# Mudar la plataforma a un servidor propio (Hostinger)

> Documento interno del PRESTADOR. Rama `vps-hostinger`, preparada el
> 1/10/2026 y **sin aplicar**: hoy el sitio sigue en Vercel con la base en Neon
> y las fotos en Vercel Blob. Esto es el camino para mudarlo entero a una VPS
> de Hostinger (KVM, Ubuntu 24.04, Docker), paso por paso y en orden.

## Qué cambia

Hoy son tres servicios: **Vercel** arma y sirve el sitio, **Neon** guarda la
base y **Vercel Blob** guarda lo que se sube desde el panel. En el servidor
propio todo eso corre en una sola máquina, en cinco contenedores:

| Contenedor | Qué hace | Reemplaza a |
|---|---|---|
| `db` | Postgres 18, la misma versión mayor que Neon | Neon |
| `app` | La aplicación (Next, empaquetado `standalone`) | Vercel |
| `web` | Caddy: HTTPS con certificado automático, comprime, sirve las fotos | El CDN de Vercel |
| `respaldo` | Un volcado diario de la base, con copia fuera de la máquina opcional | Los respaldos de Neon |
| `worker` | La cola de trabajos y las tareas programadas (el worker de Go, `backend/`) | Nada: en Vercel no había |
| `correo` | **Opcional.** Las casillas propias: recibe, guarda y manda correo (Stalwart) | Resend para los avisos; Gmail para las casillas |
| `correo-web` | **Opcional.** Leer el correo desde el navegador (el webmail propio, en Go) | — |

`correo` y `correo-web` solo levantan con `COMPOSE_PROFILES=correo` en
`.env.produccion`: ver [Correo propio](#14-correo-propio-opcional) antes de
encenderlos.

Y un sexto que no queda corriendo: `migrador`, que aplica las migraciones en
cada despliegue y corre los scripts de mudanza.

**Lo que se paga a cambio no es plata, es trabajo.** Vercel y Neon se encargan
solos de las actualizaciones, del certificado, de que el disco no se llene y de
los respaldos. Acá el certificado y los respaldos están automatizados, pero
alguien tiene que mirar de vez en cuando que sigan andando (ver
[Mantenimiento](#mantenimiento)).

## Qué hay en el repositorio

| Archivo | Para qué |
|---|---|
| `Dockerfile` | La imagen de la aplicación y la del migrador |
| `docker-compose.prod.yml` | Los servicios, los volúmenes y la red |
| `Caddyfile` | HTTPS, compresión, fotos, sondas bloqueadas, registro de acceso |
| `scripts/desplegar.sh` | El reemplazo del push que disparaba el deploy |
| `scripts/respaldo.sh` | El respaldo diario (lo corre el contenedor `respaldo`) |
| `scripts/ensayar-restauracion.sh` | Prueba restaurar un respaldo en una base aparte, sin tocar producción ([restaurar un respaldo](restaurar-un-respaldo.md)) |
| `scripts/mudar-base.sh` | Una vez: trae la base de Neon |
| `scripts/mudar-subidas.ts` | Una vez: trae los archivos de Vercel Blob |
| `servidor/fail2ban/` | El filtro y las cárceles de fail2ban |
| `backend/` | El backend en Go; por ahora, el webmail (`mjbj correo`). Ver `docs/go/` |
| `scripts/correo.sh` | El correo propio: instalarlo, casillas, alias, registros DNS, respaldo |
| `.github/workflows/desplegar.yml` | Desplegar desde GitHub, apagado por omisión |

## Antes de empezar

- Una VPS de Hostinger con **Ubuntu 24.04**. La KVM 2 (2 vCPU, 8 GB) sobra; la
  KVM 1 (4 GB) alcanza. Lo más pesado es el build, no el tráfico.
- Acceso al DNS del dominio. En esta guía el dominio es `mjbj.com.ar`; donde diga
  eso va el real.
- La connection string **directa** de Neon (sin `-pooler` en el host). Está en
  `.env.local` como `DATABASE_URL_UNPOOLED`.
- Acceso al proyecto en Vercel y al repositorio en GitHub.
- Todos los valores de las variables que hoy están cargadas en Vercel:
  `vercel env pull .env.vercel --environment=production` los baja a un archivo
  (que **no** se commitea).

En los comandos, `<IP>` es la IP pública de la VPS y `mjbj` el usuario que se
crea en el paso 2.

---

## 1. Crear la VPS

En hPanel → VPS: sistema operativo **Ubuntu 24.04** (la imagen «limpia»; la que
viene con Docker también sirve, y entonces el paso 5 ya está hecho). Al
crearla, cargar la **clave pública SSH** de la máquina desde la que se va a
administrar (`~/.ssh/id_ed25519.pub`); si no hay, `ssh-keygen -t ed25519`.

Si en hPanel está activado el firewall de la VPS, tiene que dejar pasar 22, 80
y 443 (TCP) y 443 (UDP), y con el correo propio también 25, 465, 587 y 993
(TCP). Con el `ufw` del paso 3 alcanza; el de hPanel es una
segunda capa opcional.

## 2. Un usuario que no sea root, y SSH solo con llave

```bash
ssh root@<IP>

adduser mjbj                      # pide una contraseña: es la de sudo, guardarla
usermod -aG sudo mjbj
rsync --archive --chown=mjbj:mjbj ~/.ssh /home/mjbj
```

**Antes de cerrar la sesión de root**, en otra terminal comprobar que entra:

```bash
ssh mjbj@<IP>
sudo whoami                       # tiene que decir root
```

Recién entonces se apaga el ingreso con contraseña y el de root. En Ubuntu 24.04
la configuración va en un archivo aparte; el nombre empieza con `00-` porque
para `sshd` **gana el primer valor que lee**, y Hostinger deja un
`50-cloud-init.conf` que puede habilitar contraseñas:

```bash
sudo tee /etc/ssh/sshd_config.d/00-mjbj.conf <<'EOF'
PermitRootLogin no
PasswordAuthentication no
KbdInteractiveAuthentication no
EOF
sudo sshd -t && sudo systemctl restart ssh
```

Y de nuevo, desde otra terminal, `ssh mjbj@<IP>` antes de cerrar la que está
abierta.

## 3. Firewall

```bash
sudo ufw default deny incoming
sudo ufw default allow outgoing
sudo ufw allow OpenSSH
sudo ufw allow 80/tcp
sudo ufw allow 443/tcp
sudo ufw allow 443/udp           # HTTP/3
sudo ufw enable
sudo ufw status verbose
```

**Docker se saltea `ufw` para los puertos que publica.** Es un comportamiento
conocido y es la razón de dos decisiones del compose: la base publica su puerto
solo en `127.0.0.1` (invisible desde afuera) y la aplicación no publica ninguno
(solo la alcanza Caddy por la red interna). Si algún día se agrega un servicio,
nunca publicarlo como `"puerto:puerto"` a secas.

La excepción a propósito es el **correo propio**, que publica 25, 465, 587 y
993: son puertos que tienen que estar abiertos a internet para que el correo
funcione. Se agregan igual a `ufw` para que la lista de lo abierto esté en un
solo lugar y se lea con `ufw status`:

```bash
sudo ufw allow 25/tcp    # recibir correo de otros servidores
sudo ufw allow 465/tcp   # mandar, para los programas de correo (TLS directo)
sudo ufw allow 587/tcp   # mandar, para los programas de correo (STARTTLS)
sudo ufw allow 993/tcp   # leer (IMAP cifrado)
```

**No 143 ni 110** (IMAP y POP3 sin cifrar): no hay programa de correo actual que
los necesite, y por ahí la clave viaja legible. Tampoco 4190 (filtros) ni 11334
(el panel de Rspamd): quedan solo dentro de Docker.

## 4. Actualizaciones automáticas

```bash
sudo apt update && sudo apt full-upgrade -y
sudo apt install -y unattended-upgrades
sudo dpkg-reconfigure -plow unattended-upgrades     # responder «Sí»
```

Para que los parches del kernel se apliquen sin que nadie entre a reiniciar,
reinicio automático de madrugada, fuera del horario del local:

```bash
sudo tee /etc/apt/apt.conf.d/52mjbj-reinicio <<'EOF'
Unattended-Upgrade::Automatic-Reboot "true";
Unattended-Upgrade::Automatic-Reboot-Time "05:00";
EOF
```

Los contenedores tienen `restart: unless-stopped`: vuelven solos después del
reinicio.

## 5. Docker

El de los repositorios de Docker, no el de Ubuntu (que viene viejo y sin el
plugin de compose):

```bash
sudo apt install -y ca-certificates curl
sudo install -m 0755 -d /etc/apt/keyrings
sudo curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc
echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/ubuntu $(. /etc/os-release && echo $VERSION_CODENAME) stable" \
  | sudo tee /etc/apt/sources.list.d/docker.list
sudo apt update
sudo apt install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
sudo usermod -aG docker mjbj
```

Salir y volver a entrar para que tome el grupo, y comprobar con
`docker run --rm hello-world`. Pertenecer al grupo `docker` equivale a ser root
en la máquina: solo `mjbj` va ahí.

Para que los registros de los contenedores no llenen el disco:

```bash
sudo tee /etc/docker/daemon.json <<'EOF'
{ "log-driver": "local", "log-opts": { "max-size": "20m", "max-file": "5" } }
EOF
sudo systemctl restart docker
```

## 6. El DNS

En el proveedor del dominio:

| Tipo | Nombre | Valor | TTL |
|---|---|---|---|
| A | `@` | `<IP>` | 300 |
| A | `www` | `<IP>` | 300 |

Y en el **otro dominio**, `mjbj.ar`, los mismos dos registros A apuntando a la
misma IP, con `DOMINIO_ALTERNATIVO="mjbj.ar"` en el paso 8: Caddy le saca su
certificado y lo redirige con un 301 a `mjbj.com.ar`, con y sin `www`. El sitio
viejo está en `mjbj.ar`, y el 301 hace que Google pase lo que tiene indexado al
dominio nuevo en vez de empezar de cero. **No apuntarlo hasta el día de la
mudanza** (paso 12): hasta entonces, `mjbj.ar` sigue siendo el sitio viejo.

**Sin registro AAAA** (IPv6), o borrarlo si existe. Docker no tiene IPv6
activado por omisión: un visitante que entra por IPv6 llega a Caddy con la IP
interna de Docker en vez de la suya, y entonces el límite de frecuencia y
fail2ban ven a todos esos visitantes como uno solo.

**El orden importa.** Caddy pide el certificado apenas arranca, y si el dominio
todavía apunta a Vercel, Let's Encrypt lo rechaza; después de cinco rechazos
hay que esperar una hora. Para probar todo **antes** de cambiar el dominio
principal, la forma cómoda es un subdominio de prueba: un registro A
`nuevo.mjbj.com.ar → <IP>`, y `DOMINIO="nuevo.mjbj.com.ar"` en el paso 8. El día de la
mudanza se cambia `DOMINIO` y se apunta el dominio principal (paso 12).

Bajar el TTL a 300 **un día antes** de la mudanza hace que el cambio se
propague en minutos y no en horas.

## 7. Traer el código

El servidor necesita leer el repositorio. Con una llave propia, de solo
lectura:

```bash
ssh-keygen -t ed25519 -C "vps-mjbj" -f ~/.ssh/id_github -N ""
cat ~/.ssh/id_github.pub
```

En GitHub → el repositorio → Settings → Deploy keys → Add deploy key: pegar la
pública, **sin** permiso de escritura. Después:

```bash
cat >> ~/.ssh/config <<'EOF'
Host github.com
  IdentityFile ~/.ssh/id_github
EOF
git clone git@github.com:nawesan12/maderera.git ~/maderera
cd ~/maderera
git checkout main
```

## 8. El entorno

```bash
cd ~/maderera
cp .env.example .env.produccion
chmod 600 .env.produccion
nano .env.produccion
```

Lo que cambia respecto del ejemplo (el resto, con los valores de Vercel):

| Variable | Valor |
|---|---|
| `APP_URL` | `https://mjbj.com.ar` — **obligatoria**: sin ella el servidor no arranca |
| `BETTER_AUTH_URL` | `https://mjbj.com.ar` |
| `BETTER_AUTH_SECRET` | **el mismo de Vercel**: si cambia, se cierran todas las sesiones |
| `APP_ENV` | `production` |
| `SEO_INDEXAR` | `si` o `no`, **siempre declarada**: se hornea en el build |
| `DOMINIO` | `mjbj.com.ar` (o el subdominio de prueba) |
| `POSTGRES_USER` / `POSTGRES_DB` | `mjbj` / `mjbj` |
| `POSTGRES_PASSWORD` | `openssl rand -hex 32` (solo letras y números: va adentro de una URL) |
| `TAREAS_SECRETO` | ya no se usa (era del contenedor `cron`, que no existe más) |
| `BLOB_READ_WRITE_TOKEN` | **vacía**: con token, las fotos nuevas seguirían yendo a Vercel |
| `DATABASE_URL` | se ignora: la arma el compose |
| `RCLONE_REMOTE` | ver [Respaldos](#respaldos) |

### Las claves de los avisos en el teléfono

El panel se instala en el teléfono y avisa de cada compra, pero solo con un par
de claves VAPID. Sin ellas el sitio anda igual y `scripts/desplegar.sh` lo
avisa en cada despliegue, sin cortarlo. Se generan **una sola vez**, en el
servidor:

```bash
cd ~/maderera
scripts/claves-push.sh .env.produccion
```

Agrega `VAPID_PUBLIC_KEY`, `VAPID_PRIVATE_KEY` y `VAPID_SUBJECT`
(`mailto:info@mjbj.com.ar`) al final del archivo. Usa solo openssl —no hace
falta Node fuera de los contenedores— y **no pisa claves que ya estén**: cada
teléfono que activó los avisos queda atado a la clave pública, y cambiarla los
deja mudos hasta que cada uno los vuelva a activar. Si se va a mudar desde
Vercel con avisos ya activados, copiar las de Vercel en vez de generar nuevas.

Las lee el servidor al atender, no el build: después de agregarlas alcanza con
`dc up -d --force-recreate app`. Para comprobar que andan: entrar al panel desde
el teléfono, en `/admin/avisos` tocar «Activar avisos en este dispositivo» y
después «Probar». En iPhone, el permiso solo aparece con el panel
agregado a la pantalla de inicio.

`APP_URL`, `APP_ENV` y `SEO_INDEXAR` llegan también al build: `robots.txt`, las
canónicas y el `metadataBase` se arman ahí. Si se cambian, hay que volver a
desplegar, no alcanza con reiniciar.

**`.env.produccion` no va al repositorio** (`.gitignore`) **ni a la imagen**
(`.dockerignore`).

Para no escribir el compose entero cada vez:

```bash
echo "alias dc='docker compose --env-file ~/maderera/.env.produccion -f ~/maderera/docker-compose.prod.yml'" >> ~/.bashrc
source ~/.bashrc
```

El resto de la guía usa `dc`.

### El certificado de ARCA

Cuando la clienta lo tramite, son dos archivos que van a `secretos/arca/`, **no**
a `.env.produccion`:

```bash
mkdir -p ~/maderera/secretos/arca
# copiarlos desde la máquina propia:
#   scp arca.crt arca.key mjbj@<IP>:~/maderera/secretos/arca/
sudo chown 1001:1001 ~/maderera/secretos/arca/arca.*
sudo chmod 400 ~/maderera/secretos/arca/arca.*
```

El compose monta esa carpeta en solo lectura en `/run/secrets/arca/` y ya
declara las rutas (`ARCA_CERTIFICADO_ARCHIVO`, `ARCA_CLAVE_PRIVADA_ARCHIVO`). El
dueño `1001` es el usuario con que corre la aplicación adentro del contenedor.
Nunca entran en la imagen. Mientras no estén, la facturación sigue con el
proveedor interno, igual que hoy, y `/admin/arca` dice qué falta.

## 9. fail2ban

```bash
sudo apt install -y fail2ban
sudo mkdir -p /var/log/caddy && sudo touch /var/log/caddy/acceso.log
sudo cp ~/maderera/servidor/fail2ban/filter.d/caddy-sondas.conf /etc/fail2ban/filter.d/
sudo cp ~/maderera/servidor/fail2ban/jail.d/mjbj.local /etc/fail2ban/jail.d/
sudo systemctl enable --now fail2ban
sudo systemctl restart fail2ban
sudo fail2ban-client status
```

Dos cárceles: `sshd` (intentos de entrar por SSH) y `caddy-sondas`, que lee el
registro de Caddy y banea por un día a quien pide tres veces en diez minutos
rutas como `/wp-login.php` o `/.env`. Esas rutas Caddy ya las contesta con 404
sin despertar a la aplicación; el ban es para que el robot deje de gastar
conexiones.

El ban va a la cadena `DOCKER-USER` y no a `INPUT` —el comentario en
`mjbj.local` explica por qué—. Para comprobar el filtro contra el registro
real: `sudo fail2ban-regex /var/log/caddy/acceso.log caddy-sondas`.

**Esto vale mientras Cloudflare sea sólo DNS** (nube gris), que es como se usa
Cloudflare en los proyectos de Nahuel. El `Caddyfile` ya cree `CF-Connecting-IP`
de los rangos de Cloudflare, así que si alguien prende el proxy (nube naranja)
el registro sigue anotando la IP del visitante y fail2ban la detecta bien, pero
**el ban no sirve**: la conexión TCP que llega a la VPS es la del servidor de
Cloudflare, no la del robot, y una regla en `DOCKER-USER` contra la IP del
robot no corta nada. Nada avisa: `fail2ban-client status` muestra baneados y
los pedidos siguen entrando.

Si se prende el proxy, antes o el mismo día:

- **Cambiar la acción de `caddy-sondas`** por una que bloquee en Cloudflare:
  fail2ban trae `cloudflare-token`, que crea una regla de acceso por IP con la
  API (un token con permiso «Zone → Firewall Services → Edit» sólo de esa zona,
  guardado en `/etc/fail2ban/action.d/cloudflare-token.local`, nunca en el
  repo). O, más simple, sacar la cárcel y bloquear las mismas rutas
  (`/wp-*`, `/.env`, `/.git`, `*.php`…) con una regla del WAF de Cloudflare,
  que las corta antes de que lleguen a la VPS.
- **Cerrar el 80 y el 443 a todo lo que no sea Cloudflare** en `DOCKER-USER`,
  con la misma lista de rangos del `Caddyfile`. Si no, quien conozca la IP de
  la VPS se saltea Cloudflare y su WAF.
- `sshd` no cambia: el 22 no pasa por Cloudflare.

## 10. Mudar los datos

**Con el sitio viejo quieto.** Todo lo que se venda en Vercel después del
volcado no llega a la base nueva. Hacerlo fuera del horario del local, y avisar.

```bash
cd ~/maderera

# La base: pregunta dos veces antes de tocar nada.
NEON_URL='postgresql://…@ep-….neon.tech/neondb?sslmode=require' ./scripts/mudar-base.sh

# Los archivos de Vercel Blob. Primero ver qué haría:
dc --profile herramientas build migrador
dc --profile herramientas run --rm migrador node_modules/.bin/tsx scripts/mudar-subidas.ts --probar
# y después hacerlo:
dc --profile herramientas run --rm migrador node_modules/.bin/tsx scripts/mudar-subidas.ts
```

`mudar-subidas.ts` no tiene una lista de columnas: recorre todas las de texto y
JSON de la base buscando URLs de Blob, baja cada archivo al volumen de subidas y
reescribe la fila a `/subidas/<nombre>`. Se puede correr las veces que haga
falta; si alguna descarga falla, lo dice y la próxima corrida la reintenta.

**Los adjuntos de WhatsApp son la excepción**: son fotos y documentos de
clientes, así que no van a `/subidas/` (que Caddy sirve a cualquiera) sino al
volumen `privado`, y la fila queda como `privado:<nombre>`. El script los muda
solos, también los que habían quedado en la carpeta pública antes de este
cambio. Los dos volúmenes entran en el respaldo: un `.tar.gz` los domingos y,
con rclone, una copia diaria (ver [Respaldos](#respaldos)).

**No dar de baja Vercel Blob** hasta que `--probar` diga «No hay URLs de Vercel
Blob en la base».

Si es una instalación sin datos previos (una copia de prueba), este paso se
saltea: el primer despliegue crea las tablas.

## 11. Primer despliegue

```bash
cd ~/maderera
./scripts/desplegar.sh --sin-pull
```

Hace, en orden: levanta la base, construye las imágenes (unos cinco minutos la
primera vez), **respalda antes de migrar**, migra en un contenedor de un solo
uso y recién ahí levanta la aplicación nueva y espera a que el chequeo de salud
dé bien. Si la migración falla, corta y la aplicación anterior sigue como
estaba. Al final levanta Caddy y el respaldo.

### Comprobar que anda

**Un 200 no prueba que ande**: el error boundary también responde 200. Hay que
mirar el contenido.

```bash
curl -sI https://mjbj.com.ar | head -20       # 200, Strict-Transport-Security, X-Frame-Options
curl -s https://mjbj.com.ar/robots.txt        # con SEO_INDEXAR=no tiene que decir Disallow: /
curl -s https://mjbj.com.ar | grep -o '<title>[^<]*'
curl -sI https://mjbj.com.ar/wp-login.php     # 404, y en el registro de Caddy
dc ps                                      # app «healthy»
```

Y en el navegador, con cada rol: entrar al panel, abrir el catálogo, **subir una
foto de producto y verla en el catálogo** (prueba el volumen, Caddy y la
optimización de imágenes de una vez), abrir el mostrador.

## 12. Cambiar el dominio

Si se probó con un subdominio:

1. `DOMINIO`, `APP_URL` y `BETTER_AUTH_URL` en `.env.produccion` pasan al
   dominio real.
2. En el DNS, el registro A de `@` y el de `www` pasan a `<IP>` (borrar los
   que apuntaban a Vercel). Lo mismo en `mjbj.ar` (`@` y `www`), con
   `DOMINIO_ALTERNATIVO="mjbj.ar"` en `.env.produccion`.
3. `./scripts/desplegar.sh --sin-pull` (las URLs se hornean en el build).
4. `dc logs -f web` hasta ver `certificate obtained successfully` para cada
   nombre (cuatro con el dominio alternativo).
5. `curl -sI https://mjbj.ar/catalogo` tiene que dar `301` con
   `location: https://mjbj.com.ar/catalogo`, y `curl -sI https://mjbj.ar/placas/`
   con `location: https://mjbj.com.ar/catalogo?cat=placas`: las direcciones
   del WordPress viejo van cada una a su equivalente
   (`servidor/caddy/sitio-viejo.caddy`, generado desde `lib/sitio-viejo.ts`).
6. **Buscadores**: Search Console, *Cambio de dirección*, sitemap, Perfil de
   Empresa de cada sucursal y Merchant Center, en `docs/SEO-MUDANZA.md`. Ojo
   antes de empezar: los dos dominios están detrás de Cloudflare, y hoy una
   regla de Cloudflare manda todo `mjbj.com.ar` a la portada de `mjbj.ar`;
   esa regla se borra, y los registros van en «Solo DNS» para que Caddy saque
   los certificados.

Y lo que apunta al sitio desde afuera:

- **Mercado Pago** → Tus integraciones → Webhooks:
  `https://mjbj.com.ar/api/pagos/webhook`. Las preferencias nuevas ya mandan la
  URL correcta (sale de `APP_URL`).
- **Meta** → la app de WhatsApp → Webhooks: `https://mjbj.com.ar/api/whatsapp/webhook`,
  con el verify token de `WHATSAPP_WEBHOOK_SECRET` y los campos `messages` y
  `message_template_status_update` (el trámite completo, en
  [WHATSAPP.md](WHATSAPP.md)). Después, en el panel, **WhatsApp →
  Configuración → Probar la conexión**: tiene que decir «Webhook suscripto» en
  verde, y «Último aviso de Meta» tiene que tener la hora del primer mensaje que
  se mande al número para probar.
- **El agente del taller**, en la PC del aserradero: `MJBJ_URL` (ver
  `agente-taller/README.md`).
- **Resend**: no cambia (es por dominio de correo, no del sitio).

## 13. Desconectar Vercel

Para que un push a `main` no salga a dos lados:

1. Vercel → proyecto `maderera` → Settings → Git → **Disconnect**. Así un push
   ya no dispara un deploy allá.
2. Settings → Domains: quitar el dominio, para que Vercel no lo reclame.
3. **Dejar Neon y Vercel Blob un par de semanas**, sin borrar: son la vuelta
   atrás. Pasado ese tiempo y con el respaldo diario funcionando
   ([Respaldos](#respaldos)), se borran el proyecto, el almacenamiento de Blob y
   la base de Neon.

Desde ahora, desplegar es entrar por SSH y correr `./scripts/desplegar.sh`
(trae `main` solo). O, sin terminal, el workflow de GitHub: ver
`.github/workflows/desplegar.yml`, que explica cómo habilitarlo y cómo hacer
que despliegue en cada push.

## 14. Correo propio (opcional)

Casillas con el dominio de la maderera —`ventas@`, `administracion@`— que se
leen desde el teléfono, la PC o el navegador, y por las que salen también los
avisos y las campañas de la tienda. Corre en dos contenedores más: `correo`
(Stalwart: mandar, recibir, leer por IMAP, firmar con DKIM, filtrar spam y
bloquear a quien prueba claves, en un solo proceso) y `correo-web` (el
webmail, en `correo.<dominio>`).

### Antes de decidir

**Es la pieza que más mantenimiento pide de todo el servidor**, y conviene
decidirlo sabiendo eso:

- **Que el correo llegue no depende solo de nosotros.** Gmail y Outlook miran
  la reputación de la IP que manda. Una IP nueva de una VPS no tiene ninguna, y
  los primeros días parte de lo que sale puede caer en spam aunque todo esté
  bien configurado. Se corrige con tiempo y poco volumen (ver
  [Calentar la IP](#calentar-la-ip)).
- **Hostinger limita lo que sale de la VPS a 5 correos por minuto**
  (ver [su ayuda](https://www.hostinger.com/support/7854530-is-smtp-port-25-blocked-on-hostinger-vps/)).
  El puerto 25 no está bloqueado, pero 5 por minuto son 300 por hora: alcanza
  para las casillas y los avisos de pedidos, **no para una campaña a toda la
  base de clientes**. Para eso hay que mandar por un relay (ver
  [Si 5 por minuto no alcanza](#si-5-por-minuto-no-alcanza)).
- **Si el servidor se cae, no entra correo.** Los otros servidores reintentan
  durante días, así que una caída de horas no pierde nada; una máquina perdida
  sin respaldo, sí.

**La alternativa**, que es lo que haría alguien que no quiere administrar
correo: las casillas en el correo de Hostinger (Business Email) o en Google
Workspace, y la tienda mandando sus avisos por Resend como hasta ahora. Se
paga un abono por casilla y no hay nada que mantener. Las dos cosas son
compatibles con el resto de esta guía: si se elige eso, no se enciende el
perfil `correo` y listo.

### Con el correo de Hostinger en vez del propio

Si las casillas se contratan en Hostinger (Business Email, en hPanel →
*Correos*), **la tienda puede mandar sus avisos y campañas por ahí mismo**,
sin Resend y sin el servidor de correo de este compose:

1. En hPanel, crear las casillas (`ventas@`, `administracion@`) y una para la
   tienda: `avisos@mjbj.com.ar`. Si el dominio está en Hostinger, hPanel carga
   solo los registros MX, SPF y DKIM; si está en otro lado, los muestra para
   copiarlos. **Confirmar en hPanel** que los tres figuren como verificados
   antes de mandar nada: sin DKIM, los avisos caen en spam.
2. Sumar el DMARC a mano (hPanel no siempre lo crea): TXT `_dmarc` con
   `v=DMARC1; p=none; rua=mailto:postmaster@mjbj.com.ar`, y endurecerlo como se
   explica [más abajo](#los-registros-dns).
3. En `.env.produccion`, **sin** `COMPOSE_PROFILES=correo`:

   ```bash
   EMAIL_PROVIDER="smtp"
   SMTP_HOST="smtp.hostinger.com"
   SMTP_PUERTO="465"
   SMTP_USUARIO="avisos@mjbj.com.ar"
   SMTP_CLAVE="<la clave de la casilla>"
   EMAIL_REMITENTE="Maderera Juan B. Justo <avisos@mjbj.com.ar>"
   ```

   `SMTP_NOMBRE_TLS` no hace falta: con un servidor público la app lo ignora y
   valida el certificado de Hostinger contra su propio nombre.
4. Desplegar y mandar una prueba desde `/admin` (un aviso de pedido a una
   casilla propia). Mirar en Gmail → *Mostrar original* que diga
   `SPF: PASS`, `DKIM: PASS` y `DMARC: PASS`.

**El ritmo de las campañas** queda en 3 por minuto por omisión, que es seguro.
El tope que manda ya no es el de la VPS sino **el diario del plan de correo**
(se ve en hPanel): conviene que `CAMPANAS_POR_MINUTO × 60 × horas de envío`
quede holgadamente por debajo, dejando lugar a los avisos del día. Si una
campaña pasa el tope, Hostinger rechaza lo que sobra y la tanda reintenta más
tarde; no se pierde, pero tarda.

**Programas de correo** con esta opción: entrante `imap.hostinger.com` (993,
SSL/TLS), saliente `smtp.hostinger.com` (465, SSL/TLS), y el webmail de
Hostinger en vez del propio. Las secciones que siguen —encenderlo, DNS
propio, calentar la IP, relay— son solo para el servidor propio.

### Encenderlo

1. **Puertos**: los del [paso 3](#3-firewall) para el correo, y en el firewall
   de hPanel si está activo.
2. **DNS**: los registros de [abajo](#los-registros-dns), salvo el DKIM, que
   sale en el paso 5. Esperar a que propaguen (`dig +short mail.mjbj.com.ar`
   tiene que dar la IP).
3. **PTR (DNS inverso)**: hPanel → VPS → Configuración → **Dirección IP** →
   *Set PTR record* junto a la IPv4, con el valor `mail.mjbj.com.ar`
   ([ayuda de Hostinger](https://www.hostinger.com/support/4805528-how-to-setup-reverse-dns-on-vps/)).
   Sin esto, Gmail rechaza o manda a spam casi todo.
4. En `.env.produccion`:

   ```bash
   COMPOSE_PROFILES="correo"
   CORREO_CLAVE="$(openssl rand -base64 32)"        # la clave de las sesiones del webmail
   CORREO_ADMIN_CLAVE="$(openssl rand -base64 24)"  # la del administrador del servidor de correo
   ```

   y desplegar (`./scripts/desplegar.sh`). Caddy saca el certificado de
   `mail.` (necesita el registro A de `mail` apuntando acá).

5. **Instalarlo** (una vez; se puede repetir sin romper nada):

   ```bash
   scripts/correo.sh iniciar
   ```

   Hace lo que pide el asistente de Stalwart: el nombre `mail.<dominio>`, el
   dominio, las dos llaves DKIM (Ed25519 y RSA), el puerto 587, el
   administrador `admin@<dominio>` con `CORREO_ADMIN_CLAVE`, y el certificado
   de Caddy. Si Caddy todavía no lo tenía, avisa: se vuelve a correr cuando
   esté.

6. Las casillas de verdad y los alias:

   ```bash
   scripts/correo.sh alta postmaster@mjbj.com.ar
   scripts/correo.sh alta ventas@mjbj.com.ar
   scripts/correo.sh alta administracion@mjbj.com.ar
   scripts/correo.sh alias info@mjbj.com.ar ventas@mjbj.com.ar
   ```

   `alta` sin clave genera una de 20 caracteres y la muestra **una sola vez**.
   `postmaster@` conviene que lo lea alguien: ahí llegan los reportes de DMARC.
   Un alias llega a **una** casilla; para repartir a varias, una casilla
   compartida o una regla en el webmail.

7. **La tienda manda por acá**: una casilla para ella y, en `.env.produccion`,

   ```bash
   EMAIL_PROVIDER="smtp"
   SMTP_USUARIO="avisos@mjbj.com.ar"
   SMTP_CLAVE="<la que dio «alta»>"
   EMAIL_REMITENTE="Maderera Juan B. Justo <avisos@mjbj.com.ar>"
   ```

   **El remitente tiene que ser la misma casilla** (o un alias suyo): el
   servidor no deja que una casilla mande como otra. El resto (`SMTP_HOST`,
   `SMTP_PUERTO`, `SMTP_NOMBRE_TLS`) lo pone el compose. Desplegar de nuevo.

8. Probar en [mail-tester.com](https://www.mail-tester.com): mandarle un correo
   desde el webmail y desde la tienda. Tiene que dar 9/10 o más; lo que falte
   lo dice con nombre y apellido (casi siempre, un registro DNS).

### Montarlo antes de mudar el dominio

El correo se puede encender en el dominio real **mientras el sitio sigue en
la dirección de prueba y las casillas siguen en el proveedor de antes**: en
`.env.produccion`, `CORREO_DOMINIO="mjbj.com.ar"`. Sin esa variable, el
correo usa el `DOMINIO` del sitio.

Lo único que hace falta en el DNS para eso son los registros A de `mail`,
`correo` y `autoconfig` (en Cloudflare, «Solo DNS», sin nube naranja: el
correo no pasa por el proxy). **El MX, el SPF y el DKIM del proveedor viejo
no se tocan**: el correo sigue llegando allá, y las casillas nuevas se
llenan con una copia. Con el PTR y los puertos del paso 3, el resto es
[Encenderlo](#encenderlo) igual.

**Instalado y cerrado, antes de todo eso.** Con `CORREO_ESCUCHA="127.0.0.1"`
en `.env.produccion`, Stalwart y el webmail se instalan y se prueban sin que
25, 465, 587 ni 993 queden abiertos a internet (Docker publica por encima de
`ufw`: no abrirlos en el cortafuegos no alcanza). Así quedó la VPS el
27/11/2026. Caddy no le pide a Let's Encrypt los certificados de `correo.` ni
de `autoconfig.` hasta la primera visita (`on_demand`, con el permiso en el
Caddyfile), así que esos dos andan apenas se carga su registro A. El de
`mail.` sí se pide al arrancar y se reintenta cada vez más espaciado: el día
que se carga su registro A, `dc restart web` lo pide al toque, y después
`scripts/correo.sh iniciar` (otra vez) se lo pasa a Stalwart. Hasta entonces
el webmail muestra la pantalla de entrada pero no puede entrar: verifica el
certificado de `mail.` y Stalwart tiene uno provisorio.

El día del MX: sacar `CORREO_ESCUCHA` de `.env.produccion`, abrir los puertos
en `ufw` (paso 3) y `dc up -d --no-deps correo`.

### Mudar las casillas desde otro proveedor

Por cada casilla: crearla acá (`scripts/correo.sh alta`) y copiar su correo
con `scripts/traer-correo.sh`, que corre imapsync. Copia solo lo que falta y
no borra nada en el origen, así que se corre dos veces:

1. **Ahora**, con el MX todavía en el proveedor viejo: la pasada larga.
   `scripts/traer-correo.sh ventas@mjbj.com.ar` pide la clave de cada lado.
2. **El día del cambio**: se cambia el MX (y SPF, DKIM, DMARC: [abajo](#los-registros-dns)),
   y se vuelve a correr por cada casilla para traer lo que entró en el medio.
   Durante un día o dos todavía puede entrar algo allá (el DNS tarda en
   propagarse): una tercera pasada al otro día lo recoge.

**Zoho, que es lo que usa hoy mjbj.com.ar**, da IMAP solo en los planes
pagos (`imappro.zoho.com`, el servidor por omisión del script). En el plan
gratis las cuentas nuevas no pueden activarlo: o se paga un mes de Mail Lite
para mudar, o se exporta cada casilla desde la configuración de Zoho y se
importa a mano. Si la cuenta tiene doble factor, la clave para imapsync es
una «contraseña de aplicación» de Zoho, no la de siempre.

### Los registros DNS

`scripts/correo.sh dns` imprime los que propone Stalwart, con sus llaves DKIM.
Para `mjbj.com.ar`, los que importan:

| Tipo | Nombre | Valor | Para qué |
|---|---|---|---|
| A | `mail` | IP de la VPS | El servidor de correo |
| A | `correo` | IP de la VPS | El webmail |
| A | `autoconfig` | IP de la VPS | Que Thunderbird se configure solo |
| MX | `@` | `mail.mjbj.com.ar` (prioridad 10) | Adónde se entrega el correo para `@mjbj.com.ar` |
| TXT | `@` | `v=spf1 mx -all` | Solo el servidor del MX puede mandar como `@mjbj.com.ar` |
| TXT | `v1-ed25519-<fecha>._domainkey` y `v1-rsa-<fecha>._domainkey` | los dos que da `scripts/correo.sh dns` | La firma DKIM de lo que sale (se firma con las dos) |
| TXT | `_dmarc` | `v=DMARC1; p=none; rua=mailto:postmaster@mjbj.com.ar; adkim=s; aspf=s` | Qué hacer con lo que no pasa SPF/DKIM, y adónde mandar los reportes |
| SRV | `_submissions._tcp` | `0 1 465 mail.mjbj.com.ar` | Programas que buscan solos dónde mandar |
| SRV | `_imaps._tcp` | `0 1 993 mail.mjbj.com.ar` | Programas que buscan solos dónde leer |

Los A van **sin el proxy de Cloudflare** (nube gris): el correo no pasa por
Cloudflare. Y el **PTR** de la IP, que no es un registro del dominio sino de
Hostinger (paso 3 de arriba).

Stalwart propone además MTA-STS, TLS-RPT, CAA y DMARC en `p=reject`: el
DMARC se carga en `p=none` primero (abajo), y el resto se puede sumar
después. **Las llaves DKIM no rotan solas** (`iniciar` lo deja así): con
rotación automática, Stalwart saca llaves nuevas cada 90 días que habría que
cargar a mano. Para que roten solas, darle a Stalwart un token de la API de
Cloudflare (panel de Stalwart → Dominio → DNS) y él publica los registros.

**DMARC empieza en `p=none`** a propósito: no rechaza nada, solo manda
reportes diarios a `postmaster@`. Así se ve si algo legítimo —la tienda, un
sistema de facturación, una impresora que manda correos— sale sin firmar.
Después de dos o tres semanas de reportes limpios, se endurece:
`p=quarantine` (lo que falle va a spam) y, más adelante, `p=reject`. Saltear
ese paso es la forma de que un aviso legítimo que nadie conocía empiece a
desaparecer.

**Si se usa Resend además** (avisos por Resend, casillas acá), los registros
que pide Resend se cargan aparte —usa su propio subdominio— y estos no cambian.

### Configurar los programas de correo

| | Servidor | Puerto | Cifrado | Usuario |
|---|---|---|---|---|
| Entrante (IMAP) | `mail.mjbj.com.ar` | 993 | SSL/TLS | la dirección completa |
| Saliente (SMTP) | `mail.mjbj.com.ar` | 465 | SSL/TLS | la dirección completa |

(587 con STARTTLS también anda, para los programas que lo prefieren.)

- **Thunderbird**: dirección y clave, nada más (lee `autoconfig`).
- **Outlook**: *Agregar cuenta* → *Configuración avanzada* → **IMAP**, con la
  tabla de arriba. Elegir IMAP y no «Exchange» ni «POP».
- **Gmail en el teléfono** (Android/iPhone): *Agregar cuenta* → *Otra* →
  **Personal (IMAP)**, con la tabla.
- **Mail del iPhone**: *Ajustes* → *Mail* → *Cuentas* → *Añadir* → *Otra* →
  *Añadir cuenta de correo*, tipo **IMAP**, con la tabla.
- **Navegador**: `https://correo.mjbj.com.ar`.

### Calentar la IP

Los primeros 15 días, poco volumen y correos que la gente abre:

- Las casillas, uso normal desde el primer día: es correo uno a uno, el mejor
  para la reputación.
- Los avisos de la tienda, también: los espera quien los recibe.
- **Las campañas, en tandas chicas** y empezando por los clientes que más
  compran (los que van a abrirlas): unas decenas por día la primera semana y
  subir de a poco. Una campaña a dos mil direcciones desde una IP nueva es la
  forma más rápida de terminar en una lista negra.
- Mirar mail-tester y los reportes de DMARC. Si Gmail empieza a mandar a spam,
  frenar las campañas antes de seguir.

### Si 5 por minuto no alcanza

El límite de Hostinger se esquiva mandando por un **relay** (Resend, Amazon
SES, Brevo, Mailgun): el servidor de correo sigue recibiendo y guardando
todo, pero lo que sale lo entrega el relay, sin el límite y con su reputación.
Con Resend, que la tienda ya conoce:

se configura en el panel de Stalwart (ver [Mantenimiento del
correo](#mantenimiento-del-correo) para entrar): *Settings → MTA → Routing*,
una ruta «relay» a `smtp.resend.com:587` con usuario `resend` y la API key
como clave, y la estrategia de salida usándola para todo.

Y en el DNS, los registros que pide Resend para el dominio. Los avisos de la
tienda siguen saliendo por `EMAIL_PROVIDER="smtp"`: pasan por el servidor
propio y de ahí al relay.

**Qué hace la aplicación con el límite.** Las campañas (`/admin/campanas`)
salen en tandas por la cola: con `EMAIL_PROVIDER="smtp"`, **3 por minuto** por
omisión, para dejar lugar a los avisos de pedidos y recibos dentro de los 5.
El editor dice cuánto va a tardar antes de enviar (mil direcciones son más de
cinco horas). Con el relay configurado, se sube con `CAMPANAS_POR_MINUTO` en
`.env.produccion` (por ejemplo, 60). Y lo que el servidor rechaza
temporalmente —el sexto correo del minuto— no se pierde: el aviso va a la
cola y se reintenta, y la tanda de la campaña corta y sigue tres minutos
después.

### Mantenimiento del correo

- **El panel de Stalwart** (cola, rechazos, IP bloqueadas, filtro de spam,
  rutas de salida) no se publica: escucha solo en la máquina. Desde la PC,
  `ssh -L 8081:127.0.0.1:8081 mjbj@<servidor>` y abrir
  `http://127.0.0.1:8081`, con `admin@<dominio>` y `CORREO_ADMIN_CLAVE`.
- **Actualizar la imagen**: la versión está fijada en el compose
  (`stalwartlabs/stalwart:v0.16.26`). Leer las notas de la versión antes —las
  mayores cambian configuración—, hacer `scripts/correo.sh respaldar`, cambiar
  el número en el compose y `dc pull correo && dc up -d correo`.
- **El certificado**: lo renueva Caddy y el worker le pide a Stalwart que lo
  vuelva a leer una vez por día (tarea `correo-certificado`). A mano:
  `scripts/correo.sh recargar-certificado`.
- **La cola**: en el panel, *Queue*. Muchos correos esperando es la señal de
  que algo rebota (un relay sin clave, una lista negra, el límite de
  Hostinger).
- **Listas negras**: si de golpe todo va a spam, mirar la IP en
  [MXToolbox](https://mxtoolbox.com/blacklists.aspx).
- **Claves**: `scripts/correo.sh clave <casilla>` genera una nueva. Cuando
  alguien deja la empresa, `baja` (borra los correos: respaldarlos antes si
  hacen falta) o `clave` para que nadie más entre.
- **Bloqueados**: Stalwart bloquea solo la IP que falla muchas claves. Si
  quedó afuera alguien de la maderera con la clave vieja en el teléfono, se
  desbloquea en el panel (*Security → Blocked IPs*).

### Por qué así, en una línea

- **Stalwart y no docker-mailserver**: un solo proceso que hace SMTP, IMAP,
  DKIM, el filtro de spam y el bloqueo de IP; la configuración se aplica por
  API (`scripts/correo.sh`) y se respalda con el resto. docker-mailserver eran
  Postfix, Dovecot, Rspamd y fail2ban, cada uno con su archivo.
- **El certificado lo saca Caddy**: el mismo que ya renueva el del sitio.
  Stalwart sabe sacar el suyo, pero pide cinco nombres (`autoconfig`,
  `autodiscover`, `mta-sts`…) y el puerto 80 es de Caddy.
- **El webmail es propio (Go + Svelte) y no tiene base**: la sesión es una
  cookie sellada con `CORREO_CLAVE`, así que el correo se lee aunque la base
  de la tienda esté caída. Corre sin root en una imagen distroless. Habla con
  Stalwart por IMAP y SMTP como cualquier programa de correo.
- **Perfil `correo`**: el servidor anda igual sin él, y apagarlo es sacar una
  línea de `.env.produccion`.

---

## Volver a la versión anterior

**Si la versión nueva anda mal** (el código, no la base). `desplegar.sh` guarda
la imagen que estaba corriendo como `mjbj-app:anterior`:

```bash
docker image tag mjbj-app:anterior mjbj-app:latest
dc up -d --no-deps --no-build app
```

Ojo: si la versión nueva traía una migración, la base ya quedó migrada y el
código viejo corre contra el esquema nuevo. Las migraciones que solo agregan
(columnas, tablas) lo aguantan; las que borran o renombran, no. En ese caso,
además:

**Si hay que volver la base atrás.** Antes de cada migración queda un volcado
en `respaldos/antes-de-migrar-<fecha>.dump`. Se pierde lo que se haya escrito
desde ese momento. El paso a paso, ensayado, está en
[restaurar un respaldo](restaurar-un-respaldo.md): se restaura en una base
nueva y se cambian de nombre, en vez de borrar los esquemas de la que está
(esa receta paraba solo `app` —la API y el worker seguían escribiendo— y
no borraba el esquema `neon_auth`, que el `pg_restore` vuelve a crear y
llenar: chocaba con lo que quedaba). Al volver
la imagen anterior, saltear el paso de migrar:

```bash
docker image tag mjbj-app:anterior mjbj-app:latest
dc up -d --no-deps --no-build app
```

**Si hay que volver a Vercel** (los primeros días, mientras Neon siga): volver
a conectar Git en Vercel, devolverle el dominio y apuntar el DNS a Vercel. Lo
que se haya escrito en el servidor después de la mudanza **no** está en Neon:
hay que volcarlo antes con `pg_dump` y cargarlo allá.

## Dónde mirar

| Qué | Dónde |
|---|---|
| La aplicación | `dc logs -f app` (los errores de Next, los `[arranque]`) |
| Caddy, certificados | `dc logs -f web` |
| Cada pedido | `/var/log/caddy/acceso.log` (JSON; `client_ip` es la IP real) |
| El respaldo | `dc logs respaldo` y `ls -lh ~/maderera/respaldos` |
| Las tareas programadas y la cola | `dc logs worker`; la última corrida de cada tarea, `select distinct on (tarea) tarea, periodo, estado, error from tareas_corridas order by tarea, iniciada_at desc` |
| La cola de trabajos | `select tipo, estado, intentos, ultimo_error from trabajos where estado <> 'hecho'` |
| Los baneados | `sudo fail2ban-client status caddy-sondas` |
| El correo | `dc logs -f correo`; la cola y los bloqueados, en el panel de Stalwart (ver Mantenimiento del correo) |
| El webmail | `dc logs -f correo-web` y `/var/log/caddy/webmail.log` |
| El estado | `dc ps` (la app tiene que decir `healthy`) |
| El disco | `df -h` y `docker system df` |
| Docker mismo | `journalctl -u docker` |

Si la aplicación no arranca, lo primero es `dc logs app`: si falta `APP_URL` el
servidor no levanta a propósito y lo dice en una línea que empieza con
`[arranque]`.

## Respaldos

El servicio `respaldo` se fija una vez por hora si ya está el volcado del día
y, pasadas las 3 de la mañana, lo hace: `respaldos/mjbj-<fecha>.dump`. Antes de
darlo por bueno comprueba que se pueda leer. Se guardan **14 días**
(`RESPALDO_DIAS`), junto con los `antes-de-migrar-*` que deja cada despliegue.

**Un respaldo en el mismo disco no sobrevive a que se pierda el disco.** La
copia fuera de la máquina se configura una vez con rclone (Backblaze B2, Google
Drive, cualquier S3):

```bash
docker run --rm -it -v ~/maderera/secretos/rclone:/config/rclone rclone/rclone config
# crear un destino, por ejemplo «b2»; después en .env.produccion:
#   RCLONE_REMOTE="b2:mjbj-respaldos"
dc up -d respaldo
dc logs -f respaldo     # al día siguiente tiene que decir «copiado a b2:…»
```

Allá se guardan 90 días (`RCLONE_DIAS`).

**Las fotos y los adjuntos de WhatsApp también.** La base guarda dónde están,
no los archivos: restaurar solo la base deja fichas sin fotos. Como nunca se
reescriben, alcanza con `respaldos/archivos-<fecha>.tar.gz` los domingos (se
guardan los dos últimos) y, con rclone, una copia diaria a
`<destino>/archivos/` que sube solo lo nuevo y nunca borra. Para restaurar:

```bash
docker run --rm -v mjbj_subidas:/archivos/subidas -v mjbj_privado:/archivos/privado \
  -v ~/maderera/respaldos:/r alpine tar -xzf /r/archivos-<fecha>.tar.gz -C /archivos
```

**El correo propio se respalda aparte**, porque Stalwart guarda todo
—buzones, casillas con sus claves, llaves DKIM— en una base que no se puede
copiar mientras escribe: `scripts/correo.sh respaldar` lo para unos segundos,
lo exporta a `respaldos/correo-<fecha>.tar.gz` y lo vuelve a levantar (lo que
llegue en esos segundos lo reintenta quien lo manda). El contenedor de
respaldo lo rota y lo sube a rclone junto con la base. Va en el cron del
usuario `mjbj`, antes del respaldo de las 3:

```bash
crontab -e
30 2 * * * cd ~/maderera && scripts/correo.sh respaldar >> respaldos/correo.log 2>&1
```

Para volver a uno: `scripts/correo.sh restaurar respaldos/correo-<fecha>.tar.gz`
(reemplaza todo el correo; pide confirmación). Probado: lo que llegó después
del respaldo desaparece y lo anterior vuelve, con las claves de entonces.

**Cada respaldo queda anotado en la base** (tabla `respaldos`): bien o mal,
el tamaño, si se copió afuera y el disco usado. Los domingos (en rigor, una
vez cada siete días) el script además lo restaura en una base aparte,
`mjbj_prueba_restaurar`, cuenta las tablas y la borra. La vigía del worker lo
lee y avisa si pasan 26 horas sin uno bueno (ver «Lo que avisa solo»).

**Probar una restauración a mano.** `scripts/ensayar-restauracion.sh` lo hace
entero: restaura en una base aparte, compara con producción, migra la copia y
la borra (ver [restaurar un respaldo](restaurar-un-respaldo.md), que también
tiene el procedimiento de verdad). Lo mínimo, a mano:

```bash
dc exec -T db createdb -U mjbj prueba_restauracion
dc exec -T db pg_restore -U mjbj -d prueba_restauracion --no-owner < respaldos/mjbj-<fecha>.dump
dc exec -T db psql -U mjbj -d prueba_restauracion -c "select count(*) from products"
dc exec -T db dropdb -U mjbj prueba_restauracion
```

Las facturas emitidas son documentación fiscal: perderlas es un problema de la
clienta ante ARCA.

## Lo que avisa solo

El worker revisa cada pocos minutos lo que falla por fuera del código
(`backend/internal/vigia`, [casos de operación y fallas](casos-de-operacion-y-fallas.md))
y lo muestra en `/admin/sistema`, una tarjeta por servicio. Cuando algo se
cae manda **un** aviso al teléfono de los admins y un correo a los admins y a
`AVISOS_SISTEMA` (en `.env.produccion`, separados por coma: quien mantiene el
sistema), con qué pasó y qué hacer; si sigue igual, un recordatorio por día;
y uno de «volvió a andar» cuando se arregla.

**Hasta entregar el sistema, a los admins (la dueña) no les llega nada**
(22/12/2026): mientras se prueba con el número de WhatsApp de prueba y sin
Mercado Pago, los avisos van solo a `AVISOS_SISTEMA` y quedan en
`/admin/sistema`. Al entregar, `VIGIA_AVISAR_ADMINS=si` en `.env.produccion`
y `./scripts/desplegar.sh --sin-pull`.

| Servicio | Qué mira | Avisa |
|---|---|---|
| WhatsApp | el diagnóstico contra Meta (`mjbj whatsapp prueba` sin el webhook público), `debug_token`, los rechazos de Meta de la cuenta y el último aviso del webhook | token vencido o revocado, número sin registrar, webhook sin suscribir, calidad roja, pago de Meta; token temporal a menos de 3 días; dos días sin avisos de Meta |
| Correo | `notifications_log` | 3 que no salen seguidos; 5 rebotes en un día |
| ARCA | el certificado y las facturas sin CAE | facturas sin autorizar hace más de una hora (el certificado lo avisa su tarea a 30, 7 y 1 días) |
| Mercado Pago | la cuenta conectada | desconectada o por vencer |
| Respaldos | la tabla `respaldos` | uno que falló; 26 h sin uno bueno; la copia afuera que falló |
| Disco | `statfs` de `/datos/privado` | 85 % y 95 % |
| Cola | `trabajos` | pendientes vencidos hace más de 15 minutos |
| Base | lo que tarda y `pg_stat_activity` | se muestra, no avisa |
| Certificado del sitio | el certificado que sirve el dominio | sin renovar con un sexto de vida; a 3 días; inválido; el sitio no contesta |
| Dominio | RDAP (`VIGIA_RDAP`, rdap.org) | a 30 y a 7 días |
| Audios | `GET` a whisper | whisper caído |
| Reloj | el `Date` de `VIGIA_HORA` | más de 2 minutos corrido |
| Última actualización | la tabla `despliegues` que anota `desplegar.sh` | uno que no terminó |

**El disco se mide desde adentro del contenedor**: `/datos/privado` es un
volumen de Docker, y Docker guarda los volúmenes en `/var/lib/docker`, en el
disco del sistema. Es el mismo número que `df -h /`. Si algún día Docker se
muda a otro disco, la tarjeta mide ese y el de `/` hay que mirarlo a mano.

**Si el worker se cae, nadie avisa** (la vigía corre adentro). `/admin/sistema`
lo dice («La revisión automática está parada») si lo último revisado tiene
más de 15 minutos, pero hay que entrar. Para enterarse sin entrar hace falta
algo de afuera: un monitor gratuito (UptimeRobot, Healthchecks) que pida
`https://<dominio>/robots.txt` cada cinco minutos cubre la VPS caída; el
worker caído con la VPS andando no lo cubre.

## Mantenimiento

Una vez por mes, cinco minutos:

- `df -h`: el disco por debajo del 80 %.
- `ls -lh ~/maderera/respaldos`: el de ayer está y pesa parecido a los demás.
- `dc ps`: todo `Up`, la app `healthy`.
- `docker image prune -f` y `docker builder prune -f --filter until=720h`: los
  builds viejos ocupan disco.
- Imágenes de base: `dc pull db web respaldo && dc up -d db web respaldo`
  (actualiza Postgres 18 y Caddy 2 dentro de la misma versión mayor). Pasar
  de la 18 a la 19 no es cambiar el número: los datos de una versión mayor no
  los lee la siguiente, y hay que volcar y restaurar (o `pg_upgrade`).
- Con el correo propio, ver además [su mantenimiento](#mantenimiento-del-correo).

Las actualizaciones del sistema y el certificado son automáticos.

## Lo que se gana respecto de Vercel

En Vercel se pagaba por cada uso, y varias cosas se recortaron por eso. Acá el
costo es fijo y el criterio cambia: no saturar una sola máquina.

- **Tareas programadas** (el worker de Go, `backend/cmd/mjbj/worker.go`;
  antes `lib/tareas` y un contenedor `cron`). Cada hora deja de verse lo que venció en la portada (un
  banner «hasta el 30/9» ya no sigue el 1/10); a las 7 salen los
  recordatorios de eventos, el parte del día al panel y la limpieza de tablas
  que crecían solas; los lunes, las reseñas de Google y los candidatos a baja.
  Cada una corre **una vez por período**: el candado está en
  `tareas_corridas`, así que reiniciar el worker no repite nada. Para que
  una vuelva a correr hoy, borrar su fila de `tareas_corridas` del período.
- **Una cola con reintentos** (`backend/internal/cola`, la atiende el
  worker; un trabajo nuevo lo despierta en el acto). Los webhooks de Mercado Pago y de
  WhatsApp guardan el trabajo y contestan; si el proceso se reinicia en ese
  segundo —un despliegue— el pago o el mensaje no se pierden. Lo que falla se
  reintenta con espera creciente, y lo que agota los intentos avisa al panel.
- **Tiempo real** (`lib/vivo`, con `PLATAFORMA=vps`). Postgres avisa con
  `LISTEN/NOTIFY` y el panel lo recibe por SSE: la bandeja de WhatsApp, el
  taller y los pedidos web nuevos aparecen sin recargar, y el mostrador se
  entera de un precio nuevo al instante. Una sola conexión escucha por proceso.

## Lo que se pierde respecto de Vercel

- **El CDN.** `/catalogo` y `/stock` mandan `Vercel-CDN-Cache-Control` para que
  la red de Vercel guarde la página cinco minutos; Caddy no guarda copias, así
  que acá esas dos páginas se arman en cada pedido. No es caro: los datos de
  abajo salen de `unstable_cache` con etiqueta y no van a la base. Si algún día
  hace falta, poner Cloudflare adelante: lee `CDN-Cache-Control`, que ya se
  manda (y entonces hay que declararlo en `trusted_proxies` del `Caddyfile`).
- **Las vistas previas por rama.** Cada cambio se prueba en local, o en una
  segunda copia del servidor con `APP_ENV="staging"` y `SEO_INDEXAR="no"`.
- **La optimización de imágenes la hace la propia máquina.** El resultado queda
  en el volumen `next_cache`, que sobrevive a los despliegues.
- **Un despliegue corta unos segundos.** El contenedor viejo termina lo que
  tiene en curso —hasta 30 segundos, incluido lo pendiente de `after()`— y
  arranca el nuevo. Además, una pestaña que quedó abierta desde antes del
  despliegue puede dar «Failed to find Server Action» en el próximo envío de un
  formulario: la clave de las acciones cambia en cada build. Se arregla
  recargando.

## Por qué cada decisión, en una línea

- **El build necesita la base**: Next prerenderiza páginas que leen ajustes y
  sucursales. Por eso la base publica `127.0.0.1:5432` y el build usa la red
  del host.
- **El migrador es una imagen aparte**: `drizzle-kit` necesita sus
  dependencias, que el empaquetado `standalone` deja afuera.
- **Las fotos en un volumen y no en `public/`**: con `standalone`, Next solo
  sirve lo que había en `public/` al arrancar, y la imagen se reconstruye en
  cada despliegue. Caddy las sirve directo; `next/image` las pide a
  `app/api/subidas/[archivo]` (ver `next.config.ts`).
- **Las cabeceras de seguridad solo en `next.config.ts`**: Caddy no agrega
  ninguna, salvo en `/subidas/`, que no pasa por Next.
- **La IP del cliente**: Caddy reemplaza el `X-Forwarded-For` que trae el
  cliente y la aplicación no tiene puerto publicado; el límite de frecuencia de
  `lib/limites` cuenta contra la IP real.
- **`DATABASE_SSL=off`**: la base está en la misma red privada y su Postgres no
  admite SSL. `DATABASE_POOL_MAX` permite subir las diez conexiones sin tocar
  código.
- **`APP_ENV`**: lo que en Vercel era `VERCEL_ENV`. Decide si se indexa.
