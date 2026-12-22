#!/usr/bin/env bash
# Conecta el bot de WhatsApp a Meta con las dos credenciales que no se
# escriben en ningún otro lado: el token de acceso y el App Secret de la app.
# El id del número, el de la cuenta y el secreto del webhook ya tienen que
# estar en .env.produccion (ver docs/WHATSAPP.md).
#
# Uso, desde la Mac:
#   ssh mjbj@179.197.224.61 '~/maderera/scripts/whatsapp-conectar.sh <token> <app-secret>'
#
# Hace: una copia de .env.produccion, guarda las dos credenciales, saca el
# modo demo, prende las respuestas automáticas, reinicia el api y el worker,
# corre `mjbj whatsapp prueba` y muestra lo que hay que pegar en el webhook
# de Meta.
set -euo pipefail
cd "$(dirname "$0")/.."

if [ $# -ne 2 ] || [ -z "$1" ] || [ -z "$2" ]; then
  echo "Uso: $0 <token de acceso> <app secret>" >&2
  exit 1
fi
for k in WHATSAPP_PHONE_NUMBER_ID WHATSAPP_WEBHOOK_SECRET; do
  grep -q "^$k=" .env.produccion || { echo "Falta $k en .env.produccion" >&2; exit 1; }
done

mkdir -p respaldos
cp .env.produccion "respaldos/env.produccion.$(date +%Y%m%d%H%M%S).bak"

poner() {
  sed -i "/^$1=/d" .env.produccion
  printf '%s=%s\n' "$1" "$2" >> .env.produccion
}
poner WHATSAPP_ACCESS_TOKEN "$1"
poner WHATSAPP_APP_SECRET "$2"
sed -i '/^WHATSAPP_PROVIDER=/d' .env.produccion

# La imagen del último despliegue: sin GIT_SHA, compose usa «mjbj-go:local»
# y la arma de nuevo con lo que haya en la carpeta.
export GIT_SHA="${GIT_SHA:-$(docker image ls mjbj-go --format '{{.Tag}}' | grep -v '^local$' | head -1)}"
dc() { docker compose --env-file .env.produccion -f docker-compose.prod.yml "$@"; }

# Las respuestas automáticas: sin esto el número recibe pero nadie contesta.
echo "update site_settings set valor = 'si', updated_at = now() where clave = 'whatsapp_bot';" |
  dc exec -T db sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -qAt' >/dev/null

# La app recibe los avisos de esta cuenta de WhatsApp (subscribed_apps). Sin
# esto Meta no manda los mensajes al webhook aunque esté configurado.
waba=$(grep '^WHATSAPP_BUSINESS_ACCOUNT_ID=' .env.produccion | cut -d= -f2- | tr -d '"')
if [ -n "$waba" ]; then
  echo "== Suscribir la app a la cuenta de WhatsApp $waba"
  curl -s -X POST "https://graph.facebook.com/v21.0/$waba/subscribed_apps" -H "Authorization: Bearer $1" | head -c 200
  echo
fi

dc up -d --no-build api worker >/dev/null
sleep 6
echo "== Prueba de la conexión"
dc exec -T api /mjbj whatsapp prueba || true

dominio=$(grep '^DOMINIO=' .env.produccion | cut -d= -f2- | tr -d '"')
verificacion=$(grep '^WHATSAPP_WEBHOOK_SECRET=' .env.produccion | cut -d= -f2- | tr -d '"')
app=$(grep '^WHATSAPP_APP_ID=' .env.produccion | cut -d= -f2- | tr -d '"')
echo
if [ -n "$app" ]; then
  # El webhook de la app, por la API: Meta llama a la URL con el token de
  # verificación y el api (ya reiniciado) le contesta. Lo mismo que el
  # formulario «Webhook → Editar» de la app, sin tener que copiar nada.
  echo "== Webhook de la app $app → https://${dominio}/api/whatsapp/webhook"
  curl -s -X POST "https://graph.facebook.com/v21.0/$app/subscriptions" \
    --data-urlencode "access_token=$app|$2" \
    --data-urlencode "object=whatsapp_business_account" \
    --data-urlencode "callback_url=https://${dominio}/api/whatsapp/webhook" \
    --data-urlencode "verify_token=$verificacion" \
    --data-urlencode "fields=messages" | head -c 300
  echo
else
  echo "== En Meta: la app → WhatsApp → Configuración → Webhook → Editar"
  echo "   URL de devolución de llamada: https://${dominio}/api/whatsapp/webhook"
  echo "   Token de verificación:        $verificacion"
  echo "   Después, en «Campos del webhook», suscribir: messages"
fi
