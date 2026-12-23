# Restaurar un respaldo

El procedimiento para volver la base de producción a un respaldo, el día que
haga falta. Está ensayado (22/12/2026, más abajo): los respaldos se pueden
restaurar y migrar hasta la versión que corre, y la copia queda con el mismo
esquema que producción.

Todo se corre en el servidor (`ssh mjbj@179.197.224.61`, `cd ~/maderera`) con
el alias de siempre:

```bash
alias dc='docker compose --env-file ~/maderera/.env.produccion -f ~/maderera/docker-compose.prod.yml'
```

## Qué respaldos hay

Todo en `~/maderera/respaldos/`, en el mismo disco que la base.

| Qué | Archivo | Quién lo hace y cuándo | Cuántos quedan |
|---|---|---|---|
| La base, diario | `mjbj-<fecha>.dump` | el contenedor `respaldo`, pasadas las 3:00 (hora argentina) | 14 días |
| La base, cada hora de 8 a 20 | `por-hora/<fecha>-HH.dump` | el contenedor `respaldo`, en punto (desde el 22/12/2026; con la fecha en el nombre desde el 23/12) | las últimas 24 horas: 13 como mucho |
| La base, antes de cada migración | `antes-de-migrar-<fecha>-<hora>.dump` | `scripts/desplegar.sh`, en cada despliegue | los 10 últimos |
| Fotos (`subidas`) y adjuntos de WhatsApp y comprobantes (`privado`) | `archivos-<fecha>.tar.gz` | el contenedor `respaldo`, los domingos | los 2 últimos |
| El correo (Stalwart) | `correo-<fecha>.tar.gz` | el cron de `mjbj`, 23:30 (2:30 UTC) | 14 días |

- Los `.dump` son `pg_dump -F c`: comprimidos, **sin cifrar**. El diario del
  22/12 pesaba 764 KB para una base de 26 MB.
- El diario se escribe como `.parcial` y se renombra recién cuando
  `pg_restore --list` lo puede leer: un volcado cortado nunca queda con nombre
  de bueno.
- Cada respaldo diario queda anotado en la tabla `respaldos` y una vez por
  semana se prueba restaurarlo en `mjbj_prueba_restaurar` (solo cuenta las
  tablas). La vigía avisa si pasan 26 horas sin uno bueno.
- **No entran en ningún respaldo**: `secretos/arca/` (la clave privada de
  ARCA y su pedido de certificado), `.env.produccion` (hay dos copias
  `env.produccion.*.bak` en `respaldos/`, en el mismo disco) y la base
  `mjbj_demo` (la copia para mostrar a prospectos; se rehace).
- **No hay copia fuera del servidor.** `RCLONE_REMOTE` está vacío y
  `secretos/rclone/` no tiene configuración. Ver «Lo que falta».

## Cuál elegir

| Qué pasó | Qué restaurar |
|---|---|
| Una migración rompió algo | el `antes-de-migrar-*` de ese despliegue: es de un minuto antes |
| Se borró o se pisó algo a mano, o un error de código escribió mal | el más nuevo de antes del daño (`ls -lt respaldos/`); si es solo un dato, **no restaurar todo**: restaurarlo aparte y copiar esas filas (ver «Recuperar unas filas») |
| La base no arranca, el volumen se corrompió | el más nuevo de todos: mirá también `por-hora/` (`ls -lt respaldos/por-hora/`), que es de hace menos de una hora |
| Se perdió el disco o el servidor | hoy no hay de dónde: los respaldos estaban en ese disco. Con rclone, se bajan de allá |

## Qué se pierde

Todo lo escrito después del respaldo elegido. En horario de atención, con el
de `por-hora/`, menos de una hora. Con el diario solo, hasta 24 horas:
pedidos, ventas del mostrador, cobros, facturas, mensajes de WhatsApp,
movimientos de stock y de caja, sesiones. Si hubo un despliegue en el medio,
el `antes-de-migrar` acorta la pérdida.

Lo que sigue existiendo afuera y hay que rehacer a mano está en el paso 9.

## Cuánto tarda

Medido el 22/12/2026, con la base de 26 MB:

| Paso | Tiempo |
|---|---|
| `pg_restore` de un volcado de 0,8 MB | 2,6 a 4,2 s |
| Migrar de la 973 a la 1131 (15 migraciones) | menos de 2 s |
| Contar las 183 tablas en las dos bases | 0,6 s |

La máquina tarda menos de un minuto. **El tiempo lo ponen las personas**:
leer este documento, decidir el respaldo, verificar y rehacer lo perdido.
Con práctica, el sistema queda parado entre 10 y 15 minutos. Cuando la base
crezca (la migración de ISIS), volver a medir con el ensayo.

## Antes de empezar

1. **Avisar en el local** que el sistema se para unos minutos y que lo que se
   cargue en papel mientras tanto se pasa después.
2. **El disco**: `df -h /`. La base restaurada ocupa unas 30 veces el
   volcado; hace falta eso más 1 GB de margen.
3. **Ensayar primero** con el respaldo elegido, sin tocar nada:
   `scripts/ensayar-restauracion.sh <archivo>`. Si dice `DISTINTO` o falla,
   no seguir con ese.

## Paso a paso

### 1. Guardar lo que hay ahora

Aunque esté mal, es lo único que tiene lo posterior al respaldo. Si la base
contesta:

```bash
dc exec -T db sh -c 'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" -F c' </dev/null > respaldos/antes-de-restaurar-$(date +%F-%H%M).dump
```

### 2. Parar lo que escribe

```bash
dc stop worker api app respaldo
```

Quedan arriba `db`, `web` (Caddy) y el correo. El sitio espera 30 segundos y
contesta 502 mientras tanto. `app` no tiene conexión a la base, pero sin la
API no sirve; se para para que nadie cargue algo que se va a perder.

### 3. Restaurar en una base nueva

No se restaura encima: se arma al lado y después se cambian de nombre. Si
algo sale mal, la de antes sigue entera.

```bash
R=respaldos/mjbj-<fecha>.dump        # el elegido
dc exec -T db sh -c 'dropdb -U "$POSTGRES_USER" --if-exists mjbj_restaurada'
dc exec -T db sh -c 'createdb -U "$POSTGRES_USER" mjbj_restaurada'
dc exec -T db sh -c 'pg_restore -U "$POSTGRES_USER" -d mjbj_restaurada --no-owner --no-privileges --exit-on-error' < "$R"
```

`--exit-on-error` corta ante el primer error: una restauración a medias no
tiene que pasar por buena.

### 4. Verificar

```bash
dc exec -T db psql -U mjbj -d mjbj_restaurada -c "select max(version_id) from goose_db_version where is_applied" \
  -c "select (select count(*) from products) productos, (select count(*) from orders) pedidos, (select count(*) from invoices) facturas, (select max(created_at) from orders) ultimo_pedido"
```

El último pedido tiene que ser de antes de la hora del respaldo, y los
conteos parecidos a los de siempre.

### 5. Cambiarlas de lugar

Desde la base `postgres`, sin nadie conectado a `mjbj`:

```bash
dc exec -T db psql -U mjbj -d postgres -v ON_ERROR_STOP=1 \
  -c "select pg_terminate_backend(pid) from pg_stat_activity where datname = 'mjbj' and pid <> pg_backend_pid()" \
  -c "alter database mjbj rename to mjbj_rota_$(date +%Y%m%d)" \
  -c "alter database mjbj_restaurada rename to mjbj"
```

`mjbj_rota_<fecha>` queda: de ahí se sacan después las filas posteriores al
respaldo si hace falta (paso 9).

### 6. Migrar

El respaldo puede ser de una versión anterior (el diario de las 3 no tiene lo
que se desplegó en el día):

```bash
export GIT_SHA=$(git rev-parse --short=12 HEAD)
dc --profile herramientas run --rm migrar
```

Tiene que terminar en `base al día` con la versión de la última migración de
`backend/db/migraciones/`.

### 7. Revisar la cola antes de levantar el worker

Lo que en el respaldo figuraba pendiente puede haberse mandado después (un
correo, un WhatsApp a un cliente): el worker lo mandaría otra vez.

```bash
dc exec -T db psql -U mjbj -d mjbj -c "select tipo, estado, created_at, left(carga::text, 80) carga from trabajos where estado in ('pendiente', 'procesando') order by created_at"
```

Si hay avisos a clientes que ya salieron, posponerlos y decidir uno por uno:

```bash
dc exec -T db psql -U mjbj -d mjbj -c "update trabajos set proximo_intento_at = now() + interval '1 day' where estado in ('pendiente', 'procesando')"
```

Las tareas del día (vencer ofertas, avisos de vencimiento) también vuelven a
correr si el respaldo no tenía su corrida en `tareas_corridas`. Las que
vencen cosas son repetibles; los recordatorios a clientes pueden salir dos
veces.

### 8. Levantar y revalidar

```bash
dc up -d --no-deps --wait api
dc up -d --no-deps worker
dc up -d --no-deps --force-recreate --wait app   # al arrancar borra la caché de páginas
dc up -d --no-deps respaldo
dc ps
```

Después, en el navegador (teléfono y computadora):

- Entrar al panel con cada rol. Las sesiones abiertas después del respaldo no
  existen: hay que volver a entrar.
- El catálogo público muestra precios y stock del respaldo.
- `/admin/sistema`: todas las tarjetas en verde, la de Respaldos incluida.
- Una venta de prueba en el mostrador **sin facturar** (la factura espera al
  paso 9).

### 9. Rehacer lo que se perdió

Lo que pasó después del respaldo sigue existiendo afuera:

- **Facturas (ARCA).** Las autorizadas después del respaldo están en ARCA y
  no en la base. La próxima factura de ese punto de venta va a querer usar un
  número que ARCA ya tiene con otros datos, y el sistema lo frena con «ARCA
  ya tiene autorizado el … con otros datos». **No facturar hasta
  reconstruirlas**: en ARCA, Mis Comprobantes → Emitidos, del día del
  respaldo en adelante, y cargar cada una (de `mjbj_rota_<fecha>` si la base
  vieja contesta; si no, a mano con el contador).
- **Cobros de Mercado Pago.** Los que entraron después están en Mercado Pago.
  Los avisos que llegaron con la API parada se reintentan solos; los que ya
  se habían recibido, no: revisarlos en el panel de Mercado Pago.
- **WhatsApp.** Los mensajes posteriores al respaldo no vuelven. Las
  conversaciones abiertas siguen en el teléfono del cliente.
- **Fotos y comprobantes subidos.** La base restaurada puede apuntar a
  archivos que ya no existen (si también se perdió el volumen) o no conocer
  archivos nuevos (no molestan). Si hay que volver los archivos:

  ```bash
  docker run --rm -v mjbj_subidas:/archivos/subidas -v mjbj_privado:/archivos/privado \
    -v ~/maderera/respaldos:/r alpine tar -xzf /r/archivos-<fecha>.tar.gz -C /archivos
  dc --profile herramientas run --rm permisos
  ```

  El de los domingos no tiene lo de la semana: el 22/12 tenía 86 de las 88
  fotos.
- **El papel del local**: lo cargado a mano mientras estuvo parado.

### 10. Limpiar

Cuando todo esté confirmado (dejarla unos días):

```bash
dc exec -T db dropdb -U mjbj mjbj_rota_<fecha>
```

## Recuperar unas filas

Si el daño es acotado (se borró un cliente, se pisó una lista de precios),
restaurar todo pierde el resto del día. Mejor: restaurarlo aparte, como el
ensayo, y copiar solo lo que falta.

```bash
dc exec -T db createdb -U mjbj rescate
dc exec -T db pg_restore -U mjbj -d rescate --no-owner --no-privileges < respaldos/mjbj-<fecha>.dump
dc exec -T db psql -U mjbj -d rescate -c "\copy (select * from customers where id = '…') to stdout" > /dev/shm/filas.tsv
dc exec -T db psql -U mjbj -d mjbj -c "\copy customers from stdin" < /dev/shm/filas.tsv
rm /dev/shm/filas.tsv
dc exec -T db dropdb -U mjbj rescate
```

Ojo con las filas que dependen de otras (items de un pedido, movimientos de
stock): copiarlas en orden y mirar que no choquen con lo que se cargó
después.

## Ensayarlo

```bash
scripts/ensayar-restauracion.sh                 # el diario más nuevo
scripts/ensayar-restauracion.sh antes-de-migrar-<fecha>-<hora>.dump
```

Restaura en `ensayo_restauracion`, compara tabla por tabla con producción
(que solo lee), migra la copia, compara el esquema y la borra. No para nada
ni escribe en producción. Una vez por mes, y siempre antes de una
restauración de verdad.

### El ensayo del 22/12/2026

Con producción andando, sin pararla.

| Respaldo | Restaurar | Migración del respaldo | Después de migrar |
|---|---|---|---|
| `antes-de-migrar-2026-12-22-2357.dump` (792 KB, el más nuevo) | 4,2 s, sin errores | 1100 (producción, 1131) | 1131 en 1,2 s; 546 índices como producción |
| `mjbj-2026-12-22.dump` (764 KB, el diario de las 3:01) | 3,0 s, sin errores | 973 | 1131 (15 migraciones); 173 tablas, 546 índices, mismas restricciones |
| el mismo, con el script | 2,6 s | 973 | 1131 en 0,7 s; esquema igual |

- El de antes de migrar tenía las 183 tablas de producción, con los mismos
  conteos salvo `goose_db_version` (+2, las dos migraciones de ese
  despliegue), `tareas_corridas` (+12) y `trabajos` (+2): lo que corrió en la
  hora y media siguiente.
- Al diario le faltaban seis tablas (las trajeron los despliegues del día:
  `autorizaciones_a_distancia`, `customer_people`, `despliegues`,
  `respaldos`, `servicios_del_sistema`, `ventas_por_autorizar`) y la
  migración las creó.
- Las tablas principales iguales en los dos: productos 101, variantes 122,
  usuarios 6, clientes 1, mensajes de WhatsApp 4; pedidos, facturas,
  entregas, caja y recibos en 0 (la base todavía no tiene operación real).
- La consulta del catálogo (productos por rubro con variantes y precios)
  dio lo mismo en las dos bases. Las secuencias quedaron con el mismo valor.
- Los `.tar.gz` de archivos y de correo se leen enteros (`tar -tzf`).

## Lo que falta

1. **La copia fuera del servidor (rclone)**, pendiente de Nahuel. Hoy un
   disco perdido es perder todo: base, fotos, comprobantes, correo, la clave
   de ARCA. Se configura una vez (ver «Respaldos» en SERVIDOR-PROPIO.md) y el
   script ya sube la base, el correo y los archivos. Conviene un destino
   `crypt` de rclone: los volcados tienen datos de clientes sin cifrar.
2. **Los secretos afuera.** `secretos/arca/` y `.env.produccion` no van en
   ningún respaldo. Perder la clave de ARCA obliga a pedir un certificado
   nuevo; perder `.env.produccion`, a rehacer cada clave (Meta, Mercado Pago,
   correo). Guardarlos en el llavero de Nahuel o en el destino cifrado de
   rclone, nunca en uno sin cifrar.
3. **Un día de pérdida es mucho para facturación.** El volcado tarda un
   segundo: se puede hacer cada hora en horario de atención (de 8 a 20) con
   el mismo script. Decisión de Nahuel.
4. **La prueba semanal todavía no corrió.** El contenedor `respaldo` se
   recreó el 22/12 a las 4:00 (07:00 UTC), después del volcado del día: la
   tabla `respaldos` está vacía y no hay marca de prueba. La primera anotación
   y la primera prueba de restaurar van a ser las del 23/12 a las 3:00.
   Mirar `/admin/sistema` ese día.
