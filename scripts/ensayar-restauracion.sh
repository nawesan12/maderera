#!/usr/bin/env bash
#
# Ensaya restaurar un respaldo sin tocar la base de producción.
#
# Lo restaura en una base aparte (`ensayo_restauracion`) del mismo Postgres,
# compara tabla por tabla con producción, la migra a la versión de la imagen
# que está corriendo, compara el esquema y la borra. Dice cuánto tardó cada
# paso. Es lo que se corrió el 22/12/2026 (docs/restaurar-un-respaldo.md),
# escrito para repetirlo una vez por mes o antes de confiar en un respaldo.
#
# Qué no hace, a propósito:
# - No escribe en la base de producción: la lee con
#   `default_transaction_read_only=on` (contar filas, comparar el esquema).
# - No para ni reinicia ningún contenedor. El migrador corre en uno de un solo
#   uso apuntado a la base del ensayo.
# - No deja nada: la base del ensayo y los conteos se borran al salir, salga
#   bien o mal.
#
# El respaldo semanal automático (scripts/respaldo.sh, `probar_restaurar`)
# solo cuenta las tablas. Este compara contra producción y prueba la
# migración, que es lo que va a pasar el día que haya que restaurar uno viejo.
#
# Uso, en el servidor (~/maderera):
#   scripts/ensayar-restauracion.sh                         # el diario más nuevo
#   scripts/ensayar-restauracion.sh antes-de-migrar-<fecha>.dump

set -euo pipefail
cd "$(dirname "$0")/.."

ENSAYO=ensayo_restauracion
DC=(docker compose --env-file .env.produccion -f docker-compose.prod.yml)
SOLO_LECTURA=(-e PGOPTIONS="-c default_transaction_read_only=on")

if [ -n "${1:-}" ]; then
  volcado="respaldos/$(basename "$1")"
else
  volcado="$(ls -1t respaldos/mjbj-*.dump 2>/dev/null | head -n 1)"
fi
if [ -z "$volcado" ] || [ ! -f "$volcado" ]; then
  echo "No encuentro el respaldo ${1:-respaldos/mjbj-*.dump}." >&2
  exit 1
fi

# Todos los `exec` con </dev/null: si no, el primero se come la entrada
# estándar (y si el script vino por `ssh … bash -s`, el resto del script).
psql_en() { # base, consulta por la entrada estándar
  "${DC[@]}" exec -T "${SOLO_LECTURA[@]}" db sh -c "psql -U \"\$POSTGRES_USER\" -d $1 -At -F' ' -v ON_ERROR_STOP=1"
}
psql_ensayo() { # el ensayo sí se escribe
  "${DC[@]}" exec -T db sh -c "psql -U \"\$POSTGRES_USER\" -d $ENSAYO -At -F' ' -v ON_ERROR_STOP=1"
}
segundos() { awk "BEGIN { printf \"%.1f\", $2 - $1 }"; }

conteos="$(mktemp -d)"
limpiar() {
  "${DC[@]}" exec -T db sh -c "dropdb -U \"\$POSTGRES_USER\" --if-exists $ENSAYO" </dev/null >/dev/null 2>&1 || true
  rm -rf "$conteos"
  if "${DC[@]}" exec -T db sh -c 'psql -U "$POSTGRES_USER" -d postgres -Atc "select datname from pg_database"' </dev/null | grep -qx "$ENSAYO"; then
    echo "OJO: $ENSAYO quedó. Borrala con: dc exec -T db dropdb -U mjbj $ENSAYO" >&2
  else
    echo "Limpio: $ENSAYO no existe."
  fi
}
trap limpiar EXIT

PROD="$("${DC[@]}" exec -T db sh -c 'echo "$POSTGRES_DB"' </dev/null)"
if [ "$PROD" = "$ENSAYO" ] || [ -z "$PROD" ]; then
  echo "La base de producción se llama «$PROD»: no sigo." >&2
  exit 1
fi

echo "Respaldo: $volcado ($(du -h "$volcado" | cut -f1), hecho $(date -r "$volcado" '+%d/%m %H:%M %Z'))"

# El volcado (formato `-F c`) viene comprimido: restaurado ocupa unas 30 veces
# más (0,8 MB → 21 MB el 22/12). Con un margen de 1 GB por encima de eso.
libre_kb="$(df -Pk / | awk 'NR==2 { print $4 }')"
necesita_kb=$(( $(du -k "$volcado" | cut -f1) * 40 + 1048576 ))
if [ "$libre_kb" -lt "$necesita_kb" ]; then
  echo "Hay $((libre_kb / 1024)) MB libres y el ensayo puede necesitar $((necesita_kb / 1024)) MB: no sigo." >&2
  exit 1
fi

"${DC[@]}" exec -T db sh -c "dropdb -U \"\$POSTGRES_USER\" --if-exists $ENSAYO" </dev/null 2>/dev/null

echo "→ Restaurando en $ENSAYO"
t0="$(date +%s.%N)"
nice -n 19 ionice -c3 cat "$volcado" | "${DC[@]}" exec -T db sh -c \
  "createdb -U \"\$POSTGRES_USER\" $ENSAYO && nice -n 19 pg_restore -U \"\$POSTGRES_USER\" -d $ENSAYO --no-owner --no-privileges --exit-on-error"
t1="$(date +%s.%N)"
echo "  restaurado en $(segundos "$t0" "$t1") s"

CONTAR="select format('select %L, count(*) from %I.%I', table_schema || '.' || table_name, table_schema, table_name)
  from information_schema.tables
  where table_schema not in ('pg_catalog', 'information_schema') and table_type = 'BASE TABLE' order by 1 \gexec"
psql_en "$PROD" <<< "$CONTAR" | sort > "$conteos/prod"
psql_ensayo <<< "$CONTAR" | sort > "$conteos/ensayo"
version() { echo "select coalesce(max(version_id), 0) from goose_db_version where is_applied" | psql_en "$1"; }

echo "→ Comparado con producción (antes de migrar)"
echo "  tablas: producción $(wc -l < "$conteos/prod"), restaurada $(wc -l < "$conteos/ensayo")"
echo "  migración: producción $(version "$PROD"), restaurada $(version "$ENSAYO")"
faltan="$(comm -23 <(cut -d' ' -f1 "$conteos/prod") <(cut -d' ' -f1 "$conteos/ensayo") | tr '\n' ' ')"
[ -n "$faltan" ] && echo "  tablas que el respaldo no tiene (las trae la migración): $faltan"
echo "  filas distintas (tabla producción respaldo):"
join "$conteos/prod" "$conteos/ensayo" | awk '$2 != $3 { print "    " $0 }'
echo "  las principales:"
join "$conteos/prod" "$conteos/ensayo" |
  grep -E '^public\.(orders|invoices|customers|products|product_variants|whatsapp_mensajes|deliveries|cash_sessions|cash_movements|receipts|payments|user) ' |
  sed 's/^/    /'

echo "→ Migrando la copia a la versión de la imagen que corre"
GIT_SHA="$(git rev-parse --short=12 HEAD)"
export GIT_SHA
usuario="$(grep -E '^POSTGRES_USER=' .env.produccion | cut -d= -f2- | tr -d '"')"
clave="$(grep -E '^POSTGRES_PASSWORD=' .env.produccion | cut -d= -f2- | tr -d '"')"
t2="$(date +%s.%N)"
# La salida se filtra: si goose mostrara la URL, llevaría la clave.
nice -n 19 "${DC[@]}" --profile herramientas run --rm --no-deps \
  -e DATABASE_URL="postgres://$usuario:$clave@db:5432/$ENSAYO" migrar </dev/null 2>&1 |
  grep -viE 'postgres://|password' | grep -oE '"msg":"[^"]*"(,"servicio":"[^"]*")?,"version":[0-9]+' | sed 's/^/  /' | tail -n 3
unset clave
t3="$(date +%s.%N)"
echo "  migrada en $(segundos "$t2" "$t3") s"

ESQUEMA="select coalesce(max(version_id), 0),
  (select count(*) from information_schema.tables where table_schema = 'public'),
  (select count(*) from pg_indexes where schemaname = 'public'),
  (select count(*) from pg_constraint c join pg_namespace n on n.oid = c.connamespace where n.nspname = 'public')
  from goose_db_version where is_applied"
p="$(psql_en "$PROD" <<< "$ESQUEMA")"
e="$(psql_en "$ENSAYO" <<< "$ESQUEMA")"
echo "→ Esquema (migración, tablas, índices, restricciones)"
echo "  producción: $p"
echo "  restaurada: $e"

# Una consulta como las del catálogo: si las relaciones o los tipos
# quedaron mal, acá falla.
TIPICA="select count(distinct p.id), count(v.id) from products p
  join categories c on c.id = p.category_id left join product_variants v on v.product_id = p.id where p.active"
echo "→ Consulta típica (productos activos, variantes): producción $(psql_en "$PROD" <<< "$TIPICA"), restaurada $(psql_en "$ENSAYO" <<< "$TIPICA")"

if [ "$p" = "$e" ]; then
  echo "BIEN: restaurado en $(segundos "$t0" "$t1") s y migrado en $(segundos "$t2" "$t3") s; el esquema queda igual al de producción."
else
  echo "DISTINTO: el esquema de la copia migrada no es el de producción. Revisar antes de confiar en este respaldo." >&2
  exit 1
fi
