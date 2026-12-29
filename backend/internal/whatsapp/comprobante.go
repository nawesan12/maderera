package whatsapp

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/formato"
	"mjbj/internal/jsmath"
	"mjbj/internal/plataforma"
	"mjbj/internal/ventas/fragmentos"
)

// El comprobante que llega por WhatsApp (22/12/2026, casos post-03 y
// post-19 de docs/casos-del-bot-despues-de-la-venta.md). El cliente manda
// la foto o el PDF de la transferencia; el bot la pasa a una persona con
// «puede ser el comprobante del pedido PED-…». Antes había que bajar la
// foto y subirla a mano en el pedido. Ahora, sobre la imagen o el PDF, «Es
// el comprobante del pedido PED-…» la carga en un toque: el mismo camino
// que el comprobante que el cliente sube desde la página del pedido
// (pagos.CargarComprobanteRecibido), en revisión hasta que alguien lo
// concilia, con quién lo cargó y de qué mensaje salió (migración 01100).
//
// Solo pedidos de ese teléfono o de la ficha de la conversación: el
// vinculado o el que armó el bot va primero, y nunca uno de otro.

// PedidoParaComprobante es un pedido al que se le puede cargar el
// comprobante desde la conversación.
type PedidoParaComprobante struct {
	ID     string  `json:"id"`
	Numero string  `json:"numero"`
	Total  float64 `json:"total"`
	// Falta es lo que falta pagar, sin lo que ya está en revisión: el
	// importe que se propone.
	Falta float64 `json:"falta"`
	// Vinculado: es el pedido de la conversación (el que armó el bot o el
	// que se vinculó).
	Vinculado bool `json:"vinculado"`
	// ConCliente: el pedido tiene ficha. Lo de más de la transferencia le
	// queda a favor; sin ficha, hay que devolverlo (el diálogo lo dice antes
	// de cargarlo).
	ConCliente bool `json:"conCliente"`
}

// ComprobanteParaCargar es lo que la bandeja le pasa a pagos.
type ComprobanteParaCargar struct {
	Pedido    string
	Importe   float64
	Datos     []byte
	Tipo      string
	MensajeID string
	Sesion    *auth.Sesion
}

// CargadorDeComprobante deja el comprobante en revisión (lo pone cmd/mjbj
// con pagos). El error con mensaje para la persona es un
// *plataforma.Problema.
type CargadorDeComprobante func(ctx context.Context, c ComprobanteParaCargar) error

// ConComprobantes conecta la carga del comprobante.
func (s *Servicio) ConComprobantes(c CargadorDeComprobante) *Servicio { s.comprobar = c; return s }

// pedidosParaComprobante son los pedidos de la conversación con algo para
// pagar por transferencia: el de la conversación (el que armó el bot, o el
// vinculado si es de la misma ficha o del mismo teléfono) y los de ese
// teléfono o esa ficha. Nunca uno de otro teléfono.
func (s *Servicio) pedidosParaComprobante(ctx context.Context, convID, waJid string) ([]PedidoParaComprobante, error) {
	tel := soloDigitos(WaIdDeJid(waJid))
	if len(tel) < 10 {
		tel = ""
	}
	filas, err := s.pool.Query(ctx, `
		SELECT o.id, o.numero, o.total::float8, (`+fragmentos.FaltaPagarPorTransferencia+`)::float8,
		       coalesce(o.id = cv.order_id OR o.bot_conversacion_id = cv.id, false), o.customer_id IS NOT NULL
		  FROM whatsapp_conversaciones cv
		  JOIN orders o ON (o.id = cv.order_id OR o.bot_conversacion_id = cv.id
		       OR (cv.customer_id IS NOT NULL AND o.customer_id = cv.customer_id)
		       OR ($2 <> '' AND right(regexp_replace(coalesce(o.contacto_telefono, ''), '\D', '', 'g'), 10) = right($2, 10))
		       OR ($2 <> '' AND o.customer_id IN (SELECT c.id FROM customers c
		              WHERE right(regexp_replace(coalesce(c.telefono, ''), '\D', '', 'g'), 10) = right($2, 10))))
		  LEFT JOIN customers c ON c.id = o.customer_id
		 WHERE cv.id = $1
		   AND (o.bot_conversacion_id = cv.id
		     OR (cv.customer_id IS NOT NULL AND o.customer_id = cv.customer_id)
		     OR ($2 <> '' AND (right(regexp_replace(coalesce(o.contacto_telefono, ''), '\D', '', 'g'), 10) = right($2, 10)
		                    OR right(regexp_replace(coalesce(c.telefono, ''), '\D', '', 'g'), 10) = right($2, 10))))
		   AND `+fragmentos.SePuedeInformarTransferencia+`
		   AND (`+fragmentos.FaltaPagarPorTransferencia+`) >= 0.01
		 ORDER BY coalesce(o.id = cv.order_id OR o.bot_conversacion_id = cv.id, false) DESC, o.created_at DESC
		 LIMIT 8`, convID, tel)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(filas, func(r pgx.CollectableRow) (PedidoParaComprobante, error) {
		var p PedidoParaComprobante
		err := r.Scan(&p.ID, &p.Numero, &p.Total, &p.Falta, &p.Vinculado, &p.ConCliente)
		p.Total, p.Falta = jsmath.Redondear2(p.Total), jsmath.Redondear2(p.Falta)
		return p, err
	})
}

// PuedeSerComprobante: una foto o un PDF (lo que acepta el comprobante del
// pedido).
func PuedeSerComprobante(mediaTipo, mime string) bool {
	m := LimpiarMime(mime)
	switch mediaTipo {
	case "image":
		return m == "image/jpeg" || m == "image/png" || m == "image/webp"
	case "document":
		return m == "application/pdf" || m == "image/jpeg" || m == "image/png" || m == "image/webp"
	}
	return false
}

// TextoComprobanteRecibido es lo que se le contesta al cliente, si se elige.
func TextoComprobanteRecibido(numero string) string {
	return "Recibimos el comprobante del pedido *" + numero + "*. Te avisamos por acá cuando se acredite."
}

// CargarComprobante carga la foto o el PDF del mensaje como comprobante de
// la transferencia del pedido, y si se pide le contesta al cliente.
func (s *Servicio) CargarComprobante(ctx context.Context, ses *auth.Sesion, mensajeID, pedidoID string, importe float64, avisar bool, texto string, confirmarTope bool) (Resultado, error) {
	if s.comprobar == nil {
		return conError("Cargar comprobantes desde acá no está disponible."), nil
	}
	if !plataforma.UUIDValido(mensajeID) || !plataforma.UUIDValido(pedidoID) {
		return conError("Elegí el pedido."), nil
	}
	var convID, waJid, direccion string
	var waMessageID, ref, mediaTipo, mime, estadoMedio *string
	err := s.pool.QueryRow(ctx, `
		SELECT m.conversacion_id, c.wa_jid, m.direccion::text, m.wa_message_id, m.media_url, m.media_tipo::text, m.media_mime, m.media_estado
		  FROM whatsapp_mensajes m JOIN whatsapp_conversaciones c ON c.id = m.conversacion_id
		 WHERE m.id = $1`, mensajeID).Scan(&convID, &waJid, &direccion, &waMessageID, &ref, &mediaTipo, &mime, &estadoMedio)
	if errors.Is(err, pgx.ErrNoRows) {
		return conError("No encontramos ese mensaje."), nil
	}
	if err != nil {
		return Resultado{}, err
	}
	if direccion != "entrante" || mediaTipo == nil || !PuedeSerComprobante(*mediaTipo, oTexto(mime, "")) {
		return conError("Solo una foto o un PDF que mandó el cliente puede ser el comprobante."), nil
	}
	if ref == nil || *ref == "" || (estadoMedio != nil && (*estadoMedio == "pendiente" || *estadoMedio == "fallido")) {
		return conError("El archivo todavía no se bajó de WhatsApp. Probá en un momento."), nil
	}
	var ya string
	if err := s.pool.QueryRow(ctx, `SELECT o.numero FROM payments p JOIN orders o ON o.id = p.order_id WHERE p.whatsapp_mensaje_id = $1`, mensajeID).
		Scan(&ya); err == nil {
		return conError("Este archivo ya se cargó como comprobante del pedido " + ya + "."), nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return Resultado{}, err
	}
	pedidos, err := s.pedidosParaComprobante(ctx, convID, waJid)
	if err != nil {
		return Resultado{}, err
	}
	var elegido *PedidoParaComprobante
	for i := range pedidos {
		if pedidos[i].ID == pedidoID {
			elegido = &pedidos[i]
		}
	}
	if elegido == nil {
		return conError("Ese pedido no es de este cliente o ya no tiene nada para pagar."), nil
	}
	// Antes de cargar: con el tope pasado se pregunta primero; si no, el
	// comprobante quedaba cargado y el «mandar igual» chocaba con «ya se
	// cargó».
	c, err := s.laConversacion(ctx, convID)
	if err != nil || c == nil {
		return conError(noEncontrada), err
	}
	ventana := VentanaAbierta(c.UltimoEntranteAt, s.ahora())
	texto = trimJS(texto)
	if texto == "" {
		texto = TextoComprobanteRecibido(elegido.Numero)
	}
	if avisar && largoJS(texto) > MaxMensaje {
		return conError("El mensaje es demasiado largo."), nil
	}
	if avisar && ventana && !confirmarTope && s.TopeAlcanzado(ctx) {
		return deErrorDeEnvio(&ErrorTope), nil
	}
	datos, tipo := s.LeerPrivado(*ref)
	if datos == nil {
		return conError("No encontramos el archivo. Pedile al cliente que lo mande de nuevo."), nil
	}
	err = s.comprobar(ctx, ComprobanteParaCargar{Pedido: pedidoID, Importe: importe, Datos: datos, Tipo: tipo, MensajeID: mensajeID, Sesion: ses})
	var prob *plataforma.Problema
	if errors.As(err, &prob) {
		return conError(prob.Detalle), nil
	}
	if err != nil {
		return Resultado{}, err
	}
	ok := "Listo: el comprobante de " + formato.Importe(jsmath.Redondear2(importe)) + " quedó en revisión en el pedido " + elegido.Numero + "."
	if !avisar {
		return Resultado{Ok: ok}, nil
	}
	if !ventana {
		return Resultado{Ok: ok + " No le avisamos: pasaron más de 24 horas desde su último mensaje."}, nil
	}
	r, err := s.Responder(ctx, ses, convID, texto, oTexto(waMessageID, ""), confirmarTope)
	if err != nil {
		s.log.Error("whatsapp: aviso del comprobante", "error", err)
		return Resultado{Ok: ok + " No se pudo mandar el aviso al cliente."}, nil
	}
	if r.Error != "" {
		return Resultado{Ok: ok + " No se le mandó el aviso: " + strings.TrimSuffix(r.Error, ".") + "."}, nil
	}
	return Resultado{Ok: ok + " Le avisamos al cliente."}, nil
}
