// Package asistente es el motor sin IA que entiende lo que escribe la gente
// en el sitio y en el WhatsApp.
//
// Es el port de `lib/asistente/lenguaje.ts` (10/11/2026): el bot de WhatsApp
// corre en Go, donde llegan los mensajes, y tiene que entender exactamente lo
// mismo que el asistente del sitio. Los casos de prueba son los mismos que los
// de vitest; si se toca uno de los dos lados, se toca el otro.
//
// **Dónde está el límite, dicho de frente.** Esto no entiende: reconoce. Con
// una pregunta que no se parezca a nada de lo previsto, la salida es
// `SinIdea`, y ahí lo honesto es buscar en el catálogo y, si no aparece nada,
// pasar a una persona. Nunca inventa una respuesta.
//
// Todo acá es puro y sin base de datos.
package asistente

import (
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Intencion es qué quiso decir quien escribió.
type Intencion string

const (
	Saludo        Intencion = "saludo"
	Buscar        Intencion = "buscar"
	Precio        Intencion = "precio"
	Stock         Intencion = "stock"
	Envios        Intencion = "envios"
	Horarios      Intencion = "horarios"
	Pagos         Intencion = "pagos"
	Cortes        Intencion = "cortes"
	Cuenta        Intencion = "cuenta"
	Calcular      Intencion = "calcular"
	ArmarCorte    Intencion = "armar_corte"
	Moldava       Intencion = "moldava"
	Documentacion Intencion = "documentacion"
	Devoluciones  Intencion = "devoluciones"
	Acopio        Intencion = "acopio"
	Factura       Intencion = "factura"
	Eventos       Intencion = "eventos"
	Persona       Intencion = "persona"
	Gracias       Intencion = "gracias"
	SinIdea       Intencion = "sin_idea"
)

// Medida es lo que dijeron de tamaño. Cero es «no lo dijeron».
type Medida struct {
	EspesorMm int
	LargoMm   int
	AnchoMm   int
}

// Cantidad son metros cuadrados o lineales, si los dijeron.
type Cantidad struct {
	Valor  float64
	Unidad string // "m2" o "m"
}

// Pieza es una pieza de un despiece escrito con palabras.
type Pieza struct {
	LargoMm    int
	AnchoMm    int
	Cantidad   int
	CantoLargo int
	CantoAncho int
	// Veta es que la pieza no se puede girar en la placa: el dibujo corre a
	// lo largo. Viaja en el enlace al cortador como una «v» al final.
	Veta bool
}

// Despiece es «4 de 600x400 en melamina blanca con canto».
type Despiece struct {
	Piezas []Pieza
	// Material es lo que dijeron del material, para elegir la placa.
	Material string
	// EspesorMm, si lo dijeron («en melamina blanca de 18mm»): ConsultaLimpia
	// lo saca del material, y sin él se elegiría cualquier espesor.
	EspesorMm int
	// Dudosa: las medidas vienen encadenadas («80 x 52 x 120 x 45», un
	// audio mal escuchado) y no se sabe cuál es cuál: hay que preguntar.
	Dudosa bool
}

// Entendido es lo que se sacó del texto.
type Entendido struct {
	Intencion Intencion
	// Puntaje es qué tan seguro está. Cero es no haber reconocido nada.
	Puntaje  int
	Consulta string
	Medida   Medida
	Cantidad *Cantidad
	Rubro    string
	Despiece *Despiece
}

var (
	reFueraDeClase = regexp.MustCompile(`[^A-Za-z0-9_\s.,x/-]`)
	reEspacios     = regexp.MustCompile(`\s+`)
)

// Normalizar pasa a minúsculas y sin acentos, como `f_unaccent` en la base:
// nadie escribe los acentos cuando escribe rápido.
func Normalizar(texto string) string {
	t := strings.ToLower(texto)
	t = norm.NFD.String(t)
	t = strings.Map(func(r rune) rune {
		if r >= 0x300 && r <= 0x36f {
			return -1
		}
		return r
	}, t)
	t = reFueraDeClase.ReplaceAllString(t, " ")
	t = reEspacios.ReplaceAllString(t, " ")
	return strings.TrimSpace(t)
}

// Los tipeos más comunes de quien escribe rápido desde el teléfono, palabra
// por palabra y ya normalizados. No va en Normalizar: esa tiene que dar lo
// mismo que la de TypeScript (lib/asistente/lenguaje.ts) y que f_unaccent.
var tipeos = map[string]string{
	"melanina": "melamina", "melamida": "melamina", "melamna": "melamina", "melamin": "melamina",
	"fenolco": "fenolico", "fenolito": "fenolico", "fenolic": "fenolico", "fenoliko": "fenolico", "fenoico": "fenolico", "fenolica": "fenolico", "fenolicas": "fenolicos",
	"machinbre": "machimbre", "machiembre": "machimbre", "machimbr": "machimbre", "machimbe": "machimbre",
	"durlok": "durlock", "durloc": "durlock", "durlog": "durlock", "durlo": "durlock",
	"aglomerao": "aglomerado", "aglomerdo": "aglomerado", "terciao": "terciado", "fibrofacl": "fibrofacil",
	"tiranters": "tirantes", "tiranes": "tirantes",
	"orario": "horario", "orarios": "horarios", "habren": "abren", "sierran": "cierran",
	"grax": "gracias", "grasias": "gracias", "gracia": "gracias", "grcias": "gracias", "graciass": "gracias",
	"tene": "tenes", "tenen": "tienen", "tiene": "tienen", "tenian": "tienen",
	"embio": "envio", "embios": "envios", "enbio": "envio", "enbios": "envios",
	"xq": "porque", "pq": "porque", "q": "que", "k": "que", "dnd": "donde", "tmb": "tambien", "tb": "tambien",
	"xfa": "por favor", "porfa": "por favor", "porfis": "por favor",
	"presu": "presupuesto", "precion": "precio", "presio": "precio",
	// Lo que whisper escribe mal de un audio (audios reales, 21/12/2026):
	// «empiezas de 60x40» es «en piezas», «mi cuite es» es el CUIT.
	"empiezas": "en piezas", "cuite": "cuit", "cuitt": "cuit",
	// Los saludos de WhatsApp (banco de conversaciones del bot, 17/12/2026).
	"compensado": "multilaminado", "compensados": "multilaminado", "contrachapado": "multilaminado",
	"holis": "hola", "hla": "hola", "ola": "hola", "wenas": "buenas", "buenaas": "buenas",
}

// reLetrasRepetidas: «holaaa», «graciasss», «buenasss». Tres o más iguales
// seguidas no se escriben en castellano; «ll» y «rr» quedan.
var reLetrasRepetidas = regexp.MustCompile(`(a{3,}|e{3,}|i{3,}|o{3,}|u{3,}|s{3,}|r{3,}|l{3,}|n{3,})`)

// Corregir arregla los tipeos de un texto ya normalizado: estira las letras
// repetidas y cambia las palabras mal escritas que se conocen.
func Corregir(normalizado string) string {
	t := reLetrasRepetidas.ReplaceAllStringFunc(normalizado, func(m string) string { return m[:1] })
	ps := strings.Fields(t)
	cambio := false
	for i, p := range ps {
		// La puntuación pegada («fenolco?») no impide reconocer la palabra.
		limpia := strings.TrimRight(p, ".,?!")
		if c, ok := tipeos[limpia]; ok && c != limpia {
			ps[i] = c + p[len(limpia):]
			cambio = true
		}
	}
	if cambio {
		t = strings.Join(ps, " ")
	}
	// «Terciado fenólico» y «multilaminado fenólico» son el fenólico
	// (recorrido del bot, 1/1/2027: decía «Fenólico no lo tenemos» y
	// mostraba el terciado de pino).
	if strings.Contains(t, " fenolic") {
		t = reTerciadoFenolico.ReplaceAllString(t, "fenolico")
	}
	return t
}

var reTerciadoFenolico = regexp.MustCompile(`\b(?:terciado|terciados|multilaminado|multilaminados|compensado) fenolic[oa]s?\b`)

type senal struct {
	intencion Intencion
	palabras  []string
	peso      int
}

// Las palabras de cada intención, en el orden en que se prueban. Escritas
// como las dice la gente: «hacen envio», «me lo cortan», «fiado».
var senales = []senal{
	{Saludo, []string{"hola", "buenas", "buen dia", "buenos dias", "buenas tardes", "buenas noches", "que tal", "hey"}, 1},
	{Gracias, []string{"gracias", "genial", "perfecto", "barbaro", "buenisimo", "dale gracias", "mil gracias", "muchas gracias", "joya"}, 1},
	{Envios, []string{"envio", "envios", "envian", "mandan", "entrega", "entregan", "domicilio", "flete", "reparto", "llevan", "traen", "llegan a", "llegan hasta"}, 1},
	{Horarios, []string{"horario", "horarios", "abren", "cierran", "abierto", "atienden", "direccion", "donde estan", "donde queda", "donde quedan", "ubicados", "ubicacion", "que hora", "a que hora", "hasta que hora", "abiertos", "sucursal", "sucursales", "local", "locales", "telefono"}, 1},
	{Pagos, []string{"pago", "pagar", "pagos", "tarjeta", "credito", "debito", "cuotas", "transferencia", "efectivo", "mercado pago", "financiacion"}, 1},
	{Cortes, []string{"corte", "cortes", "cortar", "cortan", "a medida", "despiece", "aserradero", "me lo cortan", "pasada de sierra", "pasadas", "tapacanto"}, 1},
	{Cuenta, []string{"cuenta corriente", "cuenta", "fiado", "credito comercial", "profesional", "mayorista", "descuento por cantidad", "revendedor", "carpintero", "constructor"}, 1},
	{Calcular, []string{"cuanto necesito", "cuanto me sale", "calcular", "calculo", "cuantas placas", "cuanto material", "cuantos metros", "me alcanza", "rinde"}, 1},
	{Moldava, []string{"moldava", "linea propia", "finger joint", "fingerjoint"}, 2},
	{Documentacion, []string{"ficha tecnica", "fichas tecnicas", "tabla de carga", "documentacion", "instructivo", "pliego"}, 1},
	{Devoluciones, []string{"devolucion", "devolver", "cambio", "cambiar", "garantia", "vino fallado", "vino mal"}, 1},
	{Acopio, []string{"acopio", "acopiar", "dejar guardado", "retirar despues", "retiro en partes", "de a poco"}, 1},
	{Factura, []string{"factura a", "factura b", "factura", "facturan", "cuit", "responsable inscripto", "monotributo"}, 1},
	{Eventos, []string{"capacitacion", "capacitaciones", "curso", "cursos", "charla", "charlas", "evento", "eventos", "taller"}, 1},
	{Persona, []string{"hablar con alguien", "con alguien", "hay alguien", "una persona", "vendedor", "vendedora", "atienden", "llamar", "llamame", "llamen", "whatsapp", "asesor", "humano", "atencion al cliente"}, 1},
	{Stock, []string{"tenes", "tienen", "hay stock", "stock", "disponible", "queda", "quedan"}, 1},
	{Precio, []string{"precio", "cuanto sale", "cuanto vale", "cuanto cuesta", "vale", "sale"}, 1},
	{Buscar, []string{"busco", "necesito", "quiero", "estoy buscando", "me sirve", "para hacer"}, 1},
}

// Rubros por como los nombra la gente: nadie escribe «construcción en seco»,
// escribe «durlock». El slug es el del catálogo.
var rubros = []struct {
	slug     string
	palabras []string
}{
	{"placas", []string{"placa", "placas", "melamina", "melaminico", "mdf", "fenolico", "multilaminado", "aglomerado", "terciado", "terciados", "chapadur", "enchapado", "enchapados", "ranurado", "ranurados", "osb", "fibrofacil", "tablero", "tableros"}},
	{"techos", []string{"techo", "techos", "tirante", "tirantes", "machimbre", "cabreada"}},
	{"pisos", []string{"piso", "pisos", "flotante", "zocalo", "zocalos", "parquet"}},
	{"molduras", []string{"moldura", "molduras", "marco", "cornisa", "varilla"}},
	{"ferreteria", []string{"tornillo", "tornillos", "bisagra", "bisagras", "clavo", "clavos", "cola", "laca", "herraje", "corredera"}},
	{"decks-y-escaleras", []string{"deck", "decks", "escalera", "escaleras", "grandis"}},
	{"construccion-en-seco", []string{"durlock", "yeso", "montante", "solera", "lana de vidrio", "construccion en seco"}},
	{"cubiertas", []string{"chapa", "chapas", "cubierta", "cubiertas", "curvin", "teja", "tejas"}},
}

// rubrosEnteros son las palabras de rubros que nombran el rubro, no un
// producto: «placas», «techos», «molduras».
var rubrosEnteros = map[string]bool{"placa": true, "placas": true, "tablero": true, "tableros": true, "techo": true, "techos": true,
	"piso": true, "pisos": true, "moldura": true, "molduras": true, "cubierta": true, "cubiertas": true, "deck": true, "decks": true,
	"escalera": true, "escaleras": true, "herraje": true, "construccion en seco": true}

// EsPalabraDeProducto: la palabra (normalizada) nombra un producto que se
// vende en una maderera («osb», «machimbre», «bisagra»), no un rubro entero
// ni otra cosa («mueble»). El bot la usa para decir que algo no está
// cargado en vez de mostrar otro producto como si fuera ese.
func EsPalabraDeProducto(w string) bool {
	if rubrosEnteros[w] {
		return false
	}
	if sinRubro[w] {
		return true
	}
	return EsPalabraDeRubro(w)
}

// EsPalabraDeRubro: la palabra es de algún rubro, de producto o entera
// («melamina», «deck», «placas»).
func EsPalabraDeRubro(w string) bool {
	for _, r := range rubros {
		for _, p := range r.palabras {
			if p == w {
				return true
			}
		}
	}
	return false
}

// sinRubro son productos que se buscan en una maderera y no son de un rubro
// del catálogo (banco, dur-37): «¿venden barniz para el deck?» mostraba el
// deck como si fuera lo pedido.
var sinRubro = map[string]bool{"barniz": true, "barnices": true, "cetol": true, "impregnante": true, "lasur": true}

// Palabras que no aportan nada a la búsqueda del catálogo.
var vacias = map[string]bool{}

func init() {
	for _, p := range strings.Fields(`hola buenas gracias por favor quiero queria necesito
		busco buscando estoy tenes tienen hay el la los las un una unos unas de del para con y o
		que cual cuanto cuanta sale vale cuesta precio me mi es en a al se su algo alguna algun
		sirve puede podrian ustedes tengo hacer haria mm tardes dia dias noches che ah eh ok si no
		buen buenos buenas onda pasas pasa pasame pasan esta estan info informacion consulta consultaba
		queria saber favor jaja jeje porque tambien hacen venden manejan trabajan
		tal como andan andas anda estas bien todo va
		metro metros mts m2 unidad unidades kilo kilos pulgada pulgadas
		naval voce voces vcs vendem tem quanto custa obrigado obrigada gostaria
		salen cuestan valen seria serian dale tira tiras`) {
		vacias[p] = true
	}
}

var (
	// «1830x2600» o «1.830x2.600»: la medida también se escribe con punto
	// de miles.
	reMedidaPorPor = regexp.MustCompile(`(\d\.\d{3}|\d{2,4})\s*[x×]\s*(\d\.\d{3}|\d{2,4})`)
	reEspesorMm    = regexp.MustCompile(`(\d{1,3})\s*mm\b`)
	// La segunda parte atrapa la unidad de largo que sigue: «machimbre de 3
	// metros» es el largo de la pieza, no un espesor de 3 mm.
	reEspesorDe = regexp.MustCompile(`\bde\s+(\d{1,2})\b(\s*(?:m2|m|mts?|metros?|cm|centimetros?)\b)?`)
	// «¿y en 18?»: con «en», solo si el número cierra la frase; «lo
	// necesito en 15 días» no es un espesor.
	reEspesorEn = regexp.MustCompile(`\ben\s+(\d{1,2})\s*(?:mm)?\s*[?!.]*$`)
	// «fenólico 18», «melamina blanca 18», «fenolico 18 cuanto sale»: el
	// número suelto atrás de una palabra, al final o antes de la pregunta.
	// «necesito 10 tirantes» no: atrás del número viene el producto.
	reEspesorSuelto = regexp.MustCompile(`\b[a-z]{3,}\s+(\d{1,2})(?:\s*[?!.]*$|\s+(?:cuanto|que|precio|hay|tenes|tienen|sale|salen|vale|por favor)\b)`)
	// Los metros admiten miles con punto: quien pide machimbre o zócalo
	// escribe «1.500». La alternativa de los miles va primero para que
	// «1.500 m» no se lea como «500 m».
	reM2     = regexp.MustCompile(`(\d{1,3}(?:\.\d{3})+(?:,\d+)?|\d+(?:[.,]\d+)?)\s*(?:m2|m²|metros? cuadrados?)`)
	reMetros = regexp.MustCompile(`(\d{1,3}(?:\.\d{3})+(?:,\d+)?|\d+(?:[.,]\d+)?)\s*(?:m|metros?|ml)\b`)
	reMiles  = regexp.MustCompile(`^\d{1,3}(?:\.\d{3})+(?:,\d+)?$`)
	// reContable es lo que se cuenta, justo atrás de un número.
	reContable = regexp.MustCompile(`^\s+(?:placas?|unidades|tirantes?|tiras?|piezas?|listones?|tablas?|montantes?|soleras?|bisagras?|contramarcos?|zocalos?|rollos?|bolsas?|chapas?|barras?|varillas?|cajas?|latas?|machimbres?|tablones?|postes?|vigas?)\b`)
)

func leerMedida(texto string) Medida {
	var m Medida
	if g := reMedidaPorPor.FindStringSubmatch(texto); g != nil {
		m.LargoMm, _ = strconv.Atoi(strings.ReplaceAll(g[1], ".", ""))
		m.AnchoMm, _ = strconv.Atoi(strings.ReplaceAll(g[2], ".", ""))
	}
	// Se acota a lo que es un espesor creíble para no confundir el «2600» de
	// una medida con un grosor de placa.
	if g := reEspesorMm.FindStringSubmatch(texto); g != nil {
		m.EspesorMm, _ = strconv.Atoi(g[1])
		return m
	}
	g := reEspesorDe.FindStringSubmatch(texto)
	if g != nil && g[2] != "" {
		g = nil
	}
	// «valor de 6 montantes»: el número delante de lo que se cuenta es la
	// cantidad, no un espesor de 6 mm.
	if i := reEspesorDe.FindStringSubmatchIndex(texto); g != nil && i != nil && reContable.MatchString(texto[i[1]:]) {
		g = nil
	}
	if g == nil {
		g = reEspesorEn.FindStringSubmatch(texto)
	}
	if g == nil {
		g = reEspesorSuelto.FindStringSubmatch(texto)
	}
	if g != nil {
		if v, _ := strconv.Atoi(g[1]); v >= 3 && v <= 50 {
			m.EspesorMm = v
		}
	}
	return m
}

// Numero lee un número escrito por un cliente, como leerCantidadDeConsulta
// (lib/catalogo/consulta.ts): punto seguido de grupos de tres dígitos es
// separador de miles («1.500» es mil quinientos), la coma es decimal, y un
// punto con otra cantidad de dígitos («3.75») es decimal, porque así lo
// escribe el teclado del celular. Lo que no es número da 0.
func Numero(s string) float64 {
	if reMiles.MatchString(s) {
		s = strings.ReplaceAll(s, ".", "")
	}
	v, err := strconv.ParseFloat(strings.Replace(s, ",", ".", 1), 64)
	if err != nil {
		return 0
	}
	return v
}

func numero(s string) float64 { return Numero(s) }

// reMedidaEscrita es lo que en un pedido es una medida y no una cantidad:
// «1.830x2.600», «18 mm», «60 cm».
// La medida termina en un número: la coma de «liston de 1x2, 10 metros» no
// es de la medida, y comérsela pegaba el «de» a los metros (el largo).
var reMedidaEscrita = regexp.MustCompile(`\d(?:[\d.,]*\d)?\s*[x×]\s*\d(?:[\d.,]*\d)?|\d(?:[\d.,]*\d)?\s*(?:mm|cm)\b`)

// SinMedidas borra las medidas de un texto normalizado antes de buscar la
// cantidad: con los miles leídos, en «fenólico 1.830x2.600» el «1.830» se
// tomaba por mil ochocientas treinta placas.
func SinMedidas(texto string) string {
	return reMedidaEscrita.ReplaceAllString(texto, " ")
}

func leerCantidad(texto string) *Cantidad {
	texto = SinMedidas(texto)
	if g := reM2.FindStringSubmatch(texto); g != nil {
		return &Cantidad{Valor: numero(g[1]), Unidad: "m2"}
	}
	// «12 metros de zócalo» es una cantidad; «machimbre de 3 metros», el
	// largo de cada pieza. Pero «precio de 12 metros» vuelve a ser cantidad:
	// el «de» es del precio, no del producto.
	if i := reMetros.FindStringSubmatchIndex(texto); i != nil {
		antes := strings.TrimRight(texto[:i[0]], " ")
		if strings.HasSuffix(antes, " de") && !reDelPrecio.MatchString(antes) {
			return nil
		}
		return &Cantidad{Valor: numero(texto[i[2]:i[3]]), Unidad: "m"}
	}
	return nil
}

var reDelPrecio = regexp.MustCompile(`\b(?:precio|precios|presupuesto|cotizacion|valor|costo)\s+de$`)

// leerRubro: gana el que aparece primero en la frase. En «busco chapa para el
// techo» se viene a comprar una chapa; el techo es para qué. Si empatan, la
// palabra más larga, que es la más específica.
func leerRubro(texto string) string {
	mejor, dondeMejor, largoMejor := "", -1, 0
	for _, r := range rubros {
		for _, p := range r.palabras {
			donde := strings.Index(texto, p)
			if donde == -1 {
				continue
			}
			if dondeMejor == -1 || donde < dondeMejor || (donde == dondeMejor && len(p) > largoMejor) {
				mejor, dondeMejor, largoMejor = r.slug, donde, len(p)
			}
		}
	}
	return mejor
}

var (
	rePuntuacion = regexp.MustCompile(`[.,;:!?]`)
	reSoloNumero = regexp.MustCompile(`^\d+(mm|cm|m|m2|mts)?$`)
	reSoloPorPor = regexp.MustCompile(`^\d+[x×]\d+$`)
	reEspacioJS  = regexp.MustCompile(`\s+`)
)

// ConsultaLimpia es lo que queda del texto sin muletillas ni números: el
// catálogo busca por nombre, no por la medida de la variante, y la medida se
// aplica después como filtro.
func ConsultaLimpia(texto string) string {
	t := rePuntuacion.ReplaceAllString(Corregir(Normalizar(texto)), " ")
	var quedan []string
	for _, p := range reEspacioJS.Split(t, -1) {
		if len(p) > 1 && !vacias[p] && !reSoloNumero.MatchString(p) && !reSoloPorPor.MatchString(p) {
			quedan = append(quedan, p)
		}
	}
	if len(quedan) > 6 {
		quedan = quedan[:6]
	}
	return strings.TrimSpace(strings.Join(quedan, " "))
}

// Preguntar por un servicio le gana a preguntar un precio, mientras no hayan
// nombrado un rubro: «cuánto sale el flete» son las zonas de envío.
var servicios = []Intencion{Envios, Horarios, Pagos, Cortes, Cuenta, Persona, Calcular, Documentacion, Devoluciones, Acopio, Factura, Eventos}

// Entender lee la intención y los datos de un texto.
func Entender(original string) Entendido {
	// «m²» se escribe «m2» antes de normalizar: Normalizar borra el «²» y
	// «6 m²» quedaba como «6 m», seis metros lineales.
	texto := Corregir(Normalizar(strings.ReplaceAll(original, "²", "2")))

	// Un despiece le gana a todo: si escribieron piezas, quieren el corte.
	if d := LeerDespiece(texto); d != nil {
		return Entendido{Intencion: ArmarCorte, Puntaje: 5, Consulta: ConsultaLimpia(original), Rubro: "placas", Despiece: d}
	}

	medida := leerMedida(texto)
	cantidad := leerCantidad(texto)
	rubro := leerRubro(texto)
	consulta := ConsultaLimpia(original)

	mejor, mejorPuntaje := SinIdea, 0
	reconocidas := map[Intencion]int{}
	for _, s := range senales {
		for _, p := range s.palabras {
			if !strings.Contains(texto, p) {
				continue
			}
			// Las frases valen más que las palabras sueltas.
			puntaje := 2
			if strings.Contains(p, " ") {
				puntaje = 3
			}
			puntaje *= s.peso
			if puntaje > reconocidas[s.intencion] {
				reconocidas[s.intencion] = puntaje
			}
			if puntaje > mejorPuntaje {
				mejor, mejorPuntaje = s.intencion, puntaje
			}
		}
	}

	if rubro == "" && (mejor == Precio || mejor == Stock) {
		type cand struct {
			i Intencion
			p int
		}
		var cs []cand
		for _, i := range servicios {
			if p := reconocidas[i]; p > 0 {
				cs = append(cs, cand{i, p})
			}
		}
		sort.SliceStable(cs, func(a, b int) bool { return cs[a].p > cs[b].p })
		if len(cs) > 0 {
			mejor, mejorPuntaje = cs[0].i, cs[0].p
		}
	}

	// Nombrar un producto gana sobre casi todo: la respuesta útil es el
	// producto, no la lista de formas de pago.
	nombraProducto := rubro != "" || len(consulta) >= 3
	deProducto := mejor == Precio || mejor == Stock || mejor == Buscar || mejor == SinIdea
	if nombraProducto && deProducto {
		p := mejorPuntaje
		if rubro != "" && p < 3 {
			p = 3
		} else if p < 1 {
			p = 1
		}
		return Entendido{Intencion: Buscar, Puntaje: p, Consulta: consulta, Medida: medida, Cantidad: cantidad, Rubro: rubro}
	}

	// Moldava es una marca y también un rubro: preguntar por ella es conocer
	// la línea, no buscar un producto suelto.
	if p, ok := reconocidas[Moldava]; ok && medida.EspesorMm == 0 {
		return Entendido{Intencion: Moldava, Puntaje: p, Consulta: consulta, Medida: medida, Cantidad: cantidad, Rubro: rubro}
	}

	// Un saludo con algo más atrás no es un saludo: es la pregunta que sigue.
	// «Buenas, abren los domingos?» es la pregunta por el horario.
	if mejor == Saludo {
		otra, p := SinIdea, 0
		for _, i := range servicios {
			if reconocidas[i] > p {
				otra, p = i, reconocidas[i]
			}
		}
		if otra != SinIdea {
			return Entendido{Intencion: otra, Puntaje: p, Consulta: consulta, Medida: medida, Cantidad: cantidad, Rubro: rubro}
		}
	}
	if mejor == Saludo && len(consulta) >= 3 {
		return Entendido{Intencion: Buscar, Puntaje: 1, Consulta: consulta, Medida: medida, Cantidad: cantidad, Rubro: rubro}
	}

	return Entendido{Intencion: mejor, Puntaje: mejorPuntaje, Consulta: consulta, Medida: medida, Cantidad: cantidad, Rubro: rubro}
}

var (
	// El patrón del TS sin el «(?!\s*x)» final, que RE2 no tiene: la cola
	// «x 4» de «600x400 x 4» se lee a mano en LeerDespiece.
	reDespiece  = regexp.MustCompile(`(?:\b(\d{1,3})\s+(?:(?:piezas?|unidades|u|tablas?|tablitas?|tablones?|estantes?|repisas?|tapas?|laterales?|puertas?|puertitas?|frentes?|fondos?|estantes?)\s+)?(?:de\s+)?)?\b(\d{2,4})\s*x\s*(\d{2,4})\b`)
	reColaCant  = regexp.MustCompile(`^\s*(?:mm)?\s*x\s*(\d{1,3})\b`)
	reSigueX    = regexp.MustCompile(`^\s*x`)
	rePideCorte = regexp.MustCompile(`\b(corte|cortes|cortar|cortame|cortan|despiece|piezas?)\b`)
	reTodoCanto = regexp.MustCompile(`canto (en )?(todo|todos|los 4|los cuatro|4 lados|cuatro lados)`)
	reConCanto  = regexp.MustCompile(`\b(con canto|con tapacanto|tapacanto|canteado)\b`)
	reSinCanto  = regexp.MustCompile(`\bsin (tapa)?canto\b`)
	// «canto en 1 lado», «canto 2 lados», «canto en 3 lados».
	reCantoLados = regexp.MustCompile(`\bcanto (?:en |de )?(?:(1|un|uno|un solo)|(2|dos)|(3|tres)) (?:solo )?lados?\b`)
	// «canto en los largos», «canto en los cortos», «canto en un largo»
	// (recorrido del bot, 1/1/2027: «largos» quedaba en el material).
	reCantoLargos  = regexp.MustCompile(`\bcantos? (?:en |de )?(?:los |ambos |los dos |2 |dos )?(?:lados )?largos\b`)
	reCantoCortos  = regexp.MustCompile(`\bcantos? (?:en |de )?(?:los |ambos |los dos |2 |dos )?(?:lados )?(?:cortos|anchos)\b`)
	reCantoUnLargo = regexp.MustCompile(`\bcantos? (?:en |de )?(?:un|1|uno) (?:solo )?(?:lado )?largo\b`)
	// «4u», «6pz», «10unid»: la cantidad con la unidad pegada.
	reCantidadPegada = regexp.MustCompile(`\b(\d{1,3})(?:u|un|unid|pz|pza|pzas|pzs|pc|pcs)\b`)
	// «600 x 400 - 2»: la cantidad después de un guion (el «=» y los dos
	// puntos ya los borró Normalizar).
	reMedidasEncadenadas = regexp.MustCompile(`\b\d{2,4}\s*x\s*\d{2,4}\s*x\s*\d{2,4}\s*x\s*\d{2,4}\b`)
	reCantidadConGuion   = regexp.MustCompile(`\b(\d{2,4})\s*x\s*(\d{2,4})\s+-\s*(\d{1,3})\b`)
	reConVeta            = regexp.MustCompile(`\b(con|respetando|siguiendo|a) (la )?veta\b`)
	reNoMaterial         = regexp.MustCompile(`^(x\d{1,3}|\d{1,3}x|piezas?|corte|cortes|cortar|cortame|cortan|corten|cortas|harian|harias|hacen|haces|serian|son|total|cantidad|despiece|canto|cantos|tapacanto|todo|todos|lado|lados|largos?|cortos?|anchos|ambos|cuatro|unidades|sin|placa|placas|tablas?|tablitas?|tablones?|estantes?|repisas?|tapas?|laterales?|puertas?|puertitas?|frentes?|fondos?|en|veta|respetando|siguiendo|cm|mm|centimetros?|milimetros?)$`)
	// Las medidas en metros, «1,20 x 0,45»: se pasan a milímetros.
	reDespieceEnMetros = regexp.MustCompile(`\b(\d)[.,](\d{1,3})\s*[x×]\s*(\d)[.,](\d{1,3})\b(?:\s*(?:m|mts|metros?)\b)?`)
	// Las medidas en centímetros dichas, «60 x 40 cm».
	reDespieceEnCm = regexp.MustCompile(`\b(\d{1,3})\s*[x×]\s*(\d{1,3})\s*(?:cm|centimetros?)\b`)
	reDiceMm       = regexp.MustCompile(`\d\s*(?:mm|milimetros?)\b`)
	// «6 piezas» suelto, cuando la medida va aparte: «60 x 40 cm, 6 piezas».
	rePiezasSueltas = regexp.MustCompile(`\b(\d{1,3})\s+(?:piezas?|unidades|u|tablas?|tablitas?|tablones?|estantes?|repisas?|tapas?|laterales?|puertas?|puertitas?|frentes?|fondos?|estantes?)\b`)
	// «De 60x40, me harían 8»: la cantidad dicha después, por audio.
	rePiezasDespues = regexp.MustCompile(`\b(?:harian|harias|hacen|haces|serian|son|cantidad|total|necesito|quiero)\s+(\d{1,3})\s*(?:piezas?|unidades)?\s*[.!?]*$`)
)

// metrosAMilimetros: «1,20» son 1200 mm.
func metrosAMilimetros(entero, decimales string) string {
	for len(decimales) < 3 {
		decimales += "0"
	}
	n, _ := strconv.Atoi(entero + decimales)
	return strconv.Itoa(n)
}

// despieceEnMilimetros escribe en milímetros las medidas dichas en metros o
// en centímetros (banco de conversaciones del bot, 17/12/2026): «60x40 cm»
// armaba piezas de seis centímetros, y «1,20 x 0,45» no se leía.
func despieceEnMilimetros(t string) string {
	t = reDespieceEnMetros.ReplaceAllStringFunc(t, func(m string) string {
		g := reDespieceEnMetros.FindStringSubmatch(m)
		return metrosAMilimetros(g[1], g[2]) + "x" + metrosAMilimetros(g[3], g[4])
	})
	return reDespieceEnCm.ReplaceAllStringFunc(t, func(m string) string {
		g := reDespieceEnCm.FindStringSubmatch(m)
		a, _ := strconv.Atoi(g[1])
		b, _ := strconv.Atoi(g[2])
		return strconv.Itoa(a*10) + "x" + strconv.Itoa(b*10)
	})
}

// LeerDespiece lee las piezas de un corte escritas con palabras: «4 de
// 600x400», «4 piezas de 600 x 400», «600x400 x 4», varias en la misma frase.
// Para no confundirlo con la medida de una placa entera hace falta una
// cantidad, la palabra corte/despiece/piezas, o más de una medida.
func LeerDespiece(texto string) *Despiece {
	t := despieceEnMilimetros(Normalizar(texto))
	// «4u 800x500», «6pz»: la cantidad con la unidad pegada.
	t = reCantidadPegada.ReplaceAllString(t, "$1 piezas")
	// La tabla pegada, «600 x 400 - 2» o «600x400 = 2» renglón por renglón:
	// la cantidad va después del guion. Se escribe «, 2 de 600x400» para que
	// el número de antes (el espesor de «melamina blanca 18», la cantidad
	// del renglón anterior) no se tome por la cantidad.
	t = reCantidadConGuion.ReplaceAllString(t, ", $3 de ${1}x$2")
	type encontrada struct{ largo, ancho, cantidad int }
	var enc []encontrada
	for desde := 0; desde <= len(t); {
		m := reDespiece.FindStringSubmatchIndex(t[desde:])
		if m == nil {
			break
		}
		fin := desde + m[1]
		grupo := func(i int) string {
			if m[2*i] < 0 {
				return ""
			}
			return t[desde+m[2*i] : desde+m[2*i+1]]
		}
		largo, _ := strconv.Atoi(grupo(2))
		ancho, _ := strconv.Atoi(grupo(3))
		cantidad, _ := strconv.Atoi(grupo(1))
		if cola := reColaCant.FindStringSubmatchIndex(t[fin:]); cola != nil && !reSigueX.MatchString(t[fin+cola[1]:]) {
			if cantidad == 0 {
				cantidad, _ = strconv.Atoi(t[fin+cola[2] : fin+cola[3]])
			}
			fin += cola[1]
		}
		if fin == desde {
			fin++
		}
		desde = fin
		if largo < 20 || ancho < 20 || largo > 3000 || ancho > 3000 {
			continue
		}
		enc = append(enc, encontrada{largo, ancho, cantidad})
	}
	if len(enc) == 0 {
		return nil
	}
	conCantidad := false
	for _, e := range enc {
		if e.cantidad > 0 {
			conCantidad = true
		}
	}
	if !rePideCorte.MatchString(t) && !conCantidad && len(enc) < 2 {
		return nil
	}
	// Una sola medida y la cantidad dicha aparte: «60 x 40, 6 piezas».
	if len(enc) == 1 && enc[0].cantidad == 0 {
		if g := rePiezasSueltas.FindStringSubmatch(t); g != nil {
			enc[0].cantidad, _ = strconv.Atoi(g[1])
		} else if g := rePiezasDespues.FindStringSubmatch(t); g != nil {
			enc[0].cantidad, _ = strconv.Atoi(g[1])
		}
	}
	// Sin decir la unidad, «60x40» son centímetros: nadie corta piezas de
	// seis centímetros, y quien no es del oficio mide en centímetros. Se
	// toma así si todo cabe en 30 cm y alguna medida tiene menos de 10.
	if !reDiceMm.MatchString(t) {
		chicas, todasCaben := false, true
		for _, e := range enc {
			todasCaben = todasCaben && e.largo <= 300 && e.ancho <= 300
			chicas = chicas || e.largo < 100 || e.ancho < 100
		}
		if chicas && todasCaben {
			for i := range enc {
				enc[i].largo *= 10
				enc[i].ancho *= 10
			}
		}
	}

	todo := reTodoCanto.MatchString(t)
	largos, cortos, unLargo := reCantoLargos.MatchString(t), reCantoCortos.MatchString(t), reCantoUnLargo.MatchString(t)
	conCanto := todo || reConCanto.MatchString(t) || reCantoLados.MatchString(t) || largos || cortos || unLargo
	sin := reSinCanto.MatchString(t)
	veta := reConVeta.MatchString(t)

	d := &Despiece{}
	for _, e := range enc {
		p := Pieza{LargoMm: max(e.largo, e.ancho), AnchoMm: min(e.largo, e.ancho), Cantidad: e.cantidad, Veta: veta}
		if p.Cantidad == 0 {
			p.Cantidad = 1
		}
		if conCanto && !sin {
			p.CantoLargo = 2
		}
		if todo && !sin {
			p.CantoAncho = 2
		}
		if !todo && !sin && (largos || cortos || unLargo) {
			p.CantoLargo, p.CantoAncho = 0, 0
			if largos {
				p.CantoLargo = 2
			}
			if unLargo {
				p.CantoLargo = 1
			}
			if cortos {
				p.CantoAncho = 2
			}
		}
		if g := reCantoLados.FindStringSubmatch(t); g != nil && !sin {
			switch {
			case g[1] != "":
				p.CantoLargo, p.CantoAncho = 1, 0
			case g[2] != "":
				p.CantoLargo, p.CantoAncho = 2, 0
			default:
				p.CantoLargo, p.CantoAncho = 2, 1
			}
		}
		d.Piezas = append(d.Piezas, p)
	}
	var mat []string
	for _, p := range strings.Split(ConsultaLimpia(t), " ") {
		if p != "" && !reNoMaterial.MatchString(p) {
			mat = append(mat, p)
		}
	}
	// El material empieza en la palabra del producto: «pies» (un audio
	// mal escuchado) o «x4» de antes no son del material.
	for i, w := range mat {
		if EsPalabraDeProducto(w) || EsPalabraDeRubro(w) {
			mat = mat[i:]
			break
		}
	}
	d.Material = strings.TrimSpace(strings.Join(mat, " "))
	d.Dudosa = reMedidasEncadenadas.MatchString(t)
	d.EspesorMm = leerMedida(t).EspesorMm
	if d.EspesorMm == 0 && len(mat) > 0 {
		// «melamina blanca 18, 4 de 80x50»: el número pegado al material es
		// el espesor, aunque no diga «de» ni «mm». Sin él se elegía cualquier
		// espesor de la placa.
		re := regexp.MustCompile(`\b` + regexp.QuoteMeta(mat[len(mat)-1]) + `\s+(?:de\s+)?(\d{1,2})(?:\s*mm)?(?:\s*[,.;]|\s+(?:con|y|en|sin|canto|cantos|tapacanto)\b|\s*$)`)
		if g := re.FindStringSubmatch(t); g != nil {
			if v, _ := strconv.Atoi(g[1]); v >= 3 && v <= 50 {
				d.EspesorMm = v
			}
		}
	}
	return d
}

var (
	reConectores = regexp.MustCompile(`\b(y|en|de|con)\b`)
	reSigue      = regexp.MustCompile(`^(y|y en|y de|y con|en|de|con|otra|otro|la de|el de)\b`)
)

// ConContexto completa la pregunta que sigue a otra: «¿y en 18?» después de
// hablar de MDF. Si el texto nuevo nombra algo, va solo.
func ConContexto(texto, anterior string) string {
	if anterior == "" {
		return texto
	}
	t := Normalizar(texto)
	nombraAlgo := len(strings.TrimSpace(reConectores.ReplaceAllString(ConsultaLimpia(texto), ""))) >= 3
	traeMedida := strings.IndexFunc(t, unicode.IsDigit) >= 0
	if !nombraAlgo && (traeMedida || reSigue.MatchString(t)) {
		return strings.TrimSpace(anterior + " " + texto)
	}
	return texto
}

// EnlaceDelDespiece es la ruta al cortador con el despiece cargado.
func EnlaceDelDespiece(d Despiece) string {
	var partes []string
	for _, p := range d.Piezas {
		s := strconv.Itoa(p.LargoMm) + "x" + strconv.Itoa(p.AnchoMm) + "x" + strconv.Itoa(p.Cantidad)
		if p.CantoLargo != 0 || p.CantoAncho != 0 {
			s += "c" + strconv.Itoa(p.CantoLargo) + strconv.Itoa(p.CantoAncho)
		}
		// La veta va al final y sola: los enlaces viejos, sin «v», siguen
		// leyéndose igual (lib/cortes/enlace.ts).
		if p.Veta {
			s += "v"
		}
		partes = append(partes, s)
	}
	// URLSearchParams escribe los espacios como «+», igual que QueryEscape.
	q := "piezas=" + url.QueryEscape(strings.Join(partes, "_"))
	if d.Material != "" {
		q += "&material=" + url.QueryEscape(d.Material)
	}
	return "/corte#" + q
}
