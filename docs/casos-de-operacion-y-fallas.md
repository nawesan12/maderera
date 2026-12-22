# 20 casos de operación y fallas: lo que se rompe por fuera del código

El 22/12/2026 el token de Meta (uno temporal, de 24 horas) venció y el bot de WhatsApp dejó de contestar. Nadie se enteró hasta que alguien corrió `mjbj whatsapp prueba` a mano. El código estaba bien: lo que falló fue algo de afuera —un permiso, un servicio, el servidor— y el sistema no se lo dijo a nadie.

Esta tanda mira eso: lo que puede fallar por fuera del código, quién se enteraba y cuándo (leído en el código, no supuesto), y qué tendría que pasar. Un caso está cubierto si:
- **alguien se entera solo**, sin tener que ir a buscarlo, y antes que el cliente si se puede;
- el aviso dice **qué pasó y qué hacer**, en castellano, y llega **una vez**: no cada cinco minutos;
- cuando se arregla, **llega otro que lo dice**;
- se ve en `/admin/sistema`, a 375 px, en claro y en oscuro.

Lo construido es la **vigía del worker** (`backend/internal/vigia`): cada minuto, en su propia rutina, corre lo que toca de trece chequeos (cada uno con su frecuencia, de 5 minutos a un día), guarda cómo está cada servicio en `servicios_del_sistema` (migración 01070) y, ante una falla, manda **un** aviso: al teléfono de los admins y por correo a los admins (la dueña) y a `AVISOS_SISTEMA` (quien mantiene el sistema). Una falla se confirma en dos vueltas seguidas antes de avisar (un corte de un minuto no despierta a nadie); si sigue, un recordatorio por día; cuando se arregla, «volvió a andar». La regla está en `vigia.Decidir` y no toca la base: se prueba sola. `/admin/sistema` tiene una tarjeta por servicio con su estado, qué hacer y la última vez que anduvo; lo que no anda va primero, y el inicio del admin lo muestra arriba.

Cada caso dice qué pasa, qué pasaba (quién se enteraba y cuándo), qué pasa ahora y en qué estado queda: **construido en esta tanda**, **ya estaba**, o **en parte** (lo que falta depende de algo de afuera, y se dice qué).

Las pruebas están en `backend/internal/vigia/vigia_test.go` (la regla de no repetir), `backend/internal/vigia/chequeos_test.go` (cada chequeo), `backend/internal/whatsapp/operacion_test.go` (el bot con el token vencido) y `tests/servicios-del-sistema.test.ts` (las tarjetas).

---

## A. WhatsApp

### 1. El token de Meta vence o lo revocan: el bot deja de contestar
**Pasa:** el token cargado en `WHATSAPP_ACCESS_TOKEN` era temporal (24 h), o alguien lo revocó desde Meta. Meta contesta 190 a todo: no sale ni un mensaje. Los mensajes de los clientes **siguen llegando** (el webhook no usa el token), pero nadie les contesta.
**Hacía:** cada conversación con un mensaje nuevo pasaba a una persona («El bot no pudo contestar.») con un aviso por conversación, pero el aviso no decía que era WhatsApp entero el caído, y desde la bandeja tampoco salía nada. La tarea diaria «whatsapp-conexion» (7 h) guardaba el diagnóstico, y el inicio del admin mostraba «WhatsApp está desconectado» — solo si alguien abría el inicio. Si a la noche no escribía nadie, nadie se enteraba. Del vencimiento que se venía, nada.
**Ahora:** la vigía corre el mismo diagnóstico que `mjbj whatsapp prueba` contra Meta cada cinco minutos (`whatsapp.Servicio.DiagnosticoGuardado`) y mira los rechazos 190 de los mensajes. A los diez minutos llega **«El bot de WhatsApp no contesta»**: «El token de Meta venció o lo revocaron: no sale ningún mensaje. Hay que generar uno nuevo y permanente en Meta (Business → Usuarios del sistema → Generar token) y cargarlo en el servidor como WHATSAPP_ACCESS_TOKEN…». **Antes de que pase:** `debug_token` dice cuándo vence el token; uno temporal que vence en menos de tres días avisa «El token de WhatsApp vence el 23/12 a las 11:00». Y la conversación que el bot no pudo contestar dice **«El bot no pudo contestar: WhatsApp no está mandando mensajes. Llamalo por teléfono.»**
**Pruebas:** `TestChequeoDeWhatsApp`, `TestUnAvisoPorFallaYUnoCuandoVuelve`, `TestVenceElToken`, `TestBotConElTokenVencidoPasaAPersonaYDiceQueLlame`.
**Estado:** construido en esta tanda. El token permanente lo tiene que generar Nahuel en Meta (24/11: trabado hasta verificar el negocio).

### 2. Meta frena los mensajes por calidad o por tope
**Pasa:** muchos clientes marcan los mensajes como no deseados. Meta baja la calidad del número (amarilla, después roja) y con la roja baja el límite de mensajes por día o los frena (131048).
**Hacía:** la calidad y el límite se veían en `/admin/whatsapp/configuracion`, si alguien entraba. Cada mensaje frenado mostraba su error en la bandeja. Nadie recibía un aviso. (El tope **propio** de gasto del mes sí avisa al 80 % y al 100 %: eso ya estaba.)
**Ahora:** calidad amarilla, **«Bajó la calidad del número de WhatsApp»** (ojo); roja o 131048, **«Meta puede frenar los mensajes de WhatsApp»** / «WhatsApp no está mandando mensajes» (falla), con «Mandá menos mensajes que no pidieron (promociones)…».
**Pruebas:** `TestChequeoDeWhatsApp` (rechazos de la cuenta), `TestOtraCondicionOtroAviso`.
**Estado:** construido en esta tanda.

### 3. Meta deja de mandar por un problema de la cuenta (el pago, un bloqueo)
**Pasa:** se venció la tarjeta de la cuenta de WhatsApp en Meta (131042), o Meta bloqueó la cuenta o el número por política (368, 131031). El diagnóstico puede dar bien —el token anda— y los mensajes no salen.
**Hacía:** cada mensaje fallido mostraba en la bandeja «avisale a quien mantiene el sistema». Nadie más se enteraba.
**Ahora:** la vigía mira los rechazos de las últimas seis horas con los códigos de la cuenta (`vigia.CodigosDeLaCuenta`) sin ninguno que haya salido después: **«WhatsApp no está mandando mensajes»**, con el texto de `whatsapp.ExplicarError` («Meta no está cobrando: falta o falló el medio de pago…»). Un rechazo de un cliente (no tiene WhatsApp, 131026) no cuenta.
**Pruebas:** `TestChequeoDeWhatsApp` (131042 y 131026).
**Estado:** construido en esta tanda.

### 4. El webhook deja de recibir avisos
**Pasa:** alguien saca la suscripción de la app en Meta, o cambia la ruta en Caddy, y los mensajes de los clientes no llegan. Del lado del sistema no se ve nada: simplemente, silencio.
**Hacía:** la tarea diaria guardaba el diagnóstico con el punto «Webhook suscripto» en error, sin avisar. Del silencio, nada.
**Ahora:** sin ninguna app suscripta, **«No llegan los mensajes de WhatsApp»** (falla). Dos días sin ningún aviso de Meta, **«No llegan mensajes de WhatsApp desde el 20/12 a las 18:30»** (ojo), con «Escribile al número desde un celular. Si no aparece en la bandeja, hay que revisar el webhook en Meta».
**Pruebas:** `TestChequeoDeWhatsApp` (webhook sin suscribir y dos días callado).
**Estado:** en parte. La vigía no prueba la URL pública como `mjbj whatsapp prueba` (es un pedido firmado a sí misma cada cinco minutos): una ruta rota en Caddy con la suscripción bien se ve recién a los dos días de silencio.

### 5. Whisper se cae: los audios no se transcriben
**Pasa:** el contenedor `whisper` se quedó sin memoria o no arrancó (no está el modelo).
**Hacía:** pasado el tiempo de espera, el audio entraba como «no pude escucharlo» y el bot le pedía al cliente que lo escribiera. Nadie se enteraba de que whisper estaba caído.
**Ahora:** **«Los audios de WhatsApp no se transcriben»** a los veinte minutos, con «hay que reiniciar whisper (docker compose restart whisper)». La tarjeta dice cuántos audios no se pudieron escuchar en el día.
**Pruebas:** `TestChequeoDeWhisperYDelReloj`.
**Estado:** construido en esta tanda.

---

## B. Correo

### 6. El correo saliente no sale
**Pasa:** cambió la clave del SMTP, el servidor de correo está caído o Hostinger cortó la cuenta.
**Hacía:** tres correos fallidos seguidos ponían «Los correos no están saliendo» en el inicio del admin (conexiones). Ningún aviso al teléfono: había que abrir el inicio.
**Ahora:** **«Los correos no están saliendo»** al teléfono, con el último error («535 Authentication failed») y «Revisá el servidor de correo y su clave (SMTP). Los avisos al teléfono siguen andando». Este no se manda por correo (no saldría); el de «volvió a andar», sí.
**Pruebas:** `TestChequeoDelCorreo`, `TestAvisadorMandaAQuienCorresponde`.
**Estado:** construido en esta tanda.

### 7. Los correos rebotan o un proveedor los bloquea
**Pasa:** Gmail u Hotmail empiezan a rechazar el correo de la maderera (la IP en una lista negra, el SPF mal). El SMTP los acepta y después llegan los avisos de no entrega.
**Hacía:** la tarea «correo-rebotes» (cada hora) leía los avisos de no entrega de la casilla y marcaba cada correo como rebotado: se veía buscando una dirección en `/admin/correos`. Nadie sumaba.
**Ahora:** cinco rebotes en un día, **«5 correos rebotaron hoy»**: «puede que un proveedor esté bloqueando el correo de la maderera. Mirá a quiénes en Correos enviados».
**Pruebas:** `TestChequeoDelCorreo`.
**Estado:** en parte: depende de que esté configurada la casilla que recibe los rebotes (`conexiones.ConfigRebotes`). Sin eso, un bloqueo que no devuelve aviso no se ve.

---

## C. Plata y facturas

### 8. El certificado de ARCA vence
**Pasa:** el certificado dura dos años; vencido, ARCA no autoriza facturas.
**Hacía:** la tarea «arca-certificado» avisa a los 30, 7 y 1 días (teléfono y correo a los admins, una vez por umbral), y el inicio lo muestra desde los 30 (casos de la cuarta tanda, 73).
**Ahora:** además, la tarjeta ARCA lo muestra. La vigía no manda un segundo aviso por lo mismo.
**Pruebas:** `TestElCertificadoDeArcaAvisaConTiempo` (conexiones), `TestChequeoDeArca`.
**Estado:** ya estaba.

### 9. ARCA está caído: facturas que no salen
**Pasa:** el servicio de ARCA no contesta (pasa varias veces al año, a veces horas). Las facturas quedan emitidas sin CAE.
**Hacía:** el worker las vuelve a pedir solas cada diez minutos (casos, 36). Si ARCA seguía caído toda la tarde, quedaba solo en el registro del worker.
**Ahora:** una factura que espera el CAE más de una hora, **«Hay 3 facturas sin autorizar en ARCA»**: «La más vieja es del 22/12 a las 10:15… El sistema las vuelve a pedir solo cada diez minutos. Si mañana siguen sin autorizar, avisale al contador y a quien mantiene el sistema». Cuando se autorizan, «ARCA volvió a andar».
**Pruebas:** `TestChequeoDeArca`.
**Estado:** construido en esta tanda.

### 10. Mercado Pago se desconecta
**Pasa:** la dueña revocó el permiso desde Mercado Pago, o la renovación del permiso (180 días) viene fallando.
**Hacía:** la tarea diaria renueva a los 60 días y verifica; el inicio mostraba «Mercado Pago está desconectado» con «Volver a conectar». Sin aviso: los clientes podían pasar días sin poder pagar en línea.
**Ahora:** **«Mercado Pago está desconectado»** al teléfono y por correo: «Los clientes no pueden pagar en línea. Entrá a Conexiones y tocá «Volver a conectar»…». Por vencer (la renovación falla), un ojo.
**Pruebas:** `TestChequeoDeMercadoPago`.
**Estado:** construido en esta tanda.

---

## D. El servidor

### 11. El disco de la VPS se llena
**Pasa:** las imágenes de Docker, los respaldos y las fotos. Lleno, Postgres deja de guardar (ventas que no se graban) y el respaldo falla.
**Hacía:** nada. `docs/SERVIDOR-PROPIO.md` pedía mirar `df -h` una vez por mes.
**Ahora:** al 85 %, **«El disco del servidor está al 87 %»**; al 95 %, **«El disco del servidor está casi lleno»**, con lo que queda libre y «hay que borrar imágenes viejas de Docker (docker system prune) o agrandar el disco».
**Cómo se mide:** desde adentro del contenedor, con `statfs` sobre `/datos/privado`, que es un volumen de Docker: está en `/var/lib/docker`, el disco del sistema. Es el mismo número que `df -h /` en la VPS. Si Docker se muda a otro disco, la tarjeta mide ese (está escrito en «Lo que avisa solo», `SERVIDOR-PROPIO.md`). El respaldo anota además el uso del disco donde quedan los volcados (`respaldos.disco_pct`).
**Pruebas:** `TestChequeoDelDisco` (incluye medir un disco de verdad).
**Estado:** construido en esta tanda.

### 12. Los respaldos no corren
**Pasa:** el contenedor `respaldo` está parado, `pg_dump` falla (disco lleno, la clave cambiada) o la copia fuera de la máquina (rclone) falla.
**Hacía:** el script escribía «FALLÓ» en su registro, que nadie lee. El compose lo decía: «lo que no está resuelto es que alguien mire de vez en cuando que sigue corriendo».
**Ahora:** `scripts/respaldo.sh` anota cada volcado en la base (`respaldos`, bien o mal, con el tamaño, la copia afuera y el disco). La vigía avisa **«El respaldo de la base falló»** con el error de `pg_dump`, **«Los respaldos no se están haciendo»** si pasan 26 horas sin uno bueno, y **«El respaldo no se copió fuera del servidor»**. Sin `RCLONE_REMOTE` la tarjeta dice «Los respaldos quedan solo en el servidor» (sin aviso: es una decisión, no una falla). `desplegar.sh` recrea el servicio cuando cambia su script.
**Pruebas:** `TestChequeoDeRespaldos`; `anotar` del script probado contra Postgres 18 (un detalle con apóstrofo incluido).
**Estado:** construido en esta tanda. La copia afuera depende de que se configure rclone (hoy no lo está).

### 13. Nunca se probó restaurar un respaldo
**Pasa:** el volcado existe pero, el día que hace falta, no se puede restaurar (una extensión, un permiso, un archivo cortado).
**Hacía:** `pg_restore --list` antes de darlo por bueno (lee el índice, no restaura). Restaurar de verdad era un paso a mano en el manual del servidor.
**Ahora:** una vez cada siete días el script restaura el volcado en una base aparte (`mjbj_prueba_restaurar`), cuenta las tablas y la borra; queda anotado. La tarjeta dice «probado el 21/12/2026»; sin una prueba buena en ocho días, «Falta probar que el respaldo se puede restaurar»; si la prueba falla, el renglón lo dice.
**Pruebas:** `probar_restaurar` corrido contra el volcado de la plantilla de pruebas (171 tablas: bien) y contra un archivo roto (detectado).
**Estado:** construido en esta tanda. Restaurar **las fotos** (el `.tar.gz` de los domingos) sigue siendo a mano.

### 14. El certificado HTTPS no se renueva
**Pasa:** Caddy renueva solo, con un tercio de vida por delante. Si no puede (el DNS cambió, el puerto 80 cerrado, Let's Encrypt limitó), nadie lo ve hasta que los navegadores dicen «el sitio no es seguro».
**Hacía:** nada.
**Ahora:** la vigía se conecta al sitio cada hora y lee el certificado como un navegador: con menos de un sexto de vida, **«El certificado del sitio no se está renovando»**; a tres días, falla; inválido, **«El sitio muestra un certificado inválido»**; sin respuesta, **«El sitio no contesta»**.
**Pruebas:** `TestChequeoDelCertificadoDelSitio` (incluye un servidor real con un certificado sin firmar).
**Estado:** construido en esta tanda. Con Cloudflare delante, el certificado que se lee es el de Cloudflare (el que ven los clientes); el de Caddy detrás no.

### 15. El dominio está por vencer
**Pasa:** `mjbj.com.ar` (NIC Argentina) o `iamnaw.dev` vence; vencido, se caen el sitio, el correo y el webhook de WhatsApp.
**Hacía:** nada. El aviso de renovación le llega a quien lo registró.
**Ahora:** una vez por día, RDAP (el whois de ahora, `VIGIA_RDAP`): a 30 días, **«El dominio mjbj.com.ar vence el 10/01/2027»**; a 7, falla, con «Hay que renovarlo en NIC Argentina…». Si RDAP no contesta, la tarjeta queda gris: no se inventa una falla.
**Pruebas:** `TestChequeoDelDominio`.
**Estado:** construido en esta tanda.

### 16. La cola del worker se traba, o el worker se cae
**Pasa:** un trabajo que nunca termina, o el contenedor `worker` caído: avisos, correos y respuestas del bot que no salen.
**Hacía:** cada trabajo que agotaba los intentos mandaba «Un trabajo automático no se pudo hacer» (uno por trabajo) y se veía en `/admin/sistema`. Con el worker trabado o caído, nada: justamente el que avisa es el worker.
**Ahora:** la vigía corre en su propia rutina, aparte de la vuelta de la cola: trabajos vencidos hace más de 15 minutos, **«Los trabajos automáticos están trabados»**, con «hay que reiniciar el worker». Si el worker entero se cae, `/admin/sistema` lo dice («La revisión automática está parada») cuando lo último revisado tiene más de 15 minutos.
**Pruebas:** `TestChequeoDeLaColaYLaBase`, `tests/servicios-del-sistema.test.ts` (la vigía parada).
**Estado:** en parte. El worker caído no lo avisa nadie por sí solo: hace falta un monitor de afuera (ver «Lo que avisa solo», `SERVIDOR-PROPIO.md`).

### 17. La base anda lenta
**Pasa:** una consulta trabada o un candado que no se suelta: las pantallas tardan o no cargan.
**Hacía:** nada.
**Ahora:** la tarjeta «Base de datos» dice cuánto tarda en contestar y si hay una consulta corriendo hace más de cinco minutos (sin contar el respaldo). Se muestra, no se avisa: lento no es caído, y una consulta larga puede ser legítima.
**Pruebas:** `TestChequeoDeLaColaYLaBase`.
**Estado:** en parte, a propósito. Si la base no contesta, el chequeo da falla y avisa.

### 18. La VPS se reinicia
**Pasa:** Hostinger reinicia el servidor por mantenimiento, o lo reinician las actualizaciones automáticas.
**Hace:** todos los servicios tienen `restart: unless-stopped` y Docker arranca con el sistema (la instalación de Docker en Ubuntu lo deja habilitado; se verifica con `systemctl is-enabled docker`): vuelve todo solo, la API y el worker esperan a que la base esté sana. El worker, al arrancar, reintenta en el acto las facturas sin CAE; el respaldo, si no está el del día, lo hace en la próxima hora. La vigía arranca a los 30 segundos y, si algo no volvió (whisper sin su modelo, el sitio sin certificado), lo avisa.
**Pruebas:** leído en `docker-compose.prod.yml` y `worker.go`; no se reinició una VPS para probarlo.
**Estado:** ya estaba. Si el servidor no vuelve, no hay quién avise desde adentro (caso 16).

### 19. Un despliegue falla a mitad
**Pasa:** `desplegar.sh` migra la base y cambia la API, pero el build de Next falla: queda la API nueva con la aplicación vieja. O se corta la conexión SSH en el medio.
**Hacía:** el script lo decía en la pantalla de quien lo corría, y salía. Si quien lo corría se iba, nadie más lo sabía.
**Ahora:** cada despliegue queda anotado en `despliegues` al empezar y, al salir por cualquier lado (`trap EXIT`), cómo terminó. Uno que falló o que empezó hace más de media hora y no terminó: **«Una actualización del sistema quedó a mitad»**, con la versión y «hay que volver a correr scripts/desplegar.sh y mirar dónde se cortó». La tarjeta «Última actualización» dice la versión que anda.
**Pruebas:** `TestChequeoDelDespliegue`.
**Estado:** construido en esta tanda.

### 20. El reloj del servidor está corrido
**Pasa:** el NTP del servidor se apagó y el reloj se adelanta o atrasa. ARCA rechaza el pedido de acceso con la hora mal (no salen facturas) y los «hace 5 minutos» mienten.
**Hacía:** nada.
**Ahora:** cada hora la vigía compara su hora con el encabezado `Date` de un servidor de afuera (`VIGIA_HORA`): más de dos minutos, **«El reloj del servidor está corrido»**, «Está 5 minutos adelantado… hay que sincronizar la hora (timedatectl set-ntp true)».
**Pruebas:** `TestChequeoDeWhisperYDelReloj`.
**Estado:** construido en esta tanda.

---

## Los avisos, uno por uno

| Cuándo | Título | Qué hacer (resumido) |
|---|---|---|
| Token vencido o revocado | El bot de WhatsApp no contesta | Generar un token permanente en Meta; llamar a los que escribieron |
| Token temporal a < 3 días | El token de WhatsApp vence el … | Generar uno permanente |
| Rechazos de la cuenta en Meta | WhatsApp no está mandando mensajes | Lo que diga el error (pago, bloqueo) |
| Calidad amarilla / roja | Bajó la calidad… / Meta puede frenar… | Menos promociones |
| Webhook sin suscribir / 2 días sin avisos | No llegan los mensajes de WhatsApp | Escribir al número de prueba; revisar el webhook |
| Whisper caído | Los audios de WhatsApp no se transcriben | Reiniciar whisper |
| 3 correos que no salen | Los correos no están saliendo | Revisar el SMTP (solo al teléfono) |
| 5 rebotes en un día | 5 correos rebotaron hoy | Mirar a quiénes |
| Facturas sin CAE > 1 h | Hay N facturas sin autorizar en ARCA | Se reintenta solo; si mañana sigue, contador |
| Mercado Pago | Mercado Pago está desconectado | Volver a conectar |
| Disco 85 % / 95 % | El disco del servidor está al …/casi lleno | Limpiar Docker o agrandar |
| Respaldo | El respaldo falló / no se están haciendo / no se copió afuera | Mirar el servicio respaldo |
| Cola | Los trabajos automáticos están trabados | Reiniciar el worker |
| HTTPS | El certificado del sitio no se está renovando / inválido / el sitio no contesta | Mirar Caddy |
| Dominio a 30 / 7 días | El dominio … vence el … | Renovarlo |
| Reloj | El reloj del servidor está corrido | `timedatectl set-ntp true` |
| Despliegue | Una actualización del sistema quedó a mitad | Volver a correr `desplegar.sh` |
| Cualquiera que se arregla | … volvió a andar | Nada |

## Lo que queda afuera

- **El worker o la VPS caídos no se avisan solos.** La vigía vive en el worker. Hace falta un monitor externo (UptimeRobot o Healthchecks contra `robots.txt`); es una cuenta que tiene que abrir Nahuel.
- **El token permanente de WhatsApp** lo genera Nahuel en Meta; la vigía solo avisa.
- **La copia de los respaldos fuera de la máquina** necesita que se configure rclone.
