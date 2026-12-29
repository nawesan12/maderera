package whatsapp

import (
	"context"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"mjbj/internal/asistente"
	"mjbj/internal/formato"
	"mjbj/internal/ventas/fragmentos"
)

// El bot después de la venta (22/12/2026, docs/casos-del-bot-despues-de-la-
// venta.md). El cliente que armó el pedido con el bot vuelve a escribir:
// «¿les llegó el pago?», «perdí el link», «¿ya está listo?», «sacá el MDF».
// El bot contesta con el pedido de la conversación —el que armó el bot o
// el que la bandeja vinculó, y siempre de ese mismo teléfono—: lo que se lee
// del pedido lo dice solo; lo que lo cambia (sumar, sacar, la dirección, la
// forma de pago, cancelarlo) no lo toca y pasa a una persona por este mismo
// número, con el motivo y el pedido. Rehacer el pedido para sumar dos placas
// era cancelar uno con stock reservado y quizá con el pago en camino: con
// una persona no se cobra dos veces ni se pierde la reserva.
//
// Nunca se habla de un pedido que no sea de ese teléfono: si nombra otro
// número, sigue el camino de siempre (estadoDelPedidoPropio, que tampoco
// dice nada de un pedido ajeno).

// PedidoBot es un pedido como lo ve el bot.
type PedidoBot struct {
	Numero string `json:"numero"`
	Token  string `json:"token,omitempty"`
	// Estado es el que ve el cliente (fragmentos.EstadoParaElCliente).
	Estado string `json:"estado"`
	// Pago es orders.estado_pago; EnRevision, hay un comprobante esperando
	// que lo aprueben; FaltaPagar, lo que falta cobrar fuera de la cuenta
	// corriente (fragmentos.SinCobrarDelPedido).
	Pago       string  `json:"pago"`
	EnRevision bool    `json:"enRevision,omitempty"`
	Total      float64 `json:"total"`
	FaltaPagar float64 `json:"faltaPagar,omitempty"`
	Entrega    string  `json:"entrega"`  // retiro | envio
	Sucursal   string  `json:"sucursal"` // slug, con retiro
	Direccion  string  `json:"direccion,omitempty"`
	// RepartoEl: el día del viaje de reparto (AAAA-MM-DD), si ya tiene.
	RepartoEl string `json:"repartoEl,omitempty"`
	// Vencido: se canceló solo porque nadie lo pagó a tiempo
	// (pedidos.VencerSinPagar, orders.vencido_at).
	Vencido bool `json:"vencido,omitempty"`
	// Transferible: se puede pagar por transferencia desde el enlace (hay
	// datos bancarios cargados y el pedido la acepta).
	Transferible bool     `json:"transferible,omitempty"`
	Renglones    []string `json:"renglones,omitempty"`
	// SoloPorTelefono: es de este teléfono pero no es el de la
	// conversación. Se usa solo si lo nombra por el número.
	SoloPorTelefono bool `json:"soloPorTelefono,omitempty"`
	// DelBot: lo armó el bot (orders.bot_conversacion_id).
	DelBot bool `json:"delBot,omitempty"`
}

// pedidoDelBotSinPagar es el pedido del bot, de esta conversación o este
// teléfono, que sigue sin pagar: mientras esté, el bot no arma otro.
func pedidoDelBotSinPagar(pedidos []PedidoBot) *PedidoBot {
	for i := range pedidos {
		if pedidos[i].DelBot && pedidos[i].abierto() && !pedidos[i].pagado() {
			return &pedidos[i]
		}
	}
	return nil
}

// respuestaYaAbierto: cerró otro carrito con un pedido del bot sin pagar.
// No se arma otro —con pedidos impagos se podía reservar todo el stock—:
// se le vuelve a mandar el enlace, y lo nuevo lo suma (o lo reemplaza) una
// persona, como cualquier cambio de un pedido sin pagar.
func respuestaYaAbierto(p PedidoBot, est EstadoBot, d DatosBot, texto string) respuestaPostventa {
	x := "Ya tenés el pedido *" + p.Numero + "* sin pagar"
	if p.Total > 0 {
		x += " (" + importe(p.Total) + ")"
	}
	x += ":\n" + p.enlace(d) + "\n\nLo que armaste ahora se lo paso a alguien del mostrador, que lo suma a ese pedido o lo reemplaza y te manda el enlace con el total nuevo por acá."
	return respuestaPostventa{persona: true, r: RespuestaBot{Texto: x, Entendio: asistente.Persona, Estado: EstadoBot{Consulta: est.Consulta}, Repetible: true,
		Motivo: "Armó otro carrito con un pedido del bot sin pagar: sumarlo a ese o reemplazarlo. Pedido " + p.resumen(d) + "."}}
}

func (p PedidoBot) cancelado() bool { return p.Estado == "cancelado" }

// sinPagar: falta pagarlo y no hay un comprobante esperando.
func (p PedidoBot) sinPagar() bool { return !p.cancelado() && p.FaltaPagar > 0 && !p.EnRevision }

func (p PedidoBot) pagado() bool { return p.Pago == "pagado" }

// abierto: todavía se puede preparar, cambiar o cancelar.
func (p PedidoBot) abierto() bool {
	switch p.Estado {
	case "entregado", "cancelado", "por-firmar":
		return false
	}
	return true
}

// enlace es la página del pedido con su token (la misma que mandó el bot).
func (p PedidoBot) enlace(d DatosBot) string {
	e := strings.TrimRight(d.Sitio, "/") + "/pedido/" + url.PathEscape(p.Numero)
	if p.Token != "" {
		e += "?t=" + url.QueryEscape(p.Token)
	}
	return e
}

// resumen es el pedido en una línea para el motivo: «PED-1234 (sin pagar,
// $ 253.500, retira en Casa Central)».
func (p PedidoBot) resumen(d DatosBot) string {
	var partes []string
	switch {
	case p.cancelado():
		partes = append(partes, "cancelado")
	case p.pagado():
		partes = append(partes, "pagado")
	case p.EnRevision:
		partes = append(partes, "comprobante en revisión")
	case p.FaltaPagar > 0:
		partes = append(partes, "sin pagar")
	}
	if p.Total > 0 {
		partes = append(partes, importe(p.Total))
	}
	if !p.cancelado() && p.Estado != "pendiente" {
		partes = append(partes, p.Estado)
	}
	switch p.Entrega {
	case "retiro":
		partes = append(partes, "retira en "+p.nombreDeSucursal(d))
	case "envio":
		if p.Direccion != "" {
			partes = append(partes, "envío a "+p.Direccion)
		} else {
			partes = append(partes, "envío")
		}
	}
	return p.Numero + " (" + strings.Join(partes, ", ") + ")"
}

func (p PedidoBot) sucursal(d DatosBot) *Sucursal {
	for _, s := range d.sucursales() {
		if s.Slug == p.Sucursal {
			return &s
		}
	}
	return nil
}

func (p PedidoBot) nombreDeSucursal(d DatosBot) string {
	if s := p.sucursal(d); s != nil {
		return s.Nombre
	}
	if p.Sucursal == "" {
		return "la sucursal"
	}
	return p.Sucursal
}

// dondeRetira: «*Casa Central* (Av. Juan B. Justo 4153), Lun a Vie…».
func (p PedidoBot) dondeRetira(d DatosBot) string {
	s := p.sucursal(d)
	if s == nil {
		return "*" + p.nombreDeSucursal(d) + "*"
	}
	t := "*" + s.Nombre + "*"
	if s.Direccion != "" {
		t += " (" + strings.TrimSuffix(s.Direccion, ", Mar del Plata") + ")"
	}
	if s.Horario != "" {
		t += ", " + s.Horario
	}
	return t
}

// DondeSeRetira es la sucursal del pedido con su dirección y el horario que
// cargó la clienta («Casa Central (Av. Juan B. Justo 4153), Lun a Vie…»),
// para el correo de «Tu pedido está listo». Vacío si el pedido no tiene
// sucursal o no se pudo leer.
func (s *Servicio) DondeSeRetira(ctx context.Context, orderID string) string {
	var slug string
	if err := s.pool.QueryRow(ctx, `SELECT coalesce(b.slug, '') FROM orders o LEFT JOIN branches b ON b.id = o.branch_id WHERE o.id = $1`,
		orderID).Scan(&slug); err != nil || slug == "" {
		return ""
	}
	for _, su := range s.sucursalesDelBot(ctx) {
		if su.Slug != slug {
			continue
		}
		t := su.Nombre
		if su.Direccion != "" {
			t += " (" + strings.TrimSuffix(su.Direccion, ", Mar del Plata") + ")"
		}
		if su.Horario != "" {
			t += ", " + su.Horario
		}
		return t
	}
	return ""
}

// diaDelReparto: «el martes 29/12».
func diaDelReparto(f string) string {
	t, err := time.ParseInLocation("2006-01-02", f, argentina)
	if err != nil {
		return ""
	}
	return "el " + nombreDelDia(t.Weekday()) + " " + t.Format("02/01")
}

// elPedido es el pedido de la conversación del que habla: el que nombra por
// el número (si es de este teléfono) o el de la conversación. nombrado:
// dijo un número; si no es de los suyos, vuelve nil y no se dice nada.
func elPedido(texto string, pedidos []PedidoBot) (p *PedidoBot, nombrado bool) {
	if n := numeroDePedidoDicho(texto); n != "" {
		for i := range pedidos {
			if pedidos[i].Numero == "PED-"+n {
				return &pedidos[i], true
			}
		}
		return nil, true
	}
	for i := range pedidos {
		if !pedidos[i].SoloPorTelefono {
			return &pedidos[i], false
		}
	}
	return nil, false
}

// reNumeroDePedidoDicho: «PED-1234», «pedido 1234», «pedido nro 1234». Más
// estricto que reNumeroDePedido: acá un «2440» suelto es una medida.
var reNumeroDePedidoDicho = regexp.MustCompile(`\b(?:ped-?\s*|pedido\s*(?:n|nro|numero|#)?\s*)(\d{3,6})\b`)

func numeroDePedidoDicho(texto string) string {
	g := reNumeroDePedidoDicho.FindStringSubmatch(asistente.Normalizar(texto))
	if g == nil {
		return ""
	}
	return g[1]
}

// otroSinPagar es otro pedido de la conversación (o del teléfono) que sigue
// sin pagar, distinto de `numero`; nil si no hay.
func otroSinPagar(pedidos []PedidoBot, numero string) *PedidoBot {
	for i := range pedidos {
		if pedidos[i].Numero != numero && pedidos[i].sinPagar() && pedidos[i].abierto() {
			return &pedidos[i]
		}
	}
	return nil
}

// Lo que el cliente dice de su pedido.
var (
	reYaPague           = regexp.MustCompile(`\b(ya (?:te |les )?(?:pague|pagamos|abone|abonamos|transferi|transferimos|deposite|depositamos|hice la transferencia|hicimos la transferencia|mande la plata|mande el pago)|(?:les|te) (?:llego|entro|impacto) (?:el pago|la plata|la transferencia|el dinero|mi pago)|(?:llego|entro|impacto|se acredito|acreditaron|recibieron|vieron|tienen) (?:el|la|mi) (?:pago|transferencia|plata)|(?:figura|esta|quedo) (?:el |mi )?(?:pago|pagado)|se (?:acredito|registro) el pago|el pago (?:llego|entro|se acredito|esta)|pague (?:por|con) (?:mercado ?pago|transferencia|el link|el enlace)|(?:te|les|le) (?:pague|transferi|deposite|abone|hice la transferencia|mande la plata)|(?:pague|transferi|deposite|abone|hice la transferencia) (?:recien|hoy|ayer|anoche|hace un rato|hace instantes|esta manana|esta tarde|ahora))\b`)
	reComprobantePedido = regexp.MustCompile(`\b(comprobante|captura del pago|captura de la transferencia)\b`)
	reElLink            = regexp.MustCompile(`\b(link|enlace|linck|lik|pagina del pedido)\b`)
	reLinkProblema      = regexp.MustCompile(`\b(no (?:me )?(?:anda|abre|funciona|carga|entra|deja)|se (?:vencio|cayo|rompio)|vencio|vencido|caduc\w*|expir\w*|da error|error|perdi|borre|no (?:lo |la )?encuentro|se me (?:borro|perdio))\b`)
	reComoPago          = regexp.MustCompile(`\b(como (?:lo |te |les )?pago|donde (?:lo )?pago|por donde (?:lo )?pago|como hago (?:para|el) pag\w*|pasame (?:para|donde) pagar|quiero pagar(?:lo)?)\b`)
	reCuantoEra         = regexp.MustCompile(`\b(cuanto (?:era|fue|es en total|era en total|es el total|era el total|quedo|quedaba)|cuanto (?:tengo|tenia|hay|habia) que (?:pagar|abonar|transferir)|cuanto (?:te |les |le )?(?:debo|devo)|cuanto (?:me )?(?:sale|salia|salio) (?:todo|el pedido|en total)|el total|el monto|el importe|que monto|que importe)\b`)
	reFacturaPedido     = regexp.MustCompile(`\b(factura|facturas|facturan|facturar|facturame|facturalo)\b`)
	reRetiraOtro        = regexp.MustCompile(`\b(?:lo|la|los|las|me lo|me la)?\s*(?:va a |puede |podria )?(?:retira\w*|busca\w*|pasa a (?:buscar|retirar)|recoge\w*|levanta\w*|recibe|recibir)\s+(?:mi|un|una|el|la)\s+(?:hermano|hermana|hijo|hija|esposa|esposo|mujer|marido|viejo|vieja|papa|mama|padre|madre|socio|socia|amigo|amiga|empleado|empleada|cadete|fletero|flete|vecino|vecina|novio|novia|cunado|cunada|primo|prima|companero|companera|chofer|yerno|nuera|suegro|suegra|tio|tia|sobrino|sobrina|encargado|encargada|carpintero|albanil|senora|senor|pareja|nieto|nieta|jefe|jefa|gente|chico|chica)\b|\b(?:mi|un|una)\s+(?:hermano|hermana|hijo|hija|esposa|esposo|mujer|marido|papa|mama|padre|madre|socio|socia|amigo|amiga|empleado|empleada|cadete|fletero|flete|vecino|vecina|novio|novia|cunado|cunada|primo|prima|chofer|encargado|encargada|senora|pareja|nieto|nieta)\s+(?:lo |la |los |las )?(?:va a |puede |podria )?(?:retira\w*|busca\w*|pasa a (?:buscar|retirar)|recoge\w*|levanta\w*|recibe)|\b(?:otra persona|alguien mas|un tercero)\b.*\b(?:retira\w*|busca\w*|recib\w*)|\b(?:retira\w*|busca\w*|recib\w*)\b.*\b(?:otra persona|alguien mas|un tercero)\b`)
	reCuandoSale        = regexp.MustCompile(`\b(cuando (?:sale|salen|lo|la|los|las|me|nos|puedo|podemos|esta|estan|estaria|llega|llegan|viene|vienen|traen|mandan|entregan|preparan|despachan)|ya (?:esta|estan|estaria) (?:listo|lista|listos|preparado|preparada|para retirar)|esta (?:listo|lista|preparado)|ya (?:lo |la )?puedo (?:ir a )?(?:retirar|buscar|pasar)|(?:lo|la) puedo (?:ir a |pasar a )?(?:retirar|buscar)|para cuando (?:esta|estaria|lo tienen|sale|llega)|que dia (?:llega|sale|lo traen|me lo traen|viene)|salio|ya salio|en camino|como (?:va|viene|anda) (?:el|mi) (?:pedido|envio|compra))\b`)
	rePagarAlRetirar    = regexp.MustCompile(`\b(?:pag\w*|abon\w*)\b.*\b(?:efectivo|cash|en el local|en el mostrador|en la sucursal|cuando (?:lo |la )?(?:retiro|busco|paso)|al retirar(?:lo)?|al retiro|cuando (?:llega|me lo traen|lo traen|me lo entregan)|contra ?entrega|con (?:tarjeta|debito|credito) (?:en el local|ahi|alla|cuando))\b|\b(?:efectivo|en el local|al retirar|contra ?entrega)\b.*\b(?:pag\w*|abon\w*)\b`)
	reSumarAlPedido     = regexp.MustCompile(`\b(agreg\w*|sumal[eo]s?|sumame|sumar(?:le)?|sumen|anad\w*|me olvide (?:de )?(?:pedir|poner|agregar|sumar)|tambien (?:quiero|necesito|agrega\w*)|(?:quiero|necesito) (?:\d+|una|un|dos|tres) [a-z]+ mas)\b`)
	reSacarDelPedido    = regexp.MustCompile(`\b(saca\w*|sacame|sacale|quita\w*|quitame|quitale|borra\w*|elimina\w*|ya no (?:quiero|necesito|va) (?:el|la|los|las)|no (?:quiero|va|lleves|pongas) (?:mas )?(?:el|la|los|las)|en vez de \d+|mejor (?:\d+|una|un|dos|tres) (?:en vez|en lugar)|cambi\w* (?:la cantidad|el producto|la medida|el espesor)|(?:son|eran|necesito|quiero) (?:\d+) (?:y no|no) \d+)\b`)
	reCambioDeEntrega   = regexp.MustCompile(`\b(otra direccion|otro domicilio|la direccion (?:es|era|esta|estaba) (?:mal|otra|equivocada)|direccion (?:equivocada|incorrecta|mal)|me equivoque (?:de|en la|con la|en el) (?:direccion|calle|altura|domicilio|numero de casa|sucursal|dia|fecha)|cambi\w* (?:la |el |de )?(?:direccion|domicilio|fecha|dia|sucursal|entrega|lugar)|(?:mandalo|mandenlo|envienlo|llevalo|llevenlo) a otra|en vez de (?:retirar|retirarlo|envio|enviarlo|mandarlo)|mejor (?:lo )?(?:retiro|paso a buscar|me lo (?:mandan|envian|traen|llevan))|prefiero (?:retirarlo|que me lo (?:manden|envien|traigan|lleven))|retiro en (?:el )?(?:aserradero|casa central) en vez)\b`)
	reCancelalo         = regexp.MustCompile(`^(?:(?:hola|che|bueno|mira|perdon|disculpa)[ ,]+)?(?:cancel\w*|anul\w*|dalo de baja|dalo por cancelado|bajalo|ya no lo (?:quiero|necesito)|no lo quiero mas|me arrepenti|no va mas|olvidate del pedido|deja sin efecto (?:el pedido)?)\b|\b(?:cancelal[oa]|cancelame (?:el|la)|anulal[oa]|anulame (?:el|la)|ya no lo (?:quiero|necesito)|no lo quiero mas|me arrepenti del pedido|cancel\w* (?:el|la|mi|ese|este) (?:pedido|compra|ped-?\s*\d+))\b`)
)

// pareceDePostventa: el texto puede hablar del pedido. Es el filtro barato
// antes de leer los pedidos de la base.
func pareceDePostventa(texto string) bool {
	t := asistente.Corregir(asistente.Normalizar(texto))
	for _, re := range []*regexp.Regexp{reYaPague, reComprobantePedido, reElLink, reComoPago, reCuantoEra, reFacturaPedido, reRetiraOtro,
		reCuandoSale, rePagarAlRetirar, reSumarAlPedido, reSacarDelPedido, reCambioDeEntrega, reCancelalo, reCancelarPedido, rePedidoPropio,
		reNumeroDePedidoDicho, reReclamo, reBronca, reFaltaAlgo, reYaPagueCorto} {
		if re.MatchString(t) {
			return true
		}
	}
	return false
}

// respuestaPostventa es lo que el bot contesta del pedido. persona: sigue
// una persona por este mismo número (el pedido no se toca solo).
type respuestaPostventa struct {
	r       RespuestaBot
	persona bool
}

// responderPostventa contesta lo que el cliente dice de su pedido; ok
// false si no habla del pedido (o no hay uno suyo) y sigue lo de siempre.
func responderPostventa(texto string, pedidos []PedidoBot, est EstadoBot, d DatosBot) (respuestaPostventa, bool) {
	var out respuestaPostventa
	if len(pedidos) == 0 || pideUnaPersona(texto) || esInsulto(texto) {
		return out, false
	}
	p, nombrado := elPedido(texto, pedidos)
	// «¿Está listo el pedido de Ricardo Fernández?»: pregunta por el de otra
	// persona. Ni el suyo se dice como si fuera ese (banco del 23/12/2026:
	// contestaba el estado del pedido propio).
	if !nombrado && pedidoDeOtraPersona(texto) {
		r := derivar(RespuestaBot{Entendio: asistente.Persona, Estado: EstadoBot{Consulta: est.Consulta}}, d, texto)
		r.Motivo = "Pregunta por el pedido de otra persona: no se dan datos de un pedido ajeno."
		out.r = r
		return out, true
	}
	if p == nil {
		return out, false
	}
	t := asistente.Corregir(asistente.Normalizar(texto))
	n := "*" + p.Numero + "*"
	contesta := func(x string) (respuestaPostventa, bool) {
		out.r = RespuestaBot{Texto: x, Entendio: asistente.Pagos, Estado: EstadoBot{Consulta: est.Consulta}, Saludo: empiezaConSaludo(texto), Repetible: true}
		return out, true
	}
	persona := func(x, motivo string) (respuestaPostventa, bool) {
		out.r = RespuestaBot{Texto: x, Entendio: asistente.Persona, Estado: EstadoBot{Consulta: est.Consulta}, Saludo: empiezaConSaludo(texto),
			Motivo: motivo + " Pedido " + p.resumen(d) + ": «" + cortarJS(trimJS(texto), 120) + "».", Repetible: true}
		out.persona = true
		return out, true
	}
	noPagues := ""
	if p.sinPagar() {
		noPagues = " Mientras tanto no lo pagues: si cambia el total, te mandamos el enlace de nuevo."
	}

	// Un reclamo sobre lo que recibió (o lo que no llegó): con el pedido.
	if m := motivoDePersona(texto); m == "Es un reclamo." {
		return persona("Lamento lo que pasó. Le paso tu reclamo del pedido "+n+" a alguien del mostrador, que te contesta por acá. Si podés, mandá una foto de cómo llegó.",
			"Reclamo.")
	}
	switch {
	case reCancelalo.MatchString(t) || reCancelarPedido.MatchString(t) || (p.cancelado() && rePorQueSeCancelo.MatchString(t)):
		if p.cancelado() {
			// «¿Por qué me lo cancelaron?»: si venció, se explica; si lo
			// canceló alguien del local, esa persona sabe por qué.
			if p.Vencido {
				return contesta(textoDelCancelado(*p, d))
			}
			if rePorQueSeCancelo.MatchString(t) {
				return persona("Le paso a alguien del mostrador para que te diga por qué se canceló el pedido "+n+": te contesta por acá.",
					"Pregunta por qué se canceló el pedido.")
			}
			return contesta("El pedido " + n + " ya figura cancelado.")
		}
		if !p.abierto() {
			return persona("El pedido "+n+" ya figura entregado: una devolución la ve alguien del mostrador, que te contesta por acá.", "Quiere cancelar un pedido entregado.")
		}
		if p.pagado() || p.EnRevision {
			return persona("Le paso a alguien del mostrador que querés cancelar el pedido "+n+". Como ya lo pagaste, te contesta por acá con la devolución.",
				"Quiere cancelar un pedido pagado.")
		}
		return persona("No lo pagues: alguien del mostrador da de baja el pedido "+n+" y te confirma por acá.", "Quiere cancelar el pedido.")
	case rePagarAlRetirar.MatchString(t):
		if p.pagado() {
			return contesta("El pedido " + n + " ya está pago: no tenés que pagar nada al retirarlo.")
		}
		return persona("Sí, se puede pagar en efectivo en el mostrador. Alguien del mostrador le cambia la forma de pago al pedido "+n+" y te confirma por acá el total y cuándo pasar.",
			"Quiere pagar al retirar (efectivo o en la sucursal), no por el enlace.")
	case p.abierto() && (reCambioDeEntrega.MatchString(t) || otraSucursal(t, *p, d)):
		x := "Le paso el cambio del pedido " + n + " a alguien del mostrador, que te confirma por acá."
		if strings.Contains(t, "direccion") || strings.Contains(t, "domicilio") || strings.Contains(t, "calle") {
			x += " Mandá la dirección correcta: calle, número y localidad."
		}
		return persona(x+noPagues, "Pide un cambio de entrega (dirección, fecha o sucursal).")
	case reSumarAlPedido.MatchString(t) && p.abierto():
		return persona("Le paso a alguien del mostrador lo que querés sumar al pedido "+n+": te confirma por acá el total nuevo."+noPagues,
			"Quiere sumar al pedido.")
	case reSacarDelPedido.MatchString(t) && p.abierto():
		return persona("Le paso a alguien del mostrador el cambio del pedido "+n+": te confirma por acá el total nuevo."+noPagues,
			"Quiere sacar o cambiar algo del pedido.")
	case reFacturaPedido.MatchString(t) && !reFacturaMal.MatchString(t) && (p.pagado() || !p.abierto()) && !p.cancelado():
		// La factura de un pedido ya pago: la manda quien factura (la de
		// uno sin pagar sale cuando se acredita, más abajo).
		return persona("Le paso a alguien del mostrador para que te mande por acá la factura del pedido "+n+". Si la necesitás A y no nos diste el CUIT, mandalo con la condición frente al IVA.",
			"Pide la factura del pedido.")
	case p.sinPagar() && reQuiereTransferir.MatchString(t) && !reYaPague.MatchString(t):
		if p.Transferible {
			return contesta("Sí. En el enlace del pedido " + n + " elegís *transferencia*: ahí están los datos de la cuenta y subís el comprobante (o lo mandás por acá).\n" + p.enlace(d))
		}
		return persona("Le paso a alguien del mostrador para que te pase los datos para transferir el pedido "+n+": te contesta por acá. Si preferís, en el enlace lo pagás con Mercado Pago.",
			"Quiere pagar el pedido por transferencia, no por el enlace.")
	}
	// Lo que se lee del pedido. Puede preguntar varias cosas a la vez (un
	// audio largo: el pago, quién lo retira y la factura): se contesta cada
	// una, una vez, y el enlace va una sola vez (banco del 23/12/2026).
	var partes []string
	sinArchivo := false
	switch {
	case vaAMandarComprobante(texto) || (reComprobantePedido.MatchString(t) && !reYaPague.MatchString(t)):
		switch {
		case p.pagado():
			partes = append(partes, "El pago del pedido "+n+" ya está acreditado: no hace falta el comprobante.")
		case p.EnRevision:
			partes = append(partes, textoDelPago(*p, d, true))
		default:
			partes = append(partes, "Dale, mandalo por acá: lo revisa alguien del mostrador y te confirmamos el pago del pedido "+n+".")
			sinArchivo = true
		}
	case reYaPague.MatchString(t):
		partes = append(partes, textoDelPago(*p, d, true))
		sinArchivo = p.sinPagar()
	case reElLink.MatchString(t) || reComoPago.MatchString(t):
		switch {
		case p.cancelado():
			partes = append(partes, textoDelCancelado(*p, d))
		case !p.sinPagar():
			partes = append(partes, textoDelPago(*p, d, false)+"\n\nEn el enlace ves cómo va:\n"+p.enlace(d))
		default:
			x := "Acá tenés de nuevo el enlace del pedido " + n + " para verlo y pagarlo:\n" + p.enlace(d) + "\n\n" + plazoParaPagar(d)
			if reLinkProblema.MatchString(t) && !strings.Contains(t, "perdi") && !strings.Contains(t, "borre") && !strings.Contains(t, "encuentro") {
				x += " Si no te abre, copialo entero en el navegador; si sigue sin andar, escribí *persona*."
			}
			partes = append(partes, x)
		}
	}
	if reCuantoEra.MatchString(t) && !nombraProducto(t) {
		partes = append(partes, textoDelTotal(*p, d))
	}
	if reFacturaPedido.MatchString(t) && !reFacturaMal.MatchString(t) {
		partes = append(partes, "Sí, hacemos factura A y B. Mandame el CUIT y si sos responsable inscripto o monotributista, y la factura del pedido "+n+
			" sale con esos datos cuando se acredite el pago.")
	}
	if reRetiraOtro.MatchString(t) {
		if p.Entrega == "envio" {
			partes = append(partes, "Sí, lo puede recibir otra persona en la dirección de entrega: firma el remito al recibirlo.")
		} else {
			x := "Sí, lo puede retirar otra persona: que diga el número del pedido, " + n + ", en " + p.dondeRetira(d) + ", y firma el retiro."
			if p.sinPagar() {
				x += " Antes tiene que estar pago:\n" + p.enlace(d)
			}
			partes = append(partes, x)
		}
	}
	if len(partes) == 0 && reYaPagueCorto.MatchString(t) {
		partes = append(partes, textoDelPago(*p, d, true))
	}
	if (reCuandoSale.MatchString(t) || (len(partes) == 0 && rePedidoPropio.MatchString(t))) && !nombraProducto(t) {
		partes = append(partes, textoDelEstado(*p, d))
	}
	if len(partes) == 0 {
		return out, false
	}
	out, ok := contesta(unaVezElEnlace(partes, p.enlace(d)))
	out.r.SinArchivo = sinArchivo
	return out, ok
}

// unaVezElEnlace junta las respuestas: sin repetir una que ya está dentro
// de otra, y con el enlace del pedido solo en la primera que lo trae.
func unaVezElEnlace(partes []string, enlace string) string {
	var out []string
	conEnlace := false
	for _, x := range partes {
		ya := false
		for _, y := range out {
			if strings.Contains(y, x) {
				ya = true
			}
		}
		if ya {
			continue
		}
		if conEnlace && strings.Contains(x, enlace) {
			// «… Antes tiene que estar pago:\n<enlace>» → «… (con el enlace
			// de arriba).»
			x = strings.ReplaceAll(x, "Lo pagás acá:\n"+enlace, "Lo pagás con el enlace de arriba.")
			x = strings.ReplaceAll(x, ":\n"+enlace, " (con el enlace de arriba).")
			x = strings.TrimSpace(strings.ReplaceAll(x, enlace, ""))
		}
		conEnlace = conEnlace || strings.Contains(x, enlace)
		out = append(out, x)
	}
	return strings.Join(out, "\n\n")
}

// plazoParaPagar: el enlace no cambia, pero el pedido sin pagar se cancela
// solo pasado el plazo (pedidos.VencerSinPagar). Decía «No vence: sirve
// hasta que lo pagues», y desde el 22/12/2026 sí vence.
func plazoParaPagar(d DatosBot) string {
	if d.HorasParaPagar > 0 {
		return "Es el mismo enlace de siempre. Ojo: si no se paga dentro de las " + strconv.Itoa(d.HorasParaPagar) + " h de armado, el pedido se cancela solo."
	}
	return "Es el mismo enlace de siempre. Ojo: si pasa el plazo sin pagarse, el pedido se cancela solo."
}

// textoDelCancelado: si venció sin pagar, se dice eso y cómo volver a
// pedirlo; si no, que figura cancelado.
func textoDelCancelado(p PedidoBot, d DatosBot) string {
	n := "*" + p.Numero + "*"
	if !p.Vencido {
		return "El pedido " + n + " figura cancelado. Si querés volver a pedirlo, decime qué llevás."
	}
	plazo := "pasó el plazo sin pagarse"
	if d.HorasParaPagar > 0 {
		plazo = "pasaron " + strconv.Itoa(d.HorasParaPagar) + " h sin pagarse"
	}
	return "El pedido " + n + " venció: " + plazo + " y se canceló solo, así que ese enlace ya no sirve para pagar. Si lo querés igual, decime qué llevás y te armo uno nuevo, con el precio y el stock de hoy."
}

var (
	// rePorQueSeCancelo: «¿por qué me lo cancelaron?», «¿cómo que se canceló?».
	rePorQueSeCancelo = regexp.MustCompile(`\b(?:por que|porque|xq|como que|que paso)\b.*\b(?:cancel\w*|anul\w*|dieron de baja|venci\w*)\b|\b(?:cancel\w*|anul\w*)\b.*\b(?:por que|porque|xq)\b`)
	// reQuiereTransferir: quiere pagar por transferencia en vez del enlace.
	reQuiereTransferir = regexp.MustCompile(`\b(?:puedo|se puede|podria|podes|pueden|quiero|quisiera|prefiero|me dejas|aceptan|acepta|como)\b.{0,30}\b(?:transferencia|transferir|transferirte|transferirles|transfiero|cbu|alias)\b|\bpor transferencia\b.{0,20}\b(?:en vez|en lugar|mejor)\b`)
	// rePedidoDeOtro: «el pedido de Ricardo Fernández», «el pedido de mi
	// marido», «a nombre de mi cliente».
	rePedidoDeOtro = regexp.MustCompile(`\b(?:pedido|compra|encargo)\s+(?:de|a nombre de|para)\s+((?:[a-z]+\s*){1,3})`)
	// Lo que va después de «el pedido de» y no es una persona: «el pedido de
	// ayer», «de la semana pasada».
	reNoEsPersona = regexp.MustCompile(`^(?:la|el|los|las|un|una|unos|unas|ayer|hoy|anoche|manana|antes|recien|esta|este|esa|ese|aca|ahi|ustedes|uds|whatsapp|siempre|nuevo|lunes|martes|miercoles|jueves|viernes|sabado|domingo|semana|mes|retiro|envio|madera|maderas|placas?|tirantes?|todo|eso|esto|que|cuando|como|donde|si|no|ya|mi)\b`)
	reTercero     = regexp.MustCompile(`^(?:mi|un|una|otro|otra)\s+(?:marido|esposa|esposo|mujer|hermano|hermana|hijo|hija|papa|mama|padre|madre|vecino|vecina|amigo|amiga|cliente|clienta|socio|socia|cunado|cunada|suegro|suegra|primo|prima|novio|novia|jefe|jefa|pareja|senora|persona|tio|tia)\b`)
)

// pedidoDeOtraPersona: pregunta por el pedido de alguien que nombra.
func pedidoDeOtraPersona(texto string) bool {
	t := asistente.Corregir(asistente.Normalizar(texto))
	g := rePedidoDeOtro.FindStringSubmatch(t)
	if g == nil {
		return false
	}
	que := strings.TrimSpace(g[1])
	if reTercero.MatchString(que) {
		return true
	}
	if reNoEsPersona.MatchString(que) || nombraProducto(que) || asistente.Entender(que).Rubro != "" {
		return false
	}
	// Un nombre: una a tres palabras de letras, la primera de tres o más.
	w := strings.Fields(que)
	return len(w) >= 1 && len(w) <= 3 && len(w[0]) >= 3
}

// otraSucursal: retira en una sucursal y nombra la otra para retirar
// («¿lo puedo retirar por el Aserradero en vez de Casa Central?»), o tiene
// envío y dice que lo retira en una.
func otraSucursal(t string, p PedidoBot, d DatosBot) bool {
	if !reRetiro.MatchString(t) {
		return false
	}
	ss := d.sucursales()
	if sucursalNombradaEn(t, ss) == nil {
		return false
	}
	if p.Entrega == "envio" {
		return true
	}
	for _, x := range ss {
		if x.Slug != p.Sucursal && strings.Contains(t, asistente.Normalizar(x.Nombre)) {
			return true
		}
	}
	return false
}

// reYaPagueCorto: «¿les llegó?», «pagado», «¿está pago?» sin más.
var reYaPagueCorto = regexp.MustCompile(`^(?:(?:hola|buenas|buen dia)[ ,]+)?(?:(?:les|te) llego|llego|esta pago|ya esta pago|pagado|ya pague|pague|listo el pago|transferido|ya transferi)\??$`)

// textoDelPago es lo que se sabe del pago. dijoQuePago: «ya pagué».
func textoDelPago(p PedidoBot, d DatosBot, dijoQuePago bool) string {
	n := "*" + p.Numero + "*"
	switch {
	case p.cancelado():
		if dijoQuePago {
			return "El pedido " + n + " figura cancelado. Si lo pagaste, mandanos el comprobante por acá y lo ve alguien del mostrador."
		}
		if p.Vencido {
			return textoDelCancelado(p, d)
		}
		return "El pedido " + n + " figura cancelado."
	case p.pagado():
		return "Sí, el pago está acreditado. " + textoDelEstado(p, d)
	case p.EnRevision:
		return "Recibimos el comprobante del pedido " + n + " y lo está verificando alguien del mostrador. Cuando se acredite lo preparamos y te avisamos por acá."
	case p.Pago == "parcial" && p.FaltaPagar > 0:
		return "Del pedido " + n + " recibimos una parte del pago: faltan " + importe(p.FaltaPagar) + ". Lo completás acá:\n" + p.enlace(d)
	case p.Pago == "rechazado":
		return "El pago del pedido " + n + " figura rechazado. Podés volver a pagarlo acá:\n" + p.enlace(d)
	case p.FaltaPagar > 0:
		return "Todavía no nos figura el pago del pedido " + n + ". Si lo pagaste con Mercado Pago, se acredita en unos minutos y te avisamos por acá. " +
			"Si transferiste, mandanos el comprobante por acá y lo revisa alguien del mostrador. El enlace para pagarlo:\n" + p.enlace(d)
	}
	return "El pedido " + n + " no tiene nada pendiente de pago."
}

// textoDelTotal: los renglones, el total y el enlace si falta pagarlo.
func textoDelTotal(p PedidoBot, d DatosBot) string {
	var b strings.Builder
	b.WriteString("Tu pedido *" + p.Numero + "*:")
	for k, r := range p.Renglones {
		if k == 12 {
			b.WriteString("\n• y " + formato.Decimal(float64(len(p.Renglones)-k), 0) + " más")
			break
		}
		b.WriteString("\n• " + r)
	}
	b.WriteString("\n*Total: " + importe(p.Total) + "*")
	switch {
	case p.pagado():
		b.WriteString("\n\nYa está pago.")
	case p.sinPagar():
		b.WriteString("\n\nLo pagás acá:\n" + p.enlace(d))
	}
	return b.String()
}

// textoDelEstado es en qué está el pedido y qué sigue.
func textoDelEstado(p PedidoBot, d DatosBot) string {
	n := "*" + p.Numero + "*"
	listoPara := "esté listo para retirar en " + p.dondeRetira(d)
	if p.Entrega == "envio" {
		listoPara = "salga para la entrega"
	}
	reparto := ""
	if p.Entrega == "envio" && p.RepartoEl != "" {
		if dia := diaDelReparto(p.RepartoEl); dia != "" {
			reparto = " Va en el reparto del " + strings.TrimPrefix(dia, "el ") + "."
		}
	}
	switch p.Estado {
	case "cancelado":
		if p.Vencido {
			return textoDelCancelado(p, d)
		}
		return "El pedido " + n + " figura cancelado. Si necesitás algo, escribí *persona*."
	case "entregado":
		return "El pedido " + n + " figura entregado. Si algo no llegó bien, contame qué pasó."
	case "por-firmar":
		return "El pedido " + n + " está listo para retirar: firmás el retiro cuando pasás."
	case "en-camino":
		x := "El pedido " + n + " salió para la entrega"
		if p.Direccion != "" {
			x += ": va en camino a " + p.Direccion
		}
		return x + "."
	case "listo":
		if p.Entrega == "envio" {
			return "El pedido " + n + " está listo y sale para la entrega." + reparto + " Te avisamos por acá cuando salga."
		}
		x := "¡Sí! El pedido " + n + " está listo: lo retirás en " + p.dondeRetira(d) + ". Decí el número del pedido en el mostrador."
		if p.sinPagar() {
			x += " Falta pagarlo:\n" + p.enlace(d)
		}
		return x
	case "preparando":
		return "Estamos preparando el pedido " + n + " en el depósito." + reparto + " Te avisamos por acá cuando " + listoPara + "."
	}
	// Pendiente.
	switch {
	case p.EnRevision:
		return "Recibimos el comprobante del pedido " + n + " y lo están verificando. Cuando se acredite lo preparamos y te avisamos por acá cuando " + listoPara + "."
	case p.sinPagar():
		return "El pedido " + n + " lo preparamos cuando se acredite el pago, y te avisamos por acá cuando " + listoPara + ". Lo pagás acá:\n" + p.enlace(d)
	}
	return "El pedido " + n + " ya está pago y entra a preparación." + reparto + " Te avisamos por acá cuando " + listoPara + "."
}

// conElPedidoEnElMotivo: lo que pasa a una persona por algo del pedido
// (cancelar, la factura, un CUIT, «persona») lleva el pedido en el motivo,
// para que quien atiende no tenga que buscarlo.
func conElPedidoEnElMotivo(r RespuestaBot, pedidos []PedidoBot, texto string, d DatosBot) RespuestaBot {
	if r.Motivo == "" || strings.Contains(r.Motivo, "PED-") {
		return r
	}
	p, nombrado := elPedido(texto, pedidos)
	if p == nil {
		return r
	}
	_ = nombrado
	r.Motivo = strings.TrimSpace(r.Motivo) + " Pedido " + p.resumen(d) + "."
	return r
}

// notaDelArchivo: mandó una foto o un documento y el pedido de la
// conversación espera el pago. Puede ser el comprobante: quien lo mira lo
// sabe por el motivo, y el cliente sabe que se lo confirman.
//
// Con el pedido ya pagado (y todavía sin entregar), un comprobante es un
// pago de más: quien lo mira lo sabe por el motivo, y al cliente se le dice
// solo si el archivo vino diciendo que es un pago (dePago); a una foto
// cualquiera no se le habla de pagos. Puede volver motivo sin texto.
func notaDelArchivo(pedidos []PedidoBot, d DatosBot, dePago bool) (texto, motivo string) {
	p, _ := elPedido("", pedidos)
	if p == nil {
		return "", ""
	}
	if p.pagado() && p.abierto() {
		motivo = "Mandó un archivo con el pedido " + p.resumen(d) + ": si es un comprobante, pagó dos veces."
		if dePago {
			texto = "El pedido *" + p.Numero + "* ya figura pagado: si este es otro pago, también lo revisan."
		}
		return texto, motivo
	}
	if !p.sinPagar() {
		return "", ""
	}
	return "Si es el comprobante del pedido *" + p.Numero + "*, lo revisan y te confirmamos el pago por acá.",
		"Mandó un archivo: puede ser el comprobante del pedido " + p.resumen(d) + "."
}

// reEpigrafeDelPago: lo que se escribe al mandar la foto de un comprobante
// («ahí va la transferencia», «te pasé la plata», «comprobante»).
var reEpigrafeDelPago = regexp.MustCompile(`\b(comprobantes?|transferencias?|transferi\w*|transfiero|pague|pagado|pago|abone|deposit\w*|la plata|sena)\b`)

// esEpigrafeDelPago: el texto que acompaña una foto o un PDF dice que es un
// pago. Entonces es el comprobante y no una consulta para contestar.
func esEpigrafeDelPago(texto string) bool {
	t := asistente.Corregir(asistente.Normalizar(texto))
	return reYaPague.MatchString(t) || reEpigrafeDelPago.MatchString(t)
}

// pedidosDeLaCharla son los pedidos de este teléfono que el bot puede
// nombrar: el vinculado a la conversación (el que armó el bot, el abierto
// del cliente o el de un aviso), siempre que sea de este teléfono o de la
// ficha de la conversación, y los de los últimos 60 días con este teléfono.
// El vinculado va primero.
func (s *Servicio) pedidosDeLaCharla(ctx context.Context, convID, waJid string) ([]PedidoBot, error) {
	tel := soloDigitos(WaIdDeJid(waJid))
	if len(tel) < 10 {
		tel = ""
	}
	filas, err := s.pool.Query(ctx, `
		SELECT o.numero, o.public_token::text, `+fragmentos.EstadoParaElCliente+`, o.estado_pago::text,
		  EXISTS (SELECT 1 FROM payments pr WHERE pr.order_id = o.id AND pr.estado = 'en_revision'),
		  o.total::float8, coalesce(`+fragmentos.SinCobrarDelPedido+`, 0)::float8,
		  coalesce(o.tipo_entrega::text, ''), coalesce(b.slug, ''), coalesce(o.direccion_entrega, ''),
		  coalesce((SELECT v.fecha::text FROM paradas_de_reparto pr JOIN viajes_de_reparto v ON v.id = pr.viaje_id WHERE pr.order_id = o.id LIMIT 1), ''),
		  coalesce((SELECT array_agg(i.descripcion ORDER BY i.orden) FROM order_items i WHERE i.order_id = o.id), '{}'),
		  coalesce((SELECT array_agg(i.cantidad::float8 ORDER BY i.orden) FROM order_items i WHERE i.order_id = o.id), '{}'),
		  coalesce((SELECT array_agg(coalesce(i.subtotal, 0)::float8 ORDER BY i.orden) FROM order_items i WHERE i.order_id = o.id), '{}'),
		  o.id IS DISTINCT FROM cv.order_id AND o.bot_conversacion_id IS DISTINCT FROM cv.id, o.bot_conversacion_id IS NOT NULL,
		  o.vencido_at IS NOT NULL,
		  (`+fragmentos.SePuedeInformarTransferencia+` AND EXISTS (SELECT 1 FROM datos_bancarios db WHERE coalesce(db.cbu, '') <> '' OR coalesce(db.alias, '') <> ''))
		  FROM whatsapp_conversaciones cv
		  JOIN orders o ON (o.id = cv.order_id OR o.bot_conversacion_id = cv.id OR ($2 <> '' AND o.created_at > now() - interval '60 days'))
		  LEFT JOIN customers c ON c.id = o.customer_id
		  LEFT JOIN branches b ON b.id = o.branch_id
		 WHERE cv.id = $1
		   AND (($2 <> '' AND (right(regexp_replace(coalesce(o.contacto_telefono, ''), '\D', '', 'g'), 10) = right($2, 10)
		                    OR right(regexp_replace(coalesce(c.telefono, ''), '\D', '', 'g'), 10) = right($2, 10)))
		     OR o.bot_conversacion_id = cv.id
		     OR (o.id = cv.order_id AND (o.customer_id = cv.customer_id OR ($2 = '' AND o.contacto_telefono IS NULL))))
		   AND (o.id = cv.order_id OR o.created_at > now() - interval '60 days')
		 ORDER BY coalesce(o.id = cv.order_id OR o.bot_conversacion_id = cv.id, false) DESC, o.created_at DESC
		 LIMIT 6`, convID, tel)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	var out []PedidoBot
	for filas.Next() {
		var p PedidoBot
		var desc []string
		var cant, sub []float64
		if err := filas.Scan(&p.Numero, &p.Token, &p.Estado, &p.Pago, &p.EnRevision, &p.Total, &p.FaltaPagar, &p.Entrega, &p.Sucursal,
			&p.Direccion, &p.RepartoEl, &desc, &cant, &sub, &p.SoloPorTelefono, &p.DelBot,
			&p.Vencido, &p.Transferible); err != nil {
			return nil, err
		}
		for k := range desc {
			if k < len(cant) && k < len(sub) {
				p.Renglones = append(p.Renglones, formato.Decimal(cant[k], 2)+" × "+desc[k]+" — "+importe(sub[k]))
			}
		}
		out = append(out, p)
	}
	return out, filas.Err()
}
