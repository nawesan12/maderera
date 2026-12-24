package whatsapp

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"

	"mjbj/internal/asistente"
	"mjbj/internal/push"
)

// pedidoDelCarrito crea el pedido del carrito del bot cuando el cliente dijo
// «listo» y contestó lo que faltaba, y le manda el enlace con el token. Lo
// que no sale solo (sin stock en la sucursal, un precio que ya no está)
// pasa a una persona con el motivo y el carrito. Queda anotado en el
// mensaje que lo pidió: si el turno se reintenta, no se crea otro pedido.
func (s *Servicio) pedidoDelCarrito(ctx context.Context, convID, waJid, entranteID, texto string, c *CarritoBot, est EstadoBot, d DatosBot) (parteDelTurno, error) {
	var p parteDelTurno
	listo := func(t string) RespuestaBot {
		return RespuestaBot{Texto: t, Entendio: asistente.Precio, Estado: EstadoBot{Consulta: est.Consulta}, Carrito: true}
	}
	hecho, err := s.yaCreado(ctx, entranteID, "botPedido")
	if err != nil {
		return p, err
	}
	if hecho != nil {
		*c = CarritoBot{}
		p.r, p.aviso = listo(hecho.Texto), hecho.Aviso
		return p, nil
	}
	if s.pedir == nil {
		r := derivar(RespuestaBot{Entendio: asistente.Persona}, d, texto)
		r.Motivo = "Cerró el carrito y el bot no puede crear pedidos acá."
		p.r = r
		return p, nil
	}
	var clienteID *string
	if err := s.pool.QueryRow(ctx, `select customer_id from whatsapp_conversaciones where id = $1`, convID).Scan(&clienteID); err != nil {
		return p, err
	}
	telefono := ""
	if n := soloDigitos(WaIdDeJid(waJid)); len(n) >= 10 && len(n) <= 15 {
		telefono = "+" + n
	}
	armado, motivo, err := s.pedir(ctx, PedidoDelBot{ConversacionID: convID, EntranteID: entranteID, Nombre: c.Nombre, Telefono: telefono, ClienteID: clienteID,
		Entrega: c.Entrega, Sucursal: c.Sucursal, Zona: c.Zona, Direccion: c.Direccion, Items: c.Items})
	if err != nil {
		return p, err
	}
	if armado.YaAbierto {
		// Ya tiene uno del bot sin pagar: no se arma otro (postventa.go).
		ya := PedidoBot{Numero: armado.Numero, Token: armado.Token, Total: armado.Total, FaltaPagar: armado.Total, Pago: "pendiente", Estado: "pendiente", DelBot: true}
		c.Paso = ""
		pv := respuestaYaAbierto(ya, est, d, texto)
		p.r, p.pasaAPersona = pv.r, true
		return p, nil
	}
	if armado.SinStock != "" {
		// Otra sucursal o el envío: se vuelve a preguntar, el carrito sigue.
		c.Entrega, c.Sucursal, c.Paso = "", "", "entrega"
		p.r = listo(armado.SinStock + "\n\n¿Cómo seguimos? Decime la otra sucursal, o la localidad o el barrio para el envío.")
		return p, nil
	}
	if motivo != "" {
		r := derivar(RespuestaBot{Entendio: asistente.Persona}, d, texto)
		r.Motivo = motivo
		p.r = r
		return p, nil
	}
	if c.Factura != "" {
		// El CUIT que dio en la charla: quien factura lo ve en el pedido.
		if _, err := s.pool.Exec(ctx, `update orders set notas = trim(both from coalesce(notas, '') || E'\n' || $2), updated_at = now()
			where id = $1 and position($2 in coalesce(notas, '')) = 0`, armado.ID, c.Factura+" (lo dio por WhatsApp)."); err != nil {
			s.log.Warn("el bot no pudo anotar el CUIT en el pedido", "error", err, "pedido", armado.Numero)
		}
	}
	enlace := strings.TrimRight(d.Sitio, "/") + "/pedido/" + url.PathEscape(armado.Numero) + "?t=" + armado.Token
	t := textoDelPedido(c, d, armado, enlace, zonaDelCarrito(&fuenteDeProduccion{ctx: ctx, s: s}, c))
	como := "retira en " + c.Sucursal
	for _, x := range d.sucursales() {
		if x.Slug == c.Sucursal {
			como = "retira en " + x.Nombre
		}
	}
	if c.Entrega == "envio" {
		como = "envío a " + c.Direccion + " (" + c.Zona + ")"
	}
	if c.Factura != "" {
		como += ". " + c.Factura
	}
	aviso := &push.Aviso{Titulo: "Pedido por WhatsApp · " + armado.Numero,
		Cuerpo: cortarJS(c.Nombre+" · "+importe(armado.Total)+" · "+como+". Lo armó el bot: lo paga por el enlace.", 200),
		URL:    "/admin/pedidos/" + armado.ID, Etiqueta: "pedido-" + armado.ID, Pantalla: "/admin/pedidos"}
	if err := s.anotarCreado(ctx, s.pool, entranteID, "botPedido", creadoPorElBot{Texto: t, Aviso: aviso}); err != nil {
		s.log.Warn("el bot no pudo anotar el pedido", "error", err, "pedido", armado.Numero)
	}
	// La conversación queda con su pedido: la bandeja lo muestra y el bot
	// contesta lo que pregunte después (postventa.go).
	if _, err := s.pool.Exec(ctx, `update whatsapp_conversaciones set order_id = $2 where id = $1`, convID, armado.ID); err != nil {
		s.log.Warn("el bot no pudo vincular el pedido a la conversación", "error", err, "pedido", armado.Numero)
	}
	if armado.Repetido {
		// Un reintento: el pedido ya estaba y el aviso ya salió.
		aviso = nil
	}
	*c = CarritoBot{}
	p.r, p.aviso = listo(t), aviso
	return p, nil
}

// guardarCarrito deja el carrito en la conversación (null si quedó vacío).
func (s *Servicio) guardarCarrito(ctx context.Context, convID string, c *CarritoBot) error {
	var j *string
	if c != nil && (c.abierto() || c.Paso != "") {
		b, _ := json.Marshal(c)
		x := string(b)
		j = &x
	}
	_, err := s.pool.Exec(ctx, `update whatsapp_conversaciones set bot_carrito = $2::jsonb where id = $1`, convID, j)
	return err
}
