package whatsapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"mjbj/internal/asistente"
	"mjbj/internal/formato"
	"mjbj/internal/fraccion"
	"mjbj/internal/jsmath"
	"mjbj/internal/numeracion"
	"mjbj/internal/push"
	"mjbj/internal/ventas"
)

// El bot de WhatsApp (10/11/2026, Nahuel: «quieren contestar menos
// whatsapps»). Usa el mismo motor sin IA que el asistente del sitio
// (internal/asistente) y hace una de dos cosas: contesta con datos —horarios,
// envíos, pagos, qué hay en el catálogo, el corte armado— o pasa a una
// persona, mandándole al cliente un wa.me al número humano con lo que pidió ya
// escrito. Una vez derivada, la conversación es de la persona y el bot se
// calla hasta que alguien lo reactive desde la bandeja.
//
// **No da precios.** Ningún precio sale sin que alguien lo mire: la pregunta
// de precio se deriva con el producto en el resumen.
//
// Responder es puro (se prueba sin base); atenderTurno (turno.go) es lo que
// lee y escribe, y contesta una vez por ráfaga de mensajes.

// ProductoBot es lo que el bot necesita de un producto del catálogo.
type ProductoBot struct {
	Nombre  string
	Slug    string
	Medidas []string
	// ConStock son los nombres de las sucursales activas que tienen, en el
	// orden de branches; Sucursales, cuántas activas hay.
	ConStock   []string
	Sucursales int
	// StockPorMedida son las sucursales con stock de cada medida (por su
	// etiqueta). ConStock es del producto entero: el Fenólico de 15 mm con
	// stock hacía decir «hay en las dos sucursales» del de 18, que no tenía.
	StockPorMedida map[string][]string
	// Aproximado: no vino por todo lo que se buscó sino por una parte o por
	// el rubro entero («placas osb» sin OSB cargado trae las placas). Si
	// ninguno nombra lo buscado, no es lo que pidió: se dice que no está y
	// van como otras opciones (noLoTenemos).
	Aproximado bool
}

// Buscador busca en el catálogo. Lo pone cmd/mjbj: el paquete no conoce el
// catálogo para no atarse a él.
type Buscador func(ctx context.Context, consulta, rubro string) ([]ProductoBot, error)

// VarianteBot es una medida de un producto, con el precio de la lista
// general: va al presupuesto que revisa una persona, nunca al cliente.
type VarianteBot struct {
	ID        string
	Label     string
	EspesorMm int
	LargoMm   int
	AnchoMm   int
	Precio    string // vacío: sin precio cargado
}

// FichaBot es lo que el bot necesita para presupuestar un producto.
type FichaBot struct {
	Nombre string
	Unidad string
	// PorM2: una placa que se vende por metro cuadrado (forma_de_venta
	// metro_cuadrado). Su precio de lista ya es por m² y la línea se guarda
	// en m² (ventas.SeVendePorM2 y unidadDeLinea de lib/ventas).
	PorM2 bool
	// FormaDeVenta y PrecioMediaPct deciden si se vende partida y cuánto sale
	// la parte (fraccion.Precio); Fracciones son las que vende además de la
	// media («1/3», «1/4»…).
	FormaDeVenta   string
	PrecioMediaPct float64
	Fracciones     []string
	Variantes      []VarianteBot
}

// Ficheador trae las medidas de un producto por su slug.
type Ficheador func(ctx context.Context, slug string) (*FichaBot, error)

// ConBuscador conecta el catálogo: la búsqueda y la ficha de cada producto.
func (s *Servicio) ConBuscador(b Buscador, f Ficheador) *Servicio {
	s.buscar, s.ficha = b, f
	return s
}

// Corteador guarda un despiece como consulta de corte (la misma que manda el
// cortador del sitio) y devuelve el token, la placa elegida por el material y,
// si no se pudo, por qué —«hay una pieza que no entra»— o vacío si no se
// reconoció la placa.
type Corteador func(ctx context.Context, d asistente.Despiece) (token, placa, motivo string, err error)

// ConCortes conecta las consultas de corte.
func (s *Servicio) ConCortes(c Corteador) *Servicio { s.cortar = c; return s }

// Presupuestar es el pedido de presupuesto que sacó el bot de la charla.
type Presupuestar struct {
	Slug     string           `json:"slug"`
	Medida   asistente.Medida `json:"medida"`
	Cantidad float64          `json:"cantidad"`
	// Unidad es la que dijo el cliente: "m2", "m", "u" (dijo unidades:
	// «10 placas», «5 tirantes») o vacío (no dijo cuánto, va una). Un
	// pendiente guardado antes de que existiera se lee vacío, como antes.
	Unidad string `json:"unidad,omitempty"`
	Texto  string `json:"texto"`
	// Eleccion es lo que contestó a «¿en qué medida?» («el de 2x4», «2,15»,
	// «la blanca»): se busca en las etiquetas de las medidas.
	Eleccion string `json:"eleccion,omitempty"`
	// Fraccion es la parte de la placa que pidió: «1/2», «1/3», «3/4»…
	// Vacío, la entera.
	Fraccion string `json:"fraccion,omitempty"`
	// Elegir: no es un presupuesto todavía, es que se le preguntó «¿de cuál
	// te paso el presupuesto?» entre varios productos (Slug vacío).
	Elegir bool `json:"elegir,omitempty"`
	// Opciones: con Elegir, los productos de la lista en el orden en que se
	// mostraron, para «el segundo».
	Opciones []string `json:"opciones,omitempty"`
	// Preguntado: ya se le preguntó la medida. Si lo que contesta no alcanza,
	// pasa a una persona en vez de preguntarle lo mismo otra vez.
	Preguntado bool `json:"preguntado,omitempty"`
	// Opcion: eligió por el lugar en la lista que se le mostró («la
	// primera» = 1, «la última» = -1). 0 si no.
	Opcion int `json:"opcion,omitempty"`
	// Criterio: eligió por una cualidad, no por la medida: «barata»,
	// «cara», «grande» o «chica».
	Criterio string `json:"criterio,omitempty"`
	// Hecho: es el último presupuesto que se armó, guardado para lo que
	// sigue («perdón, era 18», «mejor 3», «y en 15?»): no espera nada.
	Hecho bool `json:"hecho,omitempty"`
	// Repregunta: a «¿en qué medida?» contestó solo la cantidad o el precio
	// («y si llevo 40 metros?», «cuánto sale»): se anota y se pregunta la
	// medida otra vez, con esto adelante («Anotado: 40 m.»). Repreguntado:
	// ya se hizo una vez; la próxima que no alcance, sigue una persona.
	Repregunta   string `json:"repregunta,omitempty"`
	Repreguntado bool   `json:"repreguntado,omitempty"`
	// Visto: no es un presupuesto, es el producto y la medida que se le
	// mostró («tirantes de 2x4»): un «dame 10» después es el pedido.
	Visto bool `json:"visto,omitempty"`
}

// EstadoBot es lo que el bot recuerda de una conversación.
type EstadoBot struct {
	Fallos   int
	Consulta string
	// Pendiente: el presupuesto que espera la medida.
	Pendiente *Presupuestar
	// Eligiendo: se le listaron varios productos para que elija de cuál
	// quiere el presupuesto. Lo que conteste se toma como pedido de precio.
	Eligiendo bool
	// Opciones: los productos de esa lista, en orden (los slugs).
	Opciones []string
	// PidioPrecio: en esta ráfaga ya pidió un precio. «cuánto sale el
	// fenólico 18» / «y el mdf 18?» es otro pedido de precio. No se guarda.
	PidioPrecio bool
	// Ultimo es el presupuesto que se acaba de armar: lo que sigue puede
	// corregirlo («perdón, era 18», «mejor 3») o pedir otro igual («y la
	// negra?»).
	Ultimo *Presupuestar
	// Visto es el producto con la medida que se le acaba de mostrar, solo:
	// «dame 10» lo pide (charla en vivo, 21/12/2026).
	Visto *Presupuestar
	// VistoAntes es el que se mostró antes que Visto, en la misma ráfaga:
	// «tenés mdf de 18» / «y de 3» / «precio de los dos» (tercera charla
	// en vivo). No se guarda.
	VistoAntes *Presupuestar
}

// TarifaBot es lo que sale cortar: la pasada de sierra y el metro de canto
// de la lista general, y los de la lista profesional si hay.
type TarifaBot struct {
	Pasada, Canto                       float64
	PasadaProfesional, CantoProfesional float64
}

// DatosBot es lo que el bot sabe del negocio.
type DatosBot struct {
	// Ahora es la hora del mensaje: fuera del horario, al derivar se dice
	// cuándo contesta la persona. Cero: no se dice nada.
	Ahora        time.Time
	Sitio        string // https://mjbj.iamnaw.dev
	NumeroHumano string // 549223…, sin el +
	StockVisible bool
	Envios       []string
	// Zonas son las zonas de envío con su flete (Envios son sus renglones).
	// Vacío: no se sabe el flete y se dice que se cotiza.
	Zonas     []ZonaBot
	Productos []ProductoBot // lo que trajo la búsqueda, si se buscó
	// Ahorro: se pasó el 80 % de los mensajes del mes (uso.go). No saluda y
	// deriva a la primera que no entiende: cada mensaje cuenta.
	Ahorro bool
	// EnlaceHumano es el enlace corto que lleva al número humano con lo que
	// escribió (/api/whatsapp/hablar/<token>). Vacío: el wa.me de siempre.
	EnlaceHumano string
	// Sucursales como se publican, con lo que la clienta editó en el panel.
	// Vacío: las de siempre (Sucursales).
	Sucursales []Sucursal
	// Cupon es el código del aviso «No te vayas» (cupon_salida_codigo): quien
	// lo manda pasa a una persona, que aplica el descuento a mano.
	Cupon string
	// TarifaCorte es lo que sale cortar, si se puede decir: con la tienda
	// prendida o la regla precios_de_corte_sin_tienda en «si». nil: no se dice.
	TarifaCorte *TarifaBot
	// Promos son las promociones bancarias vigentes y las de la semana que
	// viene. nil: no se sabe (no se leyeron) y no se dice que no hay.
	Promos []PromoBot
	// NombreCliente es el nombre que ya se sabe (la ficha o el perfil de
	// WhatsApp): el pedido del carrito no lo pregunta. Vacío, lo pregunta.
	NombreCliente string
	// HorasParaPagar es el plazo para pagar un pedido del bot antes de que
	// se cancele solo (Config.HorasParaPagar). 0: no se dice cuánto.
	HorasParaPagar int
}

// ZonaBot es una zona de envío como la carga el panel (shipping_zones): el
// flete fijo, o «a cotizar» (se arregla con el presupuesto).
type ZonaBot struct {
	Nombre, Demora string
	Costo          float64
	GratisDesde    float64
	ACotizar       bool
}

// conFlete: la zona tiene un flete fijo que se puede decir (la misma regla
// que el carrito, pedidos.acciones: ni a cotizar ni en cero).
func (z ZonaBot) conFlete() bool { return !z.ACotizar && z.Costo > 0 }

// renglonesDeZonas son las zonas como se listan: «• Tandil — 3 a 5 días».
func renglonesDeZonas(zs []ZonaBot) []string {
	var out []string
	for _, z := range zs {
		linea := "• " + z.Nombre
		if z.Demora != "" {
			linea += " — " + z.Demora
		}
		out = append(out, linea)
	}
	return out
}

// zonaPorRenglon es la zona de un renglón de Envios, si se conoce.
func zonaPorRenglon(zs []ZonaBot, renglon string) *ZonaBot {
	for i := range zs {
		r := "• " + zs[i].Nombre
		if renglon == r || strings.HasPrefix(renglon, r+" — ") {
			return &zs[i]
		}
	}
	return nil
}

// reCostoDelEnvio: pregunta cuánto sale el envío («¿y cuánto sale más o
// menos?», «el flete cuánto cobra», «¿es gratis?»).
var reCostoDelEnvio = regexp.MustCompile(`\b(cuanto (?:sale|salen|cuesta|cuestan|vale|valen|cobra|cobran|cobras|es|seria|me sale|me cobran)|costo|costos|precio|precios|tarifa|tarifas|gratis|sin cargo|se cobra|cobran el)\b`)

// textoDelFlete es lo que sale el envío a una zona: el flete fijo si lo
// tiene; si es a cotizar (o no se sabe), que depende de lo que lleve. Nunca
// se calla: «¿cuánto sale?» sin respuesta es lo que pasaba con Tandil.
func textoDelFlete(z *ZonaBot) string {
	if z != nil && z.conFlete() {
		t := "El envío sale " + pesos(z.Costo) + "."
		if z.GratisDesde > 0 {
			t += " Comprando desde " + pesos(z.GratisDesde) + ", es sin cargo."
		}
		return t
	}
	return "El costo del envío depende de lo que lleves: te lo pasa una persona con el presupuesto."
}

// sucursales son las publicadas, o las de siempre.
func (d DatosBot) sucursales() []Sucursal {
	if len(d.Sucursales) > 0 {
		return d.Sucursales
	}
	return Sucursales
}

// RespuestaBot es lo que decidió.
type RespuestaBot struct {
	Texto string
	// SinArchivo: el texto pide que mande algo (el despiece, el
	// comprobante); si en la misma ráfaga llegó un archivo, ya lo mandó y no
	// se dice (banco, dur-30).
	SinArchivo bool
	// Agradece: es un «gracias» solo. Responder no contesta nada;
	// JuntarRespuestas dice «¡De nada!» si el bot ya contestó algo en la
	// charla, una vez.
	Agradece bool
	// Ademas: lo demás que pidió junto con lo de Presupuestar («y 2 de
	// melamina blanca»). Lo suma al presupuesto la persona que lo revisa.
	Ademas []string
	// Derivar: se pasa a una persona y el bot se calla.
	Derivar bool
	// Buscar: hace falta el catálogo con esta consulta antes de contestar.
	Buscar   string
	Rubro    string
	Estado   EstadoBot
	Entendio asistente.Intencion
	// Presupuestar: hay un producto elegido y pidieron precio. Lo arma
	// atenderTurno con la ficha, en revisión.
	Presupuestar *Presupuestar
	// Cortar: escribieron un despiece; atenderTurno intenta guardarlo como
	// consulta de corte. Texto ya trae el link al cortador por si no se puede.
	Cortar *asistente.Despiece
	// Motivo: por qué se derivó, si no es obvio («pidió 12 m y se vende
	// por placa»). Va en el aviso a la persona.
	Motivo string
	// NoEntendio: el «no lo encontré» de la primera vez. En una ráfaga con
	// algo que sí se entendió, se descarta.
	NoEntendio bool
	// CorteArmado: mandó el enlace de un corte armado en el sitio
	// (/corte/c/<token>). Lo lee atenderTurno y lo pasa a una persona.
	CorteArmado string
	// Saludo: el mensaje empezaba saludando («hola, tienen melamina?»). Si
	// todavía no se lo saludó, la respuesta arranca con «¡Hola!».
	Saludo bool
	// ConCorte: pidió el presupuesto de placas cortadas; al presupuesto se le
	// suma el armador de cortes.
	ConCorte bool
	// AlDerivar es cómo empieza el pase a una persona si no es el de siempre
	// («Te paso con una persona, que te aplica el descuento del código…»).
	AlDerivar string
	// DatosFiscales: mandó un CUIT válido para la factura (casos, 31). Se
	// anota en el presupuesto y sigue una persona por este número.
	DatosFiscales *DatosFiscalesBot
	// Pregunta: es la pregunta de la medida de un presupuesto. Si en la
	// misma ráfaga llega la respuesta («cuánto sale el mdf» / «de 18»), no
	// se pregunta y se contesta a la vez: CompletaPendiente la saca.
	Pregunta          bool
	CompletaPendiente bool
	// Lista: es la lista «Esto tenemos» de lo que preguntó. Si en la misma
	// ráfaga se le pregunta la medida de ese mismo producto («¿tenés
	// fenólico?» / «cuánto sale»), la pregunta ya los nombra y la lista sobra.
	Lista bool
	// Carrito: es del carrito (carrito_bot.go). Se dice aunque se haya dicho
	// igual hace un rato: «¿qué llevo?» dos veces se contesta dos veces.
	Carrito bool
	// Repetible: se dice aunque se haya dicho hace un rato (el estado del
	// pedido, postventa.go: «¿ya está?» dos veces se contesta dos veces).
	Repetible bool
}

// TopeBotPorHora es cuántas respuestas da el bot en una conversación en una
// hora antes de frenarse. Una charla de verdad no llega: son 15 mensajes.
const TopeBotPorHora = 15

// TopeBotDiezMinutos es el freno rápido: con las ráfagas juntadas, una
// persona no recibe cinco respuestas en diez minutos; otro contestador
// automático, sí.
const TopeBotDiezMinutos = 5

// Con el carrito abierto, el freno es otro: cerrar un pedido son seis o
// siete idas y vueltas en pocos minutos («y 10 tirantes», «mejor 12», «sacá
// el MDF», «listo», «retiro», «aserradero»), y con el de siempre el bot se
// frenaba a mitad del pedido. Otro contestador automático no arma un
// carrito.
const (
	TopeBotPorHoraConCarrito     = 30
	TopeBotDiezMinutosConCarrito = 14
)

// textoPagos son los medios de pago (lib/medios-de-pago.ts).
const textoPagos = "Se puede pagar con:\n• Efectivo\n• Transferencia\n• Mercado Pago\n• Débito y crédito\n• Cuenta corriente, si tenés cuenta profesional aprobada"

// pieDerivar es el pase al número humano (el enlace abre otro chat de
// WhatsApp). Antes decía «Te paso con una persona. Escribile acá y seguís con
// una persona del mostrador:», dos veces lo mismo y al revés (21/12/2026).
const pieDerivar = "Para seguir con una persona del mostrador, escribile acá:"

// Responder decide la respuesta a un texto. Si hace falta el catálogo,
// devuelve Buscar y hay que llamarla de nuevo con DatosBot.Productos lleno.
func Responder(texto string, est EstadoBot, d DatosBot, conBusqueda bool) RespuestaBot {
	// Lo dicho en un audio, como se escribe: «diez placas de dieciocho».
	texto = comoSeEscribe(texto)
	// La respuesta automática de otro negocio («Gracias por comunicarte, te
	// responderemos a la brevedad»): contestarla es empezar un ida y vuelta
	// entre dos bots que Meta cobra de un solo lado. La publicidad y las
	// cadenas con enlaces, tampoco: cada respuesta se paga.
	if esAutorespuesta(texto) || esSpam(texto, d.Sitio) {
		return RespuestaBot{Entendio: asistente.Gracias, Estado: est}
	}
	// «Gracias. Y hacen envíos a Batán?»: se contesta la pregunta. El
	// «gracias» del principio callaba el turno entero.
	// Un «gracias» solo, después de que el bot contestó: un «¡De nada!»
	// corto, una vez (charla en vivo, 21/12/2026). JuntarRespuestas lo
	// calla si el bot todavía no dijo nada o ya lo dijo.
	if soloAgradece(texto) {
		return RespuestaBot{Entendio: asistente.Gracias, Estado: est, Agradece: !d.Ahorro}
	}
	texto = sinAgradecimiento(texto)
	// «Perdón, me equivoqué de número»: no era para la maderera. Antes que
	// la persona: «era para otra persona» no pide una.
	if numeroEquivocado(texto) {
		return RespuestaBot{Entendio: asistente.Gracias, Estado: est}
	}
	// Contesta a la lista que se le mostró: «la primera», «la más barata»,
	// «las dos», «ninguna», «sí» (simulador, 22/12/2026).
	if r, ok := respuestaALaLista(texto, est); ok {
		return r
	}
	// Trae el código del aviso «No te vayas»: el descuento lo aplica una
	// persona, que tiene que ver el código en el resumen.
	if c := cuponDicho(texto, d.Cupon); c != "" {
		r := derivar(RespuestaBot{Entendio: asistente.Persona, Estado: EstadoBot{Consulta: est.Consulta}}, d, texto)
		if c == "?" {
			r.Motivo = "Pregunta por un cupón de descuento."
		} else {
			r.Motivo = "Tiene el cupón " + c + ": aplicale el descuento a mano."
			r.AlDerivar = "Te paso con una persona, que te aplica el descuento del código *" + c + "*."
			r = derivar(r, d, texto)
		}
		return r
	}
	// Pidió una persona, o es un reclamo o algo de su cuenta: no hay
	// respuesta automática que sirva, y gana sobre todo lo demás.
	// «¿Es un bot?» dentro de un reclamo («hace 3 semanas que espero, me
	// contesta una máquina?») es el reclamo: gana la persona.
	if preguntaSiEsBot(texto) && motivoDePersona(texto) == "" && motivoParaDerivar(texto) == "" {
		return RespuestaBot{Entendio: asistente.Persona, Estado: EstadoBot{Consulta: est.Consulta}, Saludo: empiezaConSaludo(texto),
			Texto: "Sí, soy el asistente automático de la Maderera Juan B. Justo. Te ayudo con precios, stock, cortes, horarios y envíos. Si preferís hablar con alguien del mostrador, escribí *persona*."}
	}
	if pideUnaPersona(texto) {
		r := derivar(RespuestaBot{Entendio: asistente.Persona, Estado: EstadoBot{Consulta: est.Consulta}}, d, texto)
		// «Me llegó rota. Quiero hablar con alguien»: el porqué va igual.
		r.Motivo = motivoDePersona(texto)
		return r
	}
	// «¿Aceptan cheque?», «¿cuotas sin interés?»: las formas de pago, y lo
	// que no está cargado lo confirma una persona (charla en vivo,
	// 21/12/2026: derivaba sin decir nada). Antes que la cuenta: «cheque»
	// solo es un cheque suyo (rechazado, a cobrar).
	if preguntaPorCheque(texto) {
		return RespuestaBot{Entendio: asistente.Pagos, Estado: EstadoBot{Consulta: est.Consulta}, Saludo: empiezaConSaludo(texto),
			Texto: textoPagos + notaDePago(texto)}
	}
	// Mandó su CUIT para la factura (casos, 31): se valida y se anota, y
	// sigue una persona por este número. Antes que el motivo de persona:
	// «la factura a nombre de la empresa» lo mandaba al otro número.
	if f := responderFiscal(texto, est); f != nil {
		return *f
	}
	if m := motivoDePersona(texto); m != "" {
		r := derivar(RespuestaBot{Entendio: asistente.Persona, Estado: EstadoBot{Consulta: est.Consulta}}, d, texto)
		r.Motivo = m
		return r
	}
	// «¿Hay promo con el Provincia?»: las promociones cargadas, con sus
	// fechas. Antes que el regateo: «descuento con banco Nación» es la promo.
	if preguntaPromo(texto) && d.Promos != nil {
		return RespuestaBot{Entendio: asistente.Pagos, Estado: EstadoBot{Consulta: est.Consulta}, Saludo: empiezaConSaludo(texto),
			Texto: textoDePromos(d.Promos, d.Ahora) + notaDePago(texto)}
	}
	// «Te mando el comprobante»: que lo mande, y lo mira una persona. Si la
	// imagen llega en la misma ráfaga, ya está (SinArchivo).
	if vaAMandarComprobante(texto) {
		return RespuestaBot{Entendio: asistente.Pagos, Estado: EstadoBot{Consulta: est.Consulta}, SinArchivo: true,
			Texto: "Dale, mandalo por acá y lo mira alguien del mostrador."}
	}
	if m := motivoParaDerivar(texto); m != "" {
		r := derivar(RespuestaBot{Entendio: asistente.Persona, Estado: EstadoBot{Consulta: est.Consulta}}, d, texto)
		r.Motivo = m
		return r
	}
	// Dejó la consulta («ah no, dejá», «olvidate»): no se insiste.
	if esCancelacion(texto) {
		return RespuestaBot{Entendio: asistente.Gracias, Estado: EstadoBot{Consulta: est.Consulta}}
	}
	// Un insulto solo no se contesta: el bot no discute, y la persona lo ve
	// igual en la bandeja. Con un reclamo adentro ya pasó a una persona.
	if esInsulto(texto) {
		return RespuestaBot{Entendio: asistente.Gracias, Estado: est}
	}
	// «¿Me mandás la lista de precios?»: contestaba las zonas de envío (por
	// «mandar»). No hay lista para mandar: el catálogo, o que diga qué
	// necesita (recorrido del bot, 1/1/2027).
	if reListaDePrecios.MatchString(asistente.Corregir(asistente.Normalizar(texto))) {
		return RespuestaBot{Entendio: asistente.Precio, Estado: EstadoBot{Consulta: est.Consulta}, Saludo: empiezaConSaludo(texto),
			Texto: "No tenemos una lista para mandar: los precios cambian seguido. Decime qué necesitás —producto, medida y cantidad— y te lo paso, o miralo en el catálogo:\n" + strings.TrimRight(d.Sitio, "/") + "/catalogo"}
	}
	// Mandó el corte que armó en el sitio: no se le pide el despiece de nuevo.
	if tok := tokenDeCorteEnTexto(texto); tok != "" {
		return RespuestaBot{Entendio: asistente.ArmarCorte, CorteArmado: tok, Estado: EstadoBot{Consulta: est.Consulta},
			Texto: "Recibimos tu corte. Lo revisa una persona y te confirma precio y entrega por acá."}
	}
	// Esperaba la medida y contestó solo cuánto lleva o cuánto sale («y si
	// llevo 40 metros?», «cuánto sale?»): es el mismo pedido. Se anota la
	// cantidad y se pregunta la medida otra vez; antes caía al «No lo
	// encontré» (Pedro, la prueba en vivo del 21/12/2026).
	if p := est.Pendiente; p != nil && !p.Repreguntado && soloCantidadOPrecio(texto) {
		q := *p
		c, u := cantidadPedida(texto, asistente.Entender(texto))
		q.Repregunta = "Para pasarte el precio me falta la medida."
		if u != "" {
			q.Cantidad, q.Unidad = c, u
			q.Repregunta = "Anotado: " + cantidadDicha(c, u) + "."
		}
		q.Preguntado, q.Repreguntado, q.Eleccion, q.Texto = false, true, "", strings.TrimSpace(p.Texto+" / "+texto)
		return RespuestaBot{Entendio: asistente.Precio, Presupuestar: &q, Estado: EstadoBot{Consulta: est.Consulta}, CompletaPendiente: true}
	}
	// Si estaba esperando la medida de un presupuesto y la contestó, se
	// completa; si escribió otra cosa, el pendiente se olvida. La medida puede
	// venir como espesor («18»), como medida («1830x2600») o como está en la
	// etiqueta («el de 2x4», «2,15», «los de 3 pulgadas»).
	enPulgadas := conPulgadasDichas(texto) != texto
	if p := est.Pendiente; p != nil && (!nombraAlgo(texto) || enPulgadas) {
		m := medidaSuelta(texto)
		if m.EspesorMm != 0 || m.LargoMm != 0 || pareceEleccion(texto) || enPulgadas {
			q := *p
			if m.EspesorMm != 0 || m.LargoMm != 0 {
				q.Medida = m
			}
			q.Eleccion = texto
			if c, u := cantidadPedida(texto, asistente.Entender(texto)); c != 1 || u != "" {
				q.Cantidad, q.Unidad = c, u
			}
			return RespuestaBot{Entendio: asistente.Precio, Presupuestar: &q, Estado: EstadoBot{Consulta: est.Consulta}, CompletaPendiente: true}
		}
	}
	// Recién se armó un presupuesto y lo que sigue lo corrige: «perdón, era
	// 18», «mejor 3», «y en 15?», «son 4 placas».
	if u := est.Ultimo; u != nil && est.Pendiente == nil {
		// «¿Y media placa cuánto sería?»: la misma, partida (recorrido del
		// 1/1/2027: buscaba «media placa» y listaba todas las placas).
		if f := fraccionPedida(texto); f != "" && u.Slug != "" && !nombraProducto(sinLaFraccion(texto)) {
			q := *u
			q.Hecho, q.Preguntado, q.Repreguntado, q.Repregunta, q.Fraccion = false, false, false, "", f
			q.Texto = strings.TrimSpace(u.Texto + " / " + texto)
			q.Cantidad, q.Unidad = 1, ""
			return RespuestaBot{Entendio: asistente.Precio, Presupuestar: &q, Estado: EstadoBot{Consulta: est.Consulta}}
		}
		if q := seguirPresupuesto(texto, *u); q != nil {
			return RespuestaBot{Entendio: asistente.Precio, Presupuestar: q, Estado: EstadoBot{Consulta: est.Consulta}}
		}
	}
	// Se le mostraron dos y pide el precio de los dos: el presupuesto con
	// el primero, y el otro lo suma la persona que lo revisa.
	if v, a := est.Visto, est.VistoAntes; v != nil && a != nil && est.Pendiente == nil && reLosDos.MatchString(asistente.Normalizar(texto)) {
		q := *a
		q.Visto, q.Texto = false, strings.TrimSpace(a.Texto+" / "+v.Texto+" / "+texto)
		if q.Cantidad == 0 {
			q.Cantidad, q.Unidad = 1, "u"
		}
		if n := cantidadSuelta(texto); n > 0 {
			q.Cantidad = n
		}
		otro := strings.TrimSpace(strings.ReplaceAll(v.Slug, "-", " ") + " " + v.Eleccion)
		return RespuestaBot{Entendio: asistente.Precio, Presupuestar: &q, Ademas: []string{otro}, Estado: EstadoBot{Consulta: est.Consulta}}
	}
	// Se le mostró un producto en una medida y pregunta el precio sin
	// nombrar otra cosa: «¿tenés fenólico de 18?» / «¿cuánto sale?» es ese
	// (el simulador, 21/12/2026: volvía a preguntar la medida).
	if v := est.Visto; v != nil && est.Pendiente == nil && preguntaPrecio(texto) && !nombraProducto(texto) && cantidadSuelta(texto) == 0 {
		if m := medidaSuelta(texto); m.EspesorMm == 0 && m.LargoMm == 0 {
			q := *v
			q.Visto, q.Texto = false, strings.TrimSpace(v.Texto+" / "+texto)
			if q.Cantidad == 0 {
				q.Cantidad, q.Unidad = 1, "u"
			}
			return RespuestaBot{Entendio: asistente.Precio, Presupuestar: &q, Estado: EstadoBot{Consulta: est.Consulta}}
		}
	}
	// Se le mostró un producto en una medida y contesta cuántos: «dame 10».
	if v := est.Visto; v != nil && est.Pendiente == nil {
		if n := cantidadSuelta(texto); n > 0 {
			q := *v
			q.Visto, q.Cantidad, q.Unidad, q.Texto = false, n, "u", strings.TrimSpace(v.Texto+" / "+texto)
			return RespuestaBot{Entendio: asistente.Precio, Presupuestar: &q, Estado: EstadoBot{Consulta: est.Consulta}}
		}
	}
	// Quiere pedir y no dijo qué: se le pide, en vez de «no lo encontré».
	if quierePedirSinDecirQue(texto) {
		return RespuestaBot{Entendio: asistente.Precio, Estado: EstadoBot{Consulta: est.Consulta}, Saludo: empiezaConSaludo(texto),
			Texto: textoContameQue}
	}
	// Ya pidió un precio (en esta ráfaga, o se le preguntó cuál): lo que
	// nombre ahora es otro pedido de precio. «No, mejor el fenólico de 18».
	// También después de un presupuesto, si sigue con «y …»: «y la negra?».
	precioEnContexto := est.Pendiente != nil || est.Eligiendo || est.PidioPrecio ||
		(est.Ultimo != nil && reYSigue.MatchString(asistente.Normalizar(texto)))
	consulta := asistente.ConContexto(sinFraccionEnNumeros(texto), est.Consulta)
	e := asistente.Entender(consulta)
	corregirIntencion(&e, texto)
	r := RespuestaBot{Entendio: e.Intencion, Estado: EstadoBot{Consulta: est.Consulta, PidioPrecio: est.PidioPrecio}, Saludo: empiezaConSaludo(texto)}
	sitio := strings.TrimRight(d.Sitio, "/")
	quierePrecio := preguntaPrecio(texto) || precioEnContexto || pideCantidad(texto, e) || fraccionPedida(texto) != ""

	// «¿Me pasás el teléfono?», «tel del aserradero»: es el dato de la
	// sucursal, aunque nombre el aserradero (que también es el corte).
	if pideTelefono(texto) {
		e.Intencion, r.Entendio = asistente.Horarios, asistente.Horarios
	}
	// «¿Cuánto me salen 10 placas de fenólico de 18?» es un pedido de precio
	// de un producto, no la calculadora (casos, 31: llegaba por audio y
	// contestaba «pasame las piezas»).
	if e.Intencion == asistente.Calcular && quierePrecio && e.Consulta != "" && nombraAlgo(texto) {
		e.Intencion, r.Entendio = asistente.Buscar, asistente.Buscar
	}
	// «Soy carpintero, tengo cuenta con ustedes. ¿Me pasás el precio del MDF
	// de 3 mm?» es el MDF (charla en vivo, 21/12/2026: mandaba solo el
	// enlace de profesionales). Lo del oficio y la cuenta no se busca.
	if e.Intencion == asistente.Cuenta && quierePrecio && e.Rubro != "" {
		e.Intencion, r.Entendio = asistente.Buscar, asistente.Buscar
		e.Consulta = strings.Join(strings.Fields(reDeLaCuenta.ReplaceAllString(e.Consulta, " ")), " ")
	}
	// «¿Cuánto sale el contramarco de Moldava?» es un producto, no la línea.
	if e.Intencion == asistente.Moldava && (quierePrecio || preguntaStock(texto)) && productoDeMoldava(e.Consulta) != "" {
		e.Intencion, r.Entendio = asistente.Buscar, asistente.Buscar
	}

	switch e.Intencion {
	case asistente.Saludo:
		if d.Ahorro {
			// Un «hola» solo no necesita respuesta: la pregunta viene atrás.
			return r
		}
		r.Texto = "¡Hola! Soy el asistente de la Maderera Juan B. Justo. Contame qué buscás —«melamina blanca de 18», «4 de 600x400 en MDF con canto»— o preguntame horarios, envíos o formas de pago."
	case asistente.Gracias:
		// Sin respuesta: un «gracias» no necesita otro mensaje (que Meta
		// cobra), y contestarlo es lo que hace que dos bots no terminen nunca.
		return r
	case asistente.Horarios:
		ss := d.sucursales()
		var b strings.Builder
		if s := sucursalNombradaEn(texto, ss); s != nil {
			// Preguntó por una: va esa sola («¿dónde queda el aserradero?»).
			// Dicho distinto que en la lista: si la lista ya salió, esto no
			// cuenta como repetido y no se calla (M3S1-026).
			fmt.Fprintf(&b, "%s está en %s.\n%s", articuloMayuscula(s.Nombre), s.Direccion, s.Horario)
			if s.Telefono != "" {
				fmt.Fprintf(&b, "\nTel. %s", s.Telefono)
			}
		} else {
			b.WriteString("Estamos en:\n")
			for _, s := range ss {
				fmt.Fprintf(&b, "\n*%s*\n%s\n%s\n", s.Nombre, s.Direccion, s.Horario)
				if s.Telefono != "" {
					fmt.Fprintf(&b, "Tel. %s\n", s.Telefono)
				}
			}
		}
		r.Texto = strings.TrimSpace(b.String())
		// «¿Abren el domingo?»: primero el sí o el no.
		manana := diaAca(d.Ahora).AddDate(0, 0, 1)
		if fechas := respuestaDeFechas(texto, d.Ahora, ss); fechas != "" && preguntaPorFecha(texto) {
			// «¿Trabajan el 24 y el 31?»: cada día, con los cierres.
			r.Texto = fechas + "\n\n" + r.Texto
		} else if dia := respuestaDelDiaEn(texto, ss); dia != "" {
			r.Texto = dia + "\n\n" + r.Texto
		} else if dia := respuestaDeManana(texto, d.Ahora, ss); dia != "" && esFeriadoFijo(manana) && !cierranTodasEl(manana, ss) {
			// «¿Mañana abren?» la víspera de Navidad: decía «de lunes a
			// viernes abrimos de 8 a 16» (recorrido del bot, 1/1/2027).
			r.Texto = "Mañana, " + strings.TrimPrefix(fechaDicha(manana), "el ") + ", es feriado: los feriados cerramos.\n\n" + r.Texto
		} else if dia != "" && !cierranTodasEl(manana, ss) {
			// Mañana cerramos por un cierre cargado: lo dice el aviso del
			// cierre, no «de lunes a viernes abrimos de 8 a 16».
			r.Texto = dia + "\n\n" + r.Texto
		}
		// «¿Están abiertos?»: si ahora sí, hasta cuándo; si no, cuándo abre.
		if ya := respuestaDeAhora(texto, d.Ahora, ss); ya != "" {
			r.Texto = ya + "\n\n" + r.Texto
		}
		// Un cierre cargado (vacaciones, feriado) va antes que todo (00752).
		if !d.Ahora.IsZero() {
			if aviso := avisoDeCierre(d.Ahora, ss); aviso != "" {
				r.Texto = aviso + "\n\n" + r.Texto
			}
		}
	case asistente.Envios:
		costo := reCostoDelEnvio.MatchString(asistente.Corregir(asistente.Normalizar(texto)))
		if lugar := lugarDeEnvio(texto); lugar != "" {
			z := zonaDeEnvio(lugar, d.Envios)
			if z == "" && esBarrioDeMarDelPlata(lugar) {
				// «¿Cuánto el flete a Punta Mogotes?»: es Mar del Plata.
				z = zonaDeEnvio("mar del plata", d.Envios)
			}
			if z != "" {
				r.Texto = "Sí, entregamos en " + strings.Replace(strings.TrimPrefix(z, "• "), " — ", ". ", 1) + "."
				r.Texto = strings.Replace(r.Texto, "..", ".", 1)
				if costo {
					// Preguntó cuánto sale: se contesta, con el flete o con
					// que se cotiza. No se omite (Laura, 21/12/2026).
					r.Texto += " " + textoDelFlete(zonaPorRenglon(d.Zonas, z))
				}
				return r
			}
			if len(d.Envios) > 0 {
				// Un lugar que no está entre las zonas: lo dice una persona,
				// no la lista entera de las otras.
				r = derivar(r, d, texto)
				r.Motivo = "Pregunta si llegan a " + lugar + "."
				return r
			}
		}
		r.Texto = "Entregamos en Mar del Plata y la zona."
		if len(d.Envios) > 0 {
			renglones := append([]string(nil), d.Envios...)
			hayFijo, hayACotizar := false, len(d.Zonas) == 0
			for i, x := range renglones {
				z := zonaPorRenglon(d.Zonas, x)
				switch {
				case z != nil && z.conFlete() && costo:
					renglones[i] += " — " + pesos(z.Costo)
					hayFijo = true
				case z == nil || !z.conFlete():
					hayACotizar = true
				}
			}
			r.Texto += "\n\n" + strings.Join(renglones, "\n")
			if costo && hayACotizar {
				que := "El costo del envío depende de lo que lleves: te lo pasa una persona con el presupuesto."
				if hayFijo {
					que = "En las otras zonas, el costo depende de lo que lleves: te lo pasa una persona con el presupuesto."
				}
				r.Texto += "\n\n" + que
			}
		}
	case asistente.Pagos:
		r.Texto = textoPagos + notaDePago(texto)
	case asistente.Cortes:
		if (preguntaPrecio(texto) || reCuantoCobran.MatchString(asistente.Normalizar(texto))) && d.TarifaCorte != nil {
			// «¿Cuánto sale el corte?»: las tarifas de la regla única
			// (cortes.ArmarCompra), las mismas de la calculadora.
			t := d.TarifaCorte
			r.Texto = fmt.Sprintf("Cada pasada de sierra sale %s y el metro de tapacanto, %s. Se paga la placa (o la parte que alcance) más todas las pasadas y el canto.", pesos(t.Pasada), pesos(t.Canto))
			if t.PasadaProfesional > 0 && t.PasadaProfesional < t.Pasada {
				r.Texto += fmt.Sprintf(" Con cuenta profesional: %s la pasada y %s el metro de canto.", pesos(t.PasadaProfesional), pesos(t.CantoProfesional))
			}
			r.Texto += "\n\nArmá el corte acá y te da el total:\n" + sitio + "/corte"
			return r
		}
		r.Texto = "Sí, cortamos placas a medida en el aserradero. Pasame el despiece acá —por ejemplo «4 de 600x400 en melamina blanca con canto»— o armalo vos en " + sitio + "/corte"
		r.SinArchivo = true
	case asistente.ArmarCorte:
		dp := e.Despiece
		n := 0
		for _, p := range dp.Piezas {
			n += p.Cantidad
		}
		// «80 x 52 x 120 x 45»: no se sabe qué medida va con cuál (un audio
		// mal escuchado, charla en vivo del 21/12/2026). Se pregunta.
		if dp.Dudosa {
			r.Texto = "No me quedaron claras las medidas. ¿Me las pasás con la cantidad de cada una? Por ejemplo: «4 de 800x500 y 2 de 1200x450 en melamina blanca de 18»."
			r.Pregunta = true
			return r
		}
		// Una pieza más grande que la placa (banco, dur-44): el enlace
		// armaba un plano imposible. Se dice, y se ofrece una persona.
		if l, a, _ := piezaQueNoEntra(*dp); l > 0 {
			// Sin la medida de la placa: sale de una lista fija y no del
			// catálogo, y podía contradecir a la ficha (2750 contra 2600).
			r.Texto = fmt.Sprintf("Una pieza de %d x %d mm no entra en una placa entera%s. ¿La querés partida en dos, o de otra medida? Si preferís, escribí *persona* y lo ve alguien del aserradero.",
				l, a, enMaterial(dp.Material))
			return r
		}
		// Un corte de cientos de piezas lo arma una persona, como un pedido
		// de cientos de placas: puede ser un tipeo, y el plano no es para el
		// cortador del sitio.
		if n > topeUnidadesBot {
			r = derivar(r, d, texto)
			r.Motivo = fmt.Sprintf("Pidió un corte de %d piezas: pasa el tope del bot.", n)
			return r
		}
		material := ""
		if dp.Material != "" {
			material = " en " + dp.Material
			if dp.EspesorMm > 0 {
				material += fmt.Sprintf(" de %d mm", dp.EspesorMm)
			}
		}
		r.Texto = fmt.Sprintf("Te armé el corte: %d %s%s. Abrilo para ver cómo entra en la placa, elegí la sucursal y mandalo:\n%s%s",
			n, plural(n, "pieza", "piezas"), material, sitio, asistente.EnlaceDelDespiece(*dp))
		r.Cortar = dp
	case asistente.Cuenta:
		r.Texto = "Si trabajás del rubro —carpintería, construcción, arquitectura— pedí la cuenta profesional: lista propia, cuenta corriente y descuentos por cantidad.\n" + sitio + "/profesionales"
		if esMayorista(texto) && !reOficio.MatchString(asistente.Normalizar(texto)) {
			// Quien compra para revender (otra maderera, un corralón): la
			// cuenta mayorista es la misma puerta (moldava.mayorista.enlace).
			r.Texto = "Para comprar por mayor y revender, pedí la cuenta mayorista: lista propia y cuenta corriente. Moldava la enviamos a todo el país.\n" + sitio + "/profesionales"
		}
	case asistente.Moldava:
		r.Texto = "Moldava es nuestra línea propia: molduras y listonería en pino finger joint, sin nudos. Se venden por tira de 3,05 m (los contramarcos, también de 2,15 m) y hacemos envíos a todo el país.\n" + sitio + "/moldava"
	case asistente.Documentacion:
		r.Texto = "Las fichas técnicas y tablas de carga están acá:\n" + sitio + "/documentacion"
	case asistente.Eventos:
		r.Texto = "Las capacitaciones y charlas están en la agenda:\n" + sitio + "/eventos"
	case asistente.Factura:
		r.Texto = "Facturamos A o B según tu condición frente al IVA. Para la A, pasame acá tu CUIT y si sos responsable inscripto o monotributista, y lo dejo anotado para tu factura."
		// Pide el CUIT: si viene en la misma ráfaga, la pregunta sobra.
		r.Pregunta = true
		if reConsumidorFinal.MatchString(asistente.Normalizar(texto)) {
			// «Consumidor final nomás»: no se le pide el CUIT que no tiene.
			r.Texto = "Facturamos A o B según tu condición frente al IVA. Como consumidor final te corresponde la B y no hace falta CUIT."
		}
	case asistente.Devoluciones:
		r.Texto = "Los cambios y devoluciones se hacen en la sucursal donde compraste, con el comprobante. Las condiciones:\n" + sitio + "/cambios-y-devoluciones"
	case asistente.Calcular:
		r.Texto = "Te hago la cuenta: si son placas, pasame las piezas («4 de 600x400 en melamina») y te armo el corte. Para techos, pisos o decks, contame los metros y lo que querés usar."
		r.SinArchivo = true
	case asistente.Persona, asistente.Acopio:
		return derivar(r, d, texto)
	default: // buscar, stock, sin_idea
		// «ok», «dale», «👍», «ya transferí»: no es una consulta, es la charla
		// de un pedido o un pago. El bot no se mete; lo ve una persona.
		if esAcuse(texto) {
			return r
		}
		if e.Consulta == "" && e.Rubro == "" {
			if !quierePrecio {
				return r
			}
			if est.Consulta == "" {
				// «¿Cuánto sale?» sin decir qué: se pregunta una vez; la
				// segunda, una persona.
				r = noEntendio(r, est, d, texto)
				if !r.Derivar {
					r.Texto = "¿De qué producto? Decime el nombre y la medida —«fenólico de 18», «3 placas de melamina blanca»— y te armo el presupuesto."
				}
				return r
			}
			// «¿Y cuánto sale?» después de hablar del fenólico: es el fenólico.
			e = asistente.Entender(est.Consulta + " " + texto)
			e.Intencion = asistente.Buscar
		}
		// Se le preguntó de cuál: lo que contesta («la blanca de 18») se busca
		// junto con lo de antes («melamina»), lo nuevo primero: si no hay
		// nada con las dos, el catálogo suelta lo de antes y queda lo nuevo.
		// Pidió precio de varias cosas («3 fenólicos de 18 y 2 de melamina
		// blanca»): el presupuesto se arma con la primera, y lo demás lo suma
		// la persona que lo revisa (Ademas). Si la primera no sale sola (falta
		// la medida, no está), el pedido entero pasa a una persona, en vez de
		// preguntarle «¿de cuál?» y perder la mitad.
		var renglones []string
		if quierePrecio && !est.Eligiendo && est.Pendiente == nil {
			if rs := renglonesDelPedido(texto); rs != nil {
				if e1 := asistente.Entender(rs[0]); e1.Consulta != "" {
					renglones = rs
					texto = rs[0]
					e.Consulta, e.Medida, e.Cantidad, e.Rubro = e1.Consulta, e1.Medida, e1.Cantidad, e1.Rubro
				}
			}
		}
		todoAUnaPersona := func() RespuestaBot {
			r = derivar(r, d, strings.Join(renglones, ", "))
			r.Motivo = "Pidió presupuesto de: " + strings.Join(renglones, " · ") + "."
			return r
		}
		buscar := sinSucursales(e.Consulta)
		if est.Eligiendo && est.Consulta != "" && !strings.Contains(e.Consulta, est.Consulta) {
			buscar = strings.TrimSpace(e.Consulta + " " + est.Consulta)
		}
		// «Pasame precio de 5 placas» después del fenólico: es el fenólico.
		if esGenerica(buscar) && est.Consulta != "" {
			buscar = est.Consulta
		}
		if buscar == "" && e.Rubro == "" {
			return noEntendio(r, est, d, texto)
		}
		if !conBusqueda {
			r.Buscar, r.Rubro = buscar, e.Rubro
			return r
		}
		ps := filtrarPorEspesor(d.Productos, e.Medida.EspesorMm)
		if len(ps) == 0 {
			// Ninguno en esa medida: se muestran igual, como en el sitio.
			// Decir «no hay» teniendo el producto en otro espesor pierde la venta.
			ps = d.Productos
		}
		if len(ps) == 0 {
			if renglones != nil {
				return todoAUnaPersona()
			}
			return noEntendio(r, est, d, texto)
		}
		if falta := loQueFalta(d.Productos, buscar); falta != "" && todosAproximados(ps) {
			// Lo que nombró no está («tenés OSB de 15?» sin OSB cargado): se
			// dice, y lo del rubro va como otras opciones. Antes salían el
			// Fenólico y la Melamina bajo «Esto tenemos:», como si fueran lo
			// pedido (Fer, la prueba en vivo del 21/12/2026).
			if renglones != nil {
				return todoAUnaPersona()
			}
			r.Estado = EstadoBot{Consulta: e.Consulta}
			r.Texto = noLoTenemos(falta, e.Rubro, e.Medida.EspesorMm, ps, sitio, d.StockVisible, quierePrecio)
			return r
		}
		// Nada de lo que escribió nombra un producto y el catálogo trajo
		// algo parecido («hola ma ya sali para casa» traía Machimbre y
		// Deck): no se muestran productos al azar.
		if todosAproximados(ps) && e.Rubro == "" && !nombraProducto(buscar) {
			return noEntendio(r, est, d, texto)
		}
		r.Estado = EstadoBot{Consulta: e.Consulta, PidioPrecio: est.PidioPrecio}
		if quierePrecio {
			r.Estado.PidioPrecio = true
			if p := productoElegido(ps, buscar); p != nil {
				// Un producto: se arma el presupuesto y lo revisa una persona.
				cant, unidad := cantidadPedida(texto, e)
				r.Presupuestar = &Presupuestar{Slug: p.Slug, Medida: e.Medida, Cantidad: cant, Unidad: unidad, Texto: texto,
					Eleccion: texto, Fraccion: fraccionPedida(texto)}
				r.ConCorte = pideCortado(texto)
				for i, x := range renglones {
					if x = renglonLimpio(x); i > 0 && x != "" {
						r.Ademas = append(r.Ademas, x)
					}
				}
				return r
			}
			if renglones != nil {
				return todoAUnaPersona()
			}
			ps = rankearProductos(ps, buscar)
			r.Texto = listarProductos(ps, sitio, d.StockVisible) + "\n\n¿De cuál te paso el presupuesto? Decime el nombre y la medida."
			r.Estado.Eligiendo = true
			for i, p := range ps {
				if i == 4 {
					break
				}
				r.Estado.Opciones = append(r.Estado.Opciones, p.Slug)
			}
			return r
		}
		// Lo que más se parece a lo que escribió, primero y solo.
		ps = rankearProductos(ps, buscar)
		// «Tirantes de 2x4 de 3 metros»: la medida que dijo, y si el largo
		// no es el que hay, se dice cuál hay.
		nota := ""
		// Con varios productos («Tirante Pino» y «Tirante Saligna»), quedan
		// los que tienen la sección que dijo: el 2x4 es solo del pino
		// (charla en vivo, 21/12/2026: mostraba los dos y «dame 10» no
		// sabía cuál).
		if len(ps) > 1 {
			var con []ProductoBot
			for _, p := range ps {
				if tieneLaSeccionDicha(p, texto) {
					con = append(con, p)
				}
			}
			if len(con) > 0 {
				ps = con
			}
		}
		if len(ps) == 1 {
			var visto *Presupuestar
			ps[0], nota, visto = medidaDichaEnLaLista(ps[0], texto)
			// «¿Tenés MDF de 18?»: con el espesor queda una sola medida, y
			// también se la vio («dame 10», «precio de los dos»).
			if visto == nil && len(ps[0].Medidas) == 1 && e.Medida.EspesorMm > 0 {
				visto = &Presupuestar{Slug: ps[0].Slug, Eleccion: ps[0].Medidas[0], Medida: e.Medida, Texto: texto, Visto: true}
			}
			if visto != nil {
				r.Estado.Visto = visto
				if est.Visto != nil && (est.Visto.Slug != visto.Slug || est.Visto.Eleccion != visto.Eleccion) {
					r.Estado.VistoAntes = est.Visto
				}
			}
		}
		r.Texto = listarProductos(ps, sitio, d.StockVisible)
		if c := colorQueFalta(texto, ps); c != "" {
			// «¿Tienen melamina gris?»: se dice que gris no hay, antes que
			// mostrar las otras como si fueran lo pedido (recorrido del bot,
			// 1/1/2027).
			r.Texto = noLoTenemos(buscar, e.Rubro, e.Medida.EspesorMm, ps, sitio, d.StockVisible, false)
			r.Estado.Visto, r.Estado.VistoAntes = nil, nil
		}
		if nota != "" {
			r.Texto += "\n\n" + nota
		}
		r.Lista = true
		// «¿Venden bisagras y tornillos?»: lo que no está también se dice
		// (charla en vivo, 21/12/2026: mostraba la bisagra y nada más).
		for _, w := range palabrasQueFaltan(d.Productos, buscar) {
			// Solo lo que escribió: «compensado naval» se busca como
			// multilaminado, y «Multilaminado no lo tenemos» no lo dijo nadie.
			if !slices.Contains(strings.Fields(asistente.Normalizar(texto)), w) {
				continue
			}
			r.Texto += "\n\n*" + nombreBuscado(w) + "* no lo tenemos cargado ahora. Si lo necesitás, escribí *persona* y lo consulta alguien del mostrador."
		}
		if pideCortado(texto) {
			r.Texto += "\n\nPara cortarla, armá el corte acá y lo revisamos:\n" + sitio + "/corte"
		}
		return r
	}
	return r
}

// reColaDelRenglon es lo que va después de lo pedido: «. ¿cuánto me sale
// todo?», «, precio?».
var reColaDelRenglon = regexp.MustCompile(`\b(cuanto (?:me )?(?:sale|salen|cuesta|cuestan|seria|serian|es)(?: todo)?|me pasas (?:el )?precio|precio|presupuesto|por favor|gracias)\b.*$`)

// renglonLimpio es el renglón sin lo que sigue a lo pedido.
func renglonLimpio(x string) string {
	if i := strings.Index(x, ". "); i >= 0 {
		x = x[:i]
	}
	x = reColaDelRenglon.ReplaceAllString(x, "")
	return strings.Trim(x, " .,")
}

// conLoDemas completa la respuesta de un presupuesto armado con lo demás
// que pidió en el mismo mensaje: lo suma la persona que lo revisa.
func conLoDemas(r RespuestaBot) RespuestaBot {
	if len(r.Ademas) == 0 {
		return r
	}
	lo := strings.Join(r.Ademas, ", ")
	r.Texto += "\n\nLo otro que pediste (" + lo + ") lo suma al presupuesto la persona que lo revisa."
	r.Motivo = "También pidió: «" + lo + "»."
	return r
}

// todoElPedido es el pase a una persona del pedido de varias cosas cuando la
// primera no se pudo armar sola (le falta la medida, no tiene precio).
func todoElPedido(r RespuestaBot, d DatosBot) RespuestaBot {
	partes := append([]string{r.Presupuestar.Texto}, r.Ademas...)
	r = derivar(r, d, strings.Join(partes, ", "))
	r.Motivo = "Pidió presupuesto de: " + strings.Join(partes, " · ") + "."
	r.Presupuestar = nil
	return r
}

// medidaDePlaca es una placa de plaza (lib/cortes/tipos.ts, MEDIDAS_DE_PLACA).
type medidaDePlaca struct{ largo, ancho int }

var (
	placasGrandes = []medidaDePlaca{{2750, 1830}, {2600, 1830}}
	placasChicas  = []medidaDePlaca{{2440, 1220}}
	// Los tableros de madera también vienen de 3050 x 1220.
	placasDePlaza   = []medidaDePlaca{{2750, 1830}, {2600, 1830}, {2440, 1220}, {3050, 1220}}
	reDePlacaGrande = regexp.MustCompile(`\b(melamina|melaminas|mdf|enchapado|enchapados|aglomerado|aglomerados|fibrofacil)\b`)
	reDePlacaChica  = regexp.MustCompile(`\b(fenolico|fenolicos|osb|terciado|terciados|multilaminado)\b`)
)

// piezaQueNoEntra es la primera pieza que no entra en ninguna placa del
// material (en ninguna de plaza, si no lo dijo), y la placa más grande de
// las que podía ser. Si todas entran, largo 0.
func piezaQueNoEntra(dp asistente.Despiece) (int, int, medidaDePlaca) {
	placas := placasDePlaza
	switch m := asistente.Normalizar(dp.Material); {
	case reDePlacaGrande.MatchString(m):
		placas = placasGrandes
	case reDePlacaChica.MatchString(m):
		placas = placasChicas
	}
	for _, p := range dp.Piezas {
		entra := false
		for _, pl := range placas {
			if p.LargoMm <= pl.largo && p.AnchoMm <= pl.ancho {
				entra = true
			}
		}
		if !entra {
			return p.LargoMm, p.AnchoMm, placas[0]
		}
	}
	return 0, 0, medidaDePlaca{}
}

// enMaterial: « de melamina blanca», o nada.
func enMaterial(m string) string {
	if m == "" {
		return ""
	}
	return " de " + m
}

var reCuantoCobran = regexp.MustCompile(`\b(cuanto cobran|cuanto cobras|cuanto cuesta|cuanto sale|cuanto vale|que cuesta|tarifa|tarifas)\b`)

// pesos es un importe como lo escribe la gente: «$ 1.320», «$ 1.095,61».
func pesos(v float64) string { return "$ " + formato.Numero(v) }

var rePrecio = regexp.MustCompile(`\b(precio|precios|cuanto sale|cuanto salen|cuanto vale|cuanto valen|cuanto cuesta|cuanto cuestan|cuanto esta|cuanto estan|cuanto seria|cuanto serian|cuanto es|cuanto me sale|cuanto me salen|presupuesto|cotizacion|cotizame|valor|pasame (?:el )?precio|pasame (?:un )?presupuesto|quanto custa|quanto custam)\b`)

// reCantidad es «10 placas», «5 u», «3 tirantes», «1.000 placas»: un número
// seguido de una unidad. No lee el «18» de un espesor ni el «600» de una
// medida. El prefijo evita empezar en medio de un número: con «\b», en
// «1.000 placas» se leía el «000».
var reCantidad = regexp.MustCompile(`(?:^|[^\d.,/])(\d{1,3}(?:\.\d{3})+|\d{1,4})\s*(?:u|un|unid|unidades|placas?|tirantes?|tablas?|piezas?|rollos?|bolsas?|chapas?|barras?|listones?|varillas?|cajas?|latas?|tiras?)\b`)

// reRellenoDeCantidad son las palabras de «y si llevo 40 metros?», «cuánto
// me sale todo?», «son unos 4 más o menos»: lo que queda sacando la
// cantidad, la unidad y la pregunta del precio.
var reRellenoDeCantidad = regexp.MustCompile(`\b(y|si|no|llevo|llevaria|llevamos|quiero|queria|quisiera|necesito|necesitaria|serian|seria|son|sean|como|unos|unas|un|una|uno|mas|menos|o|aprox|aproximadamente|entonces|el|la|los|las|lo|de|del|en|a|por|x|me|te|que|cuanto|cuantos|cuantas|sale|salen|saldria|saldrian|cuesta|cuestan|vale|valen|es|esta|estan|precio|precios|total|todo|cada|ese|esa|eso|esos|esas|bueno|dale|ok|pasame|decime|mm|m2|m|mts|metros?|cuadrados?|lineales?|u|unidades|placas?|tiras?|piezas?|tirantes?|tablas?)\b`)

// soloCantidadOPrecio: el texto dice cuánto lleva o pregunta cuánto sale, y
// nada más («y si llevo 40 metros?», «cuánto sale?», «son 4»). Sin producto
// ni medida: con un «¿en qué medida?» esperando, es el mismo pedido.
func soloCantidadOPrecio(texto string) bool {
	t := asistente.Corregir(asistente.Normalizar(texto))
	e := asistente.Entender(t)
	if e.Rubro != "" || e.Medida.LargoMm != 0 {
		return false
	}
	c, u := cantidadPedida(texto, e)
	if u == "" && !preguntaPrecio(texto) {
		return false
	}
	// «y si llevo 4?»: el motor lee el 4 como espesor; es la cantidad.
	if e.Medida.EspesorMm != 0 && (u == "" || float64(e.Medida.EspesorMm) != c) {
		return false
	}
	resto := reRellenoDeCantidad.ReplaceAllString(t, " ")
	resto = strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' || r == '.' || r == ',' || r == '?' || r == '!' || r == '¿' || r == '¡' {
			return ' '
		}
		return r
	}, resto)
	return strings.TrimSpace(resto) == ""
}

// cantidadDicha es la cantidad como la dijo: «40 m», «6 m²», «4».
func cantidadDicha(c float64, u string) string {
	n := formato.Decimal(c, 2)
	switch u {
	case "m":
		return n + " m"
	case "m2":
		return n + " m²"
	}
	return n
}

// nombraAlgo: el texto trae un producto o un rubro, no solo una medida. Con
// un presupuesto esperando la medida, «de 18» la completa y «mejor pasame
// precio de mdf de 18» es otro pedido.
func nombraAlgo(texto string) bool {
	e := asistente.Entender(texto)
	// Sin letras no nombra nada: «el de 1/2» es una medida.
	resto := reConectoresBot.ReplaceAllString(e.Consulta, "")
	return e.Rubro != "" || strings.IndexFunc(resto, func(r rune) bool { return r >= 'a' && r <= 'z' }) >= 0
}

// Los m² y los metros también: «de 18, 6 m2» completa la medida con la
// cantidad, no pide otra cosa.
var reConectoresBot = regexp.MustCompile(`\b(la|el|las|los|y|en|de|con|esa|ese|esas|esos|medida|espesor|grosor|mm|m2|m|metros?|cuadrados?|pulgadas?|pulg|largo|ancho|grande|chica|chico)\b`)

// esAcuse: lo que se dice en la charla de un pedido o un pago y no es una
// consulta: «dale», «listo», «ya transferí», «te mando el comprobante».
var (
	// Solas, son todo el mensaje: «si tienen mdf?» no es un acuse.
	reAcuseCorto = regexp.MustCompile(`^(ok|oka|okey|okis|oki|okas|okk|dale|listo|joya|genial|perfecto|bueno|buenisimo|barbaro|si|no|claro|de una|vale|entendido|ahi va|ya esta|re bien|todo bien|de nada|saludos|abrazo|abrazos|ja(ja)+|je(je)+|genio|genia|crack|capo|capa|idolo|idola|groso|grosa|maestro|master|sos un genio|sos un crack|un genio|un crack|mil gracias|muchas gracias|gracias)( (gracias|muchas gracias|mil gracias|che|genial|perfecto|dale|genio|genia|crack|capo|idolo|groso|maestro|saludos|abrazo|abrazos|ja(ja)+))*$`)
	// En cualquier parte: la charla de un pago o un envío.
	reAcusePago = regexp.MustCompile(`\b(transferi|transferencia hecha|comprobante|ya pague|pague|deposite|te mande|te mando|aguardo|quedo atento|cuando llega|cuando me llega|cuando sale)\b`)
)

func esAcuse(texto string) bool {
	t := strings.Trim(asistente.Corregir(asistente.Normalizar(texto)), " .,")
	return reAcuseCorto.MatchString(t) || reAcusePago.MatchString(t)
}

// reAutorespuesta son las respuestas automáticas de WhatsApp Business y de
// los contestadores: lo que manda una máquina, no una persona.
var reAutorespuesta = regexp.MustCompile(`\b(mensaje automatico|respuesta automatica|auto ?respuesta|te responderemos|le responderemos|responderemos a la brevedad|respondemos a la brevedad|nos comunicaremos|en breve (te|le|nos)|a la brevedad posible|fuera (del|de nuestro) horario|no (estoy|estamos) disponibles?|gracias por (comunicarte|comunicarse|contactarte|contactarnos|escribirnos|tu mensaje|su mensaje)|este numero (ya )?no|no recibe mensajes)\b`)

func esAutorespuesta(texto string) bool {
	return reAutorespuesta.MatchString(asistente.Normalizar(texto))
}

var reNumeroSolo = regexp.MustCompile(`^(\d{1,2})\s*(mm)?$`)

// medidaSuelta lee la medida de una respuesta corta: «18», «de 18», «18mm»,
// «1830x2600».
func medidaSuelta(texto string) asistente.Medida {
	t := asistente.Normalizar(texto)
	if g := reNumeroSolo.FindStringSubmatch(t); g != nil {
		var n int
		fmt.Sscan(g[1], &n)
		if n >= 3 && n <= 50 {
			return asistente.Medida{EspesorMm: n}
		}
	}
	return asistente.Entender(t).Medida
}

// cantidadPedida es cuánto piden y en qué: los metros o los m² si los
// dijeron («m» o «m2»), si no las unidades («u»), y si no una (sin unidad).
// Las unidades dichas se separan del uno por defecto porque «10 tirantes» de
// algo que se vende por metro no son 10 metros. Las medidas se borran antes:
// el «1.830» de «1.830x2.600» no es una cantidad.
var reUnaYMedia = regexp.MustCompile(`\buna\s+(?:placa\s+)?y\s+media\b`)

func cantidadPedida(texto string, e asistente.Entendido) (float64, string) {
	if e.Cantidad != nil && e.Cantidad.Valor > 0 {
		return e.Cantidad.Valor, e.Cantidad.Unidad
	}
	t := asistente.SinMedidas(asistente.Normalizar(texto))
	// «Una placa y media»: una entera (la media la suma el carrito, como en
	// «3 placas y media»). Sin esto no había cantidad y salía la lista.
	if reUnaYMedia.MatchString(t) {
		return 1, "u"
	}
	if g := reCantidad.FindStringSubmatch(t); g != nil {
		if n := asistente.Numero(g[1]); n > 0 {
			return n, "u"
		}
	}
	// «Necesito como 10», al final: la cantidad sin decir de qué.
	if g := reCantidadAlFinal.FindStringSubmatch(t); g != nil {
		if n := asistente.Numero(g[1]); n > 0 {
			return n, "u"
		}
	}
	// «20 contramarcos», «6 bisagras»: el número delante del producto que
	// nombró es la cantidad, aunque no sea una unidad de la lista.
	for _, g := range reNumeroYPalabra.FindAllStringSubmatch(t, -1) {
		for _, w := range strings.Fields(e.Consulta) {
			// En plural: «6 montantes»; «fenólico 18 decime» no son 18.
			if len(w) > 3 && strings.HasSuffix(g[2], "s") && (mismaPalabra(g[2], w) || strings.HasPrefix(g[2], w)) {
				// Uno solo no se dice: «precio 1 fenólico» es el de una, como
				// si no hubiera dicho nada.
				if n := asistente.Numero(g[1]); n > 1 {
					return n, "u"
				}
			}
		}
	}
	// «quiero 2 de fenólico de 18», «dame 3 del MDF»: el número y «de» el
	// producto que nombró (revisión del carrito, 22/12/2026: sin «placas»
	// no se tomaba la cantidad y el carrito no se armaba).
	for _, g := range reNumeroDeProducto.FindAllStringSubmatch(t, -1) {
		for _, w := range strings.Fields(e.Consulta) {
			if len(w) > 2 && (mismaPalabra(g[2], w) || strings.HasPrefix(g[2], w)) {
				if n := asistente.Numero(g[1]); n > 0 {
					return n, "u"
				}
			}
		}
	}
	return 1, ""
}

// reNumeroDeProducto: «2 de fenólico», «3 del mdf», «10 de los tirantes».
var reNumeroDeProducto = regexp.MustCompile(`(?:^|[^\d.,/x])(\d{1,3})\s+(?:de|del)\s+(?:(?:la|las|el|los)\s+)?([a-z]{3,})`)

// reCantidadAlFinal: «necesito como 10», «serían 5», «llevo unas 20».
var reCantidadAlFinal = regexp.MustCompile(`\b(?:necesito|quiero|llevo|llevaria|serian|son|como|unas|unos)\s+(?:como\s+|unas\s+|unos\s+)?(\d{1,4})\s*[.!?]*$`)

// reNumeroYPalabra: un número y la palabra que sigue.
var reNumeroYPalabra = regexp.MustCompile(`(?:^|[^\d.,/])(\d{1,4})\s+([a-z]{4,})`)

// pideCantidad: dijo cuánto quiere («3 placas», «50 m2», «20 contramarcos»).
// Con la cantidad dicha es un pedido, aunque no pregunte el precio.
func pideCantidad(texto string, e asistente.Entendido) bool {
	_, u := cantidadPedida(texto, e)
	return u != ""
}

// Los topes de lo que el bot presupuesta solo. Ningún pedido real por
// WhatsApp pasa de esto, y si alguno pasa lo tiene que ver una persona: un
// tipeo («2000 placas» por «20») no puede salir como presupuesto.
const (
	topeUnidadesBot = 200
	topeMetrosBot   = 2000
)

// cantidadCotizada es lo que va al presupuesto, en la unidad de venta.
type cantidadCotizada struct {
	Cantidad float64
	// Unidad es la de la línea: la del producto, o metro_cuadrado para la
	// placa que se vende por m².
	Unidad string
	// Convertida: pidieron m² y se vende por placa. Pedido es lo que dijeron
	// («6 m²») y Cubre los m² de las placas enteras: lo que se paga.
	Convertida bool
	// PlacasAM2: pidieron placas de una que se vende por m²; Pedido es
	// «10 placas» y Cantidad, los m² que suman.
	PlacasAM2 bool
	// EnTiras: pidieron metros de algo que se vende por tira; Cubre son los
	// metros de las tiras enteras.
	EnTiras bool
	Pedido  string
	Cubre   float64
}

// porQueNoSeCotiza es la razón tipada de cantidadEnUnidadDeVenta: el aviso
// de la derivación dice lo que pasó, no lo que suele pasar. Con un solo
// false, «1.000 m² de melamina» (211 placas, pasa el tope) salía como
// «la placa no tiene medida cargada» y quien atendía buscaba un error en una
// ficha que estaba bien.
type porQueNoSeCotiza int

const (
	seCotiza porQueNoSeCotiza = iota
	sinMedidaCargada
	unidadQueNoSePasa
	pasaElTope
)

// unidadDeLineaBot es unidadDeLinea (lib/ventas/forma-de-venta.ts).
func unidadDeLineaBot(f FichaBot) string {
	if f.PorM2 && f.Unidad == "placa" {
		return "metro_cuadrado"
	}
	return f.Unidad
}

// cantidadEnUnidadDeVenta pasa lo que pidieron a la unidad en que se vende el
// producto. Los m² de un producto por m² y los metros de uno por metro van
// igual; los m² de una placa se cuentan en placas enteras (es una cantidad de
// placas, no plata: se redondea para arriba) y las placas de una placa por
// m² se pasan a m² con su área. Cualquier otra combinación —metros de una
// placa, m² de algo que se vende por unidad, una placa sin medida, piezas de
// algo que se vende por metro— no se cotiza y lo resuelve una persona:
// cotizar «12 metros de melamina» como 12 placas, o «10 tirantes» como 10
// metros, es lo que pasaba antes. Con un tope pasado, la cantidad igual
// vuelve, para que el aviso diga cuánto era.
func cantidadEnUnidadDeVenta(cant float64, unidadDicha string, f FichaBot, v VarianteBot) (cantidadCotizada, porQueNoSeCotiza) {
	linea := unidadDeLineaBot(f)
	c := cantidadCotizada{Unidad: linea}
	if cant <= 0 {
		return c, unidadQueNoSePasa
	}
	area := 0.0
	if v.LargoMm > 0 && v.AnchoMm > 0 {
		area = float64(v.LargoMm) * float64(v.AnchoMm) / 1e6
	}
	porMetro := linea == "metro_cuadrado" || linea == "metro_lineal"
	switch {
	case unidadDicha == "m" && linea == "tira" && v.LargoMm > 0:
		// Moldava se vende por tira (00482): «12 metros de contramarco» son
		// las tiras enteras que los cubren.
		largo := float64(v.LargoMm) / 1000
		c.Cantidad = math.Ceil(cant/largo - 1e-9)
		c.EnTiras = true
		c.Pedido = formato.Decimal(cant, 2) + " m"
		c.Cubre = c.Cantidad * largo
	case unidadDicha == "":
		// No dijo cuánto (o un pendiente de antes): una, en la unidad de venta.
		c.Cantidad = cant
	case unidadDicha == "u" && linea == "metro_cuadrado" && f.Unidad == "placa":
		if area == 0 {
			return c, sinMedidaCargada
		}
		// Los m² a dos decimales: es lo que se imprime en el presupuesto.
		c.Cantidad = jsmath.Round(float64(cant*area)*100) / 100
		c.PlacasAM2 = true
		c.Pedido = formato.Decimal(cant, 2) + " " + plural(int(cant), "placa", "placas")
	case unidadDicha == "u" && porMetro:
		return c, unidadQueNoSePasa
	case unidadDicha == "u":
		c.Cantidad = cant
	case unidadDicha == "m2" && linea == "metro_cuadrado", unidadDicha == "m" && linea == "metro_lineal":
		c.Cantidad = cant
	case unidadDicha == "m2" && linea == "placa":
		if area == 0 {
			return c, sinMedidaCargada
		}
		// El épsilon: que 9,516 m² pedidos en placas de 4,758 no den 3.
		c.Cantidad = math.Ceil(cant/area - 1e-9)
		c.Convertida = true
		c.Pedido = formato.Decimal(cant, 2) + " m²"
		c.Cubre = c.Cantidad * area
	default:
		return c, unidadQueNoSePasa
	}
	tope := float64(topeUnidadesBot)
	if porMetro {
		tope = topeMetrosBot
	}
	if c.Cantidad > tope {
		return c, pasaElTope
	}
	return c, seCotiza
}

// preguntaPrecio con los tipeos corregidos: «presio de la melamina».
func preguntaPrecio(texto string) bool {
	return rePrecio.MatchString(asistente.Corregir(asistente.Normalizar(texto)))
}

func noEntendio(r RespuestaBot, est EstadoBot, d DatosBot, texto string) RespuestaBot {
	if est.Fallos >= 1 || d.Ahorro {
		return derivar(r, d, texto)
	}
	r.NoEntendio = true
	r.Estado = EstadoBot{Fallos: est.Fallos + 1, Consulta: est.Consulta}
	r.Texto = "No lo encontré. Probá con el nombre del producto y la medida —«fenólico de 18», «machimbre de pino»— o escribí *persona* y te paso con el mostrador."
	if fuera := fueraDelRubro(texto); fuera != "" {
		// «¿Venden cemento?»: no es que no lo encontró, es que no es de una
		// maderera (Lucho, la prueba en vivo del 21/12/2026). Cuenta como el
		// «no lo encontré»: la segunda vez, una persona.
		r.Texto = "Somos una maderera: no vendemos " + fuera + ". Lo nuestro son placas, maderas, molduras, herrajes y cortes a medida. Si buscás otra cosa, escribí *persona* y te paso con el mostrador."
	}
	return r
}

// reFueraDelRubro es lo que una maderera no vende: el corralón (cemento,
// arena, hierro, ladrillos), la pinturería, la sanitaria y las herramientas
// eléctricas. Se mira solo cuando el catálogo no trajo nada: si la clienta
// carga algo de esto, gana el catálogo.
var reFueraDelRubro = regexp.MustCompile(`\b(cemento|cementos|arena|cal|piedra|piedras|canto rodado|ladrillos?|bloques? de cemento|hierros?|malla sima|mallas? de hierro|ceramicos?|ceramicas?|porcelanatos?|azulejos?|sanitarios?|inodoros?|griferias?|cables?|pinturas?|latex|amoladoras?|taladros?|herramientas electricas)\b`)

// fueraDelRubro son las cosas que nombró y una maderera no vende («cemento
// ni arena»), o vacío.
func fueraDelRubro(texto string) string {
	var cosas []string
	for _, c := range reFueraDelRubro.FindAllString(asistente.Corregir(asistente.Normalizar(texto)), -1) {
		if !slices.Contains(cosas, c) {
			cosas = append(cosas, c)
		}
	}
	return strings.Join(cosas, " ni ")
}

func derivar(r RespuestaBot, d DatosBot, texto string) RespuestaBot {
	cuando := ""
	if !d.Ahora.IsZero() {
		if p := proximaAperturaEn(d.Ahora, d.sucursales()); p != "" {
			cuando = " Ahora estamos cerrados: te contestan " + p + "."
		}
	}
	r.Derivar = true
	if d.NumeroHumano == "" {
		r.Texto = "Te va a contestar una persona del mostrador por acá, en el horario de atención." + cuando
		if r.AlDerivar != "" {
			r.Texto = r.AlDerivar + " Te contesta por acá, en el horario de atención." + cuando
		}
		return r
	}
	enlace := d.EnlaceHumano
	if enlace == "" {
		enlace = enlaceHumano(d.NumeroHumano, texto)
	}
	if r.AlDerivar != "" {
		// «Te paso con una persona, que te aplica el descuento…»: ya dijo con
		// quién sigue; falta dónde.
		r.Texto = r.AlDerivar + cuando + " Escribile acá:\n" + enlace
		return r
	}
	// El enlace siempre al final: es lo que se toca. Antes, por qué pasa
	// (charla en vivo, 21/12/2026: «nunca dice que lo pasa ni por qué»).
	r.Texto = strings.TrimSpace(porQuePasa(r.Motivo)+cuando+" "+pieDerivar) + "\n" + enlace
	return r
}

// porQuePasa es la frase corta de por qué sigue una persona, según el
// motivo; vacía si pidió una persona (ya lo sabe) o no hay motivo.
func porQuePasa(motivo string) string {
	m := strings.ToLower(motivo)
	switch {
	case m == "":
		return ""
	case strings.Contains(m, "reclamo"):
		return "Lamento lo que pasó: esto lo tiene que ver alguien del mostrador."
	case strings.Contains(m, "cambio en su pedido"):
		return "El cambio en tu pedido lo hace alguien del mostrador."
	case strings.Contains(m, "repetir un pedido"):
		return "Tus compras anteriores las busca alguien del mostrador para armarte el mismo pedido."
	case strings.Contains(m, "su pedido"):
		return "El estado de tu pedido lo busca alguien del mostrador."
	case strings.Contains(m, "cancelar"):
		return "Cancelar un pedido lo hace alguien del mostrador."
	case strings.Contains(m, "factura"):
		return "La factura la corrige alguien del mostrador."
	case strings.Contains(m, "su cuenta"):
		return "Lo de tu cuenta lo ve alguien del mostrador."
	case strings.Contains(m, "cbu"):
		return "Los datos para transferir te los pasa alguien del mostrador."
	case strings.Contains(m, "descuento") || strings.Contains(m, "mejor precio"):
		return "Un precio especial lo ve alguien del mostrador."
	case strings.Contains(m, "tope"):
		return "Un pedido así de grande lo arma alguien del mostrador."
	case strings.Contains(m, "llegan a"):
		return "Si llegamos hasta ahí te lo confirma alguien del mostrador."
	case strings.Contains(m, "presupuesto de"):
		return "El presupuesto de todo junto lo arma alguien del mostrador."
	}
	return "Eso lo ve alguien del mostrador."
}

// abierto, proximaApertura y aperturaSiguiente son las de horario.go con el
// horario de siempre de las dos sucursales (lunes a viernes de 8 a 16 y
// sábados de 8 a 12). El bot usa las de horario.go con lo editado.
func abierto(t time.Time) bool                       { return abiertoEn(t, Sucursales) }
func proximaApertura(t time.Time) string             { return proximaAperturaEn(t, Sucursales) }
func aperturaSiguiente(t time.Time) (time.Time, int) { return aperturaSiguienteEn(t, Sucursales) }

// enlaceHumano es el wa.me al número humano con la consulta ya escrita, así el
// cliente no tiene que contar todo de nuevo.
func enlaceHumano(numero, texto string) string {
	// Recortado: el texto va entero en la URL, y un mensaje largo pasaría el
	// límite de 4096 de Meta y la respuesta no saldría.
	msg := "Hola, vengo del WhatsApp automático. " + cortarJS(strings.TrimSpace(texto), 400)
	return enlaceConTexto(numero, msg)
}

// enlaceConTexto es el wa.me con el mensaje escrito.
func enlaceConTexto(numero, msg string) string {
	return "https://wa.me/" + numero + "?text=" + url.QueryEscape(msg)
}

func filtrarPorEspesor(ps []ProductoBot, mm int) []ProductoBot {
	if mm == 0 {
		return ps
	}
	re := regexp.MustCompile(fmt.Sprintf(`(^|[^\d])%d\s*mm`, mm))
	// «corredera de 50» es la de 50 cm: el número se dijo sin unidad y la
	// medida está en centímetros. Sin esto se mostraban todas y el stock
	// salía de la de 45 (mes 23).
	reCm := regexp.MustCompile(fmt.Sprintf(`(^|[^\d])%d\s*cm\b`, mm))
	var quedan []ProductoBot
	for _, p := range ps {
		var ms []string
		for _, m := range p.Medidas {
			if re.MatchString(m) {
				ms = append(ms, m)
			}
		}
		if len(ms) == 0 {
			for _, m := range p.Medidas {
				if reCm.MatchString(m) {
					ms = append(ms, m)
				}
			}
		}
		if len(ms) > 0 {
			p.Medidas = ms
			quedan = append(quedan, p)
		}
	}
	return quedan
}

// todosAproximados: ninguno vino por todo lo que se buscó.
func todosAproximados(ps []ProductoBot) bool {
	for _, p := range ps {
		if !p.Aproximado {
			return false
		}
	}
	return len(ps) > 0
}

// loQueFalta es lo que nombró y no está en ninguno de los productos que
// vinieron: «osb» de «placas osb» sin OSB cargado. Cuenta solo una palabra
// de producto (asistente.EsPalabraDeProducto): «mueble» de «placas para un
// mueble» no es algo que falte. Devuelve lo buscado desde esa palabra
// («chapa sinusoidal»), o vacío.
//
// Si alguna palabra de producto sí está («melamina blanca y 6 bisagras»
// trae la melamina), no falta nada: es un pedido de varias cosas, que sigue
// su camino.
func loQueFalta(ps []ProductoBot, consulta string) string {
	palabras := strings.Fields(asistente.Normalizar(consulta))
	desde := -1
	for i, w := range palabras {
		if !asistente.EsPalabraDeProducto(w) {
			continue
		}
		esta := false
		for _, p := range ps {
			for _, x := range strings.Fields(asistente.Normalizar(p.Nombre)) {
				if mismaPalabra(x, w) {
					esta = true
				}
			}
		}
		if esta {
			return ""
		}
		if desde < 0 {
			desde = i
		}
	}
	if desde < 0 {
		return ""
	}
	// Hasta la palabra de otro rubro: «barniz deck» es el barniz (para el
	// deck), «tornillos melamina» son los tornillos.
	hasta := len(palabras)
	for k := desde + 1; k < len(palabras); k++ {
		if asistente.EsPalabraDeRubro(palabras[k]) {
			hasta = k
			break
		}
	}
	return strings.Join(palabras[desde:hasta], " ")
}

var (
	// rePulgadasDichas: «2x4», «1 x 2», «3x6»: la sección en pulgadas.
	rePulgadasDichas = regexp.MustCompile(`\b(\d)\s*x\s*(\d{1,2})\b`)
	// reLargoDicho: «de 3 metros», «de 3,60 m».
	reLargoDicho = regexp.MustCompile(`\bde (\d+(?:[.,]\d{1,2})?)\s*(?:m|mts|metros?)\b`)
	// reLargoDeEtiqueta: «— 3,05 m», «x 3.60m».
	reLargoDeEtiqueta = regexp.MustCompile(`(\d+(?:[.,]\d{1,2})?)\s*m\b`)
	// reCantidadSuelta: «dame 10», «mandame 4», «quiero 6 de esos».
	reCantidadSuelta = regexp.MustCompile(`^(?:(?:y|dale|bueno|ok|entonces)\s+)*(?:dame|damelos|mandame|poneme|anotame|separame|quiero|necesito|llevo|me llevo|traeme|haceme|preparame)\s+(\d{1,4})(?:\s+(?:unidades|u|de esos|de esas|de ese|de esa|placas|tirantes|tiras|piezas))?(?:\s+(?:por favor|nomas))?$`)
)

// cantidadSuelta es el número de «dame 10», o 0.
func cantidadSuelta(texto string) float64 {
	t := strings.Trim(asistente.Corregir(asistente.Normalizar(texto)), " .,!?")
	if g := reCantidadSuelta.FindStringSubmatch(t); g != nil {
		return asistente.Numero(g[1])
	}
	return 0
}

// medidaDichaEnLaLista deja en la lista solo las medidas de la sección que
// nombró («2x4»), con una nota si el largo que dijo no es el que hay. Si
// queda una sola, es lo que se le mostró (Visto) para el «dame 10».
func medidaDichaEnLaLista(p ProductoBot, texto string) (ProductoBot, string, *Presupuestar) {
	t := asistente.Corregir(asistente.Normalizar(texto))
	g := rePulgadasDichas.FindStringSubmatch(t)
	if g == nil {
		return p, "", nil
	}
	seccion := regexp.MustCompile(`\b` + g[1] + ` x ` + g[2] + `\b`)
	var quedan []string
	for _, m := range p.Medidas {
		if seccion.MatchString(asistente.Normalizar(m)) {
			quedan = append(quedan, m)
		}
	}
	if len(quedan) == 0 {
		return p, "", nil
	}
	p.Medidas = quedan
	nota := ""
	if l := reLargoDicho.FindStringSubmatch(t); l != nil && len(quedan) == 1 {
		if e := reLargoDeEtiqueta.FindStringSubmatch(quedan[0]); e != nil && asistente.Numero(l[1]) != asistente.Numero(e[1]) {
			nota = fmt.Sprintf("De %s m no hay: el de %s viene de %s m.", strings.ReplaceAll(l[1], ".", ","), g[1]+"x"+g[2], strings.ReplaceAll(e[1], ".", ","))
		}
	}
	var visto *Presupuestar
	if len(quedan) == 1 {
		visto = &Presupuestar{Slug: p.Slug, Eleccion: quedan[0], Texto: texto, Visto: true}
	}
	return p, nota, visto
}

// tieneLaSeccionDicha: el producto tiene alguna medida con la sección en
// pulgadas que nombró el texto («2x4»). Sin sección dicha, no filtra.
func tieneLaSeccionDicha(p ProductoBot, texto string) bool {
	g := rePulgadasDichas.FindStringSubmatch(asistente.Corregir(asistente.Normalizar(texto)))
	if g == nil {
		return true
	}
	seccion := regexp.MustCompile(`\b` + g[1] + ` x ` + g[2] + `\b`)
	for _, m := range p.Medidas {
		if seccion.MatchString(asistente.Normalizar(m)) {
			return true
		}
	}
	return false
}

// nombraProducto: alguna palabra es de un producto o de un rubro.
func nombraProducto(consulta string) bool {
	for _, w := range strings.Fields(asistente.Normalizar(consulta)) {
		if asistente.EsPalabraDeProducto(w) || asistente.EsPalabraDeRubro(w) {
			return true
		}
	}
	return false
}

// palabrasQueFaltan son las palabras de producto que nombró y no están en
// ninguno de los productos que vinieron («tornillos» de «bisagras y
// tornillos»).
func palabrasQueFaltan(ps []ProductoBot, consulta string) []string {
	var out []string
	for _, w := range strings.Fields(asistente.Normalizar(consulta)) {
		if !asistente.EsPalabraDeProducto(w) || slices.Contains(out, w) {
			continue
		}
		esta := false
		for _, p := range ps {
			for _, x := range strings.Fields(asistente.Normalizar(p.Nombre)) {
				if mismaPalabra(x, w) {
					esta = true
				}
			}
		}
		if !esta {
			out = append(out, w)
		}
	}
	return out
}

// nombreBuscado es lo que se nombró, como se escribe: «OSB», «Chapa
// sinusoidal».
func nombreBuscado(buscar string) string {
	f := strings.Fields(reGenerico.ReplaceAllString(buscar, " "))
	if len(f) == 0 {
		return ""
	}
	if len(f) == 1 && len([]rune(f[0])) <= 4 {
		return strings.ToUpper(f[0])
	}
	n := strings.Join(f, " ")
	return strings.ToUpper(n[:1]) + n[1:]
}

// noLoTenemos es la respuesta a un producto que no está en el catálogo: que
// no está, que lo puede consultar una persona, y lo del mismo rubro como
// otras opciones (no a un pedido de precio: lo pidió de lo que no hay). El
// primer párrafo es siempre el mismo, así «tenés OSB de 15?» / «cuánto
// sale» en la misma ráfaga dan una sola respuesta.
func noLoTenemos(buscar, rubro string, espesor int, ps []ProductoBot, sitio string, stock, quierePrecio bool) string {
	nombre := nombreBuscado(buscar)
	t := "*" + nombre + "* no lo tenemos cargado ahora. Si lo necesitás, escribí *persona* y lo consulta alguien del mostrador."
	if nombre == "" {
		t = "Eso no lo tenemos cargado ahora. Si lo necesitás, escribí *persona* y lo consulta alguien del mostrador."
	}
	if quierePrecio {
		return t
	}
	otras := "Otras opciones"
	if rubro == "placas" {
		otras = "Otras placas"
	}
	if espesor > 0 && len(filtrarPorEspesor(ps, espesor)) > 0 {
		otras += fmt.Sprintf(" de %d mm", espesor)
	}
	if len(ps) > 3 {
		ps = ps[:3]
	}
	lista := strings.TrimPrefix(listarProductos(ps, sitio, stock), "Esto tenemos:")
	return t + "\n\n" + otras + " que sí tenemos:" + lista
}

func listarProductos(ps []ProductoBot, sitio string, stock bool) string {
	if len(ps) > 4 {
		ps = ps[:4]
	}
	var b strings.Builder
	b.WriteString("Esto tenemos:\n")
	for _, p := range ps {
		fmt.Fprintf(&b, "\n*%s*", p.Nombre)
		if len(p.Medidas) > 0 {
			ms := p.Medidas
			if len(ms) > 3 {
				ms = append(ms[:3:3], fmt.Sprintf("y %d más", len(p.Medidas)-3))
			}
			// Una medida con partes («2,90 m · 140 mm · Gris»): una por
			// renglón, que pegadas con « · » no se sabe dónde termina cada
			// una (tercera charla en vivo, el Deck PVC).
			sep := " · "
			for _, m := range ms {
				if strings.Contains(m, "·") {
					sep = "\n"
				}
			}
			b.WriteString("\n" + strings.Join(ms, sep))
		}
		if stock {
			if d := dondeHay(conStockDeLasMedidas(p)); d != "" {
				b.WriteString("\nHay en " + d)
			} else {
				b.WriteString("\nSin stock ahora")
			}
		}
		b.WriteString("\n" + sitio + "/catalogo/" + p.Slug + "\n")
	}
	return strings.TrimSpace(b.String())
}

// conStockDeLasMedidas deja en ConStock solo las sucursales que tienen
// alguna de las medidas que se muestran (las del espesor pedido), en el
// orden de branches. Sin el detalle por medida, queda como vino.
func conStockDeLasMedidas(p ProductoBot) ProductoBot {
	if p.StockPorMedida == nil {
		return p
	}
	hay := map[string]bool{}
	for _, m := range p.Medidas {
		for _, x := range p.StockPorMedida[m] {
			hay[x] = true
		}
	}
	var quedan []string
	for _, x := range p.ConStock {
		if hay[x] {
			quedan = append(quedan, x)
		}
	}
	p.ConStock = quedan
	return p
}

// dondeHay es «las dos sucursales», «todas las sucursales» o las que tienen,
// con el artículo de cada una («el Aserradero»).
func dondeHay(p ProductoBot) string {
	n := len(p.ConStock)
	switch {
	case n == 0:
		return ""
	case n == p.Sucursales && n == 2:
		return "las dos sucursales"
	case n == p.Sucursales && n > 2:
		return "todas las sucursales"
	}
	nombres := make([]string, n)
	for i, x := range p.ConStock {
		nombres[i] = conArticulo(x)
	}
	if n == 1 {
		return nombres[0]
	}
	return strings.Join(nombres[:n-1], ", ") + " y " + nombres[n-1]
}

// articuloMayuscula es conArticulo al principio de la frase.
func articuloMayuscula(nombre string) string {
	a := conArticulo(nombre)
	return strings.ToUpper(a[:1]) + a[1:]
}

// conArticulo: «el Aserradero» se dice con artículo; Casa Central, no.
func conArticulo(nombre string) string {
	if strings.EqualFold(nombre, "Aserradero") {
		return "el " + nombre
	}
	return nombre
}

func plural(n int, uno, varios string) string {
	if n == 1 {
		return uno
	}
	return varios
}

// Turno es lo que se contesta a una ráfaga de mensajes: las partes van en un
// solo mensaje, que es lo que Meta cobra.
type Turno struct {
	Partes  []string
	Derivar bool
	Estado  EstadoBot
}

// JuntarRespuestas arma una sola respuesta para varios mensajes seguidos
// («hola» / «tenés fenólico?» / «y hacen envíos?»): cada respuesta una vez,
// sin el saludo si hay algo más que decir, sin el «no lo encontré» si otra
// cosa se entendió, y con el pase a una persona al final, con todo lo que
// escribió en el enlace. `textos` son los mensajes que dieron cada
// respuesta; `extra`, lo que se dice de lo que no es texto (una foto, un
// audio que no se pudo escuchar); `dichos`, lo que el bot ya le contestó
// en las últimas horas, que no se repite.
func JuntarRespuestas(rs []RespuestaBot, textos, extra []string, est EstadoBot, d DatosBot, dichos []string) Turno {
	t := Turno{Estado: est}
	conArchivo := slices.Contains(extra, textoArchivo)
	saludo := ""
	noEntendio := ""
	saludoAlEmpezar := false
	alDerivar, motivo := "", ""
	var utiles []string
	pregunta := -1
	var listas []int
	for _, r := range rs {
		t.Estado = r.Estado
		saludoAlEmpezar = saludoAlEmpezar || r.Saludo
		if r.Derivar && alDerivar == "" {
			alDerivar = r.AlDerivar
		}
		if r.Derivar && motivo == "" {
			motivo = r.Motivo
		}
		if r.CompletaPendiente && pregunta >= 0 {
			// «¿Cuánto sale el MDF?» / «de 18» en la misma ráfaga: la
			// pregunta de la medida ya está contestada.
			utiles = append(utiles[:pregunta], utiles[pregunta+1:]...)
			pregunta = -1
		}
		switch {
		case r.Derivar:
			t.Derivar = true
		case r.Agradece && r.Texto == "":
			if len(dichos) > 0 && len(rs) == 1 {
				utiles = append(utiles, textoDeNada)
			}
		case r.Texto == "", r.SinArchivo && conArchivo:
		case r.Entendio == asistente.Saludo:
			saludo = r.Texto
		case r.NoEntendio:
			noEntendio = r.Texto
		default:
			if strings.HasPrefix(r.Texto, "Te armé el corte") {
				// «necesito cortes» / el despiece en la misma ráfaga: el
				// «pasame el despiece» ya está contestado.
				for i := range utiles {
					if strings.HasPrefix(utiles[i], "Sí, cortamos placas a medida") {
						utiles[i] = ""
					}
				}
			}
			if armoAlgo(r) {
				// «hola» / «necesito» / «melamina» / «negra» / «2 placas»:
				// lo anotado ya dice cuál; la lista de las melaminas y el
				// «contame qué necesitás» de antes sobran (recorrido del bot,
				// 1/1/2027).
				for k := len(listas) - 1; k >= 0; k-- {
					if i := listas[k]; utiles[i] != "" && algunProductoNombrado(utiles[i], r.Texto) {
						utiles[i] = ""
					}
				}
				for i := range utiles {
					if utiles[i] == textoContameQue {
						utiles[i] = ""
					}
				}
			}
			if r.Pregunta {
				// La lista de recién era de lo mismo que ahora se pregunta: va
				// solo la pregunta, que también nombra las medidas.
				for k := len(listas) - 1; k >= 0; k-- {
					if i := listas[k]; utiles[i] != "" && productosNombrados(utiles[i], r.Texto) {
						utiles[i] = ""
					}
				}
				pregunta = len(utiles)
			}
			if r.Lista {
				listas = append(listas, len(utiles))
			}
			utiles = append(utiles, r.Texto)
		}
	}
	utiles = append(utiles, extra...)
	if len(utiles) > 0 {
		// Algo se entendió: el «no lo encontré» de otro mensaje no suma un
		// fallo ni se dice.
		t.Estado.Fallos = 0
	}
	vistas := map[string]bool{}
	repetidas := 0
	delCarrito := map[string]bool{}
	for _, r := range rs {
		if (r.Carrito || r.Repetible) && !r.Derivar {
			delCarrito[r.Texto] = true
		}
	}
	for _, u := range utiles {
		if u != "" && !vistas[u] && yaDicho(u, dichos) && !delCarrito[u] {
			repetidas++
		}
		if u != "" && !vistas[u] && (delCarrito[u] || !yaDicho(u, dichos)) {
			vistas[u] = true
			t.Partes = append(t.Partes, u)
		}
	}
	t.Partes = sinPartesRepetidas(t.Partes)
	// Todo lo que había para decir era la lista de recién, y sigue la
	// elección: no se calla (simulador, 22/12/2026: «1» y «la de 2750»
	// después de «¿De cuál te paso el presupuesto?» no tenían respuesta).
	if len(t.Partes) == 0 && repetidas > 0 && !t.Derivar && (t.Estado.Eligiendo || t.Estado.Pendiente != nil) {
		t.Partes = []string{textoListaYaDicha}
	}
	// El «no lo encontré» ya se le dijo: la segunda vez pasa a una persona.
	if len(t.Partes) == 0 && !t.Derivar && noEntendio != "" && yaDicho(noEntendio, dichos) {
		t.Derivar = true
	}
	if t.Derivar {
		// «Una persona lo revisa y te confirma por acá» (el CUIT) y, abajo,
		// «escribile acá» con el enlace: se contradicen. Con el pase va el
		// enlace solo (recorrido del bot, 1/1/2027).
		for i := range t.Partes {
			t.Partes[i] = strings.Replace(t.Partes[i], " Una persona lo revisa y te confirma por acá.", "", 1)
		}
		// El pase se arma de nuevo con todo lo que escribió; el cómo (el del
		// cupón) se conserva.
		t.Partes = append(t.Partes, derivar(RespuestaBot{AlDerivar: alDerivar, Motivo: motivo}, d, strings.Join(textos, "\n")).Texto)
		t.Estado = EstadoBot{}
	}
	// Un cierre de hoy (vacaciones, feriado) se dice con cualquier respuesta:
	// «te lo manda una persona en un rato» no es cierto si volvemos el 4.
	if len(t.Partes) > 0 && !t.Derivar && !d.Ahora.IsZero() {
		if aviso := avisoDeCierreHoy(d.Ahora, d.sucursales()); aviso != "" && !yaDicho(aviso, dichos) && !strings.Contains(strings.Join(t.Partes, "\n"), aviso) {
			t.Partes = append(t.Partes, aviso)
		}
	}
	switch {
	case len(t.Partes) == 0 && noEntendio != "" && !yaDicho(noEntendio, dichos):
		t.Partes = []string{noEntendio}
	case len(t.Partes) == 0 && saludo != "" && !yaDicho(saludo, dichos):
		t.Partes = []string{saludo}
	case len(t.Partes) > 0 && saludo != "" && !yaDicho(saludo, dichos):
		t.Partes[0] = "¡Hola! " + t.Partes[0]
	case len(t.Partes) > 0 && saludoAlEmpezar && !yaSaludo(dichos) && !strings.HasPrefix(t.Partes[0], "¡Hola!"):
		// «Hola, buen día. ¿Tienen melamina?»: se saluda una vez.
		t.Partes[0] = "¡Hola! " + t.Partes[0]
	}
	return t
}

// rePulgadaEnPalabras: «el de media», «media pulgada», «tres cuartos», «una
// pulgada» (tercera charla en vivo: «el de media» no elegía el 1/2").
var rePulgadaEnPalabras = regexp.MustCompile(`\b(media|tres cuartos|un cuarto|una)(?: pulgadas?)?\b`)

// conPulgadasDichas suma la fracción a lo que eligió con palabras, solo si
// habla de pulgadas o dice «el de media» sin más.
func conPulgadasDichas(eleccion string) string {
	t := asistente.Normalizar(eleccion)
	g := rePulgadaEnPalabras.FindStringSubmatch(t)
	if g == nil || (g[1] == "una" && !strings.Contains(t, "pulgada")) || (g[1] == "media" && !strings.Contains(t, "pulgada") && !regexp.MustCompile(`^(?:el|la|los|las)? ?(?:de )?media$`).MatchString(strings.TrimSpace(t))) {
		return eleccion
	}
	return eleccion + " " + map[string]string{"media": `1/2"`, "tres cuartos": `3/4"`, "un cuarto": `1/4"`, "una": `1"`}[g[1]]
}

// reLosDos: «precio de los dos», «cuánto salen ambos», «pasame de las dos».
var reLosDos = regexp.MustCompile(`\b(?:los dos|las dos|ambos|ambas|de los 2|de las 2|los 2|las 2)\b`)

// reNombreEnNegrita es el nombre de un producto en una lista o una pregunta:
// «*Fenólico*».
var reNombreEnNegrita = regexp.MustCompile(`\*([^*\n]+)\*`)

// textoContameQue es la respuesta a «quiero hacer un pedido» sin decir qué.
const textoContameQue = "Dale, contame qué necesitás: producto, medida y cantidad —por ejemplo «3 placas de melamina blanca de 18»— y te armo el presupuesto."

// armoAlgo: la respuesta anota en el carrito o arma el presupuesto.
func armoAlgo(r RespuestaBot) bool {
	return !r.Derivar && (r.Carrito || strings.HasPrefix(r.Texto, "Listo: te armo el presupuesto"))
}

// algunProductoNombrado: la lista nombra algún producto que el otro texto
// dice (en negrita o dentro del renglón «*2 × Melamina Negra …*»).
func algunProductoNombrado(lista, otro string) bool {
	for _, n := range reNombreEnNegrita.FindAllStringSubmatch(lista, -1) {
		if strings.Contains(otro, n[1]) {
			return true
		}
	}
	return false
}

// productosNombrados: todos los productos de la lista están en el otro texto.
func productosNombrados(lista, otro string) bool {
	ns := reNombreEnNegrita.FindAllStringSubmatch(lista, -1)
	for _, n := range ns {
		if !strings.Contains(otro, "*"+n[1]+"*") {
			return false
		}
	}
	return len(ns) > 0
}

// sinPartesRepetidas: una ráfaga es una respuesta. «¿A qué hora abren el
// sábado?» / «¿y dónde están?» daban el sábado con las dos sucursales y otra
// vez las dos sucursales: la parte que ya está dentro de otra se va (queda la
// más completa, donde estaba la primera), y de las demás se sacan los
// párrafos que ya se dijeron más arriba.
func sinPartesRepetidas(partes []string) []string {
	if len(partes) < 2 {
		return partes
	}
	quedan := append([]string(nil), partes...)
	for i := 0; i < len(quedan); i++ {
		for j := 0; j < len(quedan); j++ {
			if i == j || quedan[i] == "" || quedan[j] == "" {
				continue
			}
			if len(quedan[j]) > len(quedan[i]) && strings.Contains(quedan[j], quedan[i]) {
				// La más completa ocupa el lugar de la primera.
				if j > i {
					quedan[i], quedan[j] = quedan[j], ""
				} else {
					quedan[i] = ""
				}
			}
		}
	}
	dichos := map[string]bool{}
	var out []string
	for _, p := range quedan {
		if p == "" {
			continue
		}
		var nuevos []string
		for _, par := range strings.Split(p, "\n\n") {
			clave := strings.TrimSpace(par)
			if clave != "" && dichos[clave] {
				continue
			}
			nuevos = append(nuevos, par)
		}
		for _, par := range nuevos {
			dichos[strings.TrimSpace(par)] = true
		}
		if q := strings.TrimSpace(strings.Join(nuevos, "\n\n")); q != "" && !strings.HasSuffix(q, ":") {
			out = append(out, q)
		}
	}
	return out
}

// yaSaludo: el bot ya saludó en esta conversación en las últimas horas.
func yaSaludo(dichos []string) bool {
	for _, d := range dichos {
		if strings.HasPrefix(d, "¡Hola!") {
			return true
		}
	}
	return false
}

// --- lo que lee y escribe ---

type ajustesBot struct {
	encendido    bool
	numeroHumano string
	stockVisible bool
	// cupon es el código del aviso «No te vayas».
	cupon string
	// tiendaActiva y preciosDeCorte deciden si se dicen las tarifas del
	// corte: con la tienda prendida, o apagada con la regla
	// precios_de_corte_sin_tienda en «si» (como la calculadora del sitio).
	tiendaActiva, preciosDeCorte bool
}

func (s *Servicio) ajustesBot(ctx context.Context) (ajustesBot, error) {
	// Sin fila, la tienda cuenta como prendida (catalogo.Tienda) y la regla
	// del corte arranca en «si» (reglas.PreciosDeCorteSinTienda).
	a := ajustesBot{tiendaActiva: true, preciosDeCorte: true}
	filas, err := s.pool.Query(ctx, `select clave, valor from site_settings where clave in ('whatsapp_bot', 'whatsapp_numero_humano', 'stock_visible',
		'cupon_salida_codigo', 'tienda_activa', 'precios_de_corte_sin_tienda')`)
	if err != nil {
		return a, err
	}
	defer filas.Close()
	for filas.Next() {
		var k, v string
		if err := filas.Scan(&k, &v); err != nil {
			return a, err
		}
		switch k {
		case "whatsapp_bot":
			a.encendido = v == "si"
		case "whatsapp_numero_humano":
			a.numeroHumano = soloDigitos(v)
		case "stock_visible":
			a.stockVisible = v == "si"
		case "cupon_salida_codigo":
			a.cupon = strings.TrimSpace(v)
		case "tienda_activa":
			a.tiendaActiva = v == "si"
		case "precios_de_corte_sin_tienda":
			a.preciosDeCorte = v == "si"
		}
	}
	return a, filas.Err()
}

// tarifaDelBot es lo que sale cortar una placa, si se puede decir: la
// tarifa general de «Placas» y la de la lista profesional. Antes era la más
// baja de todas las listas propias: una de constructora o mayorista, que es
// un acuerdo privado, salía publicada como «precio profesional» (22/12/2026).
// nil si la tienda está apagada y la regla dice que no, o si
// no hay tarifa cargada.
func (s *Servicio) tarifaDelBot(ctx context.Context, a ajustesBot) *TarifaBot {
	if !a.tiendaActiva && !a.preciosDeCorte {
		return nil
	}
	var t TarifaBot
	var pasadaPro, cantoPro *float64
	err := s.pool.QueryRow(ctx, `
		select coalesce(max(precio_por_pasada) filter (where price_list_id is null), 0)::float8,
		       coalesce(max(precio_por_metro_canto) filter (where price_list_id is null), 0)::float8,
		       min(precio_por_pasada) filter (where price_list_id = pro.id)::float8,
		       min(precio_por_metro_canto) filter (where price_list_id = pro.id)::float8
		  from cutting_rates
		  left join (select id from price_lists where slug = 'profesional' and active) pro on true
		 where activo and f_unaccent(lower(material)) = 'placas'`).Scan(&t.Pasada, &t.Canto, &pasadaPro, &cantoPro)
	if err != nil {
		s.log.Warn("whatsapp: no se pudo leer la tarifa del corte", "error", err)
		return nil
	}
	if t.Pasada <= 0 {
		return nil
	}
	if pasadaPro != nil && cantoPro != nil {
		t.PasadaProfesional, t.CantoProfesional = *pasadaPro, *cantoPro
	}
	return &t
}

var reNoDigito = regexp.MustCompile(`\D`)

func soloDigitos(s string) string { return reNoDigito.ReplaceAllString(s, "") }

func (s *Servicio) zonasParaBot(ctx context.Context) []ZonaBot {
	filas, err := s.pool.Query(ctx, `select nombre, coalesce(demora_estimada, ''), costo::float8, envio_gratis_desde::float8, a_cotizar
		from shipping_zones where activa order by orden, nombre`)
	if err != nil {
		return nil
	}
	defer filas.Close()
	var out []ZonaBot
	for filas.Next() {
		var z ZonaBot
		if filas.Scan(&z.Nombre, &z.Demora, &z.Costo, &z.GratisDesde, &z.ACotizar) != nil {
			return nil
		}
		out = append(out, z)
	}
	return out
}

// estadoParaElBot es lo que decide si el bot habla en una conversación.
type estadoParaElBot struct {
	EstadoBot
	ajustes ajustesBot
	// carrito es el del bot (nunca nil); nombre, el que ya se sabe del
	// cliente (la ficha o el perfil de WhatsApp).
	carrito *CarritoBot
	nombre  string
}

// Por qué el bot no habla.
const (
	callaApagado = "apagado"
	// callaPersona: la conversación es de una persona (derivada, asignada o
	// con alguien que escribió hace poco). Fuera de horario puede salir el
	// aviso de cerrado (turno.go).
	callaPersona = "persona"
	callaTope    = "tope"
	callaFrenado = "frenado"
)

// botPuedeHablar dice si al bot le toca contestar en esta conversación, y con
// qué memoria; si no, por qué. No le toca si está apagado, si la
// conversación está derivada o asignada a alguien, si una persona escribió o
// salió un aviso automático en las últimas 12 horas (es la charla de un
// pedido), si se llegó a un tope del mes, o si ya contestó demasiado en la
// última hora o en los últimos diez minutos (el freno contra otro
// contestador automático).
func (s *Servicio) botPuedeHablar(ctx context.Context, convID string) (*estadoParaElBot, string, error) {
	aj, err := s.ajustesBot(ctx)
	if err != nil || !aj.encendido {
		return nil, callaApagado, err
	}
	var estado string
	var fallos, deLaHora, deDiezMinutos int
	var consulta, pendiente, asignado, carrito *string
	var nombre string
	var personaReciente bool
	err = s.pool.QueryRow(ctx, `
		-- Las ventanas (12 h, 1 h, 10 min) con el reloj del servicio, el mismo
		-- que anota ocurrido_at: con now() el banco, que fija la hora, las
		-- dejaba atrás a medida que pasaban las horas reales (22/12/2026).
		select c.bot_estado, c.bot_fallos, c.bot_consulta, c.bot_pendiente::text, c.asignado_a_user_id,
			c.bot_carrito::text, coalesce(nullif(btrim(cu.nombre), ''), nullif(btrim(c.display_name), ''), ''),
			exists (select 1 from whatsapp_mensajes m where m.conversacion_id = c.id and m.direccion = 'saliente'
				and coalesce(m.origen, '') in ('panel', 'telefono', 'aviso') and m.ocurrido_at > $2::timestamptz - interval '12 hours'
				and m.ocurrido_at > coalesce(c.bot_devuelto_at, '-infinity'::timestamptz)),
			(select count(*) from whatsapp_mensajes m where m.conversacion_id = c.id and m.origen = 'bot'
				and m.ocurrido_at > $2::timestamptz - interval '1 hour'),
			(select count(*) from whatsapp_mensajes m where m.conversacion_id = c.id and m.origen = 'bot'
				and m.ocurrido_at > $2::timestamptz - interval '10 minutes')
		  from whatsapp_conversaciones c left join customers cu on cu.id = c.customer_id
		 where c.id = $1`, convID, s.ahora()).Scan(&estado, &fallos, &consulta, &pendiente, &asignado, &carrito, &nombre, &personaReciente, &deLaHora, &deDiezMinutos)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, callaApagado, nil
	}
	if err != nil {
		return nil, "", err
	}
	if estado != "activo" || asignado != nil || personaReciente {
		return nil, callaPersona, nil
	}
	if s.TopeAlcanzado(ctx) {
		// Con el tope del mes el bot no contesta: la conversación pasa a una
		// persona, a la vista en la bandeja, y se avisa. Antes el cliente
		// quedaba sin respuesta y nadie se enteraba.
		if err := s.pasarAPersona(ctx, derivacionDelBot{convID: convID, motivo: "Se llegó al tope de WhatsApp del mes.", via: viaPanel}); err != nil {
			return nil, "", err
		}
		s.avisar(ctx, push.Aviso{Titulo: "WhatsApp: el bot no contesta (tope del mes)", Cuerpo: "Se llegó al tope de WhatsApp del mes. Contestale vos.",
			URL: "/admin/whatsapp?chat=" + convID, Etiqueta: "whatsapp-" + convID, Pantalla: "/admin/whatsapp"})
		return nil, callaTope, nil
	}
	topeHora, topeDiez := TopeBotPorHora, TopeBotDiezMinutos
	if carrito != nil {
		topeHora, topeDiez = TopeBotPorHoraConCarrito, TopeBotDiezMinutosConCarrito
	}
	if deLaHora >= topeHora || deDiezMinutos >= topeDiez {
		if err := s.pasarAPersona(ctx, derivacionDelBot{convID: convID, motivo: "El bot contestó demasiadas veces seguidas.", via: viaPanel}); err != nil {
			return nil, "", err
		}
		cuerpo := fmt.Sprintf("Contestó %d veces en una hora en la misma conversación. Sigue una persona.", deLaHora)
		if deLaHora < topeHora {
			cuerpo = fmt.Sprintf("Contestó %d veces en diez minutos: puede ser otro contestador automático. Sigue una persona.", deDiezMinutos)
		}
		s.avisar(ctx, push.Aviso{Titulo: "WhatsApp: el bot se frenó", Cuerpo: cuerpo,
			URL: "/admin/whatsapp?chat=" + convID, Etiqueta: "whatsapp-" + convID, Pantalla: "/admin/whatsapp"})
		return nil, callaFrenado, nil
	}
	e := &estadoParaElBot{EstadoBot: EstadoBot{Fallos: fallos}, ajustes: aj, carrito: &CarritoBot{}, nombre: nombre}
	if carrito != nil {
		_ = json.Unmarshal([]byte(*carrito), e.carrito)
	}
	if consulta != nil {
		e.Consulta = *consulta
	}
	if pendiente != nil {
		var p Presupuestar
		if json.Unmarshal([]byte(*pendiente), &p) == nil {
			switch {
			case p.Hecho:
				e.Ultimo = &p
			case p.Visto:
				e.Visto = &p
			case p.Slug != "":
				e.Pendiente = &p
			case p.Elegir:
				e.Eligiendo, e.Opciones = true, p.Opciones
			}
		}
	}
	return e, "", nil
}

// parteDelTurno es lo que el bot contestó a uno de los mensajes de una
// ráfaga, con lo que hay que hacer después de mandarlo.
type parteDelTurno struct {
	r     RespuestaBot
	aviso *push.Aviso
	// pasaAPersona: la persona sigue en la bandeja, por este mismo número:
	// el corte y el presupuesto prometen «te confirmamos por acá», y alguien
	// lo tiene que hacer. No es derivar a otro número.
	pasaAPersona bool
	// presupuesto: armó uno.
	presupuesto bool
	// tocado: cambió el carrito y la respuesta lleva el carrito al final.
	tocado bool
}

// resolverTexto decide la respuesta a un texto con todo lo que hace falta: el
// catálogo, las zonas de envío, el corte guardado y el presupuesto armado.
// No manda nada. entranteID es el mensaje que lo pidió: lo que se crea (el
// corte, el presupuesto) queda anotado ahí, y si el turno se reintenta no se
// crea otra vez.
func (s *Servicio) resolverTexto(ctx context.Context, convID, waJid, entranteID, texto string, est EstadoBot, d DatosBot, yaPresupuesto bool, c *CarritoBot) (parteDelTurno, error) {
	var p parteDelTurno
	fuente := &fuenteDeProduccion{ctx: ctx, s: s}
	pasoAntes := c.Paso
	// Con el carrito abierto: verlo, sacar, cambiar, vaciar o cerrarlo.
	if rc := responderCarrito(fuente, texto, c, est, d, d.NombreCliente); rc.accion != carritoNada {
		if rc.accion == carritoPedido || (pasoAntes == "" && c.Paso != "") {
			// Empieza a cerrar otro con uno del bot sin pagar: no se arma
			// otro (postventa.go). checkout lo vuelve a mirar al crear.
			pedidos, err := s.pedidosDeLaCharla(ctx, convID, waJid)
			if err != nil {
				s.log.Warn("el bot no pudo leer los pedidos de la conversación", "error", err)
			} else if ya := pedidoDelBotSinPagar(pedidos); ya != nil {
				c.Paso = ""
				pv := respuestaYaAbierto(*ya, est, d, texto)
				p.r, p.pasaAPersona = pv.r, true
				return p, nil
			}
		}
		if rc.accion == carritoPedido {
			return s.pedidoDelCarrito(ctx, convID, waJid, entranteID, texto, c, est, d)
		}
		p.tocado = rc.pie
		p.r = respuestaDelCarrito(rc, d, texto, est)
		return p, nil
	}
	p, err := s.resolverSinCarrito(ctx, convID, waJid, entranteID, texto, est, d, yaPresupuesto, c)
	p.r = conElPasoPendiente(fuente, p.r, c, d)
	return p, err
}

func (s *Servicio) resolverSinCarrito(ctx context.Context, convID, waJid, entranteID, texto string, est EstadoBot, d DatosBot, yaPresupuesto bool, c *CarritoBot) (parteDelTurno, error) {
	var p parteDelTurno
	est = conElCarritoEnContexto(texto, est, c)
	// El pedido de la conversación (postventa.go): se lee una vez, y solo
	// si el texto puede hablar de él o pasa a una persona.
	var pedidos []PedidoBot
	leidos := false
	losPedidos := func() []PedidoBot {
		if !leidos {
			leidos = true
			var err error
			if pedidos, err = s.pedidosDeLaCharla(ctx, convID, waJid); err != nil {
				s.log.Warn("el bot no pudo leer los pedidos de la conversación", "error", err)
			}
		}
		return pedidos
	}
	if pareceDePostventa(texto) {
		if pv, ok := responderPostventa(texto, losPedidos(), est, d); ok {
			p.r, p.pasaAPersona = pv.r, pv.persona
			return p, nil
		}
	}
	r := Responder(texto, est, d, false)
	if r.Entendio == asistente.Envios {
		d.Zonas = s.zonasParaBot(ctx)
		d.Envios = renglonesDeZonas(d.Zonas)
		r = Responder(texto, est, d, false)
	}
	if r.Buscar != "" || r.Rubro != "" {
		if s.buscar != nil {
			ps, err := s.buscar(ctx, r.Buscar, r.Rubro)
			if err != nil {
				s.log.Warn("el bot no pudo buscar en el catálogo", "error", err)
			}
			d.Productos = ps
		}
		r = Responder(texto, est, d, true)
	}
	// Solo cuando pregunta el estado y nada más: «necesito cambiar la
	// dirección», «agreguen 2 placas» los tiene que leer una persona
	// (revisión del 21/12/2026: el estado reemplazaba el pase).
	if r.Derivar && strings.Contains(r.Motivo, "su pedido") && !pideCambioDelPedido(texto) {
		// El pedido es de este teléfono: el estado lo dice el bot.
		estado, err := s.estadoDelPedidoPropio(ctx, waJid, texto)
		if err != nil {
			s.log.Warn("el bot no pudo leer el pedido", "error", err)
		} else if estado != "" {
			r = RespuestaBot{Entendio: asistente.Persona, Texto: estado, Estado: EstadoBot{Consulta: est.Consulta}}
		}
	}
	if (r.Derivar || r.DatosFiscales != nil) && r.Motivo != "" {
		// Quien atiende ve de qué pedido habla.
		r = conElPedidoEnElMotivo(r, losPedidos(), texto, d)
	}
	if r.Cortar != nil && s.cortar != nil {
		hecho, err := s.yaCreado(ctx, entranteID, "botCorte")
		if err != nil {
			return p, err
		}
		if hecho == nil {
			texto, aviso, err := s.consultaDeCorte(ctx, convID, *r.Cortar, d.Sitio, r.Texto)
			if err != nil {
				s.log.Warn("el bot no pudo guardar el corte", "error", err)
			} else {
				hecho = &creadoPorElBot{Texto: texto, Aviso: aviso}
				if aviso != nil {
					if err := s.anotarCreado(ctx, s.pool, entranteID, "botCorte", *hecho); err != nil {
						s.log.Warn("el bot no pudo anotar el corte", "error", err)
					}
				}
			}
		}
		if hecho != nil {
			r.Texto, p.aviso = hecho.Texto, hecho.Aviso
			p.pasaAPersona = hecho.Aviso != nil
		}
	}
	if r.CorteArmado != "" {
		texto, aviso, err := s.corteQueMando(ctx, convID, r.CorteArmado)
		if err != nil {
			return p, err
		}
		if texto != "" {
			r.Texto = texto
		}
		p.aviso, p.pasaAPersona = aviso, true
	}
	// El CUIT con el carrito abierto: se anota y la compra sigue.
	if r.DatosFiscales != nil && c.abierto() {
		if err := s.anotarDatosFiscales(ctx, convID, waJid, *r.DatosFiscales); err != nil {
			return p, err
		}
		r.Texto, r.DatosFiscales, r.Motivo, r.Carrito = r.DatosFiscales.conElCarrito(c), nil, "", true
		p.r, p.tocado = r, true
		return p, nil
	}
	// Con la cantidad dicha (o el carrito abierto), al carrito: se paga por
	// el enlace sin pasar por una persona.
	if rc, ok := alCarrito(&fuenteDeProduccion{ctx: ctx, s: s}, d, r, c); ok {
		p.r, p.tocado = rc, rc.Carrito
		return p, nil
	}
	if r.Presupuestar != nil && yaPresupuesto {
		// Ya armó un presupuesto en esta ráfaga («cuánto sale el fenólico 18»
		// / «y el mdf 18?»): uno solo, y lo demás lo suma la persona que lo
		// revisa. Dos presupuestos para un mismo pedido confunden a los dos.
		r.Motivo = "También pidió precio de: «" + cortarJS(trimJS(r.Presupuestar.Texto), 80) + "»."
		r.Texto = "Lo otro que pediste lo suma al presupuesto la persona que lo revisa."
		r.Presupuestar = nil
		p.pasaAPersona = true
	}
	if r.Presupuestar != nil {
		pr, err := s.presupuestar(ctx, convID, waJid, entranteID, *r.Presupuestar)
		if err != nil {
			return p, err
		}
		switch {
		case pr.Aviso != nil:
			r.Texto, p.aviso, p.presupuesto = pr.Texto, pr.Aviso, true
			// Queda para lo que sigue: «perdón, era 18», «mejor 3».
			hecho := *r.Presupuestar
			r.Estado.Ultimo = &hecho
			if r.ConCorte {
				r.Texto += "\n\nPara cortarlas, armá el corte acá y lo sumamos:\n" + strings.TrimRight(d.Sitio, "/") + "/corte"
			}
			if len(r.Ademas) > 0 {
				r = conLoDemas(r)
				p.pasaAPersona = true
			}
		case len(r.Ademas) > 0:
			// La primera no salió sola: el pedido entero, a una persona.
			r = todoElPedido(r, d)
		case pr.Texto != "":
			// Falta la medida: queda pendiente hasta la respuesta.
			r.Texto, r.Estado.Consulta, r.Estado.Pendiente = pr.Texto, pr.Consulta, pr.Pendiente
			r.Pregunta = true
		default:
			// Sin precio cargado, sin ficha o una cantidad que no se puede
			// pasar a la unidad de venta: lo resuelve una persona.
			r = derivar(r, d, r.Presupuestar.Texto)
			r.Motivo = pr.Motivo
		}
	}
	if r.DatosFiscales != nil {
		if err := s.anotarDatosFiscales(ctx, convID, waJid, *r.DatosFiscales); err != nil {
			return p, err
		}
		p.pasaAPersona = true
		p.aviso = &push.Aviso{Titulo: "Factura por WhatsApp", Cuerpo: r.Motivo, URL: "/admin/whatsapp?chat=" + convID,
			Etiqueta: "whatsapp-" + convID, Pantalla: "/admin/whatsapp"}
	}
	p.r = r
	return p, nil
}

// ReactivarBot le devuelve la conversación al bot.
func (s *Servicio) ReactivarBot(ctx context.Context, convID string) error {
	// bot_devuelto_at: lo que escribió una persona antes ya no lo calla. La
	// asignación se suelta: con alguien asignado el bot calla, y «Devolver
	// al bot» después de «Atiendo yo» no lo prendía (casos de la dueña, 19).
	// El carrito se suelta: lo que tenía lo resolvió la persona.
	_, err := s.pool.Exec(ctx, `update whatsapp_conversaciones set bot_estado = 'activo', bot_fallos = 0, bot_derivada_at = null, bot_pendiente = null,
		bot_motivo = null, bot_devuelto_at = now(), asignado_a_user_id = null, bot_carrito = null where id = $1`, convID)
	if err != nil {
		return err
	}
	return terminarDerivaciones(ctx, s.pool, convID, terminadaBot, s.ahora())
}

// AtiendeUnaPersona es «Atiendo yo» (casos de la dueña, 19): la conversación
// pasa a una persona como si el bot la hubiera derivado (el bot calla hasta
// que se la devuelvan con ReactivarBot), con el nombre de quien la tomó, y
// queda asignada a esa persona si no era de nadie. Dice si existía.
func (s *Servicio) AtiendeUnaPersona(ctx context.Context, convID, userID, nombre string) (bool, error) {
	t, err := s.pool.Exec(ctx, `update whatsapp_conversaciones set bot_estado = 'derivada', bot_derivada_at = now(), bot_fallos = 0,
		bot_pendiente = null, bot_motivo = $2, asignado_a_user_id = coalesce(asignado_a_user_id, $3) where id = $1`,
		convID, "Atiende "+primerNombre(nombre)+".", userID)
	if err != nil || t.RowsAffected() == 0 {
		return false, err
	}
	// Lo que el bot había derivado y nadie tomó, lo toma esta persona. No es
	// una derivación: el cliente no pidió a nadie.
	return true, tomarDerivaciones(ctx, s.pool, convID, &userID, tomadaAtiendo, s.ahora())
}

// primerNombre es el nombre de pila: «Atiende Marta.», no el nombre completo.
func primerNombre(nombre string) string {
	if n, _, ok := strings.Cut(strings.TrimSpace(nombre), " "); ok && n != "" {
		return n
	}
	if strings.TrimSpace(nombre) == "" {
		return "una persona"
	}
	return strings.TrimSpace(nombre)
}

// creadoPorElBot es lo que el bot creó a partir de un mensaje (un corte, un
// presupuesto), anotado en ese mensaje: si el turno falla antes de contestar
// y se reintenta, se contesta lo mismo sin crearlo de nuevo.
type creadoPorElBot struct {
	Texto string      `json:"texto"`
	Aviso *push.Aviso `json:"aviso"`
}

// yaCreado lee lo anotado en el entrante bajo `clave`, si hay.
func (s *Servicio) yaCreado(ctx context.Context, entranteID, clave string) (*creadoPorElBot, error) {
	if entranteID == "" {
		return nil, nil
	}
	var crudo []byte
	err := s.pool.QueryRow(ctx, `select datos->$2 from whatsapp_mensajes where id = $1`, entranteID, clave).Scan(&crudo)
	if errors.Is(err, pgx.ErrNoRows) || len(crudo) == 0 || string(crudo) == "null" {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var c creadoPorElBot
	if err := json.Unmarshal(crudo, &c); err != nil || c.Texto == "" {
		return nil, nil
	}
	return &c, nil
}

// anotarCreado guarda en el entrante lo que se creó por él.
func (s *Servicio) anotarCreado(ctx context.Context, q interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}, entranteID, clave string, c creadoPorElBot) error {
	if entranteID == "" {
		return nil
	}
	b, _ := json.Marshal(c)
	_, err := q.Exec(ctx, `update whatsapp_mensajes set datos = coalesce(datos, '{}'::jsonb) || jsonb_build_object($2::text, $3::jsonb) where id = $1`,
		entranteID, clave, string(b))
	return err
}

// presupuestoDelBot es lo que salió de un pedido de precio:
//   - Texto y Aviso, si lo armó (o si ya lo había armado por este mismo
//     mensaje, en un turno que no llegó a contestar);
//   - Texto, Consulta y Pendiente si falta saber la medida;
//   - Motivo, si no se puede: sin ficha o sin precio, lo ve una persona.
type presupuestoDelBot struct {
	Texto, Consulta string
	Pendiente       *Presupuestar
	Aviso           *push.Aviso
	Motivo          string
}

// presupuestar elige la medida y arma el presupuesto en revisión.
func (s *Servicio) presupuestar(ctx context.Context, convID, waJid, entranteID string, p Presupuestar) (presupuestoDelBot, error) {
	var res presupuestoDelBot
	if s.ficha == nil {
		return res, nil
	}
	if hecho, err := s.yaCreado(ctx, entranteID, "botPresupuesto"); err != nil || hecho != nil {
		if err != nil {
			return res, err
		}
		return presupuestoDelBot{Texto: hecho.Texto, Aviso: hecho.Aviso}, nil
	}
	f, err := s.ficha(ctx, p.Slug)
	if err != nil || f == nil {
		return res, err
	}
	dec := decidirPresupuesto(*f, p)
	if dec.Pregunta != "" {
		pend := dec.Pendiente
		if pend == nil {
			pend = &p
		}
		return presupuestoDelBot{Texto: dec.Pregunta, Consulta: dec.Consulta, Pendiente: pend}, nil
	}
	if dec.Variante == nil {
		return presupuestoDelBot{Motivo: dec.Motivo}, nil
	}
	v, cc, descripcion := *dec.Variante, dec.Cantidad, dec.Descripcion
	precio := v.Precio
	var presentacion *string
	if dec.Presentacion != "" {
		// Una parte de la placa: su precio (fraccion.Precio) y su
		// presentación en el renglón, como la arma el mostrador.
		precio, presentacion = dec.PrecioUnitario, &dec.Presentacion
	}

	var nombre, telefono string
	var clienteID, sucursalID *string
	if err := s.pool.QueryRow(ctx, `
		select coalesce(cu.nombre, c.display_name, 'Cliente de WhatsApp'), c.customer_id, c.branch_id
		  from whatsapp_conversaciones c left join customers cu on cu.id = c.customer_id where c.id = $1`, convID).Scan(&nombre, &clienteID, &sucursalID); err != nil {
		return res, err
	}
	// El teléfono, solo si el remitente vino con número: con BSUID no lo hay.
	var tel *string
	if n := soloDigitos(WaIdDeJid(waJid)); len(n) >= 10 && len(n) <= 15 {
		telefono = "+" + n
		tel = &telefono
	}
	var variante *string
	if v.ID != "" {
		variante = &v.ID
	}
	ahora := s.ahora()
	var id, numero string
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return res, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if numero, err = numeracion.Presupuesto(ctx, tx, ahora.In(argentina)); err != nil {
		return res, err
	}
	if err := tx.QueryRow(ctx, `
		insert into quotes (numero, customer_id, contacto_nombre, contacto_telefono, branch_id, estado, origen,
		                    subtotal, total, notas, asesor, valido_hasta)
		values ($1, $2, $3, $4, $5, 'revision', 'whatsapp', round($6::numeric * $7::numeric, 2), round($6::numeric * $7::numeric, 2),
		        $8, 'Bot de WhatsApp', $9)
		returning id`, numero, clienteID, nombre, tel, sucursalID, precio, cc.Cantidad,
		notaDelBot(p, cc), ahora.UTC().AddDate(0, 0, 7)).Scan(&id); err != nil {
		return res, err
	}
	if _, err := tx.Exec(ctx, `
		insert into quote_items (quote_id, variant_id, descripcion, unidad, cantidad, precio_unitario, subtotal, orden, presentacion)
		values ($1, $2, $3, $4, $5::numeric, $6::numeric, round($5::numeric * $6::numeric, 2), 0, $7)`,
		id, variante, descripcion, cc.Unidad, cc.Cantidad, precio, presentacion); err != nil {
		return res, err
	}
	// En metros o m², con la unidad: «1 × Machimbre» de un producto por metro
	// se lee como una pieza.
	cant := formato.Decimal(cc.Cantidad, 2) + sufijoDeUnidad(cc.Unidad)
	cuerpo := nombre + ": " + cant + " × " + descripcion + ". Revisalo y mandalo."
	if cc.Convertida || cc.PlacasAM2 || cc.EnTiras {
		cuerpo = nombre + ": pidió " + cc.Pedido + ", van " + cant + " × " + descripcion + ". Revisalo y mandalo."
	}
	aviso := &push.Aviso{Titulo: "Presupuesto " + numero + " por WhatsApp", Cuerpo: cuerpo,
		URL: "/admin/presupuestos/" + id, Etiqueta: "presupuesto-" + id, Pantalla: "/admin/presupuestos"}
	// En la misma transacción: o queda el presupuesto y la anotación, o
	// ninguno de los dos.
	if err := s.anotarCreado(ctx, tx, entranteID, "botPresupuesto", creadoPorElBot{Texto: dec.Texto, Aviso: aviso}); err != nil {
		return res, err
	}
	if err := tx.Commit(ctx); err != nil {
		return res, err
	}
	return presupuestoDelBot{Texto: dec.Texto, Aviso: aviso}, nil
}

// decisionPresupuesto es lo que se hace con un pedido de precio, sin tocar la
// base: preguntar la medida, armarlo con una variante o pasarlo a una persona.
type decisionPresupuesto struct {
	// Pregunta: falta saber cuál; Consulta es lo que se recuerda para seguir.
	Pregunta, Consulta string
	// Pendiente es lo que queda esperando la respuesta, si no es el mismo pedido.
	Pendiente *Presupuestar
	// Variante elegida, con la cantidad en su unidad de venta.
	Variante    *VarianteBot
	Cantidad    cantidadCotizada
	Descripcion string
	// Texto es lo que se le contesta al cliente cuando se arma.
	Texto string
	// Fraccion es la parte de la placa que pidió («1/2», «1/3»…), vacío si
	// es la entera; Presentacion, la del renglón («media_largo») y
	// PrecioUnitario, el de esa parte (fraccion.Precio).
	Fraccion       string
	Presentacion   string
	PrecioUnitario string
	// Motivo: por qué no se cotiza solo (va a una persona).
	Motivo string
}

// decidirPresupuesto elige la medida y la cantidad de un pedido de precio.
func decidirPresupuesto(f FichaBot, p Presupuestar) decisionPresupuesto {
	dijoMedida := p.Medida.EspesorMm != 0 || p.Medida.LargoMm != 0
	vs := elegirVariantes(f.Variantes, p.Medida)
	if p.Opcion != 0 {
		// La misma lista que se le mostró (las primeras seis, en ese orden).
		lista := vs
		if len(lista) == 0 {
			lista = f.Variantes
		}
		if len(lista) > 6 {
			lista = lista[:6]
		}
		i := p.Opcion - 1
		if p.Opcion < 0 {
			i = len(lista) - 1
		}
		if i >= 0 && i < len(lista) {
			vs, dijoMedida = []VarianteBot{lista[i]}, true
		}
	}
	if p.Criterio != "" {
		lista := vs
		if len(lista) == 0 {
			lista = f.Variantes
		}
		if v, ok := porCriterio(lista, p.Criterio); ok {
			vs, dijoMedida = []VarianteBot{v}, true
		}
	}
	if len(vs) != 1 && p.Eleccion != "" {
		// «El de 2x4», «2,15», «los de 3 pulgadas», «la recta»: se busca en
		// las etiquetas, entre las que quedaron o entre todas.
		base := vs
		if len(base) == 0 {
			base = f.Variantes
		}
		if es := porEtiqueta(base, p.Eleccion, f.Nombre); len(es) > 0 {
			vs, dijoMedida = es, true
		} else if es := porLargo(base, p.Eleccion); len(es) > 0 {
			vs, dijoMedida = es, true
		}
	}
	if len(vs) == 0 {
		// Dijeron una medida que no está: se pregunta entre todas, no se
		// cotiza otra sin avisar.
		vs = f.Variantes
		if len(vs) == 1 && dijoMedida {
			q := p
			q.Medida, q.Eleccion = asistente.Medida{}, ""
			return decisionPresupuesto{Pregunta: fmt.Sprintf("El *%s* lo tenemos en %s. ¿Te sirve?", f.Nombre, vs[0].Label),
				Consulta: asistente.ConsultaLimpia(f.Nombre), Pendiente: &q}
		}
	}
	if len(vs) > 1 {
		// Ya se le preguntó y lo que contestó no alcanzó: que lo vea una
		// persona antes que preguntarle lo mismo otra vez.
		// La primera vez que no alcanza, se pregunta de nuevo con la lista
		// («la de 2750» cuando las dos son de 2750; simulador, 22/12/2026).
		if p.Preguntado && p.Repreguntado {
			return decisionPresupuesto{Motivo: "No quedó clara la medida del " + f.Nombre + ": «" + cortarJS(trimJS(p.Eleccion), 60) + "»."}
		}
		if p.Preguntado {
			p.Repreguntado = true
			p.Repregunta = "No me quedó claro cuál."
		}
		var ms []string
		for _, v := range vs {
			if len(ms) == 6 {
				break
			}
			ms = append(ms, "• "+v.Label)
		}
		q := p
		q.Preguntado, q.Eleccion, q.Repregunta = true, "", ""
		el := articuloDelProducto(f.Nombre)
		que := "En qué medida querés " + el
		if !hayMedidaDistinta(vs) {
			// «¿Cuál querés del Machimbre?»: no «de el».
			que = "Cuál querés de " + el
			if el == "el" {
				que = "Cuál querés del"
			}
		}
		pregunta := fmt.Sprintf("¿%s *%s*?\n%s", que, f.Nombre, strings.Join(ms, "\n"))
		if p.Repregunta != "" {
			pregunta = p.Repregunta + " " + pregunta
		}
		return decisionPresupuesto{Pregunta: pregunta, Consulta: asistente.ConsultaLimpia(f.Nombre), Pendiente: &q}
	}
	if len(vs) == 0 {
		return decisionPresupuesto{}
	}
	if vs[0].Precio == "" {
		return decisionPresupuesto{Motivo: "Sin precio cargado: " + strings.TrimSpace(f.Nombre+" "+vs[0].Label) + "."}
	}
	v := vs[0]
	descripcion := strings.TrimSpace(f.Nombre + " " + v.Label)
	if p.Fraccion != "" {
		return decidirFraccion(f, p, v, descripcion)
	}
	cc, razon := cantidadEnUnidadDeVenta(p.Cantidad, p.Unidad, f, v)
	if razon != seCotiza {
		// No se cotiza algo mal: lo resuelve una persona, que ve en el aviso
		// qué pidió y por qué no salió solo.
		return decisionPresupuesto{Motivo: motivoSinCotizar(p, razon, cc, v)}
	}
	cant := formato.Decimal(cc.Cantidad, 2) + sufijoDeUnidad(cc.Unidad)
	return decisionPresupuesto{Variante: &v, Cantidad: cc, Descripcion: descripcion,
		Texto: fmt.Sprintf("Listo: te armo el presupuesto de *%s × %s*.%s Una persona lo revisa y te lo manda por acá en un rato.", cant, descripcion, aclaracionDeLaConversion(cc))}
}

// decidirFraccion arma el presupuesto de una parte de la placa: «media placa
// de MDF 18». La parte tiene que ser una que el producto vende (la media, en
// toda placa que se vende partida; las demás, si están en sus fracciones), y
// el precio es el de la regla única (fraccion.Precio), el mismo de la ficha,
// el carrito y el mostrador.
func decidirFraccion(f FichaBot, p Presupuestar, v VarianteBot, descripcion string) decisionPresupuesto {
	presentacion := presentacionDeFraccion(p.Fraccion, p.Texto)
	prod := ventas.ProductoQueSeVende{Unit: f.Unidad, FormaDeVenta: f.FormaDeVenta, PrecioMediaPct: f.PrecioMediaPct, Fracciones: f.Fracciones}
	if presentacion == nil || !ventas.PresentacionValida(prod, presentacion) {
		como := "entera"
		if ventas.AdmiteMedia(prod) {
			como = "entera o por la mitad"
		}
		return decisionPresupuesto{Motivo: fmt.Sprintf("Pidió %s del %s, que se vende %s.", nombreDeFraccion(p.Fraccion), f.Nombre, como)}
	}
	cant := p.Cantidad
	if p.Unidad != "" && p.Unidad != "u" || cant <= 0 {
		return decisionPresupuesto{Motivo: fmt.Sprintf("Pidió %s del %s y no quedó clara la cantidad.", nombreDeFraccion(p.Fraccion), f.Nombre)}
	}
	if cant > topeUnidadesBot {
		return decisionPresupuesto{Motivo: "Pidió " + formato.Decimal(cant, 2) + " de " + nombreDeFraccion(p.Fraccion) + ": pasa el tope del bot, revisalo."}
	}
	entera, err := strconv.ParseFloat(v.Precio, 64)
	if err != nil || entera <= 0 {
		return decisionPresupuesto{Motivo: "Sin precio cargado: " + descripcion + "."}
	}
	precio := ventas.PrecioDePresentacion(entera, presentacion, f.PrecioMediaPct)
	descripcion = ventas.DescripcionConPresentacion(descripcion, presentacion)
	return decisionPresupuesto{Variante: &v, Cantidad: cantidadCotizada{Cantidad: cant, Unidad: f.Unidad}, Descripcion: descripcion,
		Fraccion: p.Fraccion, Presentacion: *presentacion, PrecioUnitario: jsmath.Texto(precio),
		Texto: fmt.Sprintf("Listo: te armo el presupuesto de *%s × %s*. Una persona lo revisa (y te dice cómo conviene partirla) y te lo manda por acá en un rato.",
			formato.Decimal(cant, 2), descripcion)}
}

// presentacionDeFraccion es la presentación del renglón: a lo largo, salvo
// que diga «al ancho» o, el cuarto, «en cruz» (recorrido del 1/1/2027: «un
// cuarto en cruz» se anotaba a lo largo). Quien atiende la cambia si hace
// falta.
func presentacionDeFraccion(f, texto string) *string {
	t := asistente.Normalizar(texto)
	sentido := "-largo"
	switch {
	case f == "1/4" && reEnCruz.MatchString(t):
		sentido = "-cruz"
	case reAlAncho.MatchString(t):
		sentido = "-ancho"
	}
	return fraccion.DeClave(f + sentido)
}

var (
	reEnCruz  = regexp.MustCompile(`\b(en cruz|cruzad[oa]s?|2 ?x ?2)\b`)
	reAlAncho = regexp.MustCompile(`\b(al ancho|a lo ancho|por el ancho|a lo corto|por lo corto)\b`)
)

// nombreDeFraccion: «media placa», «un tercio de placa».
func nombreDeFraccion(f string) string {
	switch f {
	case "1/2":
		return "media placa"
	case "1/3":
		return "un tercio de placa"
	case "2/3":
		return "dos tercios de placa"
	case "1/4":
		return "un cuarto de placa"
	case "3/4":
		return "tres cuartos de placa"
	}
	return "una parte de la placa"
}

// articuloDelProducto: «la Melamina Blanca», «la Bisagra», «el Fenólico».
// Por la primera palabra: las que terminan en «a» son femeninas.
func articuloDelProducto(nombre string) string {
	if f := strings.Fields(asistente.Normalizar(nombre)); len(f) > 0 && strings.HasSuffix(f[0], "a") {
		return "la"
	}
	return "el"
}

// hayMedidaDistinta: las variantes difieren en medidas (no solo en color o
// en algo libre): la pregunta es «¿en qué medida?».
func hayMedidaDistinta(vs []VarianteBot) bool {
	for _, v := range vs[1:] {
		if v.EspesorMm != vs[0].EspesorMm || v.LargoMm != vs[0].LargoMm || v.AnchoMm != vs[0].AnchoMm {
			return true
		}
	}
	return false
}

var (
	reXEtiqueta    = regexp.MustCompile(`\s*[x×]\s*`)
	rePulgadas     = regexp.MustCompile(`(\d)\s*(?:pulgadas?|pulg)\b`)
	reConDigito    = regexp.MustCompile(`\d`)
	reUnidadPegada = regexp.MustCompile(`^(\d+(?:[.,]\d+)?|\d+/\d+)(mm|m|cm)$`)
)

// fichasDeEtiqueta parte una etiqueta o una respuesta en lo que se puede
// comparar: «2" x 4" — 3,05 m» es «2x4», «3,05»; «15mm» es «15».
func fichasDeEtiqueta(s string) []string {
	t := rePulgadas.ReplaceAllString(asistente.Normalizar(s), "$1")
	t = reXEtiqueta.ReplaceAllString(t, "x")
	var out []string
	for _, w := range strings.Fields(t) {
		w = strings.Trim(w, ".,;:?!")
		if g := reUnidadPegada.FindStringSubmatch(w); g != nil {
			w = g[1]
		}
		switch w {
		case "", "m", "mm", "cm", "de", "el", "la", "los", "las", "y", "en", "largo", "ancho", "medida", "espesor":
			continue
		}
		out = append(out, w)
		// «1/2x4» también es «1/2» y «4»: «el de 1/2» elige el machimbre de
		// 1/2" x 4".
		if a, b, ok := strings.Cut(w, "x"); ok && reConDigito.MatchString(a) && reConDigito.MatchString(b) {
			out = append(out, a, b)
		}
	}
	return out
}

// porEtiqueta son las variantes cuya etiqueta tiene lo que contestó: «el de
// 2x4» elige el «2" x 4" — 3,05 m». Gana la que tiene más de los números que
// dijo (la cantidad, «20», no está en ninguna y no molesta); si empatan, la
// que no tiene otros números («2"» le gana a «2 1/2"» si dijo «2
// pulgadas»). Sin números, las palabras: «la recta», «la blanca».
func porEtiqueta(vs []VarianteBot, eleccion, producto string) []VarianteBot {
	eleccion = conPulgadasDichas(eleccion)
	nombre := map[string]bool{}
	for _, w := range fichasDeEtiqueta(producto) {
		nombre[w] = true
	}
	var numeros, palabras []string
	for _, w := range fichasDeEtiqueta(eleccion) {
		switch {
		case reConDigito.MatchString(w):
			numeros = append(numeros, w)
		case len(w) > 2 && !nombre[w] && !reConectoresBot.MatchString(w):
			palabras = append(palabras, w)
		}
	}
	type conPuntaje struct {
		v              VarianteBot
		puntos, sobran int
	}
	var cs []conPuntaje
	mejor := 0
	for _, v := range vs {
		tiene := map[string]bool{}
		numerosDeLaEtiqueta := 0
		for _, w := range fichasDeEtiqueta(v.Label) {
			tiene[w] = true
			if reConDigito.MatchString(w) {
				numerosDeLaEtiqueta++
			}
		}
		c := conPuntaje{v: v}
		for _, n := range numeros {
			if tiene[n] {
				c.puntos += 10
			}
		}
		c.sobran = numerosDeLaEtiqueta - c.puntos/10
		if c.puntos == 0 {
			for _, w := range palabras {
				// En plural también: «bisagras rectas» es la «Recta».
				if tiene[w] || tiene[strings.TrimSuffix(w, "s")] || tiene[strings.TrimSuffix(w, "es")] {
					c.puntos++
				}
			}
		}
		cs = append(cs, c)
		mejor = max(mejor, c.puntos)
	}
	if mejor == 0 {
		return nil
	}
	var quedan []conPuntaje
	menosSobran := 1 << 30
	for _, c := range cs {
		if c.puntos == mejor {
			quedan = append(quedan, c)
			menosSobran = min(menosSobran, c.sobran)
		}
	}
	var out []VarianteBot
	for _, c := range quedan {
		if mejor < 10 || c.sobran == menosSobran {
			out = append(out, c.v)
		}
	}
	return out
}

var (
	reElLargo = regexp.MustCompile(`\b(largo|larga|largos|largas|grande|grandes|mas largo|mas larga)\b`)
	reElCorto = regexp.MustCompile(`\b(corto|corta|cortos|cortas|chico|chica|mas corto|mas corta)\b`)
)

// porLargo elige por el largo cuando contestan «el largo» o «el corto» entre
// medidas de distinto largo (el contramarco de 3,05 y el de 2,15).
func porLargo(vs []VarianteBot, eleccion string) []VarianteBot {
	t := asistente.Normalizar(eleccion)
	largo, corto := reElLargo.MatchString(t), reElCorto.MatchString(t)
	if largo == corto || len(vs) < 2 {
		return nil
	}
	mejor := vs[0].LargoMm
	for _, v := range vs {
		if (largo && v.LargoMm > mejor) || (corto && v.LargoMm < mejor) {
			mejor = v.LargoMm
		}
	}
	var out []VarianteBot
	for _, v := range vs {
		if v.LargoMm == mejor && mejor > 0 {
			out = append(out, v)
		}
	}
	if len(out) == len(vs) {
		return nil
	}
	return out
}

// motivoSinCotizar es lo que lee quien atiende en el aviso de la derivación,
// sin abrir la charla: qué pidió y por qué el bot no lo cotizó.
func motivoSinCotizar(p Presupuestar, razon porQueNoSeCotiza, c cantidadCotizada, v VarianteBot) string {
	pedido := formato.Decimal(p.Cantidad, 2)
	switch p.Unidad {
	case "m2":
		pedido += " m²"
	case "m":
		pedido += " m"
	case "u":
		pedido += " " + plural(int(p.Cantidad), "unidad", "unidades")
	}
	que := strings.TrimSpace(v.Label)
	switch razon {
	case sinMedidaCargada:
		return "Pidió " + pedido + " y la placa " + que + " no tiene medida cargada: no se cotizó."
	case pasaElTope:
		// Lo que hubiera salido, si es otra cosa que lo pedido: «1.000 m²
		// (211 placas)».
		if c.Convertida || c.PlacasAM2 || p.Unidad == "" {
			pedido += " (" + formato.Decimal(c.Cantidad, 2) + sufijoDeUnidad(c.Unidad)
			if sufijoDeUnidad(c.Unidad) == "" {
				pedido += " " + plural(int(c.Cantidad), nombreDeUnidad(c.Unidad), pluralDeUnidad(nombreDeUnidad(c.Unidad)))
			}
			pedido += ")"
		}
		return "Pidió " + pedido + ": pasa el tope del bot, revisalo."
	}
	return "Pidió " + pedido + " y se vende por " + nombreDeUnidad(c.Unidad) + ": no se cotizó."
}

// pluralDeUnidad: «placas», «unidades», «kilos».
func pluralDeUnidad(n string) string {
	if strings.HasSuffix(n, "d") {
		return n + "es"
	}
	return n + "s"
}

// sufijoDeUnidad es la unidad corta detrás de una cantidad en metros: «6 m²».
// Las unidades y las placas van sin nada, como siempre.
func sufijoDeUnidad(u string) string {
	switch u {
	case "metro_cuadrado":
		return " m²"
	case "metro_lineal":
		return " m"
	}
	return ""
}

// nombreDeUnidad es formatearUnidadLarga (lib/unidades.ts).
func nombreDeUnidad(u string) string {
	switch u {
	case "", "unidad":
		return "unidad"
	case "metro_lineal":
		return "metro"
	case "metro_cuadrado":
		return "metro cuadrado"
	case "kg":
		return "kilo"
	}
	return strings.ReplaceAll(u, "_", " ")
}

// aclaracionDeLaConversion le dice al cliente qué cubren las placas enteras:
// pidió 6 m² y dos placas de 1,83 × 2,60 son 9,52 m². Decir «2 placas
// (6 m²)» le haría creer que paga lo que pidió, y la discusión es en el
// mostrador con cola.
func aclaracionDeLaConversion(c cantidadCotizada) string {
	if c.EnTiras {
		return fmt.Sprintf(" Pediste %s: %s %s %s m.", c.Pedido, formato.Decimal(c.Cantidad, 2),
			plural(int(c.Cantidad), "tira entera cubre", "tiras enteras cubren"), formato.Decimal(c.Cubre, 2))
	}
	if c.PlacasAM2 {
		return fmt.Sprintf(" Pediste %s: son %s m².", c.Pedido, formato.Decimal(c.Cantidad, 2))
	}
	if !c.Convertida {
		return ""
	}
	return fmt.Sprintf(" Pediste %s: %s %s %s m².", c.Pedido, formato.Decimal(c.Cantidad, 2),
		plural(int(c.Cantidad), "placa entera cubre", "placas enteras cubren"), formato.Decimal(c.Cubre, 2))
}

// notaDelBot es la nota del presupuesto: lo que escribió el cliente y, si se
// pasó de m² a placas, la diferencia, para que quien lo revisa la vea antes
// de mandarlo.
func notaDelBot(p Presupuestar, c cantidadCotizada) string {
	nota := "Pedido por WhatsApp: «" + cortarJS(trimJS(p.Texto), 300) + "»"
	if c.Convertida {
		nota += fmt.Sprintf("\nPidió %s; se cotizan %s placas enteras, que cubren %s m².", c.Pedido,
			formato.Decimal(c.Cantidad, 2), formato.Decimal(c.Cubre, 2))
	}
	if c.PlacasAM2 {
		nota += fmt.Sprintf("\nPidió %s; se vende por m² y se cotizan %s m².", c.Pedido, formato.Decimal(c.Cantidad, 2))
	}
	if c.EnTiras {
		nota += fmt.Sprintf("\nPidió %s; se vende por tira y se cotizan %s tiras enteras, que cubren %s m.", c.Pedido,
			formato.Decimal(c.Cantidad, 2), formato.Decimal(c.Cubre, 2))
	}
	return nota
}

// elegirVariantes deja las medidas que coinciden con lo que dijeron.
func elegirVariantes(vs []VarianteBot, m asistente.Medida) []VarianteBot {
	if m.EspesorMm == 0 && m.LargoMm == 0 {
		return vs
	}
	var quedan []VarianteBot
	for _, v := range vs {
		if m.EspesorMm != 0 && v.EspesorMm != m.EspesorMm {
			continue
		}
		if m.LargoMm != 0 && !((v.LargoMm == m.LargoMm && v.AnchoMm == m.AnchoMm) || (v.LargoMm == m.AnchoMm && v.AnchoMm == m.LargoMm)) {
			continue
		}
		quedan = append(quedan, v)
	}
	return quedan
}

var argentina = func() *time.Location {
	l, err := time.LoadLocation("America/Argentina/Buenos_Aires")
	if err != nil {
		return time.FixedZone("ART", -3*3600)
	}
	return l
}()

// consultaDeCorte guarda el despiece como consulta de corte. Si no reconoce la
// placa, deja el texto con el link al cortador; si una pieza no entra, lo dice.
func (s *Servicio) consultaDeCorte(ctx context.Context, convID string, d asistente.Despiece, sitio, textoSinConsulta string) (string, *push.Aviso, error) {
	token, placa, motivo, err := s.cortar(ctx, d)
	if err != nil {
		return "", nil, err
	}
	sitio = strings.TrimRight(sitio, "/")
	if motivo != "" {
		return motivo + "\n\nPodés corregirlo en el cortador:\n" + sitio + asistente.EnlaceDelDespiece(d), nil, nil
	}
	if token == "" {
		return textoSinConsulta, nil, nil
	}
	n := 0
	for _, p := range d.Piezas {
		n += p.Cantidad
	}
	enlace := sitio + "/corte/c/" + token
	// Es una consulta, no un corte en la cola: lo revisa una persona y lo
	// pasa a corte. «Ya lo tiene el aserradero» prometía algo que no pasó.
	texto := fmt.Sprintf("Te armé el corte: %d %s en *%s*. Lo revisa una persona y te confirma precio y entrega por acá.\n\nEl plano:\n%s",
		n, plural(n, "pieza", "piezas"), placa, enlace)
	// La consulta queda atada a la conversación: «Pasar a corte» trae el
	// cliente y el teléfono.
	if _, err := s.pool.Exec(ctx, `update consultas_corte set whatsapp_conversacion_id = $2 where token = $1`, token, convID); err != nil {
		return "", nil, err
	}
	var nombre string
	_ = s.pool.QueryRow(ctx, `select coalesce(cu.nombre, c.display_name, 'Cliente de WhatsApp') from whatsapp_conversaciones c
		left join customers cu on cu.id = c.customer_id where c.id = $1`, convID).Scan(&nombre)
	aviso := &push.Aviso{Titulo: "Corte por WhatsApp", Cuerpo: fmt.Sprintf("%s: %d %s en %s. Confirmale precio y entrega.", nombre, n, plural(n, "pieza", "piezas"), placa),
		URL: "/corte/c/" + token, Etiqueta: "corte-" + token, Pantalla: "/admin/cortes"}
	return texto, aviso, nil
}

// corteQueMando lee el corte que el cliente armó en el sitio y mandó por
// acá: lo ata a la conversación y avisa, para que una persona lo pase a
// corte con su cliente. Un enlace que no existe vuelve sin texto.
func (s *Servicio) corteQueMando(ctx context.Context, convID, token string) (string, *push.Aviso, error) {
	var material string
	var piezas int
	err := s.pool.QueryRow(ctx, `
		update consultas_corte c set whatsapp_conversacion_id = coalesce(c.whatsapp_conversacion_id, $2)
		 where c.token = $1
		returning c.material,
			(coalesce((select sum((x->>'cantidad')::numeric) from jsonb_array_elements(c.piezas) x), 0)
			 + coalesce((select sum((x->>'cantidad')::numeric) from consultas_corte_grupos g, jsonb_array_elements(g.piezas) x
			             where g.consulta_id = c.id), 0))::int`, token, convID).Scan(&material, &piezas)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	var nombre string
	_ = s.pool.QueryRow(ctx, `select coalesce(cu.nombre, c.display_name, 'Cliente de WhatsApp') from whatsapp_conversaciones c
		left join customers cu on cu.id = c.customer_id where c.id = $1`, convID).Scan(&nombre)
	texto := fmt.Sprintf("Recibimos tu corte: %d %s en *%s*. Lo revisa una persona y te confirma precio y entrega por acá.",
		piezas, plural(piezas, "pieza", "piezas"), material)
	aviso := &push.Aviso{Titulo: "Corte por WhatsApp", Cuerpo: fmt.Sprintf("%s mandó su corte: %d %s en %s. Pasalo a corte.", nombre, piezas, plural(piezas, "pieza", "piezas"), material),
		URL: "/corte/c/" + token, Etiqueta: "corte-" + token, Pantalla: "/admin/cortes"}
	return texto, aviso, nil
}
