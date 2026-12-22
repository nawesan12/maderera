package whatsapp

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"mjbj/internal/asistente"
)

// El banco de conversaciones (testdata/banco_de_conversaciones.json) corrido
// por Responder, sin base: el catálogo es el de testdata/catalogo_del_banco.json
// con una búsqueda que se porta como la del catálogo (cada palabra en el
// nombre, la subcategoría o el rubro). El flujo entero —webhook, cola, base,
// presupuestos y cortes de verdad— lo corre cmd/mjbj/bot_banco_test.go con el
// mismo banco.

// BancoDeConversaciones es el archivo del banco.
type BancoDeConversaciones struct {
	Conversaciones []ConversacionDelBanco `json:"conversaciones"`
}

// ConversacionDelBanco es una charla con un número.
type ConversacionDelBanco struct {
	ID      string            `json:"id"`
	Ahora   string            `json:"ahora"`
	Ajustes map[string]string `json:"ajustes"`
	Textos  map[string]string `json:"textos"`
	Ahorro  bool              `json:"ahorro"`
	// Cierres son los de «Cierres y feriados» (vacaciones, un feriado):
	// fechas de acá, los dos días incluidos; sin sucursal, las dos.
	Cierres []CierreDelBanco `json:"cierres"`
	// Promos son las promociones bancarias cargadas (fechas de acá: desde
	// el principio del día, hasta el final).
	Promos []PromoDelBanco `json:"promos"`
	// SinProductos son los productos del catálogo del banco que en esta
	// conversación no están (los slugs): «tenés OSB?» con un catálogo que no
	// lo tiene, como la base de la prueba en vivo del 21/12/2026.
	SinProductos []string `json:"sinProductos"`
	// Zonas, si vienen, reemplazan las zonas de envío del catálogo.
	Zonas  []ZonaDelBanco  `json:"zonas"`
	Turnos []TurnoDelBanco `json:"turnos"`
}

// ZonaDelBanco es una zona de envío: la demora y el flete (fijo, o a
// cotizar), como la carga el panel.
type ZonaDelBanco struct {
	Nombre      string  `json:"nombre"`
	Demora      string  `json:"demora"`
	Costo       float64 `json:"costo"`
	GratisDesde float64 `json:"gratisDesde"`
	ACotizar    bool    `json:"aCotizar"`
}

// CierreDelBanco es un cierre del local en el banco.
type CierreDelBanco struct {
	Desde    string `json:"desde"`
	Hasta    string `json:"hasta"`
	Sucursal string `json:"sucursal"`
	Motivo   string `json:"motivo"`
}

// PromoDelBanco es una promoción bancaria en el banco.
type PromoDelBanco struct {
	Medio  string `json:"medio"`
	Titulo string `json:"titulo"`
	Dias   string `json:"dias"`
	Desde  string `json:"desde"`
	Hasta  string `json:"hasta"`
}

// fechaDelBanco es una fecha «2026-12-24» a medianoche de acá.
func fechaDelBanco(f string) time.Time {
	t, err := time.ParseInLocation("2006-01-02", f, argentina)
	if err != nil {
		return time.Time{}
	}
	return t
}

// TurnoDelBanco es una ráfaga y lo que tiene que pasar.
type TurnoDelBanco struct {
	Mensajes      []string        `json:"mensajes"`
	Espera        string          `json:"espera"`
	Contiene      []string        `json:"contiene"`
	NoContiene    []string        `json:"noContiene"`
	Motivo        string          `json:"motivo"`
	Item          *ItemDelBanco   `json:"item"`
	Enlace        string          `json:"enlace"`
	PermitePrecio bool            `json:"permitePrecio"`
	UnaVez        bool            `json:"unaVez"`
	Sistema       string          `json:"sistema"`
	Extra         json.RawMessage `json:"extra"`
}

// ItemDelBanco es el renglón del presupuesto que se espera.
type ItemDelBanco struct {
	Descripcion string  `json:"descripcion"`
	Cantidad    float64 `json:"cantidad"`
	Fraccion    string  `json:"fraccion"`
}

// CatalogoDelBanco es el archivo del catálogo de prueba.
type CatalogoDelBanco struct {
	Categorias []struct {
		Slug, Nombre string
		Apagada      bool
	} `json:"categorias"`
	Productos []ProductoDelBanco `json:"productos"`
	Zonas     []ZonaDelBanco     `json:"zonas"`
}

// ProductoDelBanco es un producto del catálogo de prueba.
type ProductoDelBanco struct {
	Slug       string   `json:"slug"`
	Nombre     string   `json:"nombre"`
	Categoria  string   `json:"categoria"`
	Sub        string   `json:"sub"`
	Unidad     string   `json:"unidad"`
	Forma      string   `json:"forma"`
	Fracciones []string `json:"fracciones"`
	Apagado    bool     `json:"apagado"`
	Variantes  []struct {
		Label   string  `json:"label"`
		Espesor float64 `json:"espesor"`
		Largo   int     `json:"largo"`
		Ancho   int     `json:"ancho"`
		Precio  string  `json:"precio"`
		Stock   []int   `json:"stock"`
	} `json:"variantes"`
}

func leerJSON[T any](t *testing.T, ruta string) T {
	t.Helper()
	b, err := os.ReadFile(ruta)
	if err != nil {
		t.Fatal(err)
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatalf("%s: %v", ruta, err)
	}
	return v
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

// catalogoDePrueba arma los productos y las fichas del banco.
type catalogoDePrueba struct {
	productos []ProductoDelBanco
	cats      map[string]string
	apagadas  map[string]bool
	zonas     []ZonaBot
}

func nuevoCatalogoDePrueba(t *testing.T) *catalogoDePrueba {
	c := leerJSON[CatalogoDelBanco](t, "testdata/catalogo_del_banco.json")
	cp := &catalogoDePrueba{productos: c.Productos, cats: map[string]string{}, apagadas: map[string]bool{}}
	for _, k := range c.Categorias {
		cp.cats[k.Slug], cp.apagadas[k.Slug] = k.Nombre, k.Apagada
	}
	cp.zonas = zonasDelBanco(c.Zonas)
	return cp
}

func zonasDelBanco(zs []ZonaDelBanco) []ZonaBot {
	var out []ZonaBot
	for _, z := range zs {
		out = append(out, ZonaBot{Nombre: z.Nombre, Demora: z.Demora, Costo: z.Costo, GratisDesde: z.GratisDesde, ACotizar: z.ACotizar})
	}
	return out
}

// paraLaConversacion es el catálogo de una conversación: sin los productos
// que no tiene y con sus zonas, si trae.
func (c *catalogoDePrueba) paraLaConversacion(conv ConversacionDelBanco) *catalogoDePrueba {
	if len(conv.SinProductos) == 0 && conv.Zonas == nil {
		return c
	}
	otro := *c
	if conv.Zonas != nil {
		otro.zonas = zonasDelBanco(conv.Zonas)
	}
	otro.productos = nil
	for _, p := range c.productos {
		if !slices.Contains(conv.SinProductos, p.Slug) {
			otro.productos = append(otro.productos, p)
		}
	}
	return &otro
}

func (c *catalogoDePrueba) activos() []ProductoDelBanco {
	var out []ProductoDelBanco
	for _, p := range c.productos {
		if !p.Apagado && !c.apagadas[p.Categoria] {
			out = append(out, p)
		}
	}
	return out
}

// buscar se porta como el catálogo: cada palabra en el nombre, la
// subcategoría o el rubro; si no aparece nada, sin las últimas palabras; y si
// tampoco, el rubro entero (buscadorDelBot).
func (c *catalogoDePrueba) buscar(consulta, rubro string) []ProductoBot {
	filtrar := func(palabras []string, cat string) []ProductoBot {
		var out []ProductoBot
		for _, p := range c.activos() {
			if cat != "" && p.Categoria != cat {
				continue
			}
			donde := asistente.Normalizar(p.Nombre + " " + p.Sub + " " + c.cats[p.Categoria])
			todas := true
			for _, w := range palabras {
				if !palabraEn(donde, w) {
					todas = false
				}
			}
			if todas {
				out = append(out, c.productoBot(p))
			}
		}
		return out
	}
	palabras := strings.Fields(asistente.Normalizar(consulta))
	if consulta == "" {
		return filtrar(nil, rubro)
	}
	ps := filtrar(palabras, "")
	aproximado := false
	for len(ps) == 0 && len(palabras) > 1 {
		palabras = palabras[:len(palabras)-1]
		ps = filtrar(palabras, "")
		aproximado = true
	}
	if len(ps) == 0 && rubro != "" {
		ps = filtrar(nil, rubro)
		aproximado = true
	}
	for i := range ps {
		ps[i].Aproximado = aproximado
	}
	return ps
}

// sinonimosDelBanco son los de la búsqueda del catálogo
// (catalogo.sinonimos) que usa el banco.
var sinonimosDelBanco = map[string][]string{
	"multilaminado": {"fenolico", "terciado"},
	"fibrofacil":    {"mdf"},
}

// palabraEn: la palabra, su singular («listones», «tirantes») o un sinónimo
// está en el producto, como en la búsqueda del catálogo.
func palabraEn(donde, w string) bool {
	formas := append([]string{w, strings.TrimSuffix(w, "s")}, sinonimosDelBanco[w]...)
	if len(w) > 5 && strings.HasSuffix(w, "es") {
		formas = append(formas, strings.TrimSuffix(w, "es"))
	}
	for _, f := range formas {
		if f != "" && strings.Contains(donde, f) {
			return true
		}
	}
	return false
}

func (c *catalogoDePrueba) productoBot(p ProductoDelBanco) ProductoBot {
	b := ProductoBot{Nombre: p.Nombre, Slug: p.Slug, Sucursales: 2, StockPorMedida: map[string][]string{}}
	hay := map[string]bool{}
	for _, v := range p.Variantes {
		b.Medidas = append(b.Medidas, v.Label)
		for i, n := range v.Stock {
			if n > 0 {
				s := []string{"Casa Central", "Aserradero"}[i]
				b.StockPorMedida[v.Label] = append(b.StockPorMedida[v.Label], s)
				hay[s] = true
			}
		}
	}
	for _, s := range []string{"Casa Central", "Aserradero"} {
		if hay[s] {
			b.ConStock = append(b.ConStock, s)
		}
	}
	return b
}

func (c *catalogoDePrueba) ficha(slug string) *FichaBot {
	for _, p := range c.activos() {
		if p.Slug != slug {
			continue
		}
		f := &FichaBot{Nombre: p.Nombre, Unidad: p.Unidad, PorM2: p.Unidad == "placa" && p.Forma == "metro_cuadrado",
			FormaDeVenta: p.Forma, PrecioMediaPct: 62.5, Fracciones: p.Fracciones}
		for i, v := range p.Variantes {
			f.Variantes = append(f.Variantes, VarianteBot{ID: fmt.Sprint(i), Label: v.Label, EspesorMm: int(v.Espesor), LargoMm: v.Largo, AnchoMm: v.Ancho, Precio: v.Precio})
		}
		return f
	}
	return nil
}

// resultadoDelTurno es lo que el bot hizo con una ráfaga.
type resultadoDelTurno struct {
	textos      []string
	derivo      bool
	conEnlace   bool
	motivo      string
	presupuesto *ItemDelBanco
	callaDesde  bool
}

// conversacionPura corre una charla del banco por Responder.
type conversacionPura struct {
	cat          *catalogoDePrueba
	d            DatosBot
	estado       EstadoBot
	dichos       []string
	derivada     bool
	ultimo       string
	pasaAPersona bool
}

func (cp *conversacionPura) resolver(texto string, yaPresupuesto bool) (RespuestaBot, *ItemDelBanco) {
	d := cp.d
	r := Responder(texto, cp.estado, d, false)
	if r.Entendio == asistente.Envios {
		d.Zonas, d.Envios = cp.cat.zonas, renglonesDeZonas(cp.cat.zonas)
		r = Responder(texto, cp.estado, d, false)
	}
	if r.Buscar != "" || r.Rubro != "" {
		d.Productos = cp.cat.buscar(r.Buscar, r.Rubro)
		r = Responder(texto, cp.estado, d, true)
	}
	var item *ItemDelBanco
	// El corte que mandó armado y el CUIT para la factura: como
	// resolverTexto, sigue una persona.
	if r.CorteArmado != "" {
		cp.pasaAPersona = true
	}
	if r.DatosFiscales != nil {
		cp.pasaAPersona = true
	}
	if r.Presupuestar != nil && yaPresupuesto {
		r.Motivo = "También pidió precio de: «" + r.Presupuestar.Texto + "»."
		r.Texto = "Lo otro que pediste lo suma al presupuesto la persona que lo revisa."
		r.Presupuestar = nil
		cp.pasaAPersona = true
	}
	if r.Presupuestar != nil {
		f := cp.cat.ficha(r.Presupuestar.Slug)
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

func (cp *conversacionPura) turno(mensajes []string) resultadoDelTurno {
	var res resultadoDelTurno
	if cp.derivada {
		res.callaDesde = true
		return res
	}
	var rs []RespuestaBot
	var textos, extra []string
	archivos, sinAudio, noVisible := false, false, false
	cp.pasaAPersona = false
	estado := cp.estado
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
			if PideLaBaja(texto) || EsPedidoDeAlta(texto) || esEco(texto, cp.dichos) {
				continue
			}
			for _, parte := range partirConsultas(texto) {
				cp.estado = estado
				r, item := cp.resolver(parte, res.presupuesto != nil)
				if item != nil {
					res.presupuesto = item
				}
				if r.Texto == "" && !r.Derivar && !r.Agradece {
					continue
				}
				textos = append(textos, parte)
				rs = append(rs, r)
				estado = r.Estado
				if r.Motivo != "" {
					res.motivo += r.Motivo + " "
				}
			}
		}
	}
	if archivos && !cp.d.Ahorro {
		extra = append(extra, textoArchivo)
	}
	if !cp.d.Ahorro {
		if sinAudio {
			extra = append(extra, textoSinAudio)
		}
		if noVisible {
			extra = append(extra, textoNoVisible)
		}
	}
	t := JuntarRespuestas(rs, textos, extra, cp.estado, cp.d, cp.dichos)
	cp.estado = t.Estado
	cp.estado.PidioPrecio = false
	if t.Estado.Pendiente == nil && t.Estado.Eligiendo {
		cp.estado = EstadoBot{Fallos: t.Estado.Fallos, Consulta: t.Estado.Consulta, Eligiendo: true}
	}
	texto := strings.Join(t.Partes, "\n\n")
	if texto != "" {
		res.textos = []string{texto}
		cp.dichos = append(cp.dichos, texto)
	}
	res.derivo = t.Derivar || archivos || cp.pasaAPersona
	res.conEnlace = t.Derivar
	if res.derivo {
		cp.derivada = true
	}
	return res
}

// revisarTurno compara lo que pasó con lo esperado y devuelve los problemas.
func revisarTurno(e TurnoDelBanco, r resultadoDelTurno, anterior string) []string {
	var mal []string
	texto := strings.Join(r.textos, "\n\n")
	// Sin tildes: «Fenólico» en el catálogo y «fenolico» en lo que escribió.
	bajo := sinTildesDelBanco(texto)
	switch e.Espera {
	case "calla":
		if texto != "" {
			mal = append(mal, "tenía que callarse")
		}
	case "contesta":
		if texto == "" || r.derivo {
			mal = append(mal, fmt.Sprintf("tenía que contestar sin pasar a nadie (derivó=%v)", r.derivo))
		}
	case "deriva":
		if !r.conEnlace {
			mal = append(mal, "tenía que pasar a una persona con el enlace")
		}
	case "persona":
		if !r.derivo || r.conEnlace || texto == "" {
			mal = append(mal, fmt.Sprintf("tenía que pasar a la bandeja por este número (derivó=%v, enlace=%v)", r.derivo, r.conEnlace))
		}
	case "presupuesto":
		if r.presupuesto == nil {
			mal = append(mal, "tenía que armar el presupuesto")
		}
	case "pregunta":
		if !strings.Contains(texto, "¿") || r.presupuesto != nil || r.conEnlace {
			mal = append(mal, "tenía que preguntar cuál")
		}
	case "corte":
		if !strings.Contains(texto, "/corte") {
			mal = append(mal, "tenía que armar el corte")
		}
	}
	if e.Item != nil && r.presupuesto != nil {
		if !strings.Contains(r.presupuesto.Descripcion, e.Item.Descripcion) || r.presupuesto.Cantidad != e.Item.Cantidad || r.presupuesto.Fraccion != e.Item.Fraccion {
			mal = append(mal, fmt.Sprintf("presupuesto de %+v, quería %+v", *r.presupuesto, *e.Item))
		}
	}
	for _, c := range e.Contiene {
		if !strings.Contains(bajo, sinTildesDelBanco(c)) {
			mal = append(mal, "falta «"+c+"»")
		}
	}
	for _, c := range e.NoContiene {
		if strings.Contains(bajo, sinTildesDelBanco(c)) {
			mal = append(mal, "sobra «"+c+"»")
		}
	}
	if e.Motivo != "" && !strings.Contains(strings.ToLower(r.motivo), strings.ToLower(e.Motivo)) {
		mal = append(mal, fmt.Sprintf("el motivo %q no dice «%s»", r.motivo, e.Motivo))
	}
	if e.Enlace != "" && !strings.Contains(texto, e.Enlace) {
		mal = append(mal, "el enlace no lleva «"+e.Enlace+"»")
	}
	mal = append(mal, invariantes(texto, anterior, e.PermitePrecio)...)
	return mal
}

// sinTildes es para comparar sin que importen las tildes ni las mayúsculas.
func sinTildesDelBanco(s string) string {
	return strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u").Replace(strings.ToLower(s))
}

// invariantes son las reglas de toda respuesta: sin precios (salvo las
// tarifas de corte, donde se piden), corta, sin restos de programación y
// nunca dos veces lo mismo seguido.
func invariantes(texto, anterior string, permitePrecio bool) []string {
	var mal []string
	if texto == "" {
		return nil
	}
	if strings.Contains(texto, "$") && !permitePrecio {
		mal = append(mal, "dio un precio")
	}
	if n := len([]rune(texto)); n > 1200 {
		mal = append(mal, fmt.Sprintf("larguísimo: %d caracteres", n))
	}
	for _, x := range []string{"%!", "<nil>", "undefined", "null", "slug", "sin_idea", "SinIdea", "\n\n\n"} {
		if strings.Contains(texto, x) {
			mal = append(mal, "tiene «"+x+"»")
		}
	}
	if texto == anterior {
		mal = append(mal, "repitió la respuesta anterior")
	}
	mal = append(mal, dosRespuestas(texto)...)
	return mal
}

// datosDelCaso son los datos del negocio para una conversación del banco: un
// martes a las 10 (abierto), salvo que el caso diga otra hora.
func datosDelCaso(c ConversacionDelBanco) DatosBot {
	d := datosDePrueba
	d.Ahora = time.Date(2026, 12, 15, 10, 0, 0, 0, argentina)
	if c.Ahora != "" {
		if a, err := time.Parse(time.RFC3339, c.Ahora); err == nil {
			d.Ahora = a
		}
	}
	d.Ahorro = c.Ahorro
	d.StockVisible = c.Ajustes["stock_visible"] == "si"
	d.Cupon = "MADERERA2026"
	if v, ok := c.Ajustes["cupon_salida_codigo"]; ok {
		d.Cupon = v
	}
	d.TarifaCorte = &TarifaBot{Pasada: 1320, Canto: 1320, PasadaProfesional: 1095.61, CantoProfesional: 1095.61}
	if c.Ajustes["tienda_activa"] == "no" && c.Ajustes["precios_de_corte_sin_tienda"] == "no" {
		d.TarifaCorte = nil
	}
	d.Sucursales = make([]Sucursal, len(Sucursales))
	copy(d.Sucursales, Sucursales)
	for _, x := range c.Cierres {
		ci := CierreDelLocal{Desde: fechaDelBanco(x.Desde), Hasta: fechaDelBanco(x.Hasta), Motivo: x.Motivo}
		for i := range d.Sucursales {
			if x.Sucursal == "" || x.Sucursal == d.Sucursales[i].Slug {
				d.Sucursales[i].Cierres = append(append([]CierreDelLocal(nil), d.Sucursales[i].Cierres...), ci)
			}
		}
	}
	d.Promos = []PromoBot{}
	for _, x := range c.Promos {
		p := PromoBot{Medio: x.Medio, Titulo: x.Titulo, Dias: x.Dias, Desde: fechaDelBanco(x.Desde)}
		if h := fechaDelBanco(x.Hasta); !h.IsZero() {
			p.Hasta = h.Add(24*time.Hour - time.Second)
		}
		// Como las lee la base: las que no vencieron y las que empiezan en la
		// semana.
		if (p.Hasta.IsZero() || !p.Hasta.Before(d.Ahora)) && (p.Desde.IsZero() || !p.Desde.After(d.Ahora.AddDate(0, 0, 7))) {
			d.Promos = append(d.Promos, p)
		}
	}
	for clave, valor := range c.Textos {
		partes := strings.SplitN(clave, ".", 3)
		for i := range d.Sucursales {
			if len(partes) == 3 && d.Sucursales[i].Slug == partes[1] {
				switch partes[2] {
				case "nombre":
					d.Sucursales[i].Nombre = valor
				case "direccion":
					d.Sucursales[i].Direccion = valor
				case "telefono":
					d.Sucursales[i].Telefono = valor
				case "horario":
					d.Sucursales[i].Horario = valor
				}
			}
		}
	}
	return d
}

func TestBancoDeConversacionesPorResponder(t *testing.T) {
	banco := leerJSON[BancoDeConversaciones](t, "testdata/banco_de_conversaciones.json")
	cat := nuevoCatalogoDePrueba(t)
	fallan, mensajes := 0, 0
	for _, c := range banco.Conversaciones {
		if solo := os.Getenv("BANCO_SOLO"); solo != "" && !strings.Contains(","+solo+",", ","+c.ID+",") {
			continue
		}
		d := datosDelCaso(c)
		cp := &conversacionPura{cat: cat.paraLaConversacion(c), d: d}
		var problemas []string
		for i, tu := range c.Turnos {
			mensajes += len(tu.Mensajes)
			r := cp.turno(tu.Mensajes)
			if os.Getenv("BANCO_VER") != "" {
				t.Logf("%s %d %q\n→ %s\n", c.ID, i+1, tu.Mensajes, strings.Join(r.textos, " | "))
			}
			for _, p := range revisarTurno(tu, r, cp.ultimo) {
				problemas = append(problemas, fmt.Sprintf("turno %d %q: %s\n      → %q", i+1, tu.Mensajes, p, strings.Join(r.textos, " | ")))
			}
			if len(r.textos) > 0 {
				cp.ultimo = r.textos[len(r.textos)-1]
			}
		}
		if len(problemas) > 0 {
			fallan++
			t.Errorf("%s:\n  %s", c.ID, strings.Join(problemas, "\n  "))
		}
	}
	t.Logf("banco por Responder: %d conversaciones, %d mensajes, %d fallan", len(banco.Conversaciones), mensajes, fallan)
}

// dosRespuestas: una ráfaga es una respuesta. Dos listas «Esto tenemos», dos
// saludos o el mismo párrafo dos veces son dos respuestas pegadas (Fer, la
// prueba en vivo del 21/12/2026).
func dosRespuestas(texto string) []string {
	var mal []string
	for _, x := range []string{"Esto tenemos:", "¡Hola!", "¿De cuál te paso el presupuesto?", "escribile acá:", "Escribile acá:"} {
		if strings.Count(texto, x) > 1 {
			mal = append(mal, "dijo dos veces «"+x+"»")
		}
	}
	vistos := map[string]bool{}
	for _, p := range strings.Split(texto, "\n\n") {
		if p = strings.TrimSpace(p); p != "" && vistos[p] {
			mal = append(mal, "repitió un párrafo: «"+p+"»")
		}
		vistos[p] = true
	}
	return mal
}
