package whatsapp

import (
	"context"
	"errors"
	"regexp"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/asistente"
	"mjbj/internal/ventas/fragmentos"
)

// «¿Ya está mi pedido? Es el 1234» (charla en vivo, 21/12/2026): si el
// pedido es de este mismo teléfono, el bot dice en qué está. Si no es suyo,
// no existe o el teléfono no coincide, pasa a una persona como siempre: el
// número es consecutivo y va en el remito, así que nunca alcanza solo para
// ver un pedido (como el seguimiento, que pide el token).

// reNumeroDePedido es el número que dijo: «PED-1234», «el 1234», «pedido
// 1234».
var reNumeroDePedido = regexp.MustCompile(`\b(?:ped-?\s*)?(\d{3,6})\b`)

// estadoDelPedidoDicho es cómo se dice cada estado.
var estadoDelPedidoDicho = map[string]string{
	"pendiente":   "está registrado y todavía no empezamos a prepararlo",
	"preparando":  "lo estamos preparando en el depósito",
	"listo":       "está listo: podés pasar a retirarlo en el horario de atención",
	"listo-envio": "está listo y sale para la entrega: te avisamos cuando salga",
	"por-firmar":  "está listo para retirar: firmás el retiro cuando pasás",
	"en-camino":   "salió para la entrega: va en camino a la dirección que nos diste",
	"entregado":   "figura entregado",
	"cancelado":   "figura cancelado",
}

// estadoDelPedidoPropio es la respuesta con el estado del pedido nombrado,
// si es del teléfono que escribe; vacía si no.
func (s *Servicio) estadoDelPedidoPropio(ctx context.Context, waJid, texto string) (string, error) {
	tel := soloDigitos(WaIdDeJid(waJid))
	if len(tel) < 10 {
		return "", nil
	}
	g := reNumeroDePedido.FindStringSubmatch(asistente.Normalizar(texto))
	if g == nil {
		return "", nil
	}
	var numero, estado, entrega string
	err := s.pool.QueryRow(ctx, `
		SELECT o.numero, `+fragmentos.EstadoParaElCliente+`, coalesce(o.tipo_entrega::text, '')
		  FROM orders o LEFT JOIN customers c ON c.id = o.customer_id
		 WHERE o.numero = 'PED-' || $1
		   AND (right(regexp_replace(coalesce(o.contacto_telefono, ''), '\D', '', 'g'), 10) = right($2, 10)
		     OR right(regexp_replace(coalesce(c.telefono, ''), '\D', '', 'g'), 10) = right($2, 10))`,
		g[1], tel).Scan(&numero, &estado, &entrega)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if estado == "listo" && entrega == "envio" {
		estado = "listo-envio"
	}
	dicho, ok := estadoDelPedidoDicho[estado]
	if !ok {
		return "", nil
	}
	return "Tu pedido " + numero + " " + dicho + ". Si necesitás algo más, escribí *persona*.", nil
}
