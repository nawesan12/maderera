package whatsapp

import (
	"net/url"
	"regexp"
	"slices"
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
var rePersona = regexp.MustCompile(`\b(persona|personas|humano|humana|hablar con|con alguien|hay alguien|asesor|asesora|asesoramiento|asesorar|asesoren|asesorame|atencion al cliente|vendedor|vendedora|que me llamen|llamame|llamenme|me llamas|me llaman|me (?:podes|pueden|puede|podrian|podrias) llamar|bot|robot|chatbot|contestador|(?:pasa|pasame|pasas|comunica|comunicame|comunicas) con|(?:el|la) (?:duen[oa]|encargad[oa]|gerente|jefe|jefa)|(?:sos|es|eres|estas|esta|me (?:esta|estas) contestando|contestando|contesta|habla|hablando|hablo) (?:con )?(?:una |un |la )?(?:maquina|robot|inteligencia artificial|ia|contestador)|respuesta automatica)\b`)

func pideUnaPersona(texto string) bool {
	return rePersona.MatchString(asistente.Corregir(asistente.Normalizar(texto)))
}

// reListaDePrecios: pide la lista entera, no el precio de algo.
var reListaDePrecios = regexp.MustCompile(`\b(?:lista|listado|listita) de precios?\b|\blista (?:con|de) (?:los|todos los) precios\b|\btodos los precios\b`)

// reEsUnBot: pregunta si le contesta una máquina («¿sos un bot?»). Se le
// contesta la verdad, sin pasarlo (charla en vivo, 21/12/2026): si quiere
// a alguien, lo pide.
var (
	reEsUnBot        = regexp.MustCompile(`\b(?:sos|es|eres|estas|esto es|me (?:esta|estas) contestando|me contesta|estoy hablando con|hablo con|habla) (?:con )?(?:un |una |la |el )?(?:bot|robot|chatbot|maquina|ia|inteligencia artificial|contestador|humano|humana|persona real|persona de verdad|automatico)\b|\bsos (?:real|humano|humana)\b`)
	reQuiereAAlguien = regexp.MustCompile(`\b(no quiero|quiero hablar|quiero una persona|pasame|pasa con|comunicame|necesito hablar)\b`)
)

func preguntaSiEsBot(texto string) bool {
	t := asistente.Corregir(asistente.Normalizar(texto))
	// «Sos una máquina de mierda» no pregunta: es un insulto, y no se
	// contesta (recorrido del bot, 1/1/2027).
	return reEsUnBot.MatchString(t) && !reQuiereAAlguien.MatchString(t) && !reInsulto.MatchString(t)
}

var (
	reAceptanCheque = regexp.MustCompile(`\b(aceptan|aceptas|acepta|toman|tomas|reciben|recibis|se puede pagar|puedo pagar|pagar con|pago con|se paga con|trabajan con)\b.{0,40}\b(cheques?|echeqs?|e cheqs?|cheque electronico)\b`)
	reNombraCheque  = regexp.MustCompile(`\b(cheques?|echeqs?|e cheqs?)\b`)
	reCuotas        = regexp.MustCompile(`\b(cuotas?|sin interes)\b`)
)

// preguntaPorCheque: pregunta si se puede pagar con cheque.
func preguntaPorCheque(texto string) bool {
	return reAceptanCheque.MatchString(asistente.Corregir(asistente.Normalizar(texto)))
}

// notaDePago es lo que las formas de pago cargadas no dicen: si acepta
// cheque y las cuotas sin interés. No se inventa: lo confirma una persona.
func notaDePago(texto string) string {
	t := asistente.Corregir(asistente.Normalizar(texto))
	cheque, cuotas := reNombraCheque.MatchString(t), reCuotas.MatchString(t)
	switch {
	case cheque && cuotas:
		return "\n\nLo del cheque y las cuotas sin interés te lo confirma alguien del mostrador: escribí *persona*."
	case cheque:
		return "\n\nSi se puede con cheque, y a qué plazo, te lo confirma alguien del mostrador: escribí *persona*."
	case cuotas:
		return "\n\nLas cuotas sin interés dependen de la tarjeta y del momento: te lo confirma alguien del mostrador si escribís *persona*."
	}
	return ""
}

// reSoloGracias: el mensaje es solo un agradecimiento («gracias!!», «dale
// genio, gracias 👍»). Un «ok» solo no es esto: no se contesta.
var reSoloGracias = regexp.MustCompile(`^(?:(?:ok|oka|okey|dale|bueno|listo|perfecto|genial|joya|barbaro|buenisimo|genio|genia|crack|capo|excelente|muy amable|que amable)\s+)*(?:muchas |mil )?gracias(?:\s+(?:genio|genia|crack|capo|maestro|che|por todo|por la info|por la informacion|por la atencion|igual|nomas|totales|de nuevo))*$`)

const textoDeNada = "¡De nada! Cualquier otra cosa, escribime por acá."

func soloAgradece(texto string) bool {
	t := strings.Join(strings.Fields(strings.NewReplacer(",", " ", ".", " ").Replace(asistente.Corregir(asistente.Normalizar(texto)))), " ")
	return reSoloGracias.MatchString(t)
}

// reComprobante: avisa que va a mandar el comprobante.
var reComprobante = regexp.MustCompile(`\b(?:te|les|le) (?:mando|paso|envio|adjunto|voy a mandar|voy a pasar|mandare) (?:el|un|la|los) (?:comprobantes?|captura|transferencia)|\b(?:ahi|ahora|ya) (?:te )?(?:mando|va|paso|envio) (?:el )?comprobante`)

func vaAMandarComprobante(texto string) bool {
	return reComprobante.MatchString(asistente.Corregir(asistente.Normalizar(texto)))
}

// reNumeroEquivocado: escribió a otro número («perdón, me equivoqué»). No
// se contesta: no era para la maderera.
var reNumeroEquivocado = regexp.MustCompile(`\b(me equivoque de (?:numero|chat|contacto|persona|whatsapp)|numero equivocado|equivocad[oa] de (?:numero|chat)|no era (?:para (?:vos|ustedes|aca|este numero)|aca)|era para otra persona|le escribi a otr[oa]|mande (?:a|al) (?:otro|cualquier) (?:numero|chat))\b`)

// reParaLaFamilia: le habla a alguien de la casa («hola ma ya salí para
// casa», «amor compro pan?»), sin nada de la maderera: es para otro número
// (segunda charla en vivo: contestaba «No lo encontré»).
var reParaLaFamilia = regexp.MustCompile(`^(?:hola\s+|ey\s+|che\s+)?(?:ma|mami|mama|pa|papi|papa|amor|gordi|gorda|gordo|abu|abue|hija|hijo|nena|nene|bebe)\b.*\b(?:sali|salgo|llego|llegando|vuelvo|volves|casa|pan|comida|cena|almuerzo|te quiero|te amo|colegio|escuela|buscame|busco|compro|compras)\b`)

func numeroEquivocado(texto string) bool {
	t := asistente.Corregir(asistente.Normalizar(texto))
	if reParaLaFamilia.MatchString(t) && !nombraProducto(t) {
		return true
	}
	return reNumeroEquivocado.MatchString(t)
}

// Un reclamo o una pregunta sobre su cuenta: no hay respuesta automática que
// sirva, y contestar el catálogo («Esto tenemos: Deck…») a quien le faltó una
// tabla es peor que no contestar. Pasa a una persona con el porqué.
var (
	reReclamo = regexp.MustCompile(`\b(reclamo|reclamar|queja|quejarme|me falto|me faltaron|faltaron|falto una|falto un|faltante|faltan|vino mal|vinieron mal|me cobraron|cobraron de mas|cobraron mal|no me llego|nunca llego|no llego|defectuos[oa]s?|en mal estado|devolver|devolucion|(?:mandaron|entregaron|trajeron|dieron|cortaron|hicieron|cobraron|facturaron|cargaron) mal|(?:corte|cortes|medida|medidas) (?:salio|salieron|vino|vinieron|esta|estan) mal|pedi \d+ y (?:me )?(?:trajeron|mandaron|llegaron|vinieron|entregaron|dieron|cargaron)|(?:me )?(?:llego|llegaron|vino|vinieron|trajeron|mandaron|entregaron|dejaron|dieron|cargaron)\s+(?:solo\s+|nada mas\s+|solamente\s+)?\d+\b.{0,40}\by\s+(?:eran|era|pedi|habia pedido|habiamos pedido|compre|compramos|tenian que ser|son)\s+\d+|(?:eran|pedi|compre|compramos)\s+\d+\b.{0,40}\by\s+(?:me\s+)?(?:llegaron|vinieron|trajeron|mandaron|dieron|entregaron)\s+(?:solo\s+)?\d+|falta(?:n|ba|ban)? (?:una|un|dos|tres|\d+) (?:placas?|tirantes?|piezas?|tablas?|listones?|unidades|bultos?) (?:en|del|de mi|de la) (?:el |mi |la )?(?:pedido|entrega|envio|compra)|(?:vino|vinieron|llego|llegaron|esta|estan|salio|salieron|dieron|vendieron|entregaron|trajeron|recibi|recibimos|dejo|dejaron|bajaron|descargaron)\s+(?:[a-z0-9]+\s+){0,3}(?:rot[oa]s?|rayad[oa]s?|fallad[oa]s?|golpead[oa]s?|partid[oa]s?|quebrad[oa]s?|manchad[oa]s?|danad[oa]s?|astillad[oa]s?|mojad[oa]s?|hinchad[oa]s?|torcid[oa]s?|combad[oa]s?|doblad[oa]s?|despegad[oa]s?|picad[oa]s?|con fallas?|con una falla|con un golpe))\b`)
	reCuenta  = regexp.MustCompile(`\b(tengo cuenta(?: corriente)?|(?:anotan|anotas|anotalo|anotamelo|cargan|cargas|cargalo|cargamelo|pasalo|ponelo|mandalo) (?:en|a) (?:la|mi) cuenta|a cuenta corriente|en mi cuenta|cheque|cheques|echeq|echeqs|e cheq|rechazaron|rechazado|rechazada|mi cuenta|mi saldo|cuanto debo|lo que debo|deuda|estado de cuenta|resumen de cuenta|mail raro|correo raro|nota de credito|factura mal|mi factura|mis facturas|la factura de|copia de la factura|(?:mandas|mandan|pasas|pasan|envias|envian|mandame|pasame|necesito|quiero) (?:la|mi|una copia de la) factura|el remito|mi remito|mi recibo|el recibo)\b`)
	// Un reclamo dicho con bronca, sin decir qué se rompió (banco de
	// conversaciones, 17/12/2026): «una vergüenza, nadie me contesta».
	reBronca = regexp.MustCompile(`\b(recaliente|re caliente|estoy caliente|calentisim[oa]|enojad[oa]|indignad[oa]|estoy hart[oa]|(?:es )?la (?:segunda|tercera) vez(?: que)?|otra vez lo mismo|siempre lo mismo|verguenza|un desastre|pesim[oa]|mala atencion|malisima atencion|nadie (?:me )?(?:contesta|responde|atiende)|no (?:me )?(?:contestan|responden|atienden)|sigo esperando|estoy esperando|hace (?:una|un|dos|tres|\d+) (?:semanas?|dias?|meses?) que|estafa|estafadores|chorros|ladrones|no vino|nunca vino|no vinieron|nunca vinieron|nunca me (?:llamaron|avisaron)|me dejaron plantad[oa])\b`)
	// Pregunta por un pedido suyo: el estado lo sabe una persona. «El
	// pedido 00123», «ya hice el pedido por la web», «cómo va mi corte».
	rePedidoPropio = regexp.MustCompile(`\b(mi pedido|mis pedidos|el pedido que (?:hice|pedi|encargue)|mi compra|lo que compre|lo que pedi|numero de pedido|seguimiento|ped-?\d+|pedido (?:n|nro|numero)?\s*\d{2,}|(?:hice|realice|tengo|tenemos|hicimos) (?:el|un) pedido|mi corte|mis cortes|el corte que (?:deje|encargue|pedi|mande)|como (?:va|viene) (?:mi|el) (?:corte|pedido))\b`)
	// Quiere cancelar algo que ya pidió (banco, 21/12/2026): lo hace una
	// persona, que ve si ya se cortó o salió.
	reCancelarPedido = regexp.MustCompile(`\b(?:cancel(?:ar|a|en|o|amos)|anul(?:ar|a|en|o|amos)|dar de baja|suspender) (?:el |la |mi |un |una |los |las )?(?:pedido|compra|orden|presupuesto|corte|encargo|envio|entrega)`)
	// «Me llegó el pedido pero falta una placa»: falta algo de lo que le
	// entregaron. Sin la entrega, «me falta una placa para el mueble» es
	// otro pedido.
	reFaltaAlgo = regexp.MustCompile(`\bfalta(?:n|ba|ban)? (?:una|un|dos|tres|\d+) [a-z]+`)
	reEntregado = regexp.MustCompile(`\b(llego|llegaron|trajeron|entregaron|mandaron|vino|vinieron|recibi|recibimos|el pedido|la entrega|el envio|el flete)\b`)
	// La factura que salió mal: la corrige quien factura.
	reFacturaMal = regexp.MustCompile(`\b(?:factura|cuit)\b.{0,30}\b(?:mal|equivocad[oa]|incorrect[oa]|erroneo|error)\b`)
)

// motivoDePersona dice por qué un texto va derecho a una persona, o vacío.
func motivoDePersona(texto string) string {
	t := asistente.Corregir(asistente.Normalizar(texto))
	switch {
	case reReclamo.MatchString(t), reBronca.MatchString(t), reFaltaAlgo.MatchString(t) && reEntregado.MatchString(t):
		return "Es un reclamo."
	case reCancelarPedido.MatchString(t):
		return "Quiere cancelar un pedido."
	case reFacturaMal.MatchString(t):
		return "Dice que la factura salió mal."
	case rePedidoPropio.MatchString(t) && pideCambioDelPedido(texto):
		return "Pide un cambio en su pedido (dirección, fecha o lo que lleva)."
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
// Sin «placa» también vale si lo que sigue es una placa: «2/3 de melamina»,
// «medio fenólico», «media de aglomerado», «la quiero a la mitad»
// (recorrido del bot, 1/1/2027: se cotizaba la entera sin avisar). «El de
// media» sola sigue siendo 1/2" (tirantes, machimbre).
// «2 medias placas», «3 tercios de MDF», «2 cuartos de melamina»: tantas
// partes (con el número, la cantidad). «Dos tercios» y «tres cuartos» en
// letras son una parte de 2/3 o 3/4; el precio da lo mismo.
var reFraccion = regexp.MustCompile(`\b(?:(media|medias|medio|medios|mitad de|la mitad de|1/2)\s+(?:de\s+)?(?:una\s+|la\s+|el\s+)?(?:placas?|` + placasDeLaFraccion + `)|(1/3|2/3|1/4|3/4)\s+(?:de\s+)?(?:una\s+|la\s+|el\s+)?(?:placas?|` + placasDeLaFraccion + `)|(un tercio|dos tercios|un cuarto|tres cuartos|una mitad|(?:a|por) (?:la )?mitad|al medio)|(tercios|cuartos)\s+(?:de\s+)?(?:placas?|` + placasDeLaFraccion + `))\b`)

const placasDeLaFraccion = `melamina|mdf|fenolico|aglomerado|terciado|osb|enchapado|multilaminado|fibrofacil|tablero|hoja`

// fraccionPedida es la parte de la placa que pidió («1/2», «1/3», «2/3»,
// «1/4», «3/4»), o vacío.
func fraccionPedida(texto string) string {
	t := asistente.Normalizar(texto)
	loc := reFraccion.FindStringSubmatchIndex(t)
	if loc == nil {
		return ""
	}
	g := make([]string, len(loc)/2)
	for i := range g {
		if loc[2*i] >= 0 {
			g[i] = t[loc[2*i]:loc[2*i+1]]
		}
	}
	// «3 placas y media de MDF»: tres enteras y una media, lo arma el
	// carrito (reYMedia); no son tres medias.
	if g[1] != "" && strings.HasSuffix(strings.TrimRight(t[:loc[0]], " "), " y") {
		return ""
	}
	switch {
	case g[1] != "":
		return "1/2"
	case g[2] != "":
		return g[2]
	}
	switch g[4] {
	case "tercios":
		return "1/3"
	case "cuartos":
		return "1/4"
	}
	if f, ok := map[string]string{"un tercio": "1/3", "dos tercios": "2/3", "un cuarto": "1/4", "tres cuartos": "3/4"}[g[3]]; ok {
		return f
	}
	// «una mitad», «a la mitad», «por la mitad», «al medio».
	return "1/2"
}

// reFraccionEnNumeros: «3/4 de melamina», «1/3 placa de MDF».
var reFraccionEnNumeros = regexp.MustCompile(`\b[123]/[234](\s+(?:de\s+)?(?:una\s+|la\s+|el\s+)?(?:placas?|` + placasDeLaFraccion + `)\b)`)

// sinFraccionEnNumeros saca la parte dicha con números antes de buscar: el
// «3» de «3/4 de melamina blanca 18» se leía como espesor y anotaba MDF de
// 3 mm (recorrido del bot, 1/1/2027). La parte ya la lee fraccionPedida.
func sinFraccionEnNumeros(texto string) string {
	t := asistente.Normalizar(texto)
	if !reFraccionEnNumeros.MatchString(t) {
		return texto
	}
	return strings.TrimSpace(reFraccionEnNumeros.ReplaceAllString(t, "$1"))
}

// sinLaFraccion es el texto sin la parte pedida ni «placa»: lo que queda
// dice si nombró otro producto («y media de MDF?») o es la misma.
func sinLaFraccion(texto string) string {
	t := asistente.Normalizar(texto)
	if loc := reFraccion.FindStringIndex(t); loc != nil {
		// Si la fracción nombra el material («media de MDF»), queda.
		m := t[loc[0]:loc[1]]
		if !reFraccionConMaterial.MatchString(m) {
			t = t[:loc[0]] + " " + t[loc[1]:]
		}
	}
	return rePalabraPlaca.ReplaceAllString(t, " ")
}

var (
	reFraccionConMaterial = regexp.MustCompile(`\b(` + placasDeLaFraccion + `)$`)
	rePalabraPlaca        = regexp.MustCompile(`\b(placas?|hojas?)\b`)
)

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
	// Por la calle: «la sucursal de Juan B. Justo», «la de Canosa». Con
	// «la de» o «sucursal de» adelante: «Maderera Juan B. Justo» es el
	// negocio, no la sucursal.
	sinPuntos := strings.Join(strings.Fields(strings.ReplaceAll(t, ".", " ")), " ")
	for i := range ss {
		if c := calleDe(ss[i].Direccion); c != "" && regexp.MustCompile(`\b(?:la de|sucursal de|local de|sobre|la que esta en|la de la) (?:la )?(?:av |avenida |diagonal |diag )?`+regexp.QuoteMeta(c)+`\b`).MatchString(sinPuntos) {
			return &ss[i]
		}
	}
	return nil
}

// reCalle es la calle de una dirección: «Av. Juan B. Justo 4153, Mar del
// Plata» es «juan b justo».
var reCalle = regexp.MustCompile(`^(?:av|avenida|diagonal|diag|calle)?\s*([a-z][a-z .]*?)\s+\d`)

func calleDe(direccion string) string {
	if g := reCalle.FindStringSubmatch(asistente.Normalizar(strings.ReplaceAll(direccion, ".", " "))); g != nil {
		return strings.Join(strings.Fields(g[1]), " ")
	}
	return ""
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

var reEnvioPegado = regexp.MustCompile(`\b(envio|envios)\s+sa([a-z]{4,})\b`)

var noSonLugares = map[string]bool{
	"domicilio": true, "casa": true, "obra": true, "la obra": true, "zona": true, "la zona": true, "mi casa": true,
	"cuanto": true, "que": true, "todo": true, "toda": true, "partir": true, "tiempo": true, "cuantos": true,
}

// lugarDeEnvio es el lugar por el que pregunta, normalizado, o vacío.
func lugarDeEnvio(texto string) string {
	t := asistente.Corregir(asistente.Normalizar(texto))
	// «Hacen envío satandil»: whisper pega la «s a» al lugar.
	t = reEnvioPegado.ReplaceAllStringFunc(t, func(m string) string {
		g := reEnvioPegado.FindStringSubmatch(m)
		if strings.HasPrefix(g[2], "bad") {
			return m // «envíos sábados»
		}
		return g[1] + " a " + g[2]
	})
	for _, g := range reLugar.FindAllStringSubmatch(t, -1) {
		l := strings.TrimSpace(g[1])
		if !noSonLugares[l] && !noSonLugares[strings.Fields(l)[0]] {
			return l
		}
	}
	return ""
}

// barriosDeMarDelPlata son los barrios que la gente nombra en vez de la
// ciudad («el flete a Punta Mogotes»). Solo los que no se confunden con otro
// lugar del país («San Juan», «Belgrano», «Constitución» no). Batán, Sierra
// de los Padres, Chapadmalal y Camet tampoco: son otras localidades, con su
// zona o a consultar.
var barriosDeMarDelPlata = []string{"punta mogotes", "mogotes", "la perla", "los troncos", "chauvin", "playa grande",
	"playa chica", "alfar", "bosque peralta ramos", "peralta ramos", "jardin peralta ramos", "colinas de peralta ramos",
	"parque luro", "don bosco", "caisamar", "pinos de anchorena", "punta iglesia", "playa serena", "acantilados",
	"termas huinco", "faro norte", "bernardino rivadavia", "villa primera", "parque palermo", "general pueyrredon",
	"las avenidas", "la juanita", "el martillo", "florentino ameghino", "san patricio", "las lilas"}

func esBarrioDeMarDelPlata(lugar string) bool {
	for _, b := range barriosDeMarDelPlata {
		if lugar == b || strings.HasPrefix(lugar, b+" ") {
			return true
		}
	}
	return false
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
var reCortado = regexp.MustCompile(`\b(cortad[oa]s?|cortar|cortame|cortarla|cortarlas|cortas|corten|cortarme|cortarmela|cortarmelas|a medida|en piezas)\b`)

func pideCortado(texto string) bool { return reCortado.MatchString(asistente.Normalizar(texto)) }

// reSeparador parte «2 placas de melamina blanca 18 y 6 bisagras» en los
// renglones del pedido.
var reSeparador = regexp.MustCompile(`\s*(?:,|;|\by\b|\bmas\b|\+)\s*`)

// renglonesDelPedido son las partes de un pedido de varios productos: cada
// una nombra un rubro distinto («melamina» y «bisagras»). Con una sola, nil.
func renglonesDelPedido(texto string) []string {
	// El «+» separa, y Normalizar lo borra.
	t := asistente.Corregir(asistente.Normalizar(strings.ReplaceAll(texto, "+", " y ")))
	var out []string
	vistos := map[string]bool{}
	for _, parte := range reSeparador.Split(t, -1) {
		e := asistente.Entender(parte)
		// Del mismo rubro pueden ser dos productos: «3 placas de fenólico 18
		// + 2 de OSB 15» (banco, 21/12/2026). Cuenta lo que nombra, sin
		// «placas».
		que := strings.TrimSpace(reGenerico.ReplaceAllString(e.Consulta, " "))
		// «…, necesito para un techo de 20 m2»: es para qué y cuánto del
		// mismo producto, no otro renglón (tercera charla en vivo).
		if e.Rubro == "" || que == "" || vistos[que] || reParaQueEs.MatchString(strings.TrimSpace(parte)) {
			continue
		}
		vistos[que] = true
		out = append(out, strings.TrimSpace(parte))
	}
	if len(out) < 2 {
		return nil
	}
	return out
}

var reParaQueEs = regexp.MustCompile(`^(?:y\s+)?(?:(?:lo|la|los|las)\s+)?(?:necesito|necesitaria|quiero|es|son|seria|va|van)?\s*(?:unos?|unas?\s+)?(?:\d+\s*(?:m2|metros?(?: cuadrados)?|mts2?)\s+)?para\s+(?:un|una|el|la|mi|hacer|cubrir|forrar|revestir|techar)\b`)

var reGenerico = regexp.MustCompile(`\b(placa|placas|presupuesto|cotizacion|unidad|unidades|piezas?|tiras?)\b`)

// Un despiece mandado en varios mensajes seguidos («2 de 1200x500» / «4 de
// 500x300» / «con canto»): es un solo corte (banco, 21/12/2026). Antes salían
// dos cortes y el canto quedaba afuera.
var (
	reCantoOVeta = regexp.MustCompile(`\b(canto|cantos|tapacanto|canteado|veta)\b`)
	rePiezaSola  = regexp.MustCompile(`^\d{1,3}\s*(?:piezas?\s*)?(?:de\s+)?\d{2,4}\s*[x×]\s*\d{2,4}\b`)
)

// juntarPiezas recibe los textos de una ráfaga (vacío lo que no es texto) y
// junta en el primero las piezas y los agregados («con canto», «en MDF de
// 18») que siguen a un despiece. Los que se juntaron quedan vacíos.
func juntarPiezas(textos []string) []string {
	out := append([]string(nil), textos...)
	base := -1
	// cabecera: el mensaje de recién dice el material del corte y todavía no
	// trae piezas («necesito cortar melamina blanca 18» / «4 de 80x50»). Las
	// piezas que siguen van con él: sin esto salían dos respuestas, «pasame
	// el despiece» y un corte sin material (Mari, la prueba en vivo del
	// 21/12/2026).
	cabecera := -1
	for i, t := range out {
		if strings.TrimSpace(t) == "" {
			continue
		}
		n := asistente.Normalizar(t)
		despiece := asistente.LeerDespiece(n) != nil || rePiezaSola.MatchString(n)
		agregado := !strings.Contains(t, "?") && len(strings.Fields(n)) <= 8 &&
			(reCantoOVeta.MatchString(n) || (asistente.Entender(n).Rubro == "placas" && asistente.LeerDespiece(n) == nil && !reHayNumeroSinMedida(n)))
		switch {
		case base >= 0 && (despiece || agregado):
			out[base] = strings.TrimRight(out[base], " ,.") + ", " + t
			out[i] = ""
		case despiece && cabecera >= 0:
			out[cabecera] = strings.TrimRight(out[cabecera], " ,.") + ", " + t
			out[i] = ""
			base = cabecera
		case despiece:
			base = i
		default:
			base = -1
		}
		cabecera = -1
		if !despiece && esCabeceraDeCorte(t, n) {
			cabecera = i
		}
	}
	return out
}

// esCabeceraDeCorte: dice qué placa quiere, sin las piezas y sin preguntar
// nada: «necesito cortar melamina blanca 18», «quiero cortar mdf de 18»,
// «melamina blanca 18». Si lo que sigue son piezas, es el material del corte.
func esCabeceraDeCorte(t, n string) bool {
	if strings.Contains(t, "?") || len(strings.Fields(n)) > 10 || reHayNumeroSinMedida(n) || preguntaPrecio(t) {
		return false
	}
	return asistente.Entender(n).Rubro == "placas"
}

// reHayNumeroSinMedida: «3 placas de mdf» es un pedido, no el material del
// corte de arriba; «en mdf de 18» sí lo es.
func reHayNumeroSinMedida(n string) bool {
	return reCantidad.MatchString(n)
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

// Lo que pasa a una persona porque no hay respuesta automática que no
// invente algo (banco de conversaciones, 21/12/2026): el CBU, el precio por
// pie, los retazos que hay, un descuento, el pedido mínimo, un consejo. Va
// después de las promociones: «descuento con el banco Nación» es la promo.
var (
	reCBU    = regexp.MustCompile(`\b(cbu|cvu|alias|numero de cuenta|nro de cuenta|datos bancarios|datos (?:para|de la) (?:transferir|transferencia|cuenta)|a (?:donde|que cuenta) (?:te |les )?(?:transfiero|deposito))\b`)
	rePie    = regexp.MustCompile(`\b(?:x|por|el|al|del|un|cada) pies?\b|\bpies? (?:tablar|tablares|cuadrados?|cubicos?)\b`)
	reRetazo = regexp.MustCompile(`\b(retazos?|retal(?:es)?|sobrantes?|recortes?|despuntes?|restos de placas?)\b`)
	// Lo que sale del aserradero y no está en el catálogo: si hay, lo sabe
	// el mostrador. Ni «no vendemos» ni «no lo encontré».
	// Estacionar o cargar en la puerta: lo sabe el mostrador.
	reEstacionar    = regexp.MustCompile(`\b(estacionamiento|estacionar|estaciono|donde dejo el auto|donde dejo la camioneta|lugar para cargar|playa de carga|playon)\b`)
	reDelAserradero = regexp.MustCompile(`\b(lena|aserrin|viruta|virutas|pallets?|palets?|tarimas?|costaneros?)\b`)
	reRegateo       = regexp.MustCompile(`\b(mas barat[oa]s?|mas economic[oa]s?|descuentos?|descuentit[oa]s?|rebajita|rebaja|rebajar|precio (?:especial|por cantidad|x cantidad|por mayor)|mejor precio|lo mejor que|regate\w*|precio (?:de )?amig[oa]s?|precio de conocid[oa]|me (?:dijo|dijeron|habia dicho|prometio|prometieron)\b.{0,30}\bque me (?:hac\w*|har\w*|dej\w*|dab\w*|da|dan)\b|un \d{1,2} (?:por ciento |porciento )?(?:en todo|de descuento|off|menos)|me (?:lo |la |los |las )?(?:haces|hacen|dejas|dejan|das|dan) (?:un |algun |mas |a )?(?:precio|descuento|mejor|barat\w*))\b`)
	reDelRubro      = regexp.MustCompile(`\b(profesional\w*|carpinter\w*|arquitect\w*|constructor\w*|cuenta corriente|mayorista\w*|revend\w*|cupon\w*|codigo)\b`)
	reMinimo        = regexp.MustCompile(`\b(?:pedido|compra|monto|cantidad) minim[oa]\b`)
	reMayorista     = regexp.MustCompile(`\b(mayorista|mayoristas|por mayor|al por mayor|revender|reventa|revendedor|revendedores)\b`)
	reTrabajo       = regexp.MustCompile(`\b(busco trabajo|buscando trabajo|buscan personal|buscando personal|necesitan personal|necesitan gente|toman gente|mi cv|el cv|curriculum|curriculo|trabajar con (?:ustedes|uds)|trabajar ahi|empleo|vacante)\b`)
	reProveedor     = regexp.MustCompile(`\b(soy representante|somos representantes|les (?:quiero|queremos|queria|queriamos) ofrecer|ofrecerles|nuestros productos|nuestros servicios|soy proveedor|somos proveedores|proveedor de|somos una agencia|agencia de (?:marketing|publicidad|diseno)|marketing digital|aumenta tus ventas|campanas en (?:instagram|facebook|redes|google)|community manager|posicionamiento web|reunion sin cargo|pagina web para tu (?:negocio|empresa))\b`)
	reBorrarDato    = regexp.MustCompile(`\b(borr(?:en|a|ar|ame) (?:mis|mi|todos mis) (?:datos|numero|telefono|informacion)|elimin(?:en|ar) (?:mis|mi) (?:datos|numero|telefono)|mis datos personales|proteccion de datos)\b`)
	reDatoAjeno     = regexp.MustCompile(`\b(?:datos|telefono|numero|direccion|mail|correo|nombre|cuit) (?:del|de la|de un|de una|de otro|de otra|de los|de mi) (?:ultimo |ultima |otro |otra )?(?:cliente|clientes|persona|vecino|vecina|comprador)\b`)
	reRecomendar    = regexp.MustCompile(`\b(?:recomenda\w*|recomiend\w*|conocen|conoces|me pasan|me pasas|tienen) (?:a |el contacto de )?(?:un|una|algun|alguna) (?:buen |buena )?(carpinter\w*|instalador\w*|colocador\w*|plomero|albanil|arquitect\w*|maestro mayor|herrero|electricista|techista|durlero|pintor|mueblero|ebanista)\b`)
	reConsejo       = regexp.MustCompile(`\b(que es mejor|que (?:me )?conviene|cual (?:es mejor|conviene|me conviene|me recomendas|recomendas|me recomiendan)|que me recomendas|que me recomiendan|me aconsejas|que material (?:uso|va|conviene|me conviene))\b`)
	reIngles        = regexp.MustCompile(`\b(hi|hello|do you|you have|how much|is it|please|thanks|thank you|i need|i want|i would|sell|price|wood|plywood|board|where is|are you|open)\b`)
)

// motivoParaDerivar es por qué un texto pasa a una persona aunque se entienda.
// reRepetirPedido: «lo mismo que la vez pasada», «repetime el último
// pedido» (tercera charla en vivo: el bot contestaba «No lo encontré»).
var reRepetirPedido = regexp.MustCompile(`\b(?:lo mismo|el mismo pedido|lo de siempre|igual) (?:que|de) (?:la (?:vez|ultima vez|otra vez|semana|compra) pasada|la ultima vez|la otra vez|siempre|el mes pasado|el otro dia|antes|mi ultim[oa] (?:pedido|compra))\b|\brepet\w* (?:el|mi|la) (?:ultim[oa] )?(?:pedido|compra)\b|\blo de siempre\b`)

func motivoParaDerivar(texto string) string {
	t := asistente.Corregir(asistente.Normalizar(texto))
	switch {
	case reRepetirPedido.MatchString(t):
		return "Quiere repetir un pedido anterior: buscalo en sus compras."
	case reDatoAjeno.MatchString(t):
		return "Pide datos de otro cliente: no se dan."
	case reBorrarDato.MatchString(t):
		return "Pide que borren sus datos personales."
	case reCBU.MatchString(t):
		return "Pide el CBU o el alias para transferir."
	case reTrabajo.MatchString(t):
		return "Busca trabajo."
	case reProveedor.MatchString(t):
		return "Es un proveedor que ofrece algo."
	case len(reIngles.FindAllString(t, -1)) >= 2:
		return "Escribe en inglés."
	case reMinimo.MatchString(t):
		return "Pregunta el pedido mínimo mayorista."
	case reRetazo.MatchString(t):
		return "Pregunta por retazos: los que hay los sabe el mostrador."
	case reEstacionar.MatchString(t):
		return "Pregunta si hay estacionamiento o lugar para cargar."
	case reDelAserradero.MatchString(t):
		return "Pregunta por leña, aserrín o pallets: si hay, lo sabe el mostrador."
	case rePie.MatchString(t):
		return "Pide precio por pie de madera."
	case reRegateo.MatchString(t) && !reDelRubro.MatchString(t):
		return "Pide un descuento o un mejor precio."
	case reRecomendar.MatchString(t):
		return "Pide que le recomienden a alguien del oficio."
	case reConsejo.MatchString(t):
		return "Pide consejo sobre qué material usar."
	}
	return ""
}

// reOficio: trabaja del rubro (carpintero, arquitecto). Aunque diga
// «precio mayorista», es la cuenta profesional: no compra para revender.
var reOficio = regexp.MustCompile(`\b(carpinter\w*|arquitect\w*|constructor\w*|ebanista|mueblero|durlero|instalador\w*|colocador\w*)\b`)

// reDeLaCuenta son las palabras del oficio y de la cuenta, que no son del
// producto: «carpintero», «cuenta», «ustedes».
var reDeLaCuenta = regexp.MustCompile(`\b(soy|somos|carpinter\w*|arquitect\w*|constructor\w*|profesional\w*|cuenta|cuentas|corriente|tengo|doy|te|con|ustedes|uds|cliente|clientes|pasas|pasa|pasame|precio)\b`)

// reConsumidorFinal: la factura es para un consumidor final, sin CUIT.
var reConsumidorFinal = regexp.MustCompile(`\bconsumidor final\b`)

// esMayorista: compra para revender («somos una maderera, queremos
// revender Moldava»). Es la cuenta mayorista, no un regateo.
func esMayorista(texto string) bool {
	return reMayorista.MatchString(asistente.Corregir(asistente.Normalizar(texto)))
}

// reCancelacion: deja la consulta («ah no, dejá», «olvidate, ya lo
// conseguí»). No se contesta: insistir es peor.
var reCancelacion = regexp.MustCompile(`^(?:(?:ah|eh|bueno|no|ok|dale|uh|ufa|perdon|gracias)\s*)*(?:deja|dejalo|dejala|dejalo ahi|deja nomas|olvidate|olvidalo|olvida|cancela|cancelalo|no importa|nada|mejor no|ya (?:lo|la|los|las) consegui|ya consegui|ya no (?:lo|la|los|las)? ?necesito|despues (?:te )?(?:veo|aviso|escribo)|(?:mejor )?(?:manana|despues|otro dia|la semana que viene|el lunes) (?:paso|lo veo|te escribo|te aviso|vuelvo|voy)|mejor paso|paso (?:manana|despues|otro dia|por ahi|por el local)|lo pienso|lo voy a pensar|no hace falta|no gracias)\b`)

func esCancelacion(texto string) bool {
	t := strings.Join(strings.Fields(strings.NewReplacer(",", " ", ".", " ").Replace(asistente.Corregir(asistente.Normalizar(texto)))), " ")
	// «Paso mañana, ¿a qué hora abren?» no deja la consulta: pregunta.
	if strings.Contains(texto, "?") || reTraePregunta.MatchString(t) {
		return false
	}
	// Corta, sin números y sin nombrar un producto: «nada que ver, quiero
	// 18» no deja la consulta.
	if len(strings.Fields(t)) > 7 || strings.IndexFunc(t, func(r rune) bool { return r >= '0' && r <= '9' }) >= 0 || asistente.Entender(t).Rubro != "" {
		return false
	}
	return reCancelacion.MatchString(t)
}

// reTraePregunta: el mensaje pregunta algo aunque no lleve signo.
var reTraePregunta = regexp.MustCompile(`\b(?:a que hora|hasta que hora|que hora|cuando|donde|cuanto|abren|cierran|atienden|tienen|hay)\b`)

// pideCambioDelPedido: además de preguntar por el pedido, pide algo que
// tiene que hacer una persona.
func pideCambioDelPedido(texto string) bool {
	return reCambioDelPedido.MatchString(asistente.Corregir(asistente.Normalizar(texto)))
}

var reCambioDelPedido = regexp.MustCompile(`\b(?:cambi\w*|agreg\w*|sum\w*|sac\w*|quit\w*|modific\w*|cancel\w*|anul\w*|otra direccion|otro dia|otra fecha|en vez|falta\w*|mal|rot[oa]s?|devol\w*|reclam\w*|factur\w*)\b`)

// reQuieroPedir: quiere pedir algo y todavía no dijo qué.
var reQuieroPedir = regexp.MustCompile(`^(?:(?:hola|buenas|buen dia|buenas tardes)\s*)?(?:quiero|quisiera|queria|necesito|me gustaria|como hago (?:para|un)|puedo) (?:hacer|realizar|encargar|pedir|armar)? ?(?:un |una )?(?:pedido|encargo|compra|presupuesto|cotizacion)(?: por aca| por whatsapp| por este medio)?$`)

func quierePedirSinDecirQue(texto string) bool {
	return reQuieroPedir.MatchString(strings.Trim(asistente.Corregir(asistente.Normalizar(texto)), " .,!?"))
}

// Lo que el motor del asistente entiende distinto de lo que se pregunta por
// WhatsApp (banco de conversaciones, 21/12/2026).
var (
	// «Aserradero» es una sucursal además del lugar donde se corta: «¿tienen
	// fenólico en el aserradero?» es stock y «¿cómo llego al aserradero?»
	// es la dirección. Es el corte si se dice algo del corte.
	reDelCorte = regexp.MustCompile(`\b(corte|cortes|cortar|cortan|cortas|corten|cortame|cortarme|cortarla|cortarlas|a medida|despiece|pasada|pasadas|tapacanto|canto|cantos|cortado|cortada|cortados|cortadas)\b`)
	// «¿Lo puedo pasar a retirar hoy?»: si está abierto.
	reRetiroCuando = regexp.MustCompile(`\b(retirar|retiro|retirarlo|retirarla|retirarlos|retirarlas|pasar a buscar|paso a buscar|pasar a retirar|paso a retirar|ir a buscar|voy a buscar|puedo ir|puedo pasar|paso hoy)\b.*\b(hoy|ahora|ahorita|esta tarde|esta manana|manana|en un rato)\b`)
	// Cómo llegar: es la dirección.
	reComoLlego = regexp.MustCompile(`\b(como llego|como voy|como se llega|para ir|como ir|como los encuentro|donde los encuentro)\b`)
	// Lo que el motor no lee como envío: «¿qué días reparten?».
	reReparto = regexp.MustCompile(`\b(reparten|repartos|reparto|repartir|entregas|entregar|mandar|traer|llevar|llevan|traen|envio|envios)\b`)
	// «¿Se puede pagar cuando me lo entregan?» es el pago, no la entrega.
	rePagarAl = regexp.MustCompile(`\b(se puede pagar|puedo pagar|pagar (?:cuando|al|en la|contra|en efectivo)|pago (?:contra|al recibir|cuando)|abonar)\b`)
	// «¿Y la negra?», «¿y en 15?»: sigue lo de recién.
	reYSigue = regexp.MustCompile(`^(?:y|y el|y la|y los|y las|y en|y de|y del|tambien|ademas)\b`)
)

// corregirIntencion ajusta lo que entendió el motor con lo que es del
// WhatsApp: el aserradero como sucursal, el reparto, el pago al recibir y
// quien compra para revender.
func corregirIntencion(e *asistente.Entendido, texto string) {
	t := asistente.Corregir(asistente.Normalizar(texto))
	switch {
	case e.Intencion == asistente.Cortes && !reDelCorte.MatchString(t):
		// Nombró el aserradero sin hablar del corte: si nombra un producto
		// es lo que hay ahí; si no, la sucursal.
		if e.Rubro != "" || (sinSucursales(e.Consulta) != "" && reStock.MatchString(t) && !reComoLlego.MatchString(t)) {
			e.Intencion = asistente.Buscar
			e.Consulta = sinSucursales(e.Consulta)
		} else {
			e.Intencion = asistente.Horarios
		}
	case reComoLlego.MatchString(t) && e.Rubro == "":
		e.Intencion = asistente.Horarios
	case (preguntaPorFecha(texto) || reRetiroCuando.MatchString(t)) && e.Rubro == "":
		// «¿Trabajan el 24?», «¿lo puedo retirar hoy?»: es el horario.
		e.Intencion = asistente.Horarios
	case e.Intencion == asistente.Envios && rePagarAl.MatchString(t):
		e.Intencion = asistente.Pagos
	case (e.Intencion == asistente.SinIdea || e.Intencion == asistente.Buscar) && e.Rubro == "" && reReparto.MatchString(t):
		e.Intencion = asistente.Envios
	case esMayorista(texto) && e.Intencion != asistente.Persona:
		e.Intencion = asistente.Cuenta
	}
}

// reSucursalEnConsulta son los nombres de las sucursales: «fenólico
// aserradero» no está en ningún producto.
var reSucursalEnConsulta = regexp.MustCompile(`\b(aserradero|casa central|central|sucursal|sucursales|local)\b`)

func sinSucursales(consulta string) string {
	return strings.Join(strings.Fields(reSucursalEnConsulta.ReplaceAllString(consulta, " ")), " ")
}

// reGenerica: la consulta no dice qué producto («5 placas», «unas placas»):
// el producto es el de antes.
var reGenerica = regexp.MustCompile(`^(?:(?:placa|placas|unidad|unidades|tira|tiras|pieza|piezas|una|unas|uno|unos|mas|otra|otras|otro|otros|esa|esas|ese|esos)\s*)+$`)

func esGenerica(consulta string) bool {
	c := strings.TrimSpace(consulta)
	return c != "" && reGenerica.MatchString(c)
}

// reSeguimiento es lo que sigue a un presupuesto armado y lo corrige: un
// número con su unidad, y las muletillas de la corrección.
var reSeguimiento = regexp.MustCompile(`^((?:(?:y|no|perdon|perdona|ah|uh|bueno|dale|mejor|entonces|corrijo|me equivoque|quise decir|en realidad|mas bien|era|eran|son|sean|que|serian|seria|pasame|pasa|haceme|cotizame|precio|presupuesto|por favor|x favor|de|en|el|la|los|las|con)\s+)*)(\d{1,4}(?:[.,]\d{1,2})?)\s*(mm|m2|m|metros?|mts|placas?|unidades|u|tiras?|tirantes?|piezas?)?(?:\s+(?:placas?|mejor|nomas|por favor|x favor|entonces|de espesor))?$`)

// La corrección que además dice lo que no era: «mejor la de 18, no la de
// 15», «son 3 no 2», «en vez de la de 15, la de 18» (banco del 23/12/2026:
// con los dos números no se entendía ninguno). Lo negado se saca y queda lo
// que sí.
var (
	reNegadoAlFinal     = regexp.MustCompile(`\s+(?:y\s+)?(?:no|en vez de|en lugar de)\s+(?:(?:el|la|los|las)\s+)?(?:de\s+)?\d{1,4}(?:[.,]\d{1,2})?(?:\s*(?:mm|placas?|unidades))?$`)
	reNegadoAlPrincipio = regexp.MustCompile(`^(?:(?:no|perdon|mejor)\s+)*(?:en vez de|en lugar de)\s+(?:(?:el|la|los|las)\s+)?(?:de\s+)?\d{1,4}(?:[.,]\d{1,2})?(?:\s*(?:mm|placas?|unidades))?\s+`)
)

func sinLoQueNiega(t string) string {
	for _, re := range []*regexp.Regexp{reNegadoAlFinal, reNegadoAlPrincipio} {
		// Solo si queda otro número: «no, 18» es la corrección entera.
		if x := re.ReplaceAllString(t, " "); x != t && strings.ContainsAny(x, "0123456789") {
			t = strings.TrimSpace(x)
		}
	}
	return t
}

// seguirPresupuesto es el último presupuesto corregido con lo que dijo, o
// nil si el texto no lo corrige.
func seguirPresupuesto(texto string, u Presupuestar) *Presupuestar {
	t := strings.Trim(asistente.Corregir(asistente.Normalizar(texto)), " ?!.,")
	// «no perdón, de 15»: la coma de la muletilla no corta la corrección.
	t = strings.Join(strings.Fields(strings.ReplaceAll(t, ",", " ")), " ")
	t = sinLoQueNiega(t)
	g := reSeguimiento.FindStringSubmatch(t)
	if g == nil {
		return nil
	}
	antes, numero, unidad := " "+g[1], g[2], g[3]
	n := asistente.Numero(numero)
	if n <= 0 {
		return nil
	}
	q := u
	q.Hecho, q.Preguntado, q.Texto = false, false, texto
	esCantidad := false
	switch {
	case unidad == "mm":
	case unidad == "m2":
		q.Cantidad, q.Unidad = n, "m2"
		return &q
	case unidad == "m" || unidad == "mts" || strings.HasPrefix(unidad, "metro"):
		q.Cantidad, q.Unidad = n, "m"
		return &q
	case unidad != "":
		esCantidad = true
	case strings.Contains(antes, " de ") || strings.Contains(antes, " en ") || strings.Contains(antes, " el ") || strings.Contains(antes, " la "):
	case strings.Contains(antes, " son ") || strings.Contains(antes, " sean ") || strings.Contains(antes, " serian "):
		esCantidad = true
	case n > 50:
		esCantidad = true
	default:
		// «mejor 3», «perdón, 18»: si antes dijo cuántas, es la cantidad; si
		// no, la medida.
		esCantidad = u.Unidad == "u"
	}
	if esCantidad {
		if n != float64(int(n)) {
			return nil
		}
		q.Cantidad, q.Unidad = n, "u"
		return &q
	}
	q.Medida = asistente.Medida{}
	if !strings.ContainsAny(numero, ".,") && n >= 3 && n <= 50 {
		q.Medida.EspesorMm = int(n)
	}
	q.Eleccion = numero
	return &q
}

// reOtraConsulta es donde empieza una segunda pregunta de horario o de
// lugar pegada a otra: «cuánto sale el fenólico de 18 y dónde están?».
var reOtraConsulta = regexp.MustCompile(`(?i)\s*(?:,\s*|\s+)(?:y\s+)(?:d[oó]nde (?:est[aá]n|quedan|est[aá] el local|los encuentro)|a qu[eé] hora (?:abren|cierran)|hasta qu[eé] hora|qu[eé] horario(?: tienen| hacen)?|cu[aá]l es el horario|hacen env[ií]os?|env[ií]an a)`)

// partirConsultas separa una pregunta de horario o de lugar que viene
// pegada a otra consulta; si no hay, devuelve el texto entero.
func partirConsultas(texto string) []string {
	loc := reOtraConsulta.FindStringIndex(texto)
	if loc == nil || loc[0] < 8 {
		return []string{texto}
	}
	antes := strings.TrimSpace(strings.TrimRight(texto[:loc[0]], " ,"))
	despues := strings.TrimSpace(texto[loc[0]:])
	despues = strings.TrimSpace(strings.TrimPrefix(strings.TrimLeft(despues, " ,"), "y "))
	despues = strings.TrimSpace(strings.TrimPrefix(despues, "Y "))
	if antes == "" || despues == "" {
		return []string{texto}
	}
	if !strings.HasSuffix(antes, "?") && strings.HasSuffix(despues, "?") {
		antes += "?"
	}
	return []string{antes, despues}
}

// coloresDePlaca son los colores y maderas con que se piden las melaminas y
// los enchapados.
var coloresDePlaca = []string{"gris", "grafito", "nogal", "wengue", "cerezo", "peral", "roble", "negra", "negro", "blanca", "blanco",
	"marron", "tabaco", "almendra", "caoba", "teka", "teca", "olmo", "fresno", "cedro", "paraiso", "lenga", "guatambu", "petiribi", "tilo", "arce"}

// colorQueFalta es el color que nombró y que no tiene ninguno de los
// productos que se van a mostrar; vacío si no nombró color o si hay.
func colorQueFalta(texto string, ps []ProductoBot) string {
	// Solo entre melaminas y enchapados: el fenólico «negro» es el film.
	deColor := false
	for _, p := range ps {
		n := asistente.Normalizar(p.Nombre)
		deColor = deColor || strings.HasPrefix(n, "melamina") || strings.HasPrefix(n, "enchapado")
	}
	if !deColor {
		return ""
	}
	for _, w := range strings.Fields(asistente.Corregir(asistente.Normalizar(texto))) {
		w = strings.Trim(w, "?!.,")
		if !slices.Contains(coloresDePlaca, w) {
			continue
		}
		raiz := strings.TrimRight(w, "oa")
		esta := false
		for _, p := range ps {
			for _, x := range strings.Fields(asistente.Normalizar(p.Nombre + " " + strings.Join(p.Medidas, " "))) {
				if strings.TrimRight(x, "oa") == raiz {
					esta = true
				}
			}
		}
		if !esta {
			return w
		}
	}
	return ""
}
