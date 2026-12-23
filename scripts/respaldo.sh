#!/bin/sh
#
# El respaldo diario de la base. Corre adentro del servicio `respaldo` del
# compose, no se llama a mano.
#
# No es una comodidad: las facturas emitidas son documentación fiscal, y
# perderlas es un problema del cliente ante ARCA. Sin esto, la única copia de
# los comprobantes de un año vive en el disco de una sola máquina.
#
# Tres decisiones que no son obvias:
#
# - **Se fija una vez por hora si ya está el de hoy**, en vez de dormir
#   veinticuatro horas entre volcado y volcado. Con el `sleep 86400` de antes,
#   la hora del respaldo era la del último reinicio del contenedor, y cada
#   reinicio hacía uno de más. Así sale uno por día, pasadas las 3 de la
#   mañana, haya o no reinicios.
# - **Se escribe con otro nombre y se renombra al final.** Un volcado cortado a
#   la mitad —la máquina se reinició, se llenó el disco— no puede quedar con el
#   nombre de un respaldo bueno. Antes de renombrarlo, `pg_restore --list`
#   comprueba que se puede leer.
# - **La copia fuera de la máquina es opcional pero es la que importa.** Un
#   respaldo en el mismo disco no sobrevive a que se pierda el disco. Con
#   `RCLONE_REMOTE` declarado, cada volcado nuevo sube también a ese destino
#   (ver docs/SERVIDOR-PROPIO.md para configurarlo).
#
# **El correo** lo exporta `scripts/correo.sh respaldar` (el cron de las
# 2:30, ver «Correo propio» en docs/SERVIDOR-PROPIO.md): Stalwart guarda todo
# —buzones, casillas, llaves DKIM— en una base que no se puede copiar
# mientras escribe, así que se para unos segundos y se exporta. Acá solo se
# rota y se sube fuera de la máquina el `correo-<fecha>.tar.gz` que deja.
#
# **Y los archivos**: las fotos subidas y los adjuntos de WhatsApp. Nunca se
# reescriben (cada nombre lleva un UUID), así que no hace falta una copia por
# día: un `.tar.gz` local los domingos, y fuera de la máquina un `rclone copy`
# diario que solo sube lo nuevo. `copy` y no `sync`, a propósito: un archivo
# borrado por error en el servidor no se borra también de la copia.
#
# **Y queda anotado en la base** (tabla `respaldos`, migración 01070): bien o
# mal, con el tamaño, si se copió afuera, si la prueba de restaurar anduvo y
# cuánto ocupa el disco. El worker lo lee (internal/vigia) y avisa al admin y
# a quien mantiene el sistema si pasan 26 horas sin uno bueno o si uno falla:
# antes, un respaldo que no se hacía no lo veía nadie. Una vez por semana el
# volcado se restaura en una base aparte (`mjbj_prueba_restaurar`) y se
# cuentan las tablas: un respaldo que nunca se probó restaurar no es un
# respaldo.
#
# Variables: POSTGRES_USER, POSTGRES_DB, PGPASSWORD (las pone el compose),
# RESPALDO_DIAS (14 por omisión), RCLONE_REMOTE y RCLONE_DIAS (90).

set -u

CARPETA=/respaldos
DIAS="${RESPALDO_DIAS:-14}"
HORA_MINIMA=3

if [ -n "${RCLONE_REMOTE:-}" ] && ! command -v rclone >/dev/null 2>&1; then
  echo "[respaldo] instalando rclone para la copia fuera de la máquina"
  apk add --no-cache rclone >/dev/null || echo "[respaldo] no se pudo instalar rclone; los respaldos quedan solo en el disco" >&2
fi

respaldar_archivos() {
  hoy="$1"
  if [ -z "$(ls -A /archivos/subidas 2>/dev/null)$(ls -A /archivos/privado 2>/dev/null)" ]; then
    return 0
  fi

  # Domingo (`%u` = 7), o si todavía no hay ninguno.
  if [ "$(date +%u)" = "7" ] || ! ls "$CARPETA"/archivos-*.tar.gz >/dev/null 2>&1; then
    destino="$CARPETA/archivos-$hoy.tar.gz"
    temporal="$destino.parcial"
    echo "[respaldo] empaquetando las fotos y los adjuntos en $destino"
    if tar -czf "$temporal" -C /archivos subidas privado && tar -tzf "$temporal" >/dev/null; then
      mv "$temporal" "$destino"
      echo "[respaldo] archivos listos: $(du -h "$destino" | cut -f1)"
    else
      echo "[respaldo] FALLÓ el respaldo de los archivos de $hoy" >&2
      rm -f "$temporal"
    fi
  fi

  if [ -n "${RCLONE_REMOTE:-}" ] && command -v rclone >/dev/null 2>&1; then
    for carpeta in subidas privado; do
      rclone copy "/archivos/$carpeta" "$RCLONE_REMOTE/archivos/$carpeta" ||
        echo "[respaldo] FALLÓ la copia de $carpeta a $RCLONE_REMOTE" >&2
    done
  fi
}

# Lo que ocupa el disco de los respaldos, en por ciento.
disco_pct() {
  df -P "$CARPETA" 2>/dev/null | awk 'NR==2 { gsub("%", "", $5); print $5 }'
}

# anotar ok archivo bytes detalle copia restauracion: un renglón en
# `respaldos`. Por la entrada estándar y no con -c, para que psql reemplace
# las variables con las comillas puestas (un detalle con un apóstrofo no
# rompe nada). Si la tabla todavía no existe (antes de migrar), no pasa nada.
anotar() {
  psql -h db -U "$POSTGRES_USER" -d "$POSTGRES_DB" -q -v ON_ERROR_STOP=1 \
    -v ok="$1" -v archivo="$2" -v bytes="$3" -v detalle="$4" -v copia="$5" -v restauracion="$6" -v disco="$(disco_pct)" \
    >/dev/null 2>&1 <<'SQL' || echo "[respaldo] no se pudo anotar en la base" >&2
insert into respaldos (ok, archivo, bytes, detalle, copia_externa, restauracion, disco_pct)
values (:'ok'::boolean, :'archivo', nullif(:'bytes', '')::bigint, :'detalle', nullif(:'copia', ''),
        nullif(:'restauracion', ''), nullif(:'disco', '')::integer);
SQL
}

# probar_restaurar volcado: lo restaura en una base aparte, cuenta las tablas
# y la borra. Una vez por semana (la marca `.prueba-de-restaurar`).
PRUEBA=mjbj_prueba_restaurar
probar_restaurar() {
  dropdb -h db -U "$POSTGRES_USER" --if-exists "$PRUEBA" 2>/dev/null
  if ! createdb -h db -U "$POSTGRES_USER" "$PRUEBA"; then
    return 1
  fi
  pg_restore -h db -U "$POSTGRES_USER" -d "$PRUEBA" --no-owner --no-privileges "$1" >/dev/null 2>"$CARPETA/.prueba-de-restaurar.log"
  tablas="$(psql -h db -U "$POSTGRES_USER" -d "$PRUEBA" -tAc "select count(*) from information_schema.tables where table_schema = 'public'" 2>/dev/null)"
  dropdb -h db -U "$POSTGRES_USER" --if-exists "$PRUEBA" 2>/dev/null
  echo "[respaldo] prueba de restaurar: ${tablas:-0} tablas"
  [ "${tablas:-0}" -gt 50 ]
}

toca_probar() {
  [ ! -f "$CARPETA/.prueba-de-restaurar" ] || [ -n "$(find "$CARPETA/.prueba-de-restaurar" -mtime +6 2>/dev/null)" ]
}

respaldar() {
  hoy="$(date +%Y-%m-%d)"
  destino="$CARPETA/mjbj-$hoy.dump"
  temporal="$destino.parcial"

  echo "[respaldo] volcando la base en $destino"
  if ! pg_dump -h db -U "$POSTGRES_USER" -d "$POSTGRES_DB" -F c -f "$temporal" 2>"$CARPETA/.volcado.log"; then
    cat "$CARPETA/.volcado.log" >&2
    echo "[respaldo] FALLÓ el volcado de $hoy" >&2
    rm -f "$temporal"
    anotar false "" "" "El volcado falló: $(tail -n 1 "$CARPETA/.volcado.log")" "" ""
    return 1
  fi

  if ! pg_restore --list "$temporal" >/dev/null; then
    echo "[respaldo] FALLÓ: el volcado de $hoy no se puede leer" >&2
    rm -f "$temporal"
    anotar false "" "" "El volcado quedó ilegible." "" ""
    return 1
  fi

  mv "$temporal" "$destino"
  echo "[respaldo] listo: $(du -h "$destino" | cut -f1)"
  bytes="$(wc -c < "$destino" | tr -d ' ')"
  copia=""
  restauracion=""
  if toca_probar; then
    if probar_restaurar "$destino"; then
      restauracion=ok
      touch "$CARPETA/.prueba-de-restaurar"
    else
      restauracion=fallo
      echo "[respaldo] FALLÓ la prueba de restaurar $destino (ver $CARPETA/.prueba-de-restaurar.log)" >&2
    fi
  fi

  respaldar_archivos "$hoy"

  # Los de hace más de DIAS días se borran, incluidos los que deja
  # `desplegar.sh` antes de cada migración.
  find "$CARPETA" -name "mjbj-*.dump" -mtime +"$DIAS" -delete
  find "$CARPETA" -name "correo-*.tar.gz" -mtime +"$DIAS" -delete
  find "$CARPETA" -name "antes-de-migrar-*.dump" -mtime +"$DIAS" -delete
  # Los de archivos son semanales: se guardan los dos últimos domingos.
  find "$CARPETA" -name "archivos-*.tar.gz" -mtime +15 -delete

  if [ -n "${RCLONE_REMOTE:-}" ] && command -v rclone >/dev/null 2>&1; then
    if rclone copyto "$destino" "$RCLONE_REMOTE/mjbj-$hoy.dump"; then
      copia=ok
      echo "[respaldo] copiado a $RCLONE_REMOTE"
      # El último del correo, no el de `$hoy`: el cron lo hace a las 23:30
      # (2:30 UTC) y le pone la fecha de ese día, así que a las 3 de la
      # mañana el de hoy todavía no existe y nunca se subía ninguno. Si ya
      # estaba allá, rclone no lo vuelve a subir.
      correo="$(ls -1t "$CARPETA"/correo-*.tar.gz 2>/dev/null | head -n 1)"
      if [ -n "$correo" ]; then
        rclone copyto "$correo" "$RCLONE_REMOTE/$(basename "$correo")" ||
          echo "[respaldo] FALLÓ la copia del correo a $RCLONE_REMOTE" >&2
      fi
      rclone delete "$RCLONE_REMOTE" --min-age "${RCLONE_DIAS:-90}d" --include "mjbj-*.dump" --include "correo-*.tar.gz" ||
        echo "[respaldo] no se pudieron borrar los viejos de $RCLONE_REMOTE" >&2
    else
      copia=fallo
      echo "[respaldo] FALLÓ la copia a $RCLONE_REMOTE; el respaldo local está" >&2
    fi
  elif [ -n "${RCLONE_REMOTE:-}" ]; then
    copia=fallo
  fi

  detalle=""
  if [ "$restauracion" = fallo ]; then
    detalle="La prueba de restaurarlo falló: $(tail -n 1 "$CARPETA/.prueba-de-restaurar.log" 2>/dev/null)"
  fi
  anotar true "$(basename "$destino")" "$bytes" "$detalle" "$copia" "$restauracion"
}

# respaldar_hora: un volcado por hora mientras la maderera atiende (de 8 a
# 20), en `por-hora/AAAA-MM-DD-HH.dump`. Los de más de 24 horas se borran,
# así que nunca hay más de trece y ocupan unos 10 MB. Sin esto, perder el
# disco a la tarde era perder el día entero de facturas, cobros y cortes
# (ensayo de restauración, 22/12/2026). Tarda un segundo; no se prueba ni se
# copia afuera: es el puente hasta el diario.
#
# La fecha va en el nombre (revisión del 23/12): con `hora-HH.dump`, si una
# hora se salteaba —el reloj del `sleep` corrido, un reinicio, un volcado que
# falló— quedaba el de ayer con el nombre de la hora de hoy, y quien
# restauraba «el de las 15» se llevaba uno de hace un día.
respaldar_hora() {
  h="$(date +%H)"
  [ "${h#0}" -ge 8 ] && [ "${h#0}" -le 20 ] || return 0
  mkdir -p "$CARPETA/por-hora"
  destino="$CARPETA/por-hora/$(date +%Y-%m-%d)-$h.dump"
  if pg_dump -h db -U "$POSTGRES_USER" -d "$POSTGRES_DB" -F c -f "$destino.parcial" 2>"$CARPETA/.volcado-hora.log" &&
    pg_restore --list "$destino.parcial" >/dev/null 2>&1; then
    mv "$destino.parcial" "$destino"
  else
    rm -f "$destino.parcial"
    echo "[respaldo] FALLÓ el volcado de las $h: $(tail -n 1 "$CARPETA/.volcado-hora.log")" >&2
  fi
  # Los de más de 24 horas, y los `hora-HH.dump` de antes de la fecha en el
  # nombre.
  find "$CARPETA/por-hora" -name "*.dump" -mmin +1440 -delete
  rm -f "$CARPETA"/por-hora/hora-*.dump
}

# hasta_la_hora_en_punto: cuántos segundos faltan para el próximo :00, y
# cinco más para no despertarse a las :59:59. Con `sleep 3600` cada vuelta
# sumaba lo que tardaba el volcado, y a los días la hora del respaldo se
# corría (y podía saltearse una).
hasta_la_hora_en_punto() {
  echo $((3600 - $(date +%s) % 3600 + 5))
}

mkdir -p "$CARPETA"

while true; do
  respaldar_hora
  hora="$(date +%H)"
  if [ ! -f "$CARPETA/mjbj-$(date +%Y-%m-%d).dump" ] && [ "${hora#0}" -ge "$HORA_MINIMA" ]; then
    respaldar
  fi
  sleep "$(hasta_la_hora_en_punto)"
done
