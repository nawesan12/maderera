package whatsapp

import (
	"strings"

	"mjbj/internal/asistente"
)

// La conversación simulada: el bot entero —Responder, la búsqueda, la ficha
// para el presupuesto y JuntarRespuestas— sin base, sin cola y sin Meta. La
// usan el banco de conversaciones (bot_banco_test.go, con el catálogo de
// prueba) y el simulador de bot.iamnaw.dev (simulador.go, con el catálogo de
// verdad). No crea presupuestos ni cortes, no avisa a nadie y no manda nada.

// FuenteDelSimulador es de dónde salen los productos, las fichas y las zonas.
type FuenteDelSimulador interface {
	Buscar(consulta, rubro string) []ProductoBot
	Ficha(slug string) *FichaBot
	Zonas() []ZonaBot
}

// ItemDelBanco es el renglón del presupuesto que se espera.
type ItemDelBanco struct {
	Descripcion string  `json:"descripcion"`
	Cantidad    float64 `json:"cantidad"`
	Fraccion    string  `json:"fraccion"`
}

// MensajeDelBanco es un mensaje con su marca leída: el tipo de WhatsApp y el
// texto (el epígrafe de una foto, lo que dijo un audio).
type MensajeDelBanco struct {
	Tipo, Texto string
	// Cambio: [editado] o [borrado], que tocan el mensaje anterior.
	Cambio string
}

// LeerMensajeDelBanco entiende las marcas del banco.
func LeerMensajeDelBanco(m string) MensajeDelBanco {
	if !strings.HasPrefix(m, "[") {
		return MensajeDelBanco{Tipo: "text", Texto: m}
	}
	fin := strings.Index(m, "]")
	marca, resto := m[1:fin], strings.TrimSpace(m[fin+1:])
	switch marca {
	case "sticker":
		return MensajeDelBanco{Tipo: "sticker"}
	case "reaccion":
		return MensajeDelBanco{Tipo: "reaction", Texto: resto}
	case "ubicacion":
		return MensajeDelBanco{Tipo: "location"}
	case "contacto":
		return MensajeDelBanco{Tipo: "contacts"}
	case "imagen":
		return MensajeDelBanco{Tipo: "image", Texto: resto}
	case "video":
		return MensajeDelBanco{Tipo: "video", Texto: resto}
	case "documento":
		return MensajeDelBanco{Tipo: "document", Texto: resto}
	case "audio":
		return MensajeDelBanco{Tipo: "audio", Texto: resto}
	case "editado":
		return MensajeDelBanco{Tipo: "edit", Texto: resto, Cambio: "editado"}
	case "borrado":
		return MensajeDelBanco{Tipo: "revoke", Cambio: "eliminado"}
	}
	return MensajeDelBanco{Tipo: "unsupported"}
}

// resultadoDelTurno es lo que el bot hizo con una ráfaga.
type resultadoDelTurno struct {
	textos      []string
	derivo      bool
	conEnlace   bool
	motivo      string
	presupuesto *ItemDelBanco
	// carrito: lo último que se sumó o se cambió en el carrito; pedido, el
	// pedido de ejemplo que se armó con «listo» (no se crea nada).
	carrito     *ItemDelBanco
	tocoCarrito bool
	pedido      *PedidoArmado
	callaDesde  bool
	// entendio: qué entendió el bot de cada mensaje (para el simulador).
	entendio []string
}

// ConversacionSimulada corre una charla del banco por Responder.
type ConversacionSimulada struct {
	Fuente FuenteDelSimulador `json:"-"`
	D      DatosBot           `json:"-"`
	// Lo que el bot recuerda entre turnos.
	Estado   EstadoBot `json:"estado"`
	Dichos   []string  `json:"dichos,omitempty"`
	Derivada bool      `json:"derivada,omitempty"`
	// Carrito es el pedido que se va armando (carrito_bot.go).
	Carrito *CarritoBot `json:"carrito,omitempty"`
	// Pedidos son los de la conversación (postventa.go): los del banco, el
	// de ejemplo del simulador y el que se armó con «listo», el más nuevo
	// primero.
	Pedidos []PedidoBot `json:"pedidos,omitempty"`
	Ultimo  string      `json:"-"`
	// pasaAPersona: en este turno algo quedó para una persona.
	pasaAPersona bool
	// tocado: en este turno cambió el carrito; pedido, el que se armó.
	tocado bool
	pedido *PedidoArmado
}

// itemDelCarrito es el renglón del carrito como lo mira el banco.
func itemDelCarrito(c *CarritoBot) *ItemDelBanco {
	if !c.abierto() || c.Ultimo < 0 || c.Ultimo >= len(c.Items) {
		return nil
	}
	i := c.Items[c.Ultimo]
	return &ItemDelBanco{Descripcion: i.Descripcion, Cantidad: i.Cantidad, Fraccion: i.Pedido.Fraccion}
}

func (cp *ConversacionSimulada) resolver(texto string, yaPresupuesto bool) (RespuestaBot, *ItemDelBanco) {
	d := cp.D
	if cp.Carrito == nil {
		cp.Carrito = &CarritoBot{}
	}
	pasoAntes := cp.Carrito.Paso
	// Con el carrito abierto: verlo, sacar, cambiar, vaciar o cerrarlo.
	if rc := responderCarrito(cp.Fuente, texto, cp.Carrito, cp.Estado, d, d.NombreCliente); rc.accion != carritoNada {
		if rc.accion == carritoPedido || (pasoAntes == "" && cp.Carrito.Paso != "") {
			// Con uno del bot sin pagar no se arma otro (postventa.go).
			if ya := pedidoDelBotSinPagar(cp.Pedidos); ya != nil {
				cp.Carrito.Paso = ""
				cp.pasaAPersona = true
				return respuestaYaAbierto(*ya, cp.Estado, d, texto).r, nil
			}
		}
		if rc.accion == carritoPedido {
			// El simulador no crea el pedido: el texto que saldría, con un
			// enlace de ejemplo.
			c := *cp.Carrito
			t, a := pedidoDeEjemplo(cp.Fuente, cp.Carrito, d)
			*cp.Carrito = CarritoBot{}
			cp.pedido = &a
			cp.Pedidos = append([]PedidoBot{pedidoBotDeEjemplo(c, a)}, cp.Pedidos...)
			return RespuestaBot{Texto: t, Entendio: asistente.Precio, Estado: EstadoBot{Consulta: cp.Estado.Consulta}, Carrito: true}, nil
		}
		cp.tocado = cp.tocado || rc.pie
		return respuestaDelCarrito(rc, d, texto, cp.Estado), nil
	}
	r, item := cp.resolverSinCarrito(texto, yaPresupuesto)
	return conElPasoPendiente(cp.Fuente, r, cp.Carrito, d), item
}

func (cp *ConversacionSimulada) resolverSinCarrito(texto string, yaPresupuesto bool) (RespuestaBot, *ItemDelBanco) {
	d := cp.D
	cp.Estado = conElCarritoEnContexto(texto, cp.Estado, cp.Carrito)
	if pareceDePostventa(texto) {
		if pv, ok := responderPostventa(texto, cp.Pedidos, cp.Estado, d); ok {
			cp.pasaAPersona = cp.pasaAPersona || pv.persona
			return pv.r, nil
		}
	}
	r := Responder(texto, cp.Estado, d, false)
	if r.Entendio == asistente.Envios {
		d.Zonas, d.Envios = cp.Fuente.Zonas(), renglonesDeZonas(cp.Fuente.Zonas())
		r = Responder(texto, cp.Estado, d, false)
	}
	if r.Buscar != "" || r.Rubro != "" {
		d.Productos = cp.Fuente.Buscar(r.Buscar, r.Rubro)
		r = Responder(texto, cp.Estado, d, true)
	}
	if (r.Derivar || r.DatosFiscales != nil) && r.Motivo != "" {
		r = conElPedidoEnElMotivo(r, cp.Pedidos, texto, d)
	}
	var item *ItemDelBanco
	// El corte que mandó armado y el CUIT para la factura: como
	// resolverTexto, sigue una persona.
	if r.CorteArmado != "" {
		cp.pasaAPersona = true
	}
	if r.DatosFiscales != nil && cp.Carrito.abierto() {
		r.Texto, r.DatosFiscales, r.Motivo, r.Carrito = r.DatosFiscales.conElCarrito(cp.Carrito), nil, "", true
		cp.tocado = true
		return r, nil
	}
	if r.DatosFiscales != nil {
		cp.pasaAPersona = true
	}
	// Con la cantidad dicha (o el carrito abierto), al carrito.
	if rc, ok := alCarrito(cp.Fuente, d, r, cp.Carrito); ok {
		cp.tocado = cp.tocado || rc.Carrito
		return rc, nil
	}
	if r.Presupuestar != nil && yaPresupuesto {
		r.Motivo = "También pidió precio de: «" + r.Presupuestar.Texto + "»."
		r.Texto = "Lo otro que pediste lo suma al presupuesto la persona que lo revisa."
		r.Presupuestar = nil
		cp.pasaAPersona = true
	}
	if r.Presupuestar != nil {
		f := cp.Fuente.Ficha(r.Presupuestar.Slug)
		if f == nil {
			return derivar(r, d, texto), nil
		}
		dec := decidirPresupuesto(*f, *r.Presupuestar)
		switch {
		case dec.Variante == nil && len(r.Ademas) > 0:
			return todoElPedido(r, d), nil
		case dec.Pregunta != "":
			r.Texto, r.Estado.Consulta, r.Estado.Pendiente = dec.Pregunta, dec.Consulta, r.Presupuestar
			if dec.Pendiente != nil {
				r.Estado.Pendiente = dec.Pendiente
			}
			r.Estado.Eligiendo = false
			r.Pregunta = true
		case dec.Variante != nil:
			item = &ItemDelBanco{Descripcion: dec.Descripcion, Cantidad: dec.Cantidad.Cantidad, Fraccion: dec.Fraccion}
			r.Texto = dec.Texto
			hecho := *r.Presupuestar
			r.Estado.Ultimo = &hecho
			if len(r.Ademas) > 0 {
				r = conLoDemas(r)
				cp.pasaAPersona = true
			}
		default:
			motivo := dec.Motivo
			r = derivar(r, d, r.Presupuestar.Texto)
			r.Motivo = motivo
		}
	}
	return r, item
}

func (cp *ConversacionSimulada) turno(mensajes []string) resultadoDelTurno {
	var res resultadoDelTurno
	if cp.Derivada {
		res.callaDesde = true
		return res
	}
	var rs []RespuestaBot
	var textos, extra []string
	archivos, sinAudio, noVisible := false, false, false
	cp.pasaAPersona, cp.tocado, cp.pedido = false, false, nil
	estado := cp.Estado
	// Lo que el cliente borra o edita antes de que el bot conteste: el
	// borrado no se contesta y el editado se contesta como quedó.
	var quedan []string
	for _, crudo := range mensajes {
		m := LeerMensajeDelBanco(crudo)
		if m.Cambio != "" && len(quedan) > 0 && LeerMensajeDelBanco(quedan[len(quedan)-1]).Tipo == "text" {
			quedan = quedan[:len(quedan)-1]
			if m.Cambio == "editado" {
				quedan = append(quedan, m.Texto)
			}
			continue
		}
		quedan = append(quedan, crudo)
	}
	mensajes = quedan
	clases := make([]claseEntrante, len(mensajes))
	deTexto := make([]string, len(mensajes))
	conArchivos := make([]bool, len(mensajes))
	for i, crudo := range mensajes {
		m := LeerMensajeDelBanco(crudo)
		var trans *string
		fallido := false
		if m.Tipo == "audio" {
			if m.Texto != "" {
				trans = &m.Texto
			} else {
				fallido = true
			}
		}
		cuerpo := m.Texto
		if m.Tipo == "audio" {
			cuerpo = ""
		}
		clases[i], deTexto[i], conArchivos[i] = clasificarEntrante(m.Tipo, cuerpo, trans, fallido)
		if clases[i] != entranteTexto {
			deTexto[i] = ""
		}
	}
	juntos := juntarPiezas(deTexto)
	dePago := false
	for i := range mensajes {
		clase, texto, conArchivo := clases[i], juntos[i], conArchivos[i]
		archivos = archivos || conArchivo
		if clase == entranteTexto && texto == "" {
			continue
		}
		switch clase {
		case entranteArchivo:
			archivos = true
		case entranteAudioSinTexto:
			sinAudio = true
		case entranteNoVisible:
			noVisible = true
		case entranteTexto:
			if PideLaBaja(texto) || EsPedidoDeAlta(texto) || esEco(texto, cp.Dichos) {
				continue
			}
			// Como en atenderTurno: el epígrafe del comprobante no es una consulta.
			if conArchivo && esEpigrafeDelPago(texto) {
				dePago = true
				continue
			}
			for _, parte := range partirConsultas(texto) {
				cp.Estado = estado
				r, item := cp.resolver(parte, res.presupuesto != nil)
				if item != nil {
					res.presupuesto = item
				}
				if r.Texto == "" && !r.Derivar && !r.Agradece {
					continue
				}
				textos = append(textos, parte)
				rs = append(rs, r)
				res.entendio = append(res.entendio, string(r.Entendio))
				estado = r.Estado
				if r.Motivo != "" {
					res.motivo += r.Motivo + " "
				}
			}
		}
	}
	if archivos && !cp.D.Ahorro {
		extra = append(extra, textoArchivo)
	}
	if archivos {
		if nota, m := notaDelArchivo(cp.Pedidos, cp.D, dePago); m != "" {
			if nota != "" && !cp.D.Ahorro {
				extra = append(extra, nota)
			}
			res.motivo += m + " "
		}
	}
	if !cp.D.Ahorro {
		if sinAudio {
			extra = append(extra, textoSinAudio)
		}
		if noVisible {
			extra = append(extra, textoNoVisible)
		}
	}
	t := JuntarRespuestas(rs, textos, extra, cp.Estado, cp.D, cp.Dichos)
	if cp.tocado && !t.Derivar {
		t.Partes = conPieDelCarrito(t.Partes, cp.Carrito)
	}
	cp.Estado = t.Estado
	cp.Estado.PidioPrecio = false
	if t.Estado.Pendiente == nil && t.Estado.Eligiendo {
		cp.Estado = EstadoBot{Fallos: t.Estado.Fallos, Consulta: t.Estado.Consulta, Eligiendo: true, Opciones: t.Estado.Opciones}
	}
	texto := strings.Join(t.Partes, "\n\n")
	if texto != "" {
		res.textos = []string{texto}
		cp.Dichos = append(cp.Dichos, texto)
	}
	res.derivo = t.Derivar || archivos || cp.pasaAPersona
	res.conEnlace = t.Derivar
	res.tocoCarrito, res.pedido = cp.tocado, cp.pedido
	if cp.tocado {
		res.carrito = itemDelCarrito(cp.Carrito)
	}
	if res.derivo && cp.Carrito.abierto() {
		// Quien sigue la charla ve lo que tenía en el carrito.
		res.motivo += resumenDelCarrito(cp.Carrito) + " "
	}
	if res.derivo {
		cp.Derivada = true
	}
	return res
}
