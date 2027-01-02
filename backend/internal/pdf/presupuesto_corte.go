package pdf

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// alLocal es «al Aserradero (…)» o «a Casa Central (…)»: decía «traé este
// presupuesto a Aserradero».
func alLocal(sucursal string) string {
	if strings.HasPrefix(strings.ToLower(sucursal), "aserradero") {
		return "al " + sucursal
	}
	return "a " + sucursal
}

// El presupuesto del corte que arma alguien en el sitio (8/12/2026): en vez
// de mandarlo por WhatsApp, se lo baja con todo resuelto. Por cada placa, las
// piezas, qué tiene que comprar (la fracción justa o la entera) con el plano
// dibujado, y las pasadas; al final, la cuenta: material, corte y tapacanto.
//
// Los números llegan ya calculados por cortes.ArmarCompra con la lista de
// quien lo baja: acá solo se dibuja.

// PiezaDelPresupuesto es un renglón del despiece.
type PiezaDelPresupuesto struct {
	Nombre     string
	LargoMm    float64
	AnchoMm    float64
	Cantidad   float64
	CantoLargo float64
	CantoAncho float64
	Veta       bool
}

// PiezaDibujada es una pieza ubicada en el plano de una placa, en mm.
type PiezaDibujada struct {
	X, Y, Ancho, Alto float64
	Indice            int
	Girada            bool
	Rotulo            string
}

// PlacaDelPresupuesto es una placa a comprar con su plano.
type PlacaDelPresupuesto struct {
	Que     string // «Placa entera», «Un cuarto de placa, en cruz»
	Largo   float64
	Ancho   float64
	Precio  float64
	Pasadas int
	Piezas  []PiezaDibujada
}

// GrupoDelPresupuesto es una placa del catálogo con su despiece y su compra.
type GrupoDelPresupuesto struct {
	Material         string
	Tapacanto        string
	Piezas           []PiezaDelPresupuesto
	Placas           []PlacaDelPresupuesto
	SubtotalMaterial float64
	Pasadas          int
	PrecioPorPasada  float64
	SubtotalCorte    float64
	MetrosCanto      float64
	PrecioPorMetro   float64
	SubtotalCanto    float64
	Total            float64
	Faltan           []string
}

// DatosPresupuestoDeCorte es todo el documento.
type DatosPresupuestoDeCorte struct {
	Codigo string
	Enlace string
	Emisor *Emisor
	Grupos []GrupoDelPresupuesto
	Total  float64
	ConIva bool
	// SinIva: los importes llegan sin IVA (la vista del profesional,
	// catalogo.Vista) y TotalConIva es lo que se paga.
	SinIva      bool
	TotalConIva float64
	Sucursal    string
	// SaleAprox: «el jueves 07/01», el día en que saldría si se encarga hoy
	// (cortes.SiEntraAhora, la misma cuenta que la cola).
	SaleAprox string
}

const altoUtilMinimo = 60.0

type armadoPresupuesto struct {
	sinIva bool
	h      *Hoja
	ancho  float64
	y      float64
}

// lugar pasa de hoja si lo que sigue no entra.
func (a *armadoPresupuesto) lugar(alto float64) {
	if a.y-alto < Margen+altoUtilMinimo/3 {
		a.h.NuevaPagina()
		a.y = AltoA4 - Margen
	}
}

var medidaEnMm = regexp.MustCompile(`(\d{3,5})\s*[xX×]\s*(\d{3,5})\s*mm`)

// DescripcionEnMetros pasa a metros las medidas de una descripción del
// catálogo («Melamina — 2600 × 1830 mm — 18mm» → «… 2,60 × 1,83 m — 18mm»).
// El espesor queda en milímetros. Es descripcionEnMetros de lib/cortes/metros.ts.
func DescripcionEnMetros(texto string) string {
	return medidaEnMm.ReplaceAllStringFunc(texto, func(m string) string {
		p := medidaEnMm.FindStringSubmatch(m)
		l, _ := strconv.ParseFloat(p[1], 64)
		a, _ := strconv.ParseFloat(p[2], 64)
		return MetrosTexto(l) + " × " + MetrosTexto(a) + " m"
	})
}

// MetrosTexto escribe milímetros en metros, como los lee quien compra
// (8/12/2026): 2600 → «2,60», 606 → «0,606». Dos decimales siempre, tres si
// hacen falta. Es lo mismo que metros() de lib/cortes/metros.ts.
func MetrosTexto(mm float64) string {
	s := strconv.FormatFloat(math.Round(mm)/1000, 'f', 3, 64)
	if strings.HasSuffix(s, "0") {
		s = s[:len(s)-1]
	}
	return strings.Replace(s, ".", ",", 1)
}

func cantoTexto(largo, ancho float64) string {
	n := int(largo + ancho)
	switch {
	case n == 0:
		return "-"
	case n == 1:
		return "1 lado"
	}
	return strconv.Itoa(n) + " lados"
}

// PresupuestoDeCorte arma el PDF.
func PresupuestoDeCorte(d DatosPresupuestoDeCorte, ahora time.Time) ([]byte, error) {
	h := NuevaHoja()
	a := &armadoPresupuesto{h: h, ancho: AnchoA4 - Margen*2, sinIva: d.SinIva}

	y := h.EncabezadoEmisor(d.Emisor, h.Y)
	h.Escribir("PRESUPUESTO DE CORTE", Opciones{X: AnchoA4 - Margen, Y: h.Y, Tamano: 15, Fuente: Negrita, Derecha: true})
	if d.Codigo != "" {
		h.Escribir("Código "+d.Codigo, Opciones{X: AnchoA4 - Margen, Y: h.Y - 16, Tamano: 11, Fuente: Mono, Derecha: true})
	}
	h.Escribir(FechaLocal(ahora), Opciones{X: AnchoA4 - Margen, Y: h.Y - 28, Tamano: 8, Color: TintaSuave, Derecha: true})
	a.y = math.Min(y, h.Y-40) - 8
	h.Raya(a.y, 0, Color{})
	a.y -= 18

	for gi, g := range d.Grupos {
		a.grupo(gi, g, len(d.Grupos))
	}

	a.totalFinal(d)
	return h.Bytes()
}

func (a *armadoPresupuesto) grupo(gi int, g GrupoDelPresupuesto, cuantos int) {
	h := a.h
	a.lugar(80)
	titulo := DescripcionEnMetros(g.Material)
	if cuantos > 1 {
		titulo = strconv.Itoa(gi+1) + ". " + titulo
	}
	h.Escribir(titulo, Opciones{X: Margen, Y: a.y, Tamano: 12, Fuente: Negrita})
	a.y -= 14
	tapa := g.Tapacanto
	if tapa == "" {
		tapa = "sin elegir"
	}
	h.Escribir("Tapacanto: "+tapa, Opciones{X: Margen, Y: a.y, Tamano: 8.5, Color: TintaSuave})
	a.y -= 18

	// Las piezas.
	cols := []struct {
		titulo string
		x      float64
		der    bool
	}{
		{"Pieza", Margen, false}, {"Largo (m)", Margen + 230, true}, {"Ancho (m)", Margen + 290, true},
		{"Cant.", Margen + 335, true}, {"Canto", Margen + 360, false}, {"Veta", Margen + 420, false},
	}
	a.lugar(30)
	for _, c := range cols {
		h.Escribir(strings.ToUpper(c.titulo), Opciones{X: c.x, Y: a.y, Tamano: 7, Fuente: Negrita, Color: TintaSuave, Derecha: c.der})
	}
	a.y -= 5
	h.Raya(a.y, 0.5, ColorLinea)
	a.y -= 11
	for i, p := range g.Piezas {
		a.lugar(14)
		nombre := p.Nombre
		if nombre == "" {
			nombre = "Pieza " + strconv.Itoa(i+1)
		}
		veta := "Libre"
		if p.Veta {
			veta = "A la veta"
		}
		vals := []string{Elipsis(nombre, Normal, 9, 220), MetrosTexto(p.LargoMm), MetrosTexto(p.AnchoMm), strconv.FormatFloat(math.Round(p.Cantidad), 'f', -1, 64), cantoTexto(p.CantoLargo, p.CantoAncho), veta}
		for j, c := range cols {
			h.Escribir(vals[j], Opciones{X: c.x, Y: a.y, Tamano: 9, Derecha: c.der})
		}
		a.y -= 13
	}
	a.y -= 8

	// Qué comprar, con el plano de cada placa.
	a.lugar(40)
	h.Escribir("QUÉ COMPRAR", Opciones{X: Margen, Y: a.y, Tamano: 7, Fuente: Negrita, Color: TintaSuave})
	a.y -= 14
	for i, p := range g.Placas {
		a.placa(i, p, g.Piezas)
	}

	for _, f := range g.Faltan {
		a.lugar(14)
		h.Escribir(f, Opciones{X: Margen, Y: a.y, Tamano: 9, Fuente: Negrita, Color: Naranja})
		a.y -= 13
	}

	// La cuenta del grupo.
	a.lugar(70)
	filas := [][2]string{
		{"Material", Moneda(g.SubtotalMaterial)},
		{"Corte: " + strconv.Itoa(g.Pasadas) + " pasadas × " + Moneda(g.PrecioPorPasada), Moneda(g.SubtotalCorte)},
	}
	if g.MetrosCanto > 0 {
		filas = append(filas, [2]string{"Tapacanto: " + metrosCorte(g.MetrosCanto) + " m × " + Moneda(g.PrecioPorMetro), Moneda(g.SubtotalCanto)})
	}
	for _, f := range filas {
		h.Escribir(f[0], Opciones{X: AnchoA4 - Margen - 200, Y: a.y, Tamano: 9, Color: TintaSuave})
		h.Escribir(f[1], Opciones{X: AnchoA4 - Margen, Y: a.y, Tamano: 9, Derecha: true})
		a.y -= 13
	}
	if cuantos > 1 {
		subtotal := "Subtotal"
		if a.sinIva {
			subtotal = "Subtotal sin IVA"
		}
		h.Escribir(subtotal, Opciones{X: AnchoA4 - Margen - 200, Y: a.y, Tamano: 9.5, Fuente: Negrita})
		h.Escribir(Moneda(g.Total), Opciones{X: AnchoA4 - Margen, Y: a.y, Tamano: 9.5, Fuente: Negrita, Derecha: true})
		a.y -= 13
	}
	a.y -= 10
	h.Raya(a.y, 0.5, ColorLinea)
	a.y -= 18
}

// placa dibuja una placa a comprar: el renglón con qué es y cuánto sale, y el
// plano a escala, con la veta rayada y el canto en trazo grueso.
func (a *armadoPresupuesto) placa(i int, p PlacaDelPresupuesto, piezas []PiezaDelPresupuesto) {
	h := a.h
	// El dibujo, hasta 300 pt de ancho y 150 de alto.
	escala := math.Min(300/p.Largo, 150/p.Ancho)
	anchoD, altoD := p.Largo*escala, p.Ancho*escala
	a.lugar(altoD + 34)

	h.Escribir("Placa "+strconv.Itoa(i+1)+": "+p.Que+" ("+MetrosTexto(p.Largo)+" × "+MetrosTexto(p.Ancho)+" m)", Opciones{X: Margen, Y: a.y, Tamano: 9.5, Fuente: Negrita})
	h.Escribir(Moneda(p.Precio), Opciones{X: AnchoA4 - Margen, Y: a.y, Tamano: 9.5, Fuente: Negrita, Derecha: true})
	a.y -= 12
	h.Escribir(strconv.Itoa(len(p.Piezas))+" piezas · "+strconv.Itoa(p.Pasadas)+" pasadas", Opciones{X: Margen, Y: a.y, Tamano: 8, Color: TintaSuave})
	a.y -= 8

	x0, techo := Margen, a.y
	// y en PDF crece hacia arriba: el borde de arriba del dibujo es techo.
	pg := h.Pagina
	pg.DibujarRectangulo(Rectangulo{X: x0, Y: techo - altoD, Ancho: anchoD, Alto: altoD, Relleno: RGB(0.95, 0.94, 0.92), Borde: TintaSuave, Grosor: 0.8})
	for _, x := range p.Piezas {
		px, py := x0+x.X*escala, techo-(x.Y+x.Alto)*escala
		pw, ph := x.Ancho*escala, x.Alto*escala
		pg.DibujarRectangulo(Rectangulo{X: px, Y: py, Ancho: pw, Alto: ph, Relleno: RGB(1, 1, 1), Borde: Tinta, Grosor: 0.6})
		var pieza PiezaDelPresupuesto
		if x.Indice >= 0 && x.Indice < len(piezas) {
			pieza = piezas[x.Indice]
		}
		// La veta corre a lo largo de la placa: rayas horizontales, suaves y
		// sin pasar por el rótulo, que tachaban la medida.
		tamRotulo := 0.0
		if x.Rotulo != "" {
			tamRotulo = math.Min(7, math.Min(ph*0.45, pw/(float64(len(x.Rotulo))*0.55)))
		}
		if pieza.Veta {
			centro := py + ph/2
			for ry := py + 3; ry < py+ph-1; ry += 4 {
				if tamRotulo >= 4 && math.Abs(ry-centro) < tamRotulo {
					continue
				}
				pg.DibujarLinea(Linea{X1: px + 1, Y1: ry, X2: px + pw - 1, Y2: ry, Grosor: 0.3, Color: RGB(0.72, 0.7, 0.68)})
			}
		}
		// El canto: el largo de la pieza va acostado salvo que esté girada.
		horiz, vert := pieza.CantoLargo, pieza.CantoAncho
		if x.Girada {
			horiz, vert = vert, horiz
		}
		if horiz >= 1 {
			pg.DibujarLinea(Linea{X1: px, Y1: py + ph, X2: px + pw, Y2: py + ph, Grosor: 2, Color: Naranja})
		}
		if horiz >= 2 {
			pg.DibujarLinea(Linea{X1: px, Y1: py, X2: px + pw, Y2: py, Grosor: 2, Color: Naranja})
		}
		if vert >= 1 {
			pg.DibujarLinea(Linea{X1: px, Y1: py, X2: px, Y2: py + ph, Grosor: 2, Color: Naranja})
		}
		if vert >= 2 {
			pg.DibujarLinea(Linea{X1: px + pw, Y1: py, X2: px + pw, Y2: py + ph, Grosor: 2, Color: Naranja})
		}
		if x.Rotulo != "" {
			tam := tamRotulo
			if tam >= 4 {
				ancho := Normal.Ancho(x.Rotulo, tam)
				h.Escribir(x.Rotulo, Opciones{X: px + (pw-ancho)/2, Y: py + ph/2 - tam/3, Tamano: tam})
			}
		}
	}
	a.y = techo - altoD - 16
}

func (a *armadoPresupuesto) totalFinal(d DatosPresupuestoDeCorte) {
	h := a.h
	a.lugar(110)
	alto := 34.0
	h.Pagina.DibujarRectangulo(Rectangulo{X: Margen, Y: a.y - alto + 12, Ancho: a.ancho, Alto: alto, Relleno: RGB(0.16, 0.14, 0.12)})
	blanco := RGB(1, 1, 1)
	titulo := "TOTAL"
	if d.SinIva {
		titulo = "TOTAL SIN IVA"
	}
	h.Escribir(titulo, Opciones{X: Margen + 12, Y: a.y - 9, Tamano: 11, Fuente: Negrita, Color: blanco})
	h.Escribir(Moneda(d.Total), Opciones{X: AnchoA4 - Margen - 12, Y: a.y - 9, Tamano: 15, Fuente: Negrita, Color: blanco, Derecha: true})
	a.y -= alto + 8

	notas := []string{}
	if d.SaleAprox != "" {
		notas = append(notas, "Si lo encargás hoy, sale "+d.SaleAprox+", más o menos.")
	}
	if d.ConIva && d.SinIva {
		notas = append(notas, "Precios sin IVA, del día de hoy. Con IVA, el total es "+Moneda(d.TotalConIva)+" (IVA "+Moneda(d.TotalConIva-d.Total)+").")
	} else if d.ConIva {
		notas = append(notas, "Precios finales con IVA incluido, del día de hoy.")
	}
	notas = append(notas,
		"Cada placa se vende entera o en la fracción justa para sus piezas; la fracción lleva un recargo sobre su parte.",
		"Se cobra cada pasada de la sierra y cada metro de tapacanto.",
	)
	if d.Codigo != "" {
		texto := "Para pedirlo, traé este presupuesto o pasanos el código " + d.Codigo + "."
		if d.Sucursal != "" {
			texto = "Para pedirlo, traé este presupuesto " + alLocal(d.Sucursal) + " o pasanos el código " + d.Codigo + "."
		}
		notas = append(notas, texto)
	}
	if d.Enlace != "" {
		notas = append(notas, "El plano en línea: "+d.Enlace)
	}
	for _, n := range notas {
		a.lugar(14)
		alto := h.EscribirParrafo(n, Parrafo{Opciones: Opciones{X: Margen, Y: a.y, Tamano: 8.5, Color: TintaSuave}, Ancho: a.ancho})
		a.y -= alto + 2
	}
}
