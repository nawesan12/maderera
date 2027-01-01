package whatsapp

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"mjbj/internal/asistente"
	"mjbj/internal/formato"
	"mjbj/internal/jsmath"
)

// El carrito del bot (Nahuel, 22/12/2026: «estaría bueno que el mismo bot
// también pueda armar carritos y que la persona solo tenga que entrar al
// link y pagar»; y «el link sale directo del bot después de que la persona
// confirma que ya no quiere agregar nada más»).
//
// Lo que el cliente pide **con cantidad** y con la medida clara («quiero 3
// placas de melamina blanca de 18», «dame 10») se suma al carrito de la
// conversación con el precio de la lista general —el mismo del presupuesto
// del bot, IVA incluido— y el bot contesta con el renglón, el total y
// «¿Algo más?». Con el carrito abierto, todo lo que pida con la medida clara
// también va al carrito. Se corrige («mejor 3»), se saca («sacá el MDF»), se
// mira («¿qué llevo?») y se vacía. Con «listo» pregunta lo mínimo —retiro en
// qué sucursal o envío a qué zona y dirección, y el nombre si no lo tiene—,
// crea el pedido sin pasar por una persona y manda el enlace con el token,
// donde se paga. La pregunta de precio sin cantidad («¿cuánto sale el
// fenólico de 18?») sigue siendo el presupuesto en revisión de siempre.
//
// Lo que no puede ir solo —sin precio, una fracción que el producto no
// vende, un corte, un flete que se cotiza, la sucursal sin stock— pasa a una
// persona como antes, con el motivo y lo que tenía en el carrito.
//
// Esto es puro: lo usan resolverTexto (con la base) y la conversación
// simulada (el banco y bot.iamnaw.dev), cada una con su FuenteDelSimulador.

// CarritoBot es el pedido que el bot arma en la charla.
type CarritoBot struct {
	Items []ItemCarritoBot `json:"items,omitempty"`
	// Ultimo es el renglón que se tocó último: «mejor 3» es ese.
	Ultimo int `json:"ultimo,omitempty"`
	// Paso es lo que el bot preguntó para cerrar el pedido: "entrega",
	// "sucursal", "zona", "direccion" o "nombre". Vacío: se sigue sumando.
	Paso      string `json:"paso,omitempty"`
	Entrega   string `json:"entrega,omitempty"` // retiro | envio
	Sucursal  string `json:"sucursal,omitempty"`
	Zona      string `json:"zona,omitempty"`
	Direccion string `json:"direccion,omitempty"`
	Nombre    string `json:"nombre,omitempty"`
	// Factura es el CUIT que dio para la factura («Factura A: CUIT …»): va
	// a las notas del pedido. Cuit, el número; ConCondicion, si dijo la
	// condición frente al IVA (si no, se le preguntó).
	Factura      string `json:"factura,omitempty"`
	Cuit         string `json:"cuit,omitempty"`
	ConCondicion bool   `json:"conCondicion,omitempty"`
}

// ItemCarritoBot es un renglón del carrito.
type ItemCarritoBot struct {
	Slug        string `json:"slug"`
	VarianteID  string `json:"varianteId"`
	Descripcion string `json:"descripcion"`
	// Cantidad y Unidad son las de la línea del pedido (la unidad de venta).
	Cantidad float64 `json:"cantidad"`
	Unidad   string  `json:"unidad"`
	// Precio es el unitario de la lista general, IVA incluido (el de la
	// parte de la placa, si es una fracción).
	Precio       float64 `json:"precio"`
	Presentacion string  `json:"presentacion,omitempty"`
	// Pedido es lo que pidió, para volver a armarlo con otra cantidad.
	Pedido Presupuestar `json:"pedido"`
}

func (i ItemCarritoBot) subtotal() float64 { return jsmath.Redondear2(float64(i.Precio * i.Cantidad)) }

// mismo: es la misma medida del mismo producto, vendida igual.
func (i ItemCarritoBot) mismo(o ItemCarritoBot) bool {
	return i.Slug == o.Slug && i.VarianteID == o.VarianteID && i.Presentacion == o.Presentacion && i.Unidad == o.Unidad
}

// abierto: hay algo en el carrito.
func (c *CarritoBot) abierto() bool { return c != nil && len(c.Items) > 0 }

// Subtotal es la suma de los renglones, sin el flete.
func (c *CarritoBot) Subtotal() float64 {
	t := 0.0
	for _, i := range c.Items {
		t += i.subtotal()
	}
	return jsmath.Redondear2(t)
}

// renglon es «3 × Melamina Blanca 2750 x 1830 — 18mm».
func (i ItemCarritoBot) renglon() string {
	return formato.Decimal(i.Cantidad, 2) + sufijoDeUnidad(i.Unidad) + " × " + i.Descripcion
}

// TopeDelRenglon es lo más que lleva un renglón del carrito del bot, sumado
// en todos los mensajes: el tope de 200 era por mensaje, y «200 placas» tres
// veces dejaba 600 reservadas sin que nadie las viera (revisión de
// seguridad, 22/12/2026). Lo mismo valida checkout.PedidoPorWhatsapp.
func TopeDelRenglon(unidad string) float64 {
	switch unidad {
	case "metro_cuadrado", "metro_lineal", "kg":
		return topeMetrosBot
	}
	return topeUnidadesBot
}

// cabe: sumado a lo que ya hay de esa medida, el renglón no pasa el tope.
func (c *CarritoBot) cabe(it ItemCarritoBot) bool {
	total := it.Cantidad
	for _, y := range c.Items {
		if y.mismo(it) {
			total += y.Cantidad
		}
	}
	return total > 0 && total <= TopeDelRenglon(it.Unidad)
}

// motivoDelTope es por qué un renglón no entra solo en el carrito.
func motivoDelTope(it ItemCarritoBot) string {
	return "Supera el tope del carrito del bot: " + it.Descripcion + " (más de " + formato.Decimal(TopeDelRenglon(it.Unidad), 0) + sufijoDeUnidad(it.Unidad) + " en el pedido)."
}

// sumar agrega un renglón (o suma la cantidad, si esa medida ya estaba) y
// devuelve cómo quedó. Quien llama mira antes que quepa (cabe).
func (c *CarritoBot) sumar(it ItemCarritoBot) ItemCarritoBot {
	for k := range c.Items {
		if c.Items[k].mismo(it) {
			c.Items[k].Cantidad = jsmath.Redondear2(float64(c.Items[k].Cantidad + it.Cantidad))
			c.Items[k].Precio = it.Precio
			c.Ultimo = k
			return c.Items[k]
		}
	}
	c.Items = append(c.Items, it)
	c.Ultimo = len(c.Items) - 1
	return it
}

// textoDelCarrito es el carrito como se lo muestra: un renglón por producto
// con su subtotal, y el total.
func textoDelCarrito(c *CarritoBot) string {
	var b strings.Builder
	b.WriteString("Tu pedido:")
	for k, i := range c.Items {
		if k == 12 {
			fmt.Fprintf(&b, "\n• y %d más", len(c.Items)-k)
			break
		}
		fmt.Fprintf(&b, "\n• %s — %s", i.renglon(), formato.Importe(i.subtotal()))
	}
	fmt.Fprintf(&b, "\n*Total: %s*", formato.Importe(c.Subtotal()))
	return strings.ReplaceAll(b.String(), "\u00a0", " ")
}

// preguntaAlgoMas es el cierre de cada respuesta del carrito.
const preguntaAlgoMas = "¿Algo más? Si ya está, decime *listo* y te paso el link para pagar."

// pieDelCarrito es lo que va al final de una respuesta que tocó el carrito:
// el carrito entero y «¿Algo más?». Con un solo renglón que la respuesta
// ya nombra («Anotado: *3 × Melamina…* ($ 253.500).»), la lista lo repetía:
// va solo la pregunta.
func pieDelCarrito(c *CarritoBot, dicho string) string {
	if !c.abierto() {
		return "El pedido quedó vacío. Cuando quieras, decime qué necesitás: producto, medida y cantidad."
	}
	todos := true
	for _, i := range c.Items {
		todos = todos && strings.Contains(dicho, "*"+i.renglon()+"*")
	}
	switch {
	case todos && len(c.Items) == 1:
		return preguntaAlgoMas
	case todos:
		return "*Total: " + importe(c.Subtotal()) + "*\n\n" + preguntaAlgoMas
	}
	return textoDelCarrito(c) + "\n\n" + preguntaAlgoMas
}

// resumenDelCarrito es el carrito en una línea, para el motivo que lee la
// persona cuando el bot le pasa la charla.
func resumenDelCarrito(c *CarritoBot) string {
	if !c.abierto() {
		return ""
	}
	var rs []string
	for _, i := range c.Items {
		rs = append(rs, i.renglon())
	}
	return "Tenía en el carrito: " + strings.Join(rs, " · ") + " (" + strings.ReplaceAll(formato.Importe(c.Subtotal()), "\u00a0", " ") + ")."
}

func importe(v float64) string { return strings.ReplaceAll(formato.Importe(v), "\u00a0", " ") }

// itemDeLaDecision es el renglón que sale de un pedido de precio resuelto.
func itemDeLaDecision(p Presupuestar, dec decisionPresupuesto) (ItemCarritoBot, bool) {
	if dec.Variante == nil {
		return ItemCarritoBot{}, false
	}
	precio := dec.Variante.Precio
	if dec.Presentacion != "" {
		precio = dec.PrecioUnitario
	}
	n, err := strconv.ParseFloat(precio, 64)
	if err != nil || !(n > 0) || dec.Cantidad.Cantidad <= 0 {
		return ItemCarritoBot{}, false
	}
	q := p
	q.Texto, q.Hecho, q.Visto, q.Preguntado, q.Repreguntado, q.Repregunta = "", false, false, false, false, ""
	if q.Unidad == "" {
		// Sin cantidad dicha va una: «mejor 3» después es la cantidad, no
		// el espesor.
		q.Cantidad, q.Unidad = 1, "u"
	}
	return ItemCarritoBot{Slug: p.Slug, VarianteID: dec.Variante.ID, Descripcion: dec.Descripcion, Cantidad: dec.Cantidad.Cantidad,
		Unidad: dec.Cantidad.Unidad, Precio: n, Presentacion: dec.Presentacion, Pedido: q}, true
}

// alCarrito suma al carrito lo que pidió —y lo demás del mismo mensaje—, si
// va al carrito: con la cantidad dicha, o con el carrito ya abierto. Todo o
// nada: si un renglón no sale solo (falta la medida, no tiene precio), sigue
// el camino de siempre con el pedido entero. ok: se sumó.
func alCarrito(f FuenteDelSimulador, d DatosBot, r RespuestaBot, c *CarritoBot) (RespuestaBot, bool) {
	p := r.Presupuestar
	if p == nil || c == nil || r.ConCorte || (p.Unidad == "" && !c.abierto()) {
		return r, false
	}
	// «¿Tienen 30 placas de OSB en stock?» pregunta si hay, no pide: sigue
	// el presupuesto, que mira una persona.
	if !c.abierto() && preguntaStock(p.Texto) {
		return r, false
	}
	// «y 2 de fenólico de 18» con el carrito abierto: el número del
	// principio es la cantidad (revisión del 22/12/2026: anotaba 1).
	if p.Unidad == "" {
		if g := reCantidadDelRenglon.FindStringSubmatch(asistente.Normalizar(p.Texto)); g != nil {
			if n := asistente.Numero(g[1]); n > 0 && n <= topeUnidadesBot {
				q := *p
				q.Cantidad, q.Unidad = n, "u"
				p = &q
			}
		}
	}
	fi := f.Ficha(p.Slug)
	if fi == nil {
		return r, false
	}
	dec := decidirPresupuesto(*fi, *p)
	it, ok := itemDeLaDecision(*p, dec)
	if !ok {
		return r, false
	}
	// «¿Y cuánto sale el MDF de 18?» con el carrito abierto: el precio, sin
	// anotarlo (banco del 23/12/2026: lo sumaba solo, de a uno). Con
	// «dame 2» después, va al carrito: queda como lo que se le mostró.
	if p == r.Presupuestar && p.Unidad == "" && len(r.Ademas) == 0 && preguntaPrecio(p.Texto) {
		visto := *p
		visto.Visto, visto.Hecho, visto.Cantidad, visto.Unidad = true, false, 0, ""
		r.Texto = "*" + it.Descripcion + "*: " + importe(it.Precio) + " " + porUnidadDeVenta(it.Unidad) + ". " + cuantosTeAnoto(it.Unidad) +
			" Si no, decime *listo* y te paso el link para pagar."
		r.Presupuestar, r.Ademas, r.Carrito, r.Pregunta = nil, nil, false, true
		r.Entendio = asistente.Precio
		r.Estado.Pendiente, r.Estado.Ultimo, r.Estado.VistoAntes, r.Estado.Eligiendo, r.Estado.Opciones = nil, nil, nil, false, nil
		r.Estado.Visto = &visto
		return r, true
	}
	items := []ItemCarritoBot{it}
	// «3 placas y media»: tres enteras y una media (banco del 23/12/2026:
	// anotaba las tres y la media se perdía). Si la media no se vende, no
	// va solo: lo arma una persona.
	if it.Presentacion == "" && it.Unidad == "placa" && reYMedia.MatchString(asistente.Normalizar(p.Texto)) {
		q := *p
		q.Fraccion, q.Cantidad, q.Unidad = "1/2", 1, "u"
		media, ok := itemDeLaDecision(q, decidirPresupuesto(*fi, q))
		if !ok || media.Presentacion == "" {
			return r, false
		}
		items = append(items, media)
	}
	aclaracion := aclaracionDeLaConversion(dec.Cantidad)
	for _, x := range r.Ademas {
		otro, ok := renglonAlCarrito(f, d, x)
		if !ok {
			return r, false
		}
		items = append(items, otro)
	}
	for _, i := range items {
		if !c.cabe(i) {
			// Un pedido así lo arma una persona: no se reserva solo.
			r = derivar(RespuestaBot{Entendio: asistente.Persona, Estado: EstadoBot{Consulta: r.Estado.Consulta}}, d, p.Texto)
			r.Motivo = motivoDelTope(i)
			return r, true
		}
	}
	var lineas []string
	for _, i := range items {
		antes := 0.0
		for _, y := range c.Items {
			if y.mismo(i) {
				antes = y.Cantidad
			}
		}
		quedo := c.sumar(i)
		linea := "*" + i.renglon() + "* (" + importe(i.subtotal()) + ")"
		if antes > 0 {
			linea += ": ahora van " + formato.Decimal(quedo.Cantidad, 2) + sufijoDeUnidad(quedo.Unidad)
		}
		lineas = append(lineas, linea)
	}
	c.Paso = ""
	if len(lineas) == 1 {
		r.Texto = "Anotado: " + lineas[0] + "." + aclaracion
	} else {
		r.Texto = "Anotado:\n• " + strings.Join(lineas, "\n• ")
	}
	r.Presupuestar, r.Ademas, r.Carrito, r.Pregunta = nil, nil, true, false
	r.Entendio = asistente.Precio
	r.Estado.Pendiente, r.Estado.Ultimo, r.Estado.Visto, r.Estado.VistoAntes, r.Estado.Eligiendo, r.Estado.Opciones = nil, nil, nil, nil, false, nil
	return r, true
}

// porUnidadDeVenta: «la placa», «el metro», «c/u».
func porUnidadDeVenta(unidad string) string {
	switch unidad {
	case "placa":
		return "la placa"
	case "tira":
		return "la tira"
	case "metro_lineal":
		return "el metro"
	case "metro_cuadrado":
		return "el m²"
	case "kg":
		return "el kilo"
	}
	return "c/u"
}

func cuantosTeAnoto(unidad string) string {
	switch unidad {
	case "metro_lineal":
		return "¿Cuántos metros te anoto?"
	case "metro_cuadrado":
		return "¿Cuántos m² te anoto?"
	case "kg":
		return "¿Cuántos kilos te anoto?"
	}
	return "¿Cuántas te anoto?"
}

// renglonAlCarrito resuelve otro renglón del mismo mensaje («y 2 de
// melamina blanca de 18»), con el catálogo, como si lo hubiera pedido solo.
func renglonAlCarrito(f FuenteDelSimulador, d DatosBot, texto string) (ItemCarritoBot, bool) {
	est := EstadoBot{PidioPrecio: true}
	r := Responder(texto, est, d, false)
	if r.Buscar != "" || r.Rubro != "" {
		d.Productos = f.Buscar(r.Buscar, r.Rubro)
		r = Responder(texto, est, d, true)
	}
	if r.Presupuestar == nil || r.ConCorte || len(r.Ademas) > 0 {
		return ItemCarritoBot{}, false
	}
	p := *r.Presupuestar
	// «… y 2 de OSB 15»: el número del principio es la cantidad.
	if g := reCantidadDelRenglon.FindStringSubmatch(asistente.Normalizar(texto)); g != nil && p.Unidad == "" {
		if n := asistente.Numero(g[1]); n > 0 && n <= topeUnidadesBot {
			p.Cantidad, p.Unidad = n, "u"
		}
	}
	fi := f.Ficha(p.Slug)
	if fi == nil {
		return ItemCarritoBot{}, false
	}
	return itemDeLaDecision(p, decidirPresupuesto(*fi, p))
}

// reYMedia: «3 placas y media», «dos y media de MDF».
var reYMedia = regexp.MustCompile(`\b(?:\d{1,3}|una)\s+(?:placas?\s+)?y\s+media\b`)

var reCantidadDelRenglon = regexp.MustCompile(`^(?:y\s+|mas\s+)?(\d{1,3})\s+(?:de|del)\b`)

// reSumaAlCarrito: con el carrito abierto, «y 3 de MDF», «sumame 2
// tirantes», «agregá una bisagra» es otro renglón, aunque no diga «cuánto
// sale».
var reSumaAlCarrito = regexp.MustCompile(`^(?:(?:y|mas|tambien|ademas|agrega(?:me|le)?|suma(?:me|le)?|anota(?:me|le)?|pone(?:me|le)?|dame|quiero|necesito|falta(?:n)?)\s+)*(?:\d{1,3}|un|una)\s+\S`)

// conElCarritoEnContexto: con el carrito abierto, lo que pide con cantidad
// es un pedido (Responder lo arma como un pedido de precio).
func conElCarritoEnContexto(texto string, est EstadoBot, c *CarritoBot) EstadoBot {
	if c.abierto() && reSumaAlCarrito.MatchString(asistente.Corregir(asistente.Normalizar(cantidadesDichas(texto)))) {
		est.PidioPrecio = true
	}
	return est
}

// --- lo que dice el cliente con el carrito abierto ---

// limpiarParaElCarrito deja el texto como se compara: sin tildes, sin
// signos y sin las muletillas de cortesía.
func limpiarParaElCarrito(texto string) string {
	t := asistente.Corregir(asistente.Normalizar(cantidadesDichas(texto)))
	t = strings.NewReplacer(",", " ", ".", " ", "!", " ", "?", " ", ";", " ").Replace(t)
	t = strings.Join(strings.Fields(t), " ")
	t = reCortesiaCarrito.ReplaceAllString(t, "")
	return strings.TrimSpace(strings.Join(strings.Fields(t), " "))
}

var reCortesiaCarrito = regexp.MustCompile(`(?:^|\s)(?:muchas gracias|mil gracias|gracias|por favor|porfa|xfa|che|bueno|buenisimo|dale|ok|okey|perfecto|genial|joya|barbaro)(?:\s|$)`)

// reListo: no quiere sumar nada más.
var reListo = regexp.MustCompile(`^(?:si\s+)?(?:listo|ya esta|ya estaria|ya fue|nada mas|nada|no|nop|nope|no nada mas|no nada|no eso es todo|no es todo|no por ahora|nada por ahora|nada mas por ahora|eso es todo|eso seria todo|es todo|seria todo|eso nomas|eso seria|eso solo|solo eso|con eso esta bien|con eso alcanza|con eso estamos|con eso|asi esta bien|esta bien asi|asi esta|no quiero nada mas|no necesito nada mas|ninguna otra cosa|nada mas que eso|cerralo|cerramos|terminamos|termine)(?:\s+(?:listo|nada mas|eso es todo|es todo|seria todo|ya esta|por ahora))*(?:\s+(?:pasame|mandame|manda|pasa|enviame)\s+(?:el\s+)?(?:link|enlace)(?:\s+(?:para|de)\s+pagar)?)?$`)

// rePagar: pide el enlace o pagar, que es lo mismo que «listo».
var rePagar = regexp.MustCompile(`^(?:(?:listo|ya esta)\s+)?(?:pasame|mandame|manda|pasa|enviame|quiero|dame)\s+(?:el\s+)?(?:link|enlace)(?:\s+(?:para|de)\s+pagar)?$|^(?:quiero\s+)?pagar$|^(?:como|donde)\s+(?:te\s+)?pago$|^cerra(?:me)?\s+el\s+pedido$`)

func diceListo(texto string) bool {
	t := limpiarParaElCarrito(texto)
	return reListo.MatchString(t) || rePagar.MatchString(t)
}

// reVerCarritoVacio: pregunta qué lleva, con nada anotado. Más angosta que
// reVerCarrito: «¿y media placa cuánto sería?» no es esto.
var reVerCarritoVacio = regexp.MustCompile(`^(?:y )?(?:que llevo|que tengo en el (?:carrito|pedido)|que (?:me )?anotaste|(?:ver|mostrame|pasame) (?:el|mi) carrito|mi carrito|que hay en (?:el|mi) (?:carrito|pedido))\s*\??$`)

// reVerCarrito: quiere ver lo que lleva.
var reVerCarrito = regexp.MustCompile(`\b(?:que llevo|que tengo(?: en el (?:carrito|pedido))?|que (?:hay|va) en el (?:carrito|pedido)|que (?:me )?anotaste|que pedi|como (?:va|viene|queda|quedo) (?:el|mi) (?:carrito|pedido)|(?:ver|mostrame|pasame|decime|repetime) (?:el|mi) (?:carrito|pedido|total)|(?:el|mi) carrito|cuanto (?:es|seria|da|va|sale|queda)(?: el)? (?:total|todo)|cuanto (?:va|llevo|vamos)|el total|total)\b|\bcuanto\b.*\b(?:todo|hasta ahora|hasta aca|en total|va dando|me va|vamos|llevo|seria|serian|queda|da)\b`)

// reVaciar: quiere empezar de cero.
var reVaciar = regexp.MustCompile(`\b(?:vacia(?:r|lo|me)?(?: el (?:carrito|pedido))?|borra(?:r|me)? todo|saca(?:r|me)? todo|quita(?:r|me)? todo|empez(?:ar|emos) de (?:nuevo|cero)|arranc(?:ar|emos|amos) de (?:nuevo|cero)|olvidate de todo|cancela(?:r|lo)? (?:el (?:carrito|pedido)|todo)|no quiero nada)\b`)

// reSacar: «sacá el MDF», «quitá la melamina», «sin el fenólico».
var reSacar = regexp.MustCompile(`^(?:y\s+|no\s+|mejor\s+)*(?:saca(?:me|le|lo|la)?|sacar|quita(?:me|le|lo|la)?|quitar|borra(?:me|le|lo|la)?|borrar|elimina(?:me|r)?|ya no quiero|no quiero|sin)\s+(?:el|la|los|las|lo|de|del)?\s*(.+)$`)

// reCambiarCantidad: «mejor 3», «que sean 5», «poné 4 del fenólico», «del
// MDF mejor 2», «cambialo a 6».
var (
	reCantidadAntes   = regexp.MustCompile(`^(?:no\s+)?(?:mejor|que sean|sean|son|pone(?:me|le)?|cambia(?:me|lo|la|le)?(?:\s+a)?|deja(?:me|lo|la)?\s+en|en vez de\s+\d+\s*)\s+(\d+(?:[.,]\d+)?)(?:\s+(?:placas?|unidades?|tiras?|tirantes?|m2|metros?(?: cuadrados)?|kilos?|kg))?(?:\s+(?:de|del|de la|de los|de las)\s+(.+?))?(?:\s+mejor)?$`)
	reCantidadDespues = regexp.MustCompile(`^(?:y\s+)?(?:de|del|de la|de los|de las|el|la|los|las)\s+(.+?)\s+(?:mejor|pone(?:me|le)?|que sean|sean|son|dejalo en|deja(?:me)? en|cambia(?:lo|la)? a)\s+(\d+(?:[.,]\d+)?)(?:\s+(?:placas?|unidades?|tiras?|m2|metros?|kilos?))?$`)
)

// reCorrigeMedida: «no perdón, la melamina de 15», «me equivoqué, el MDF es
// de 18». El grupo es lo que nombra, sin la muletilla.
var reCorrigeMedida = regexp.MustCompile(`^(?:(?:no|perdon|perdona|mejor|me equivoque|era|eran|corrijo|en realidad|quise decir)\s+)+(.+)$`)

// itemsNombrados son los renglones que nombra el texto («el mdf», «la
// melamina negra», «los tirantes»): todas las palabras que pesan, en la
// descripción o en el slug.
func itemsNombrados(c *CarritoBot, que string) []int {
	var palabras []string
	for _, w := range strings.Fields(asistente.Normalizar(que)) {
		if len(w) < 3 || reConectoresBot.MatchString(w) {
			continue
		}
		palabras = append(palabras, w)
	}
	if len(palabras) == 0 {
		return nil
	}
	var out []int
	for k, i := range c.Items {
		donde := asistente.Normalizar(i.Descripcion + " " + strings.ReplaceAll(i.Slug, "-", " "))
		todas := true
		for _, w := range palabras {
			if !palabraEnElCarrito(donde, w) {
				todas = false
				break
			}
		}
		if todas {
			out = append(out, k)
		}
	}
	return out
}

// palabraEnElCarrito: la palabra, en singular o sin la «es» del plural.
func palabraEnElCarrito(donde, w string) bool {
	for _, f := range []string{w, strings.TrimSuffix(w, "s"), strings.TrimSuffix(w, "es")} {
		if len(f) >= 3 && strings.Contains(donde, f) {
			return true
		}
	}
	return false
}

// accionCarrito es lo que el carrito decidió de un mensaje.
type accionCarrito int

const (
	// carritoNada: no es para el carrito; sigue Responder.
	carritoNada accionCarrito = iota
	// carritoContesta: Texto es la respuesta (y el carrito ya cambió).
	carritoContesta
	// carritoPedido: están todos los datos: hay que crear el pedido.
	carritoPedido
	// carritoPersona: no sale solo (el flete se cotiza, otra zona): pasa a
	// una persona con Motivo.
	carritoPersona
)

// respuestaCarrito es la acción con su texto (o el motivo, si pasa a una
// persona).
type respuestaCarrito struct {
	accion accionCarrito
	texto  string
	motivo string
	// pie: la respuesta tocó el carrito y va con el carrito y «¿Algo más?».
	pie bool
}

// responderCarrito decide qué hacer con un mensaje cuando el carrito está
// abierto: verlo, sacar, cambiar una cantidad, vaciarlo, cerrarlo, o
// contestar lo que se le preguntó para cerrarlo. nombre es el que ya se
// sabe del cliente (la ficha o el perfil de WhatsApp); vacío, se pregunta.
func responderCarrito(f FuenteDelSimulador, texto string, c *CarritoBot, est EstadoBot, d DatosBot, nombre string) respuestaCarrito {
	if !c.abierto() {
		// «¿Qué llevo?» sin nada anotado: se le dice, en vez de «no lo
		// encontré» (recorrido del bot, 1/1/2027).
		if t := asistente.Normalizar(texto); reVerCarritoVacio.MatchString(t) && !nombraProducto(t) {
			if est.Ultimo != nil {
				return respuestaCarrito{accion: carritoContesta, texto: "Lo que pediste va en el presupuesto: lo revisa una persona y te lo manda por acá. Si querés sumar algo, decime producto, medida y cantidad."}
			}
			return respuestaCarrito{accion: carritoContesta, texto: "Todavía no anotaste nada. Decime producto, medida y cantidad —por ejemplo «3 placas de melamina blanca de 18»— y te lo anoto."}
		}
		return respuestaCarrito{}
	}
	t := limpiarParaElCarrito(texto)
	if t == "" {
		return respuestaCarrito{}
	}
	pregunta := strings.Contains(texto, "?")
	// Dio el CUIT sin la condición y se le preguntó: «responsable
	// inscripto», «monotributo».
	if c.Cuit != "" && !c.ConCondicion && len(strings.Fields(t)) <= 6 && !pregunta {
		if cond := condicionDicha(texto); cond != "" {
			df := DatosFiscalesBot{Cuit: c.Cuit, Condicion: cond}
			return respuestaCarrito{accion: carritoContesta, texto: df.conElCarrito(c), pie: true}
		}
	}
	// Lo que se le preguntó para cerrar va primero: «Casa Central», «Alem
	// 3200», «Marta».
	if c.Paso != "" {
		if r, ok := contestarPaso(f, texto, t, c, d, nombre); ok {
			return r
		}
	}
	switch {
	case reVaciar.MatchString(t) && !pregunta:
		*c = CarritoBot{}
		return respuestaCarrito{accion: carritoContesta, texto: "Listo, vacié el pedido. Cuando quieras, decime qué necesitás: producto, medida y cantidad."}
	case diceListo(texto):
		return cerrarCarrito(f, c, d, nombre)
	}
	if g := reSacar.FindStringSubmatch(t); g != nil && !pregunta {
		que := strings.TrimSpace(g[1])
		// «Sacame uno de los tirantes», «sacale 2 al MDF»: unos menos, no
		// el renglón entero (banco del 23/12/2026: decía «No tengo eso»).
		if h := reUnosDe.FindStringSubmatch(que); h != nil {
			if n := numeroDicho(h[1]); n > 0 {
				if ks := itemsNombrados(c, h[2]); len(ks) == 1 {
					return cambiarCantidad(f, c, ks[0], c.Items[ks[0]].Cantidad-n)
				}
			}
		}
		ks := itemsNombrados(c, que)
		switch {
		case len(ks) == 1:
			sacado := c.Items[ks[0]]
			c.Items = append(c.Items[:ks[0]], c.Items[ks[0]+1:]...)
			c.Ultimo, c.Paso = max(0, len(c.Items)-1), ""
			return respuestaCarrito{accion: carritoContesta, texto: "Saqué *" + sacado.renglon() + "*.", pie: true}
		case len(ks) > 1:
			var rs []string
			for _, k := range ks {
				rs = append(rs, "• "+c.Items[k].renglon())
			}
			return respuestaCarrito{accion: carritoContesta, texto: "¿Cuál saco?\n" + strings.Join(rs, "\n")}
		case nombraAlgo(que):
			return respuestaCarrito{accion: carritoContesta, texto: "No tengo eso en el pedido.", pie: true}
		}
	}
	// Se le preguntó otra cosa (la medida de otro producto, cuál de una
	// lista, cuántos del que se le mostró): «18» y «10» son la respuesta a
	// eso, no una corrección del carrito.
	esperaOtra := est.Pendiente != nil || est.Eligiendo || est.Visto != nil
	// «no perdón, de 15», «mejor 3», «y en 15?»: lo último que se anotó,
	// corregido (o, con «y …», otro igual en esa medida).
	if k := c.Ultimo; k >= 0 && k < len(c.Items) && !esperaOtra {
		if q := seguirPresupuesto(texto, c.Items[k].Pedido); q != nil {
			if fi := f.Ficha(q.Slug); fi != nil {
				dec := decidirPresupuesto(*fi, *q)
				if nuevo, ok := itemDeLaDecision(*q, dec); ok {
					c.Paso = ""
					if strings.HasPrefix(t, "y ") {
						if !c.cabe(nuevo) {
							return respuestaCarrito{accion: carritoPersona, motivo: motivoDelTope(nuevo)}
						}
						quedo := c.sumar(nuevo)
						return respuestaCarrito{accion: carritoContesta, texto: "Anotado: *" + quedo.renglon() + "* (" + importe(quedo.subtotal()) + ")." + aclaracionDeLaConversion(dec.Cantidad), pie: true}
					}
					c.Items[k] = nuevo
					return respuestaCarrito{accion: carritoContesta, texto: "Cambiado: *" + nuevo.renglon() + "* (" + importe(nuevo.subtotal()) + ")." + aclaracionDeLaConversion(dec.Cantidad), pie: true}
				}
			}
		}
	}
	// «no perdón, la melamina de 15»: la medida de uno que nombra.
	if g := reCorrigeMedida.FindStringSubmatch(t); g != nil && !pregunta {
		if ks := itemsNombrados(c, g[1]); len(ks) == 1 {
			if m := asistente.Entender(texto).Medida; m.EspesorMm != 0 || m.LargoMm != 0 {
				it := c.Items[ks[0]]
				q := it.Pedido
				q.Medida, q.Eleccion, q.Opcion, q.Criterio = m, "", 0, ""
				if fi := f.Ficha(it.Slug); fi != nil {
					dec := decidirPresupuesto(*fi, q)
					if nuevo, ok := itemDeLaDecision(q, dec); ok {
						c.Items[ks[0]] = nuevo
						c.Ultimo, c.Paso = ks[0], ""
						return respuestaCarrito{accion: carritoContesta, texto: "Cambiado: *" + nuevo.renglon() + "* (" + importe(nuevo.subtotal()) + ").", pie: true}
					}
					if dec.Pregunta != "" {
						return respuestaCarrito{accion: carritoContesta, texto: "No tengo *" + it.Descripcion + "* en esa medida. " + dec.Pregunta}
					}
				}
			}
		}
	}
	// «y una media también»: media placa de lo último que se anotó
	// (recorrido del bot, 1/1/2027: se perdía). Si ese producto no se vende
	// por la mitad, lo ve una persona.
	if g := reYUnaMedia.FindStringSubmatch(t); g != nil && !esperaOtra {
		if k := c.Ultimo; k >= 0 && k < len(c.Items) && c.Items[k].Presentacion == "" {
			it := c.Items[k]
			q := it.Pedido
			q.Fraccion, q.Cantidad, q.Unidad = "1/2", numeroDicho(g[1]), "u"
			q.Texto = "media placa"
			if fi := f.Ficha(it.Slug); fi != nil {
				dec := decidirPresupuesto(*fi, q)
				media, ok := itemDeLaDecision(q, dec)
				if !ok || media.Presentacion == "" {
					return respuestaCarrito{accion: carritoPersona, motivo: "Pidió media placa de " + it.Descripcion + " y no salió sola." + nombreDelMotivo(dec)}
				}
				if !c.cabe(media) {
					return respuestaCarrito{accion: carritoPersona, motivo: motivoDelTope(media)}
				}
				quedo := c.sumar(media)
				c.Paso = ""
				return respuestaCarrito{accion: carritoContesta, texto: "Anotado: *" + quedo.renglon() + "* (" + importe(quedo.subtotal()) + ").", pie: true}
			}
		}
	}
	// «Sumale 2 más de OSB», «y 3 más», «otra más»: a lo que ya está.
	if g := reMasDeLoMismo.FindStringSubmatch(t); g != nil && !pregunta && (g[2] != "" || !esperaOtra) {
		if n := numeroDicho(g[1]); n > 0 {
			k := c.Ultimo
			if g[2] != "" {
				ks := itemsNombrados(c, g[2])
				if len(ks) != 1 {
					k = -1
				} else {
					k = ks[0]
				}
			}
			if k >= 0 && k < len(c.Items) {
				return cambiarCantidad(f, c, k, c.Items[k].Cantidad+n)
			}
		}
	}
	// «No perdón, negra», «mejor el fenólico»: otro producto en lugar del
	// último, con la misma cantidad (banco del 23/12/2026: «No lo encontré»).
	if g := reCorrigeMedida.FindStringSubmatch(t); g != nil && !pregunta && !esperaOtra && !reEmpiezaConNumero.MatchString(g[1]) {
		if k := c.Ultimo; k >= 0 && k < len(c.Items) && len(itemsNombrados(c, g[1])) == 0 && nombraAlgo(g[1]) {
			if nuevo, ok := otroEnLugarDe(f, d, c.Items[k], g[1]); ok && !nuevo.mismo(c.Items[k]) {
				c.Items[k] = nuevo
				c.Paso = ""
				return respuestaCarrito{accion: carritoContesta, texto: "Cambiado: *" + nuevo.renglon() + "* (" + importe(nuevo.subtotal()) + ").", pie: true}
			}
		}
	}
	if n, ks, ok := cantidadNueva(t, c); ok && !pregunta && (len(ks) > 0 || !esperaOtra) {
		if len(ks) > 1 {
			var rs []string
			for _, k := range ks {
				rs = append(rs, "• "+c.Items[k].renglon())
			}
			return respuestaCarrito{accion: carritoContesta, texto: "¿De cuál? Tenés:\n" + strings.Join(rs, "\n")}
		}
		k := c.Ultimo
		if len(ks) == 1 {
			k = ks[0]
		}
		if k < 0 || k >= len(c.Items) {
			k = len(c.Items) - 1
		}
		it := c.Items[k]
		p := it.Pedido
		p.Cantidad = n
		if p.Unidad == "" {
			p.Unidad = "u"
		}
		fi := f.Ficha(it.Slug)
		if fi == nil {
			return respuestaCarrito{}
		}
		dec := decidirPresupuesto(*fi, p)
		nuevo, ok := itemDeLaDecision(p, dec)
		if !ok {
			return respuestaCarrito{accion: carritoPersona, motivo: "Quiso cambiar a " + formato.Decimal(n, 2) + " el " + it.Descripcion + " y no salió solo." + nombreDelMotivo(dec)}
		}
		c.Items[k] = nuevo
		c.Ultimo, c.Paso = k, ""
		return respuestaCarrito{accion: carritoContesta, texto: "Cambiado: *" + nuevo.renglon() + "* (" + importe(nuevo.subtotal()) + ")." + aclaracionDeLaConversion(dec.Cantidad), pie: true}
	}
	if reVerCarrito.MatchString(t) && !nombraProducto(t) {
		return respuestaCarrito{accion: carritoContesta, texto: textoDelCarrito(c) + "\n\n" + preguntaAlgoMas}
	}
	return respuestaCarrito{}
}

var (
	// reYUnaMedia: «y una media», «y media también», «sumale 2 medias».
	reYUnaMedia = regexp.MustCompile(`^(?:y|suma(?:me|le)?|agrega(?:me|le)?|anota(?:me|le)?|pone(?:me|le)?|mas)?\s*(una|1|dos|2|tres|3)\s+medias?(?:\s+placas?)?(?:\s+(?:tambien|mas|de esa|de esas|de la misma))?$`)
	// reUnosDe: «uno de los tirantes», «2 del MDF», «una de la melamina».
	reUnosDe = regexp.MustCompile(`^(\d{1,3}|un|una|uno|dos|tres|cuatro|cinco)\s+(?:de\s+(?:los|las|el|la)|del|de|al|a\s+(?:la|los|las))\s+(.+)$`)
	// reMasDeLoMismo: «sumale 2 más de OSB», «y 3 más», «otra más».
	reMasDeLoMismo = regexp.MustCompile(`^(?:(?:y|suma(?:me|le)?|agrega(?:me|le)?|anota(?:me|le)?|pone(?:me|le)?|dame|quiero|necesito)\s+)*(\d{1,3}|un|una|uno|otra|otro|dos|tres|cuatro|cinco)\s+mas(?:\s+(?:de|del|de la|de los|de las)\s+(.+))?$`)
)

// numeroDicho es «3», «una», «otra», «dos».
func numeroDicho(w string) float64 {
	switch w {
	case "un", "una", "uno", "otra", "otro":
		return 1
	}
	if n, ok := numerosEnPalabras[w]; ok {
		return float64(n)
	}
	return asistente.Numero(w)
}

// cambiarCantidad deja el renglón k con n (lo saca si queda en cero).
func cambiarCantidad(f FuenteDelSimulador, c *CarritoBot, k int, n float64) respuestaCarrito {
	it := c.Items[k]
	if n <= 0 {
		c.Items = append(c.Items[:k], c.Items[k+1:]...)
		c.Ultimo, c.Paso = max(0, len(c.Items)-1), ""
		return respuestaCarrito{accion: carritoContesta, texto: "Saqué *" + it.renglon() + "*.", pie: true}
	}
	p := it.Pedido
	p.Cantidad = n
	if p.Unidad == "" {
		p.Unidad = "u"
	}
	fi := f.Ficha(it.Slug)
	if fi == nil {
		return respuestaCarrito{}
	}
	dec := decidirPresupuesto(*fi, p)
	nuevo, ok := itemDeLaDecision(p, dec)
	if !ok {
		return respuestaCarrito{accion: carritoPersona, motivo: "Quiso cambiar a " + formato.Decimal(n, 2) + " el " + it.Descripcion + " y no salió solo." + nombreDelMotivo(dec)}
	}
	if !c.cabe(ItemCarritoBot{Slug: nuevo.Slug, VarianteID: nuevo.VarianteID, Presentacion: nuevo.Presentacion, Unidad: nuevo.Unidad, Cantidad: nuevo.Cantidad - it.Cantidad}) && nuevo.Cantidad > it.Cantidad {
		return respuestaCarrito{accion: carritoPersona, motivo: motivoDelTope(nuevo)}
	}
	c.Items[k] = nuevo
	c.Ultimo, c.Paso = k, ""
	como := "Cambiado"
	switch {
	case nuevo.Cantidad > it.Cantidad:
		como = "Sumé " + formato.Decimal(nuevo.Cantidad-it.Cantidad, 2) + ", ahora van"
	case nuevo.Cantidad < it.Cantidad:
		como = "Saqué " + formato.Decimal(it.Cantidad-nuevo.Cantidad, 2) + ", quedan"
	}
	return respuestaCarrito{accion: carritoContesta, texto: como + ": *" + nuevo.renglon() + "* (" + importe(nuevo.subtotal()) + ")." + aclaracionDeLaConversion(dec.Cantidad), pie: true}
}

func nombreDelMotivo(dec decisionPresupuesto) string {
	if dec.Motivo != "" {
		return " " + dec.Motivo
	}
	return ""
}

var reEmpiezaConNumero = regexp.MustCompile(`^\d`)

// otroEnLugarDe es el renglón con lo que nombró en lugar de it («negra» en
// vez de la blanca): lo que dijo, o con el nombre del producto delante
// («melamina negra»), con la cantidad y, si no dijo otra, la medida de it.
func otroEnLugarDe(f FuenteDelSimulador, d DatosBot, it ItemCarritoBot, que string) (ItemCarritoBot, bool) {
	var candidatos []string
	if nombraProducto(que) {
		candidatos = append(candidatos, que)
	}
	if w := strings.Fields(asistente.Normalizar(it.Descripcion)); len(w) > 0 && !strings.Contains(" "+que+" ", " "+w[0]+" ") {
		candidatos = append(candidatos, w[0]+" "+que)
	}
	for _, x := range candidatos {
		if !strings.ContainsAny(x, "0123456789") && it.Pedido.Medida.EspesorMm > 0 {
			x += " de " + strconv.Itoa(it.Pedido.Medida.EspesorMm)
		}
		if nuevo, ok := renglonAlCarrito(f, d, formato.Decimal(it.Cantidad, 2)+" de "+x); ok && nuevo.Cantidad == it.Cantidad {
			return nuevo, true
		}
	}
	return ItemCarritoBot{}, false
}

// cantidadNueva lee «mejor 3» y «del MDF poné 2»: la cantidad y, si nombró
// uno, cuál.
func cantidadNueva(t string, c *CarritoBot) (float64, []int, bool) {
	var numero, que string
	if g := reCantidadAntes.FindStringSubmatch(t); g != nil {
		numero, que = g[1], g[2]
	} else if g := reCantidadDespues.FindStringSubmatch(t); g != nil {
		numero, que = g[2], g[1]
	} else {
		return 0, nil, false
	}
	n := asistente.Numero(numero)
	if n <= 0 || n > topeUnidadesBot {
		return 0, nil, false
	}
	if que == "" {
		return n, nil, true
	}
	ks := itemsNombrados(c, que)
	if len(ks) == 0 {
		// «mejor 3 de melamina negra», que no está: no es cambiar, es otro.
		return 0, nil, false
	}
	return n, ks, true
}

// --- el cierre ---

// cerrarCarrito empieza (o sigue) el cierre: pregunta lo que falte o, si
// está todo, pide crear el pedido.
func cerrarCarrito(f FuenteDelSimulador, c *CarritoBot, d DatosBot, nombre string) respuestaCarrito {
	if c.Nombre == "" && nombre != "" {
		c.Nombre = nombre
	}
	ss := d.sucursales()
	switch {
	case c.Entrega == "":
		c.Paso = "entrega"
		return respuestaCarrito{accion: carritoContesta, texto: preguntaEntrega(ss)}
	case c.Entrega == "retiro" && c.Sucursal == "":
		c.Paso = "sucursal"
		return respuestaCarrito{accion: carritoContesta, texto: preguntaSucursal(ss)}
	case c.Entrega == "envio" && c.Zona == "":
		c.Paso = "zona"
		return respuestaCarrito{accion: carritoContesta, texto: "¿A qué localidad o barrio te lo enviamos?"}
	case c.Entrega == "envio" && c.Direccion == "":
		c.Paso = "direccion"
		t := "¿A qué dirección lo llevamos? Calle, número y entre qué calles."
		if z := zonaDelCarrito(f, c); z != nil {
			t = textoDelEnvio(*z, c.Subtotal()) + " " + t
		}
		return respuestaCarrito{accion: carritoContesta, texto: t}
	case c.Nombre == "":
		c.Paso = "nombre"
		return respuestaCarrito{accion: carritoContesta, texto: "¿A nombre de quién lo dejo?"}
	}
	c.Paso = ""
	return respuestaCarrito{accion: carritoPedido}
}

func preguntaEntrega(ss []Sucursal) string {
	var b strings.Builder
	b.WriteString("¿Lo retirás o te lo enviamos?\n\nRetiro sin cargo en:")
	for _, s := range ss {
		fmt.Fprintf(&b, "\n• *%s*, %s", s.Nombre, strings.TrimSuffix(s.Direccion, ", Mar del Plata"))
	}
	b.WriteString("\n\nPara el envío, decime la localidad o el barrio.")
	return b.String()
}

func preguntaSucursal(ss []Sucursal) string {
	var rs []string
	for _, s := range ss {
		rs = append(rs, "• *"+s.Nombre+"*, "+strings.TrimSuffix(s.Direccion, ", Mar del Plata"))
	}
	return "¿En qué sucursal lo retirás?\n" + strings.Join(rs, "\n")
}

// textoDelEnvio: «El envío a Mar del Plata sale $ 15.000.» (o sin cargo).
func textoDelEnvio(z ZonaBot, subtotal float64) string {
	if z.GratisDesde > 0 && subtotal >= z.GratisDesde {
		return "El envío a " + z.Nombre + " es sin cargo."
	}
	return "El envío a " + z.Nombre + " sale " + importe(z.Costo) + "."
}

// costoDelEnvio es el flete que se suma: el de la zona, o cero si la compra
// pasa el «sin cargo desde» (checkout.CalcularEnvio).
func costoDelEnvio(z *ZonaBot, subtotal float64) float64 {
	if z == nil || z.ACotizar || (z.GratisDesde > 0 && subtotal >= z.GratisDesde) {
		return 0
	}
	return z.Costo
}

func zonaDelCarrito(f FuenteDelSimulador, c *CarritoBot) *ZonaBot {
	if c.Zona == "" {
		return nil
	}
	zs := f.Zonas()
	for i := range zs {
		if zs[i].Nombre == c.Zona {
			return &zs[i]
		}
	}
	return nil
}

var (
	reRetiro = regexp.MustCompile(`\b(?:retir\w*|lo busco|la busco|los busco|las busco|paso a buscar\w*|lo paso a buscar|lo voy a buscar|voy a buscar\w*|busco yo|paso yo|voy yo|en el local|por el local|en la sucursal|por la sucursal|lo saco|retiro)\b`)
	reEnvio  = regexp.MustCompile(`\b(?:envi\w*|mand\w*|a domicilio|domicilio|flete|traer\w*|traigan|traemelo|trae|llev\w*|entreg\w*|delivery)\b`)
)

// zonaNombrada es la zona de envío que nombra el texto: por el lugar
// («a Batán», «en Sierra») o porque dice el nombre de una.
func zonaNombrada(t string, zs []ZonaBot) *ZonaBot {
	envios := renglonesDeZonas(zs)
	lugar := lugarDeEnvio(t)
	if lugar == "" {
		lugar = t
	}
	if r := zonaDeEnvio(lugar, envios); r != "" {
		return zonaPorRenglon(zs, r)
	}
	if esBarrioDeMarDelPlata(lugar) {
		if r := zonaDeEnvio("mar del plata", envios); r != "" {
			return zonaPorRenglon(zs, r)
		}
	}
	for i := range zs {
		if n := asistente.Normalizar(zs[i].Nombre); n != "" && strings.Contains(" "+t+" ", " "+n+" ") {
			return &zs[i]
		}
	}
	return nil
}

// contestarPaso entiende la respuesta a lo que se preguntó para cerrar. ok:
// era la respuesta (o una que no alcanza y se vuelve a preguntar).
func contestarPaso(f FuenteDelSimulador, texto, t string, c *CarritoBot, d DatosBot, nombre string) (respuestaCarrito, bool) {
	ss := d.sucursales()
	pregunta := strings.Contains(texto, "?") || reTraePregunta.MatchString(t)
	switch c.Paso {
	case "entrega", "sucursal":
		if pregunta {
			return respuestaCarrito{}, false
		}
		s := sucursalNombradaEn(t, ss)
		if s == nil && c.Paso == "sucursal" {
			s = sucursalPorLugar(t, ss)
		}
		if s != nil && !reEnvio.MatchString(t) {
			c.Entrega, c.Sucursal = "retiro", s.Slug
			return cerrarCarrito(f, c, d, nombre), true
		}
		// «¿En qué sucursal?» / «no, mejor mandámelo»: cambia a envío
		// (banco del 23/12/2026: volvía a preguntar la sucursal).
		if c.Paso == "sucursal" && !reEnvio.MatchString(t) {
			return respuestaCarrito{}, false
		}
		zs := f.Zonas()
		z := zonaNombrada(t, zs)
		if reRetiro.MatchString(t) && z == nil {
			c.Entrega = "retiro"
			if len(ss) == 1 {
				c.Sucursal = ss[0].Slug
			}
			return cerrarCarrito(f, c, d, nombre), true
		}
		if z != nil || reEnvio.MatchString(t) || lugarDeEnvio(t) != "" {
			c.Entrega = "envio"
			if z == nil {
				if lugar := lugarDeEnvio(t); lugar != "" {
					return respuestaCarrito{accion: carritoPersona, motivo: "Quiere el pedido con envío a " + lugar + ", que no está entre las zonas."}, true
				}
				return cerrarCarrito(f, c, d, nombre), true
			}
			return elegirZona(f, c, d, nombre, *z, texto), true
		}
		return respuestaCarrito{}, false
	case "cotizar":
		if pregunta {
			return respuestaCarrito{}, false
		}
		if s := sucursalNombradaEn(t, ss); s != nil && !reEnvio.MatchString(t) {
			c.Entrega, c.Sucursal, c.Zona = "retiro", s.Slug, ""
			return cerrarCarrito(f, c, d, nombre), true
		}
		if reRetiro.MatchString(t) {
			c.Entrega, c.Zona, c.Paso = "retiro", "", "sucursal"
			if len(ss) == 1 {
				c.Sucursal = ss[0].Slug
			}
			return cerrarCarrito(f, c, d, nombre), true
		}
		if reQuiereCotizar.MatchString(t) || reEnvio.MatchString(t) {
			return respuestaCarrito{accion: carritoPersona, motivo: "Quiere el pedido con envío a " + c.Zona + ": el flete se cotiza."}, true
		}
		return respuestaCarrito{}, false
	case "zona":
		if pregunta {
			return respuestaCarrito{}, false
		}
		zs := f.Zonas()
		if z := zonaNombrada(t, zs); z != nil {
			return elegirZona(f, c, d, nombre, *z, texto), true
		}
		if reRetiro.MatchString(t) {
			c.Entrega, c.Zona = "retiro", ""
			return cerrarCarrito(f, c, d, nombre), true
		}
		if !nombraProducto(t) && len(strings.Fields(t)) <= 5 && !diceListo(texto) {
			return respuestaCarrito{accion: carritoPersona, motivo: "Quiere el pedido con envío a «" + cortarJS(trimJS(texto), 60) + "», que no está entre las zonas."}, true
		}
		return respuestaCarrito{}, false
	case "direccion":
		if pregunta || nombraProducto(t) {
			return respuestaCarrito{}, false
		}
		dir := strings.TrimSpace(texto)
		if !pareceDireccion(dir) {
			return respuestaCarrito{accion: carritoContesta, texto: "Me falta la dirección con la altura: calle y número (por ejemplo «Alem 3200 entre Brown y Rawson»)."}, true
		}
		c.Direccion = cortarJS(dir, 200)
		return cerrarCarrito(f, c, d, nombre), true
	case "nombre":
		if pregunta || nombraProducto(t) {
			return respuestaCarrito{}, false
		}
		n := nombreDicho(texto)
		if n == "" {
			return respuestaCarrito{accion: carritoContesta, texto: "¿A nombre de quién lo dejo? Con el nombre y el apellido alcanza."}, true
		}
		c.Nombre = n
		return cerrarCarrito(f, c, d, nombre), true
	}
	return respuestaCarrito{}, false
}

// reQuiereCotizar: acepta que una persona le cotice el envío.
var reQuiereCotizar = regexp.MustCompile(`^(?:si|dale|ok|bueno|cotiza\w*|que me lo coticen|cotizamelo|con envio|envio|mandamelo|traemelo|persona)\b`)

// elegirZona anota la zona del envío; si el flete se cotiza, pasa a una
// persona: el pedido no se paga sin saber cuánto sale llevarlo.
func elegirZona(f FuenteDelSimulador, c *CarritoBot, d DatosBot, nombre string, z ZonaBot, texto string) respuestaCarrito {
	if !z.conFlete() {
		// El flete se cotiza (en producción, las tres zonas): antes de pasar
		// a una persona se ofrece retirar, que sale solo con el link
		// (revisión del 22/12/2026: «Eso lo ve alguien» sin decir por qué).
		if c.Paso != "cotizar" {
			c.Paso, c.Zona = "cotizar", z.Nombre
			var suc []string
			for _, s := range d.sucursales() {
				suc = append(suc, "• *"+s.Nombre+"*, "+s.Direccion)
			}
			texto := "El envío a " + z.Nombre + " se cotiza según la dirección, así que el total te lo confirma alguien del mostrador.\n\n" +
				"¿Te lo cotizamos (escribí *cotizar*), o preferís retirarlo? Si lo retirás, decime en qué sucursal y te paso el link para pagar ya."
			if len(suc) > 0 {
				texto += "\n" + strings.Join(suc, "\n")
			}
			return respuestaCarrito{accion: carritoContesta, texto: texto}
		}
		return respuestaCarrito{accion: carritoPersona, motivo: "Quiere el pedido con envío a " + z.Nombre + ": el flete se cotiza."}
	}
	c.Entrega, c.Zona, c.Sucursal = "envio", z.Nombre, ""
	// «Mandámelo a Alem 3200, Mar del Plata»: la dirección vino con la
	// zona y no se vuelve a preguntar.
	if c.Direccion == "" {
		c.Direccion = direccionDicha(texto)
	}
	return cerrarCarrito(f, c, d, nombre)
}

// reAntesDeLaDireccion es el «mandámelo a» que va antes de la dirección.
var reAntesDeLaDireccion = regexp.MustCompile(`(?i)^.*?\b(?:(?:me\s+)?(?:lo|la|los|las)\s+(?:mandan|env[ií]an|traen|llevan)|mand[aá]mel[oa]s?|mand[aá]l[oa]s?|env[ií]amel[oa]s?|env[ií]al[oa]s?|tr[aá]emel[oa]s?|ll[eé]vamel[oa]s?|ll[eé]val[oa]s?|env[ií]o|enviar|mandar|llevar|traer)\s+(?:a|al|en|para|hasta)\s+`)

// direccionDicha es la calle con la altura que vino en el mensaje («Alem
// 3200 entre Brown y Rawson»), o vacío si no trae una.
func direccionDicha(texto string) string {
	x := strings.TrimSpace(texto)
	if loc := reAntesDeLaDireccion.FindStringIndex(x); loc != nil {
		x = x[loc[1]:]
	}
	x = strings.Trim(x, " .,!;")
	if len(strings.Fields(x)) < 2 || !strings.ContainsAny(x, "0123456789") || !pareceDireccion(x) {
		return ""
	}
	return cortarJS(x, 200)
}

// sucursalPorLugar: «la primera», «1», «la de Canosa».
func sucursalPorLugar(t string, ss []Sucursal) *Sucursal {
	switch {
	case regexp.MustCompile(`^(?:la\s+)?(?:1|primera|uno)$`).MatchString(t) && len(ss) > 0:
		return &ss[0]
	case regexp.MustCompile(`^(?:la\s+)?(?:2|segunda|dos)$`).MatchString(t) && len(ss) > 1:
		return &ss[1]
	}
	return nil
}

var reDireccion = regexp.MustCompile(`[a-záéíóúñ]{3,}.*\d{1,5}|\d{1,5}.*[a-záéíóúñ]{3,}`)

// pareceDireccion: una calle con altura («Alem 3200», «calle 12 n 1450»).
func pareceDireccion(s string) bool {
	return len([]rune(s)) >= 5 && reDireccion.MatchString(strings.ToLower(s))
}

var (
	reNombreDicho  = regexp.MustCompile(`(?i)^(?:(?:hola\s+)?(?:soy|me llamo|mi nombre es|a nombre de|ponelo a nombre de|pone(?:lo)?|es)\s+)`)
	reSoloLetras   = regexp.MustCompile(`^[\p{L}][\p{L}' .-]*$`)
	reNoEsUnNombre = regexp.MustCompile(`^(?:si|no|listo|dale|ok|gracias|hola|nada|ya esta|retiro|envio|chau)$`)
)

// nombreDicho es el nombre que contestó: «Marta Gómez», «soy Juan».
func nombreDicho(texto string) string {
	s := strings.TrimSpace(strings.Trim(strings.TrimSpace(texto), ".!,"))
	s = strings.TrimSpace(reNombreDicho.ReplaceAllString(s, ""))
	if s == "" || len([]rune(s)) > 60 || !reSoloLetras.MatchString(s) || len(strings.Fields(s)) > 5 ||
		reNoEsUnNombre.MatchString(asistente.Normalizar(s)) {
		return ""
	}
	palabras := strings.Fields(s)
	for i, w := range palabras {
		r := []rune(w)
		palabras[i] = strings.ToUpper(string(r[0])) + string(r[1:])
	}
	return strings.Join(palabras, " ")
}

// --- el pedido ---

// PedidoDelBot es lo que el bot manda crear cuando el cliente cierra.
type PedidoDelBot struct {
	ConversacionID string
	// EntranteID: el mensaje que lo cerró; el pedido queda atado a él y un
	// reintento devuelve el mismo (01080).
	EntranteID string
	Nombre     string
	// Telefono: el del remitente, con +; vacío si vino sin número (BSUID).
	Telefono  string
	ClienteID *string
	Entrega   string // retiro | envio
	Sucursal  string // slug, con retiro
	Zona      string // nombre de la zona, con envío
	Direccion string
	Items     []ItemCarritoBot
}

// PedidoArmado es el pedido creado: el número, el token del enlace y los
// importes que quedaron (con los precios de la base al crearlo).
type PedidoArmado struct {
	ID, Numero, Token string
	Total, Envio      float64
	// SinStock: no se creó porque la sucursal elegida no tiene lo que se
	// lleva; es el texto para el cliente («En Casa Central no hay
	// suficiente de…»), y se le vuelve a preguntar cómo lo recibe.
	SinStock string
	// YaAbierto: la conversación ya tenía un pedido del bot sin pagar y no
	// se armó otro (vuelve ese). Repetido: el mismo mensaje ya lo había
	// creado.
	YaAbierto, Repetido bool
}

// Pedidor crea el pedido del bot (lo pone cmd/mjbj con checkout). Motivo:
// no se pudo crear solo —la sucursal no tiene stock, un precio que ya no
// está— y lo sigue una persona.
type Pedidor func(ctx context.Context, p PedidoDelBot) (armado PedidoArmado, motivo string, err error)

// ConPedidos conecta la creación del pedido del bot.
func (s *Servicio) ConPedidos(p Pedidor) *Servicio { s.pedir = p; return s }

// textoDelPedido es lo que se le manda al cliente con el enlace.
func textoDelPedido(c *CarritoBot, d DatosBot, a PedidoArmado, enlace string, zona *ZonaBot) string {
	var b strings.Builder
	saludo := "¡Listo!"
	if n := primerNombre(c.Nombre); n != "" && n != "una persona" {
		saludo = "¡Listo, " + n + "!"
	}
	fmt.Fprintf(&b, "%s Tu pedido *%s* quedó armado:", saludo, a.Numero)
	for k, i := range c.Items {
		if k == 12 {
			fmt.Fprintf(&b, "\n• y %d más", len(c.Items)-k)
			break
		}
		fmt.Fprintf(&b, "\n• %s — %s", i.renglon(), importe(i.subtotal()))
	}
	if c.Entrega == "envio" {
		envio := "sin cargo"
		if a.Envio > 0 {
			envio = importe(a.Envio)
		}
		fmt.Fprintf(&b, "\n• Envío a %s — %s", c.Zona, envio)
	}
	fmt.Fprintf(&b, "\n*Total: %s*", importe(a.Total))
	switch c.Entrega {
	case "retiro":
		for _, s := range d.sucursales() {
			if s.Slug == c.Sucursal {
				fmt.Fprintf(&b, "\n\nLo retirás en *%s* (%s), %s.", s.Nombre, strings.TrimSuffix(s.Direccion, ", Mar del Plata"), s.Horario)
			}
		}
	case "envio":
		fmt.Fprintf(&b, "\n\nLo llevamos a %s", c.Direccion)
		if zona != nil && zona.Demora != "" {
			fmt.Fprintf(&b, " (%s)", zona.Demora)
		}
		b.WriteString(".")
	}
	fmt.Fprintf(&b, "\n\nAcá lo ves y lo pagás:\n%s\n\nCuando se acredite el pago lo preparamos y te avisamos por acá.", enlace)
	// El pedido sin pagar se cancela solo (pedidos.VencerSinPagar): se
	// dice el plazo, para que no lo deje para la semana que viene.
	if d.HorasParaPagar > 0 {
		fmt.Fprintf(&b, " Tenés %d h para pagarlo: después se cancela solo.", d.HorasParaPagar)
	}
	return b.String()
}

// respuestaDelCarrito es la RespuestaBot de lo que decidió el carrito (salvo
// el pedido, que lo arma quien lo crea).
func respuestaDelCarrito(rc respuestaCarrito, d DatosBot, texto string, est EstadoBot) RespuestaBot {
	if rc.accion == carritoPersona {
		r := derivar(RespuestaBot{Entendio: asistente.Persona}, d, texto)
		r.Motivo = rc.motivo
		return r
	}
	return RespuestaBot{Texto: rc.texto, Entendio: asistente.Precio, Estado: EstadoBot{Consulta: est.Consulta}, Carrito: true}
}

// conElPasoPendiente: el cierre esperaba un dato y el mensaje fue otra cosa
// («¿a qué hora abren?»): se contesta eso y se vuelve a preguntar.
func conElPasoPendiente(f FuenteDelSimulador, r RespuestaBot, c *CarritoBot, d DatosBot) RespuestaBot {
	if c == nil || c.Paso == "" || r.Derivar || r.Carrito || !c.abierto() {
		return r
	}
	rc := cerrarCarrito(f, c, d, d.NombreCliente)
	if rc.accion != carritoContesta {
		return r
	}
	if r.Texto == "" || r.NoEntendio {
		r.Texto, r.NoEntendio = rc.texto, false
	} else {
		r.Texto += "\n\n" + rc.texto
	}
	r.Carrito = true
	return r
}

// conPieDelCarrito cierra la respuesta de un turno que tocó el carrito con
// el carrito entero y «¿Algo más?», una vez.
func conPieDelCarrito(partes []string, c *CarritoBot) []string {
	todo := strings.Join(partes, "\n\n")
	pie := pieDelCarrito(c, todo)
	if strings.Contains(todo, pie) || (c.abierto() && strings.Contains(todo, preguntaAlgoMas)) {
		return partes
	}
	return append(partes, pie)
}

// pedidoBotDeEjemplo es el pedido de ejemplo como lo recuerda la
// conversación simulada, para lo que pregunte después.
func pedidoBotDeEjemplo(c CarritoBot, a PedidoArmado) PedidoBot {
	p := PedidoBot{Numero: a.Numero, Token: a.Token, Estado: "pendiente", Pago: "pendiente", Total: a.Total, FaltaPagar: a.Total,
		Entrega: c.Entrega, Sucursal: c.Sucursal, Direccion: c.Direccion, DelBot: true}
	for _, i := range c.Items {
		p.Renglones = append(p.Renglones, i.renglon()+" — "+importe(i.subtotal()))
	}
	return p
}

// pedidoDeEjemplo es el pedido del simulador: no se crea nada, el número y
// el enlace son de muestra y el total sale del carrito.
func pedidoDeEjemplo(f FuenteDelSimulador, c *CarritoBot, d DatosBot) (string, PedidoArmado) {
	z := zonaDelCarrito(f, c)
	envio := 0.0
	if c.Entrega == "envio" {
		envio = costoDelEnvio(z, c.Subtotal())
	}
	a := PedidoArmado{Numero: "PED-EJEMPLO", Token: "ejemplo", Envio: envio, Total: jsmath.Redondear2(float64(c.Subtotal() + envio))}
	enlace := strings.TrimRight(d.Sitio, "/") + "/pedido/PED-EJEMPLO?t=ejemplo"
	return textoDelPedido(c, d, a, enlace, z), a
}
