package whatsapp

import (
	"regexp"
	"strconv"
	"strings"

	"mjbj/internal/asistente"
)

// Las respuestas a una lista del bot (simulador, 22/12/2026). Después de
// «¿En qué medida querés la Melamina Blanca?» o de «¿De cuál te paso el
// presupuesto?», la gente contesta «la primera», «dale la 2», «la más
// barata», «las dos», «ninguna» o «sí». El bot se callaba («sí», «la
// blanca»), decía «No lo encontré» o lo pasaba a una persona como si fuera
// un pedido de descuento («la más barata»).

// reRellenoDeLista es lo que va antes de la elección: «dale», «ok», «bueno».
var reRellenoDeLista = regexp.MustCompile(`^(?:(?:dale|ok|okey|oka|bueno|buenisimo|si|listo|entonces|mejor|perfecto|joya|genial|eh|ah|y|pasame|mandame|quiero|dame|me llevo|me quedo con|prefiero|voy con|vamos con)[ ,]+)+`)

// reOpcionDicha elige por el lugar en la lista: «la primera», «el 2», «la
// opción 2», «la de arriba», «la última», «la que dijiste primero».
var reOpcionDicha = regexp.MustCompile(`^(?:(?:la|el|los|las|esa|esta|ese|este)\s+)*(?:(?:opcion|numero|nro|n)\s+)*(?:de\s+)?(?:que\s+(?:dijiste|pusiste|mandaste|me pasaste)\s+(?:al\s+)?)?(primer[oa]?|1(?:ra|ro|era|ero)?|uno|una|segund[oa]|2(?:da|do)?|dos|tercer[oa]?|3(?:ra|ro|era|ero)?|tres|cuart[oa]|4(?:ta|to)?|quint[oa]|5(?:ta|to)?|sext[oa]|6(?:ta|to)?|ultim[oa]|final|arriba|abajo)(?:\s+(?:opcion|medida|de la lista|que pusiste|que me pasaste|de arriba))?(?:\s+(?:porfa|por favor|gracias|dale))?$`)

var lugarDicho = map[string]int{"primer": 1, "primero": 1, "primera": 1, "1": 1, "1ra": 1, "1ro": 1, "1era": 1, "1ero": 1, "uno": 1, "una": 1, "arriba": 1,
	"segundo": 2, "segunda": 2, "2": 2, "2da": 2, "2do": 2, "dos": 2,
	"tercer": 3, "tercero": 3, "tercera": 3, "3": 3, "3ra": 3, "3ro": 3, "3era": 3, "3ero": 3, "tres": 3,
	"cuarto": 4, "cuarta": 4, "4": 4, "4ta": 4, "4to": 4, "quinto": 5, "quinta": 5, "5": 5, "5ta": 5, "5to": 5,
	"sexto": 6, "sexta": 6, "6": 6, "6ta": 6, "6to": 6, "ultimo": -1, "ultima": -1, "final": -1, "abajo": -1}

// textoDeLista es lo que contestó, sin signos ni el relleno del principio.
func textoDeLista(texto string) string {
	t := strings.TrimSpace(strings.Trim(asistente.Normalizar(texto), ".!?¡¿, "))
	return strings.TrimSpace(reRellenoDeLista.ReplaceAllString(t, ""))
}

// opcionDicha es el lugar que eligió (1 a 6; -1 la última) o 0 si no eligió
// por el lugar. «Una», «uno», «dos» o un número solos no cuentan: son la
// cantidad («una», «2»), y la cantidad la atiende el pedido pendiente.
func opcionDicha(texto string) int {
	t := textoDeLista(texto)
	g := reOpcionDicha.FindStringSubmatch(t)
	if g == nil || t == "una" || t == "uno" || t == "dos" || t == "tres" {
		return 0
	}
	if _, err := strconv.Atoi(t); err == nil {
		return 0
	}
	return lugarDicho[g[1]]
}

var (
	// reCualquiera: le da igual cuál.
	reCualquiera = regexp.MustCompile(`^(?:cualquiera|la que sea|el que sea|me da igual|da igual|lo mismo|cualquiera de las dos|cualquiera de los dos)$`)
	// reNinguna: ninguna de la lista le sirve.
	reNinguna = regexp.MustCompile(`^(?:no\s+)?(?:ninguna|ninguno|ninguna de esas|ninguno de esos|ninguna de las dos|ninguno de los dos|otra|otro|otra medida|ninguna me sirve|no me sirve ninguna|no esta la que busco)$`)
	// reLasDos: todas las de la lista.
	reLasDos = regexp.MustCompile(`^(?:las dos|los dos|ambas|ambos|las 2|los 2|todas|todos|de las dos|de los dos|una de cada|uno de cada)$`)
	// reCualDijo: contesta sin decir cuál («sí», «esa», «ok»).
	reCualDijo = regexp.MustCompile(`^(?:si|sii|siii|sip|esa|ese|eso|esta|este|esas|esos|ok|okey|dale|bueno|perfecto|joya|listo|genial|de una|obvio|claro|correcto|exacto|la misma|el mismo)$`)
	// reCriterio elige por una cualidad.
	reCriterio = regexp.MustCompile(`^(?:la|el|los|las)?\s*(?:que\s+(?:sea|es)\s+)?(?:mas\s+)?(barat[oa]s?|economic[oa]s?|car[oa]s?|grandes?|gruesa?o?s?|anchas?o?s?|larg[oa]s?|chic[oa]s?|fin[oa]s?|angost[oa]s?|cort[oa]s?|delgad[oa]s?)$`)
)

// criterioDicho es «barata», «cara», «grande» o «chica», o vacío.
func criterioDicho(t string) string {
	g := reCriterio.FindStringSubmatch(t)
	if g == nil {
		return ""
	}
	switch c := g[1]; {
	case strings.HasPrefix(c, "barat"), strings.HasPrefix(c, "econom"):
		return "barata"
	case strings.HasPrefix(c, "car"):
		return "cara"
	case strings.HasPrefix(c, "grand"), strings.HasPrefix(c, "grues"), strings.HasPrefix(c, "anch"), strings.HasPrefix(c, "larg"):
		return "grande"
	default:
		return "chica"
	}
}

// porCriterio elige la variante más barata, más cara, más grande o más chica.
// La grande es la de más superficie y, a igual superficie, la más gruesa.
func porCriterio(vs []VarianteBot, criterio string) (VarianteBot, bool) {
	if len(vs) == 0 {
		return VarianteBot{}, false
	}
	mejor, valor := -1, 0.0
	for i, v := range vs {
		var x float64
		switch criterio {
		case "barata", "cara":
			if v.Precio == "" {
				continue
			}
			p, err := strconv.ParseFloat(v.Precio, 64)
			if err != nil {
				continue
			}
			x = p
		default:
			x = float64(v.LargoMm)*float64(v.AnchoMm)*1000 + float64(v.EspesorMm)
		}
		if criterio == "barata" || criterio == "chica" {
			x = -x
		}
		if mejor < 0 || x > valor {
			mejor, valor = i, x
		}
	}
	if mejor < 0 {
		return VarianteBot{}, false
	}
	return vs[mejor], true
}

// nombreDeSlug es «melamina blanca» de «melamina-blanca».
func nombreDeSlug(slug string) string { return strings.ReplaceAll(slug, "-", " ") }

// soloRepiteElProducto: lo que escribió son palabras del producto que ya se
// eligió («la blanca» con la Melamina Blanca pendiente): no elige medida.
func soloRepiteElProducto(t, slug string) bool {
	del := strings.Fields(nombreDeSlug(slug))
	quedan := 0
	for _, w := range strings.Fields(t) {
		if w == "la" || w == "el" || w == "de" || w == "los" || w == "las" {
			continue
		}
		quedan++
		esta := false
		for _, x := range del {
			if mismaPalabra(x, w) {
				esta = true
			}
		}
		if !esta {
			return false
		}
	}
	return quedan > 0
}

const textoCualDeLaLista = "¿Cuál? Decime «la primera», «la segunda» o la medida, y te armo el presupuesto."

// textoListaYaDicha: lo único que había para contestar era la lista que se le
// acaba de mostrar; repetirla no ayuda y callarse tampoco.
const textoListaYaDicha = "Esa lista ya te la pasé arriba. ¿Cuál querés? Decime «la primera», «la segunda» o el nombre y la medida."

// respuestaALaLista contesta lo que escribió después de una lista: la de las
// medidas de un producto (Pendiente) o la de varios productos (Eligiendo).
// ok es falso si no es una respuesta a la lista.
func respuestaALaLista(texto string, est EstadoBot) (RespuestaBot, bool) {
	pend := est.Pendiente
	conMedidas := pend != nil && pend.Slug != "" && pend.Preguntado
	conProductos := est.Eligiendo && pend == nil && len(est.Opciones) > 0
	if !conMedidas && !conProductos {
		return RespuestaBot{}, false
	}
	t := textoDeLista(texto)
	crudo := strings.TrimSpace(strings.Trim(asistente.Normalizar(texto), ".!?¡¿, "))
	sigue := EstadoBot{Consulta: est.Consulta}
	pedir := func(q Presupuestar, ademas ...string) (RespuestaBot, bool) {
		return RespuestaBot{Entendio: asistente.Precio, Presupuestar: &q, Ademas: ademas, Estado: sigue, CompletaPendiente: true}, true
	}
	producto := func(i int) Presupuestar {
		q := Presupuestar{Slug: est.Opciones[i], Cantidad: 1, Texto: texto}
		if pend != nil && pend.Cantidad > 0 {
			q.Cantidad, q.Unidad = pend.Cantidad, pend.Unidad
		}
		return q
	}
	n := opcionDicha(texto)
	if reLasDos.MatchString(t) {
		// «Las dos» no es «la segunda».
		n = 0
	}
	if n == 0 && reCualquiera.MatchString(t) {
		n = 1
	}
	// Un número solo, después de la lista de medidas con viñetas, es su
	// lugar («1», «2»): la cantidad ya la dijo, y si no, la corrige después.
	if v, err := strconv.Atoi(t); err == nil && conMedidas && v >= 1 && v <= 6 && pend.Cantidad > 0 {
		n = v
	}
	// En la lista de productos, un número hasta la cantidad de la lista es
	// su lugar: «1» no es «una placa» de nada todavía.
	if v, err := strconv.Atoi(t); err == nil && conProductos && v >= 1 && v <= len(est.Opciones) {
		n = v
	}
	switch {
	case n != 0 && conMedidas:
		q := *pend
		q.Opcion, q.Eleccion = n, ""
		return pedir(q)
	case n != 0:
		i := n - 1
		if n < 0 {
			i = len(est.Opciones) - 1
		}
		if i < len(est.Opciones) {
			return pedir(producto(i))
		}
	case reLasDos.MatchString(t) && conMedidas:
		q := *pend
		q.Opcion, q.Eleccion = 1, ""
		return pedir(q, "las otras medidas de "+nombreDeSlug(pend.Slug)+" que se le mostraron")
	case reLasDos.MatchString(t):
		var otros []string
		for _, o := range est.Opciones[1:] {
			otros = append(otros, nombreDeSlug(o))
		}
		return pedir(producto(0), otros...)
	case conMedidas && criterioDicho(t) != "":
		q := *pend
		q.Criterio, q.Eleccion = criterioDicho(t), ""
		return pedir(q)
	case conProductos && criterioDicho(t) != "":
		// «La más barata» entre productos distintos: no es pedir descuento,
		// y sin la medida no se sabe cuál es.
		return RespuestaBot{Entendio: asistente.Precio, Estado: est, Pregunta: true, Texto: textoCualDeLaLista}, true
	case reNinguna.MatchString(t):
		return RespuestaBot{Entendio: asistente.Precio, Estado: sigue, Pregunta: true,
			Texto: "Dale. ¿Qué medida buscás? Si no está en la lista, escribí *persona* y lo consulta alguien del mostrador."}, true
	case reCualDijo.MatchString(crudo) || reCualDijo.MatchString(t) || (conMedidas && soloRepiteElProducto(t, pend.Slug)):
		// Sigue esperando la misma respuesta.
		return RespuestaBot{Entendio: asistente.Precio, Estado: est, Pregunta: true, Texto: textoCualDeLaLista}, true
	}
	return RespuestaBot{}, false
}
