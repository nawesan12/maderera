#!/usr/bin/env bash
#
# Despliegue en el servidor propio.
#
# Reemplaza al push que disparaba el deploy en Vercel. Hace lo mismo que se
# hacía a mano, en el orden que importa:
#
#   1. Trae el código.
#   2. Construye las dos imágenes: la de la aplicación y la del migrador.
#   3. **Respalda la base antes de migrar.** Una migración que sale mal con el
#      respaldo de ayer pierde un día de facturación; con el de hace un minuto,
#      no pierde nada.
#   4. Migra, en un contenedor de un solo uso. **Si falla, se corta acá**: la
#      aplicación que está corriendo sigue siendo la vieja, contra el esquema
#      viejo, y no se entera de nada.
#   5. Recién ahí cambia el contenedor de la aplicación por el nuevo.
#
# El orden es el de siempre y por el mismo motivo: si se levanta primero el
# código nuevo, corre contra el esquema viejo.
#
# Uso: ./scripts/desplegar.sh            (trae el código con git pull)
#      ./scripts/desplegar.sh --sin-pull (despliega lo que ya hay en la carpeta)

set -euo pipefail

cd "$(dirname "$0")/.."

ENTORNO=.env.produccion
COMPOSE=(docker compose --env-file "$ENTORNO" -f docker-compose.prod.yml)
# Para ensayar la mudanza en otra máquina: un compose más que pisa lo que ahí
# no puede ser igual (puertos ocupados, rutas). En el servidor no se declara.
# Ver «Ensayar en otra máquina» en docs/SERVIDOR-PROPIO.md.
if [ -n "${COMPOSE_ENSAYO:-}" ]; then
  COMPOSE+=(-f "$COMPOSE_ENSAYO")
fi

if [ ! -f "$ENTORNO" ]; then
  echo "Falta $ENTORNO. Copiá .env.example y completalo (ver docs/SERVIDOR-PROPIO.md)." >&2
  exit 1
fi

# Lo mínimo para que el despliegue tenga sentido. El compose también se queja
# si falta alguna, pero tarde y en inglés.
faltan=()
for variable in POSTGRES_USER POSTGRES_PASSWORD POSTGRES_DB DOMINIO APP_URL BETTER_AUTH_SECRET BETTER_AUTH_URL; do
  if ! grep -Eq "^${variable}=\"?[^\"[:space:]]+" "$ENTORNO"; then
    faltan+=("$variable")
  fi
done
if [ ${#faltan[@]} -gt 0 ]; then
  echo "En $ENTORNO faltan: ${faltan[*]}" >&2
  exit 1
fi

# Lo que no frena el despliegue pero apaga algo que la clienta pidió. Se avisa
# y se sigue: el sitio anda igual, y cortar acá dejaría sin desplegar un
# arreglo urgente por una clave que se puede agregar después.
avisos=()
for variable in VAPID_PUBLIC_KEY VAPID_PRIVATE_KEY; do
  if ! grep -Eq "^${variable}=\"?[^\"[:space:]]+" "$ENTORNO"; then
    avisos+=("$variable")
  fi
done
if [ ${#avisos[@]} -gt 0 ]; then
  echo "Aviso: en $ENTORNO faltan ${avisos[*]}." >&2
  echo "  Sin eso, el panel no avisa en el teléfono cuando entra una venta." >&2
  echo "  Se generan una sola vez con: scripts/claves-push.sh $ENTORNO" >&2
  echo >&2
fi

if [ "${1:-}" != "--sin-pull" ]; then
  echo "→ Trayendo el código"
  git pull --ff-only
fi

GIT_SHA="$(git rev-parse --short=12 HEAD)"
export GIT_SHA
echo "→ Desplegando $GIT_SHA"

# Las carpetas que el compose monta desde el disco del servidor. Si no
# existieran, Docker las crearía como root y vacías; mejor que existan desde ya.
mkdir -p respaldos secretos/arca secretos/rclone

echo "→ Levantando la base (el build la necesita)"
"${COMPOSE[@]}" up -d --wait db

# Cada despliegue queda anotado en la base (tabla `despliegues`, 01070): el
# worker avisa si uno empezó y no terminó (casos de operación y fallas). Al
# salir por cualquier lado, bien o mal, se anota cómo terminó. La primera vez
# la tabla todavía no existe (se crea al migrar): no pasa nada.
anotar_despliegue() {
  "${COMPOSE[@]}" exec -T db sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -q -v ON_ERROR_STOP=1' >/dev/null 2>&1 <<< "$1" || true
}
anotar_despliegue "insert into despliegues (version) values ('$GIT_SHA');"
terminar_despliegue() {
  local codigo=$?
  local ok=false
  [ "$codigo" -eq 0 ] && ok=true
  anotar_despliegue "insert into despliegues (version, empezado_at) select '$GIT_SHA', now() where not exists (select 1 from despliegues where version = '$GIT_SHA' and terminado_at is null);
    update despliegues set terminado_at = now(), ok = $ok where id = (select max(id) from despliegues where version = '$GIT_SHA' and terminado_at is null);"
}
trap terminar_despliegue EXIT

# La imagen que está corriendo queda guardada con otro nombre: es la vuelta
# atrás si la nueva sale mal (ver «Volver a la versión anterior» en
# docs/SERVIDOR-PROPIO.md).
if docker image inspect mjbj-app:latest >/dev/null 2>&1; then
  docker image tag mjbj-app:latest mjbj-app:anterior
fi

# Primero el migrador y la migración, después la aplicación. El build de la
# aplicación prerenderiza páginas que leen la base: si el código nuevo lee una
# columna que trae la migración, construirlo contra el esquema viejo falla. Al
# revés el riesgo es menor —la versión que sigue corriendo convive un par de
# minutos con columnas que no conoce—, y si el build falla después de migrar,
# la anterior sigue sirviendo.
# El secreto con que el worker de Go le avisa a Next qué revalidar. Si falta
# se genera una vez: es entre dos servicios de esta misma máquina y nadie lo
# tiene que tipear.
if ! grep -Eq '^REVALIDAR_SECRETO=.+' "$ENTORNO"; then
  echo "REVALIDAR_SECRETO=\"$(openssl rand -hex 32)\"" >> "$ENTORNO"
  echo "→ Generé REVALIDAR_SECRETO en $ENTORNO"
fi
# El secreto con que Next le pide a la API lo que no va con la sesión de
# nadie: los precios de una lista para la caché, y el recibo y el resumen de
# cuenta que arman los PDF y los avisos de la cola. Sin él, Go contesta 403.
# Lo leen los dos (app y api) del mismo archivo.
if ! grep -Eq '^API_SECRETO_INTERNO=.+' "$ENTORNO"; then
  echo "API_SECRETO_INTERNO=\"$(openssl rand -hex 32)\"" >> "$ENTORNO"
  echo "→ Generé API_SECRETO_INTERNO en $ENTORNO"
fi

echo "→ Construyendo el backend en Go"
"${COMPOSE[@]}" build api

echo "→ Respaldando la base antes de migrar"
mkdir -p respaldos
respaldo="respaldos/antes-de-migrar-$(date +%Y-%m-%d-%H%M).dump"
# shellcheck disable=SC2016 # las variables las expande el shell del contenedor
"${COMPOSE[@]}" exec -T db sh -c 'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" -F c' < /dev/null > "$respaldo"
echo "  $respaldo ($(du -h "$respaldo" | cut -f1))"
# Quedan los diez últimos: uno por despliegue, sin tope, con la base real
# llenaban el disco (los diarios los poda el contenedor de respaldo).
ls -1t respaldos/antes-de-migrar-*.dump 2>/dev/null | tail -n +11 | xargs -r rm -f

echo "→ Migrando (goose)"
if ! "${COMPOSE[@]}" --profile herramientas run --rm migrar; then
  echo >&2
  echo "La migración FALLÓ. No se tocó la aplicación: sigue corriendo la versión anterior." >&2
  echo "El respaldo de antes de migrar está en $respaldo." >&2
  exit 1
fi

# Go primero: la aplicación nueva le pide la sesión (y, tanda por tanda, los
# datos), así que tiene que estar arriba antes de que Next arranque.
# Los volúmenes los escriben Go (65532) y Next (1001): ver `permisos` en el compose.
if ! "${COMPOSE[@]}" --profile herramientas run --rm permisos; then
  echo "Aviso: no se pudieron ajustar los permisos de subidas y privado. Ver: dc --profile herramientas run --rm permisos" >&2
fi

echo "→ Cambiando la API y el worker por los nuevos"
if ! "${COMPOSE[@]}" up -d --no-deps --wait --wait-timeout 120 api; then
  echo "La API nueva no arrancó. Ver: dc logs api" >&2
  exit 1
fi
# Whisper transcribe los audios del bot de WhatsApp: sin el modelo, no se
# levanta y los audios se contestan con «¿me lo escribís?».
if [ -f "${WHISPER_MODELOS:-../whisper-modelos}/ggml-small-q5_1.bin" ]; then
  "${COMPOSE[@]}" up -d --no-deps whisper
fi
"${COMPOSE[@]}" up -d --no-deps worker

# Los comprobantes de transferencia y los documentos técnicos van a la
# carpeta privada (se sirven con sesión, no por /subidas/). Mueve lo que haya
# quedado en la pública de antes; repetible: si no hay nada, no hace nada.
if ! "${COMPOSE[@]}" run --rm --no-deps api privados; then
  echo "Aviso: no se pudieron mover los archivos privados. Ver: dc run --rm api privados" >&2
fi

echo "→ Construyendo la aplicación"
# Con bake, no con `compose build`: la app se construye con `network: host`
# para llegar a la base, y desde Compose v5 eso es un permiso que hay que dar
# con `--allow=network.host`, que `compose build` no acepta (corta con
# «additional privileges requested»). Compose arma la definición y bake la
# construye con el permiso.
if ! "${COMPOSE[@]}" build --print app | docker buildx bake -f - --allow=network.host; then
  echo >&2
  echo "El build FALLÓ después de migrar. La aplicación anterior sigue corriendo." >&2
  exit 1
fi

echo "→ Cambiando la aplicación por la nueva"
# `--wait` espera a que el chequeo de salud dé bien: si la imagen nueva no
# arranca —por ejemplo, porque falta APP_URL—, el script termina con error y
# lo dice, en vez de dar por bueno un contenedor que se reinicia en bucle.
if ! "${COMPOSE[@]}" up -d --no-deps --wait --wait-timeout 180 app; then
  echo >&2
  echo "La aplicación nueva no arrancó. Ver: docker compose --env-file $ENTORNO -f docker-compose.prod.yml logs app" >&2
  echo "Para volver a la anterior, ver «Volver a la versión anterior» en docs/SERVIDOR-PROPIO.md." >&2
  exit 1
fi

# Otra vez después de levantar Next: un volumen vacío se copia de la imagen al
# crear el contenedor y puede volver al dueño de la imagen.
"${COMPOSE[@]}" --profile herramientas run --rm permisos > /dev/null || true

echo "→ Levantando el resto"
"${COMPOSE[@]}" up -d --no-deps web respaldo

# scripts/respaldo.sh también está montado como archivo: si cambió, el
# contenedor tiene que leer el nuevo (el que anota cada respaldo en la base).
# Un volcado a medias queda como .parcial y se rehace en la próxima hora.
respaldo_en_disco="$(md5sum < scripts/respaldo.sh)"
respaldo_andando="$("${COMPOSE[@]}" exec -T respaldo cat /respaldo.sh 2>/dev/null | md5sum)"
if [ "$respaldo_en_disco" != "$respaldo_andando" ]; then
  echo "→ El script del respaldo cambió: reiniciando el respaldo"
  "${COMPOSE[@]}" up -d --no-deps --force-recreate respaldo
fi

# El Caddyfile está montado como archivo: cuando `git pull` lo reemplaza, el
# contenedor sigue leyendo el viejo, y un cambio de rutas no se aplicaba
# nunca. Si cambió, se valida primero (un error tiraría el sitio entero) y
# recién ahí se recrea Caddy.
caddy_en_disco="$(cat Caddyfile servidor/caddy/sitio-viejo.caddy | md5sum)"
caddy_andando="$("${COMPOSE[@]}" exec -T web cat /etc/caddy/Caddyfile /etc/caddy/sitio-viejo.caddy 2>/dev/null | md5sum)"
if [ "$caddy_en_disco" != "$caddy_andando" ]; then
  echo "→ El Caddyfile cambió: validando"
  if "${COMPOSE[@]}" run --rm --no-deps -T web caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile >/dev/null; then
    "${COMPOSE[@]}" up -d --no-deps --force-recreate web
  else
    echo "Aviso: el Caddyfile nuevo no valida; Caddy sigue con el anterior." >&2
  fi
fi

# El contenedor `cron` ya no existe (la cola y las tareas de Next se borraron:
# todo lo periódico lo corre el worker de Go). Si quedó andando de un
# despliegue anterior, le pegaría cada minuto a una ruta que ya no está.
PROYECTO="$("${COMPOSE[@]}" config 2>/dev/null | sed -n 's/^name: //p' | head -n 1)"
if [ -n "$PROYECTO" ]; then
  VIEJO="$(docker ps -aq --filter "label=com.docker.compose.project=$PROYECTO" --filter label=com.docker.compose.service=cron)"
  if [ -n "$VIEJO" ]; then
    echo "→ Sacando el contenedor cron de antes"
    docker rm -f $VIEJO >/dev/null
  fi
fi

# El correo propio solo si está encendido (`COMPOSE_PROFILES=correo` en
# $ENTORNO). Nombrarlo en `up` lo encendería aunque el perfil esté apagado: por
# eso se pregunta antes qué servicios ve el compose.
if "${COMPOSE[@]}" config --services | grep -qx correo; then
  echo "→ Levantando el correo"
  if ! grep -qE '^CORREO_CLAVE=.+' "$ENTORNO"; then
    echo >&2
    echo "  Falta CORREO_CLAVE en $ENTORNO (la clave de las sesiones del webmail):" >&2
    echo "    echo \"CORREO_CLAVE=\$(openssl rand -base64 32)\" >> $ENTORNO" >&2
    exit 1
  fi
  "${COMPOSE[@]}" build correo-web
  "${COMPOSE[@]}" up -d --no-deps --remove-orphans correo correo-web

  # La primera vez Stalwart arranca sin configurar: lo instala
  # `scripts/correo.sh iniciar`. Se avisa acá, que es donde alguien está mirando.
  sleep 5
  if ! "${COMPOSE[@]}" exec -T correo test -f /etc/stalwart/config.json 2>/dev/null; then
    echo
    echo "  El correo todavía no está instalado:"
    echo "    scripts/correo.sh iniciar"
    echo "  Ver «Correo propio» en docs/SERVIDOR-PROPIO.md."
  fi
fi

echo "→ Limpiando imágenes viejas y la caché de compilación"
docker image prune -f >/dev/null
# La caché de compilación crecía con cada despliegue hasta llenar el disco
# (69 GB el 17/12/2026). Se queda con lo último, que es lo que acelera el
# próximo build, y suelta el resto.
docker builder prune -f --keep-storage 12GB >/dev/null 2>&1 || true

echo
echo "Listo: $GIT_SHA. Estado:"
"${COMPOSE[@]}" ps
