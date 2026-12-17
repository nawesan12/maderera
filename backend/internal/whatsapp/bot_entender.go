package whatsapp

import (
	"net/url"
	"regexp"
	"sort"
	"strings"

	"mjbj/internal/asistente"
)

// Lo que el bot reconoce antes de pasarle el texto al motor del asistente
// (internal/asistente). Vive acá y no en el motor porque es del WhatsApp: el
// asistente del sitio no deriva a una persona ni lee reclamos, y su motor
// tiene que entender lo mismo que el de TypeScript (lib/asistente).
//
// Salió del mes simulado (27/11/2026): el bot se callaba ante «gracias, y
// hacen envíos a Batán?», contestaba el catálogo a un reclamo y el servicio
// de corte a quien pedía hablar con una persona.

// reAgradecimiento es el «gracias» del principio, con lo que suele ir antes
// («ok», «dale») y el «y» de lo que sigue. Lo que queda atrás es la pregunta.
var reAgradecimiento = regexp.MustCompile(`(?i)^\s*(?:(?:ok|oka|okey|dale|bueno|listo|perfecto|genial|joya|b[aá]rbaro|buen[ií]simo)[\s,.!]+)?(?:(?:muchas|mil)\s+)?(?:gracia+s+|grax|grasia+s+)[\s,.!¡¿]*(?:(?:y|che)\s+)?`)

// sinAgradecimiento saca el «gracias» del principio si atrás hay algo más:
// «Ok gracias, hacen envíos a Batán?» es la pregunta por el envío. Un
// «gracias» solo queda igual (no se contesta).
func sinAgradecimiento(texto string) string {
	loc := reAgradecimiento.FindStringIndex(texto)
	if loc == nil || loc[1] == 0 {
		return texto
	}
	resto := strings.TrimSpace(texto[loc[1]:])
	// «gracias genio», «mil gracias crack»: lo de atrás es un elogio, no una
	// pregunta.
	if len(asistente.Normalizar(resto)) < 3 || esAcuse(resto) {
		return texto
	}
	return resto
}

// rePersona: pidió hablar con alguien. Gana sobre todo lo demás: «quiero
// hablar con una persona por un mueble a medida» no es la pregunta por el
// corte, y «persona, es un reclamo» es la persona.
var rePersona = regexp.MustCompile(`\b(persona|personas|humano|humana|hablar con|con alguien|hay alguien|asesor|asesora|asesoramiento|asesorar|asesoren|asesorame|atencion al cliente|vendedor|vendedora|que me llamen|llamame|llamenme|bot|robot|contestador)\b`)

func pideUnaPersona(texto string) bool {
	return rePersona.MatchString(asistente.Corregir(asistente.Normalizar(texto)))
}

// Un reclamo o una pregunta sobre su cuenta: no hay respuesta automática que
// sirva, y contestar el catálogo («Esto tenemos: Deck…») a quien le faltó una
// tabla es peor que no contestar. Pasa a una persona con el porqué.
var (
	reReclamo = regexp.MustCompile(`\b(reclamo|reclamar|queja|quejarme|me falto|me faltaron|faltaron|falto una|falto un|faltante|faltan|vino mal|vinieron mal|me cobraron|cobraron de mas|cobraron mal|no me llego|nunca llego|no llego|defectuos[oa]s?|en mal estado|devolver|devolucion|(?:vino|vinieron|llego|llegaron|esta|estan|salio|salieron|dieron|vendieron|entregaron|trajeron|recibi|recibimos)\s+(?:[a-z0-9]+\s+){0,3}(?:rot[oa]s?|rayad[oa]s?|fallad[oa]s?|golpead[oa]s?|partid[oa]s?|quebrad[oa]s?|manchad[oa]s?|danad[oa]s?|astillad[oa]s?|mojad[oa]s?|hinchad[oa]s?|torcid[oa]s?|combad[oa]s?|doblad[oa]s?|despegad[oa]s?|picad[oa]s?|con fallas?|con una falla|con un golpe))\b`)
	reCuenta  = regexp.MustCompile(`\b(cheque|cheques|echeq|echeqs|e cheq|rechazaron|rechazado|rechazada|mi cuenta|mi saldo|cuanto debo|lo que debo|deuda|estado de cuenta|resumen de cuenta|mail raro|correo raro|nota de credito|factura mal|mi factura|mis facturas|la factura de|copia de la factura|(?:mandas|mandan|pasas|pasan|envias|envian|mandame|pasame|necesito|quiero) (?:la|mi|una copia de la) factura|el remito|mi remito|mi recibo|el recibo)\b`)
	// Un reclamo dicho con bronca, sin decir qué se rompió (banco de
	// conversaciones, 17/12/2026): «una vergüenza, nadie me contesta».
	reBronca = regexp.MustCompile(`\b(verguenza|un desastre|pesim[oa]|mala atencion|malisima atencion|nadie (?:me )?(?:contesta|responde|atiende)|no (?:me )?(?:contestan|responden|atienden)|sigo esperando|estoy esperando|hace (?:una|un|dos|tres|\d+) (?:semanas?|dias?|meses?) que|estafa|estafadores|chorros|ladrones|no vino|nunca vino|no vinieron|nunca vinieron|nunca me (?:llamaron|avisaron)|me dejaron plantad[oa])\b`)
	// Pregunta por un pedido suyo: el estado lo sabe una persona.
	rePedidoPropio = regexp.MustCompile(`\b(mi pedido|mis pedidos|el pedido que (?:hice|pedi|encargue)|mi compra|lo que compre|lo que pedi|numero de pedido|seguimiento|ped-?\d+)\b`)
)

// motivoDePersona dice por qué un texto va derecho a una persona, o vacío.
func motivoDePersona(texto string) string {
	t := asistente.Corregir(asistente.Normalizar(texto))
	switch {
	case reReclamo.MatchString(t), reBronca.MatchString(t):
		return "Es un reclamo."
	case rePedidoPropio.MatchString(t):
		return "Pregunta por su pedido."
	case reCuenta.MatchString(t):
		return "Pregunta por su cuenta, un cheque o un comprobante."
	}
	return ""
}

// Lo que no se contesta (banco de conversaciones, 17/12/2026): un insulto
// solo, y la publicidad o las cadenas con un enlace. Antes les contestaba
// «No lo encontré» o el catálogo de decks, y cada respuesta se paga.
var (
	reInsulto = regexp.MustCompile(`\b(pelotud[oa]s?|boludo de mierda|forro|forra|forros|la concha|conchud[oa]|hij[oa] de puta|hdp|la puta que|puto|puta|mierda|idiota|imbecil|inutil(?:es)?|tarad[oa]|gil|garca|chupame|andate a)\b`)
	reEnlace  = regexp.MustCompile(`(?i)(https?://|www\.|bit\.ly/|t\.me/|tinyurl|wa\.me/|\b[a-z0-9-]+\.(?:com|net|xyz|info|ar|io|me|top|site|online|link)(?:/|\b))`)
	reGancho  = regexp.MustCompile(`\b(gana|ganas|ganaste|gane|ganar|dinero|plata facil|premio|sorteo|felicitaciones|inverti|invertir|inversion|inversiones|cripto|bitcoin|usdt|forex|trading|duplica|duplicar|prestamo|prestamos|oferta exclusiva|promo exclusiva|click|clic|haz clic|entra a|ingresa a|reclamalo|seguidores|likes|trabajo desde (?:tu )?casa|desde tu casa)\b`)
)

func esInsulto(texto string) bool {
	return reInsulto.MatchString(asistente.Corregir(asistente.Normalizar(texto)))
}

// esSpam: un enlace que no es del sitio con un gancho de los de siempre
// («ganaste», «invertí», «entrá a»). Un cliente que manda un enlace de un
// producto o una ubicación no tiene el gancho.
func esSpam(texto, sitio string) bool {
	t := strings.ToLower(texto)
	if sitio != "" {
		if u, err := url.Parse(sitio); err == nil && u.Host != "" {
			t = strings.ReplaceAll(t, strings.ToLower(u.Host), "")
		}
	}
	return reEnlace.MatchString(t) && reGancho.MatchString(asistente.Normalizar(texto))
}

// reCupon: habla de un código de descuento («tengo el cupón», «cómo uso el
// código»).
var reCupon = regexp.MustCompile(`\b(cupon|cupones|codigo de descuento|codigo promocional|codigo del descuento|el codigo|un codigo|tengo (?:el|un) codigo|descuento de la pagina|descuento de la web)\b`)

// cuponDicho es el código del aviso «No te vayas» si lo escribió (en
// cualquier forma: «maderera2026», «MADERERA 2026»), «?» si habla de un
// cupón sin decir cuál, o vacío.
func cuponDicho(texto, cupon string) string {
	t := asistente.Normalizar(texto)
	if c := asistente.Normalizar(cupon); c != "" {
		if strings.Contains(strings.ReplaceAll(t, " ", ""), strings.ReplaceAll(c, " ", "")) {
			return strings.ToUpper(strings.TrimSpace(cupon))
		}
	}
	if reCupon.MatchString(t) {
		return "?"
	}
	return ""
}

// reTelefono: pide el teléfono de una sucursal.
var reTelefono = regexp.MustCompile(`\b(tel|telefono|telefonos|celular|nro de telefono|numero de telefono|numero para llamar|fijo)\b`)

func pideTelefono(texto string) bool {
	return reTelefono.MatchString(asistente.Normalizar(texto))
}

// reStock: pregunta si hay.
var reStock = regexp.MustCompile(`\b(tenes|tienen|tiene|hay|stock|disponible|venden|trabajan|manejan)\b`)

func preguntaStock(texto string) bool {
	return reStock.MatchString(asistente.Corregir(asistente.Normalizar(texto)))
}

// productoDeMoldava es lo que nombra además de la línea: «contramarco» en
// «cuánto sale el contramarco de moldava». Vacío si habla de la línea.
func productoDeMoldava(consulta string) string {
	var quedan []string
	for _, w := range strings.Fields(consulta) {
		switch w {
		case "moldava", "linea", "propia", "molduras", "moldura", "finger", "joint", "fingerjoint", "pino":
			continue
		}
		quedan = append(quedan, w)
	}
	return strings.Join(quedan, " ")
}

// reSaludoInicial: el mensaje arranca saludando.
var reSaludoInicial = regexp.MustCompile(`^(hola|buenas|buen dia|buenos dias|buenas tardes|buenas noches|que tal)\b`)

func empiezaConSaludo(texto string) bool {
	return reSaludoInicial.MatchString(asistente.Corregir(asistente.Normalizar(texto)))
}

// reFraccion: pidió una parte de la placa.
var reFraccion = regexp.MustCompile(`\b(?:(media|mitad de|1/2)\s+(?:de\s+)?(?:una\s+)?placa|(1/3|2/3|1/4|3/4)\s+(?:de\s+)?(?:una\s+)?placa|(un tercio|dos tercios|un cuarto|tres cuartos|una mitad))\b`)

// fraccionPedida es la parte de la placa que pidió («1/2», «1/3», «2/3»,
// «1/4», «3/4»), o vacío.
func fraccionPedida(texto string) string {
	g := reFraccion.FindStringSubmatch(asistente.Normalizar(texto))
	if g == nil {
		return ""
	}
	switch {
	case g[1] != "":
		return "1/2"
	case g[2] != "":
		return g[2]
	}
	return map[string]string{"un tercio": "1/3", "dos tercios": "2/3", "un cuarto": "1/4", "tres cuartos": "3/4", "una mitad": "1/2"}[g[3]]
}

// pareceEleccion: con una medida esperando, lo que escribió parece la
// respuesta («2,15», «el de 2x4», «la recta»), no otra charla.
func pareceEleccion(texto string) bool {
	t := asistente.Normalizar(texto)
	if strings.IndexFunc(t, func(r rune) bool { return r >= '0' && r <= '9' }) >= 0 {
		return true
	}
	if t == "" || esAcuse(texto) || reSaludoInicial.MatchString(asistente.Corregir(t)) {
		return false
	}
	return len(strings.Fields(t)) <= 3
}

// sucursalNombradaEn es la sucursal por la que preguntan, con el nombre
// publicado (el editado) o el de siempre.
func sucursalNombradaEn(texto string, ss []Sucursal) *Sucursal {
	t := asistente.Normalizar(texto)
	for i := range ss {
		if n := asistente.Normalizar(ss[i].Nombre); n != "" && strings.Contains(t, n) {
			return &ss[i]
		}
	}
	for i := range ss {
		for _, x := range Sucursales {
			if x.Slug == ss[i].Slug && strings.Contains(t, asistente.Normalizar(x.Nombre)) {
				return &ss[i]
			}
		}
		if ss[i].Slug == "casa-central" && strings.Contains(t, "central") {
			return &ss[i]
		}
	}
	return nil
}

// reTokenDeCorte es el enlace de un corte armado en el sitio (/corte/c/…).
var reTokenDeCorte = regexp.MustCompile(`/corte/c/([a-z2-7]{8,40})\b`)

// tokenDeCorteEnTexto es el token del corte que mandó, si mandó el enlace.
func tokenDeCorteEnTexto(texto string) string {
	if g := reTokenDeCorte.FindStringSubmatch(strings.ToLower(texto)); g != nil {
		return g[1]
	}
	return ""
}

// reLugar es el lugar de «hacen envíos a Batán?», «llegan hasta Sierra de
// los Padres?». Dos palabras como mucho, y nunca «domicilio» ni «la obra».
var reLugar = regexp.MustCompile(`\b(?:a|hasta|para|en)\s+([a-z]{3,}(?:\s+[a-z]{2,}){0,3}?)\s*(?:$|,|\.|\bcuanto\b|\bque\b|\by\b|\bsale\b)`)

var noSonLugares = map[string]bool{
	"domicilio": true, "casa": true, "obra": true, "la obra": true, "zona": true, "la zona": true, "mi casa": true,
	"cuanto": true, "que": true, "todo": true, "toda": true, "partir": true, "tiempo": true, "cuantos": true,
}

// lugarDeEnvio es el lugar por el que pregunta, normalizado, o vacío.
func lugarDeEnvio(texto string) string {
	t := asistente.Corregir(asistente.Normalizar(texto))
	for _, g := range reLugar.FindAllStringSubmatch(t, -1) {
		l := strings.TrimSpace(g[1])
		if !noSonLugares[l] && !noSonLugares[strings.Fields(l)[0]] {
			return l
		}
	}
	return ""
}

// zonaDeEnvio busca el lugar entre las zonas («• Mar del Plata — Coordinamos
// al confirmar»): devuelve la línea de la zona, o vacío.
func zonaDeEnvio(lugar string, envios []string) string {
	for _, linea := range envios {
		nombre := strings.TrimPrefix(linea, "• ")
		if i := strings.Index(nombre, " — "); i >= 0 {
			nombre = nombre[:i]
		}
		n := asistente.Normalizar(nombre)
		if n != "" && (strings.Contains(n, lugar) || strings.Contains(lugar, n)) {
			return linea
		}
	}
	return ""
}

// reDia es el día por el que preguntan el horario.
var reDia = regexp.MustCompile(`\b(domingo|domingos|sabado|sabados|feriado|feriados|lunes|martes|miercoles|jueves|viernes)\b`)

// respuestaDelDia es la primera línea de la respuesta al horario cuando
// preguntaron por un día: «El domingo cerramos.» El horario es el de las dos
// sucursales (abierto(), en bot.go).
func respuestaDelDia(texto string) string { return respuestaDelDiaEn(texto, Sucursales) }

// sucursalNombrada es la sucursal por la que preguntan («¿dónde queda el
// aserradero?»), si nombran una.
func sucursalNombrada(texto string) *Sucursal { return sucursalNombradaEn(texto, Sucursales) }

// reCortado: lo quieren cortado. El bot agrega el armador de cortes a la
// respuesta del catálogo.
var reCortado = regexp.MustCompile(`\b(cortad[oa]s?|cortar|cortame|cortarla|cortarlas|a medida|en piezas)\b`)

func pideCortado(texto string) bool { return reCortado.MatchString(asistente.Normalizar(texto)) }

// reSeparador parte «2 placas de melamina blanca 18 y 6 bisagras» en los
// renglones del pedido.
var reSeparador = regexp.MustCompile(`\s*(?:,|;|\by\b|\bmas\b|\+)\s*`)

// renglonesDelPedido son las partes de un pedido de varios productos: cada
// una nombra un rubro distinto («melamina» y «bisagras»). Con una sola, nil.
func renglonesDelPedido(texto string) []string {
	t := asistente.Corregir(asistente.Normalizar(texto))
	var out []string
	vistos := map[string]bool{}
	for _, parte := range reSeparador.Split(t, -1) {
		e := asistente.Entender(parte)
		if e.Rubro == "" || vistos[e.Rubro] {
			continue
		}
		vistos[e.Rubro] = true
		out = append(out, strings.TrimSpace(parte))
	}
	if len(out) < 2 {
		return nil
	}
	return out
}

// mismaPalabra: igual, o una es el plural de la otra («tirantes» y
// «tirante», «tablones» y «tablon»).
func mismaPalabra(a, b string) bool {
	if a == b {
		return true
	}
	if len(a) < len(b) {
		a, b = b, a
	}
	return a == b+"s" || a == b+"es"
}

// rankearProductos ordena lo que trajo el catálogo por cuántas palabras de la
// consulta tiene el nombre, y deja solo los que más tienen: a «melamina
// blanca de 18» le contesta la Melamina Blanca, no el Fenólico que viene
// antes por orden alfabético. Con un solo ganador, se suman los del mismo
// tipo (la primera palabra del nombre: «Tirante»), que son la alternativa.
// Si ninguno nombra nada de la consulta, vuelven como estaban.
func rankearProductos(ps []ProductoBot, consulta string) []ProductoBot {
	var palabras []string
	for _, w := range strings.Fields(asistente.Normalizar(consulta)) {
		if len(w) > 2 {
			palabras = append(palabras, w)
		}
	}
	if len(palabras) == 0 || len(ps) < 2 {
		return ps
	}
	puntaje := func(p ProductoBot) int {
		nombre := strings.Fields(asistente.Normalizar(p.Nombre))
		n := 0
		for _, w := range palabras {
			for _, x := range nombre {
				if mismaPalabra(x, w) {
					n++
					break
				}
			}
		}
		return n
	}
	type conPuntaje struct {
		p ProductoBot
		n int
	}
	cs := make([]conPuntaje, len(ps))
	mejor := 0
	for i, p := range ps {
		cs[i] = conPuntaje{p, puntaje(p)}
		mejor = max(mejor, cs[i].n)
	}
	if mejor == 0 {
		return ps
	}
	sort.SliceStable(cs, func(a, b int) bool { return cs[a].n > cs[b].n })
	var ganadores []ProductoBot
	for _, c := range cs {
		if c.n == mejor {
			ganadores = append(ganadores, c.p)
		}
	}
	if len(ganadores) == 1 {
		tipo := primeraPalabra(ganadores[0].Nombre)
		for _, c := range cs {
			if c.n > 0 && c.n < mejor && primeraPalabra(c.p.Nombre) == tipo {
				ganadores = append(ganadores, c.p)
			}
		}
	}
	return ganadores
}

func primeraPalabra(nombre string) string {
	f := strings.Fields(asistente.Normalizar(nombre))
	if len(f) == 0 {
		return ""
	}
	return strings.TrimSuffix(f[0], "s")
}

// productoElegido es el producto del que pide precio: el único que vino, o
// el que más palabras de la consulta tiene en el nombre, si es uno solo. La
// Melamina Blanca le gana a la Negra cuando pidieron «melamina blanca»; con
// «melamina» sola empatan y se pregunta.
func productoElegido(ps []ProductoBot, consulta string) *ProductoBot {
	if len(ps) == 1 {
		return &ps[0]
	}
	var palabras []string
	for _, w := range strings.Fields(asistente.Normalizar(consulta)) {
		if len(w) > 2 {
			palabras = append(palabras, w)
		}
	}
	mejor, cuantos, idx := 0, 0, -1
	for i, p := range ps {
		n := 0
		nombre := strings.Fields(asistente.Normalizar(p.Nombre))
		for _, w := range palabras {
			for _, x := range nombre {
				if mismaPalabra(x, w) {
					n++
					break
				}
			}
		}
		switch {
		case n > mejor:
			mejor, cuantos, idx = n, 1, i
		case n == mejor && n > 0:
			cuantos++
		}
	}
	if cuantos == 1 && idx >= 0 {
		return &ps[idx]
	}
	return nil
}
