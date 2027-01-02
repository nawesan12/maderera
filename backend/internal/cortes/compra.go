package cortes

// Qué tiene que comprar quien arma un corte en el sitio (8/12/2026, la
// clienta): por cada placa del plano, la fracción más chica que alcanza para
// sus piezas —o la entera—, y la cuenta con todo: el material, cada pasada de
// la sierra y cada metro de tapacanto.
//
// Reemplaza, para el sitio, la regla vieja de la media placa («más de la
// mitad: entera y el corte gratis; menos: solo las pasadas»): ahora el
// material siempre se vende, en la fracción justa, y todas las pasadas se
// cobran. Ver la memoria fracciones-y-calculadora-8-12.

import (
	"math"
	"sort"

	"mjbj/internal/fraccion"
)

// PctMediaPorOmision es el precio de la media placa, en % de la entera: un
// 25 % sobre su parte (la clienta, 8/12/2026). Con una placa de $10.000, la
// mitad sale $6.250 y el cuarto $3.125. Cada producto puede tener el suyo
// (products.precio_media_pct, el mismo que cobra el mostrador por la media).
const PctMediaPorOmision = fraccion.PctMediaPorOmision

// FraccionesQueSeVenden son las claves que acepta un producto, en el orden en
// que se muestran en su ficha.
var FraccionesQueSeVenden = fraccion.QueSeVenden

// Fraccion es un pedazo de placa que se puede comprar, con su medida ya
// descontado lo que se come la sierra al partirla.
type Fraccion struct {
	// Clave: «entera», «1/2-largo», «1/3-ancho», «1/4-cruz»…
	Clave string `json:"clave"`
	// Parte de la placa: 1, 0.5, 0.333…
	Parte float64 `json:"parte"`
	// Factor del precio de la entera: la parte con el recargo de la media,
	// hasta 1.
	Factor float64 `json:"factor"`
	// Nombre: «Media placa, partida a lo largo».
	Nombre string `json:"nombre"`
	// Corto: «½ a lo largo», para la planilla y el PDF.
	Corto string  `json:"corto"`
	Largo float64 `json:"largo"`
	Ancho float64 `json:"ancho"`
}

// FactorDeFraccion es cuánto del precio de la entera cuesta una parte: la
// misma proporción que la media del producto (con la media al 62,5 %, cada
// parte con un 25 % encima). Nunca más que la entera. Es fraccion.Factor: la
// misma regla para la calculadora, el carrito, el mostrador y la ficha.
func FactorDeFraccion(parte, pctMedia float64) float64 {
	return fraccion.Factor(parte, pctMedia)
}

// PrecioDeFraccion es lo que sale esa fracción de una placa de precio
// entero, al peso (fraccion.Precio).
func PrecioDeFraccion(precioEntera float64, f Fraccion, pctMedia float64) float64 {
	return fraccion.Precio(precioEntera, f.Parte, pctMedia)
}

// tramo es lo que queda de una medida partida en n con k partes juntas: de
// 1830 en tercios con un disco de 4, un tercio son 607 y dos tercios 1219
// (lo que sobra después de sacar un tercio y la pasada).
func tramo(medida, sierra float64, n, k int) float64 {
	parte := math.Floor((medida - float64(n-1)*sierra) / float64(n))
	if k == 1 {
		return parte
	}
	// k de n: la medida menos las partes que se sacan y sus pasadas.
	return medida - float64(n-k)*(parte+sierra)
}

var nombresDeFraccion = map[string][2]string{
	"1/2": {"Media placa", "½"},
	"1/3": {"Un tercio de placa", "⅓"},
	"2/3": {"Dos tercios de placa", "⅔"},
	"1/4": {"Un cuarto de placa", "¼"},
	"3/4": {"Tres cuartos de placa", "¾"},
}

// FraccionesDe son las fracciones que se pueden comprar de una placa de
// largo × ancho, entre las que admite el producto, de la más chica a la más
// grande. «A lo largo» parte el ancho (la veta queda entera); «al ancho»
// parte el largo; el cuarto también se vende en cruz (mitad y mitad).
func FraccionesDe(largo, ancho, sierra, pctMedia float64, admitidas []string) []Fraccion {
	if sierra < 0 || math.IsNaN(sierra) {
		sierra = 0
	}
	out := []Fraccion{}
	agregar := func(clave string, parte float64, nombre, corto string, l, a float64) {
		if l <= 0 || a <= 0 {
			return
		}
		out = append(out, Fraccion{Clave: clave, Parte: parte, Factor: FactorDeFraccion(parte, pctMedia), Nombre: nombre, Corto: corto, Largo: l, Ancho: a})
	}
	for _, f := range admitidas {
		var n, k int
		switch f {
		case "1/2":
			n, k = 2, 1
		case "1/3":
			n, k = 3, 1
		case "2/3":
			n, k = 3, 2
		case "1/4":
			n, k = 4, 1
		case "3/4":
			n, k = 4, 3
		default:
			continue
		}
		parte := float64(k) / float64(n)
		nom := nombresDeFraccion[f]
		agregar(f+"-largo", parte, nom[0]+", partida a lo largo", nom[1]+" a lo largo", largo, tramo(ancho, sierra, n, k))
		agregar(f+"-ancho", parte, nom[0]+", partida al ancho", nom[1]+" al ancho", tramo(largo, sierra, n, k), ancho)
		if f == "1/4" {
			agregar("1/4-cruz", parte, "Un cuarto de placa, en cruz", "¼ en cruz", tramo(largo, sierra, 2, 1), tramo(ancho, sierra, 2, 1))
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Parte < out[j].Parte })
	return out
}

// PlacaEntera es la «fracción» de toda la placa.
func PlacaEntera(largo, ancho float64) Fraccion {
	return Fraccion{Clave: "entera", Parte: 1, Factor: 1, Nombre: "Placa entera", Corto: "Entera", Largo: largo, Ancho: ancho}
}

// PlacaAComprar es una placa del plano con lo que hay que comprar para sus
// piezas, y su plano dentro de esa fracción.
type PlacaAComprar struct {
	Fraccion Fraccion `json:"fraccion"`
	Precio   float64  `json:"precio"`
	Pasadas  int      `json:"pasadas"`
	Piezas   int      `json:"piezas"`
	// El plano de esa placa sola, con la medida de la fracción. Los índices
	// de las piezas son los del despiece, como en el plano entero.
	Plano Plano `json:"plano"`
}

// Compra es la cuenta entera del corte del sitio.
type Compra struct {
	Placas              []PlacaAComprar `json:"placas"`
	PrecioPorPlaca      float64         `json:"precioPorPlaca"`
	SubtotalMaterial    float64         `json:"subtotalMaterial"`
	Pasadas             int             `json:"pasadas"`
	PrecioPorPasada     float64         `json:"precioPorPasada"`
	SubtotalCorte       float64         `json:"subtotalCorte"`
	MetrosCanto         float64         `json:"metrosCanto"`
	PrecioPorMetroCanto float64         `json:"precioPorMetroCanto"`
	SubtotalCanto       float64         `json:"subtotalCanto"`
	Total               float64         `json:"total"`
	NoEntran            []NoEntra       `json:"noEntran"`
	Faltan              []string        `json:"faltan"`
}

// DatosDeCompra es lo que hace falta para armar la compra.
type DatosDeCompra struct {
	Piezas      []PiezaAcortar
	PlacaLargo  float64
	PlacaAncho  float64
	AnchoSierra float64
	// Las fracciones que vende el producto («1/2», «1/3»…). Vacío: entera.
	Fracciones []string
	// El precio de la media en % de la entera; cero: PctMediaPorOmision.
	PctMedia            float64
	PrecioPorPlaca      float64
	PrecioPorPasada     float64
	PrecioPorMetroCanto float64
}

// placaSola es el plano de una sola placa con estas piezas, o nada si no
// entran todas en una.
func placaSola(piezas []PiezaAcortar, largo, ancho, sierra float64) (Plano, bool) {
	// Antes de buscar un acomodo, lo que no puede entrar ni por superficie
	// ni por medida: cada intento es una búsqueda entera, y con 35 piezas
	// el plano del sitio tardaba dos segundos probando cuartos y tercios
	// donde no entraban (clientes del sitio, 2/1/2027).
	if !puedeEntrar(piezas, largo, ancho) {
		return Plano{}, false
	}
	s := sierra
	p := ConLaHoja(CalcularPlano(DatosDelPlano{Piezas: piezas, PlacaLargo: largo, PlacaAncho: ancho, AnchoSierra: &s}))
	return p, len(p.Placas) == 1 && len(p.NoEntran) == 0
}

// puedeEntrar es la condición necesaria para que las piezas entren en una
// placa de largo × ancho: que sumen menos superficie y que cada una quepa
// de alguna forma (girada si la veta lo permite). Si da falso, no entran;
// si da verdadero, lo dice la búsqueda.
func puedeEntrar(piezas []PiezaAcortar, largo, ancho float64) bool {
	superficie := 0.0
	for i := range piezas {
		p := &piezas[i]
		if len(orientacionesPosibles(p, largo, ancho)) == 0 {
			return false
		}
		superficie += p.LargoMm * p.AnchoMm * math.Max(1, math.Floor(p.Cantidad))
	}
	return superficie <= largo*ancho
}

// ClavesDeLaCompra es qué fracción se vende de cada placa del plano, en su
// orden («entera», «1/2-largo», «1/4-cruz»…): lo que guarda el corte
// (cutting_orders.fracciones) para que el taller sepa qué se llevó el
// cliente.
func ClavesDeLaCompra(c Compra) []string {
	out := make([]string, len(c.Placas))
	for i, p := range c.Placas {
		out[i] = p.Fraccion.Clave
	}
	return out
}

// ArmarCompra resuelve el plano en placas enteras y, placa por placa, busca
// la fracción más barata donde entran sus piezas. Entre dos fracciones del
// mismo precio gana la de menos pasadas.
func ArmarCompra(d DatosDeCompra) (Plano, Compra) {
	sierra := d.AnchoSierra
	plano := ConLaHoja(CalcularPlano(DatosDelPlano{Piezas: d.Piezas, PlacaLargo: d.PlacaLargo, PlacaAncho: d.PlacaAncho, AnchoSierra: &sierra}))
	return plano, CompraSobre(plano, d)
}

// CompraSobre es ArmarCompra con el plano en placas enteras ya calculado
// (el mismo que armaría ArmarCompra con estos datos): el plano del sitio lo
// calculaba dos veces por pedido.
func CompraSobre(plano Plano, d DatosDeCompra) Compra {
	sierra := d.AnchoSierra
	fracciones := FraccionesDe(d.PlacaLargo, d.PlacaAncho, sierra, d.PctMedia, d.Fracciones)

	c := Compra{
		Placas: []PlacaAComprar{}, PrecioPorPlaca: d.PrecioPorPlaca, PrecioPorPasada: d.PrecioPorPasada,
		PrecioPorMetroCanto: d.PrecioPorMetroCanto, NoEntran: plano.NoEntran, Faltan: []string{},
	}
	if c.NoEntran == nil {
		c.NoEntran = []NoEntra{}
	}

	for _, placa := range plano.Placas {
		// Las piezas de esta placa, una por unidad, con lo que dice el
		// despiece (veta, canto, nombre) y de qué renglón vienen.
		sueltas := make([]PiezaAcortar, len(placa.Piezas))
		origen := make([]int, len(placa.Piezas))
		for i, x := range placa.Piezas {
			o := d.Piezas[x.Indice]
			sueltas[i] = PiezaAcortar{LargoMm: o.LargoMm, AnchoMm: o.AnchoMm, Cantidad: 1, RespetaVeta: o.RespetaVeta,
				Etiqueta: o.Etiqueta, CantoLargo: o.CantoLargo, CantoAncho: o.CantoAncho}
			origen[i] = x.Indice
		}

		elegida := PlacaEntera(d.PlacaLargo, d.PlacaAncho)
		sola := Plano{PlacaLargo: plano.PlacaLargo, PlacaAncho: plano.PlacaAncho, AnchoSierra: plano.AnchoSierra,
			Placas: []PlacaDelPlano{placa}, NoEntran: []NoEntra{}, TotalPiezas: len(placa.Piezas),
			Pasadas: len(placa.Cortes), FijadasDescartadas: []PiezaFijada{}}
		reubicar := false
		for i := 0; i < len(fracciones); i++ {
			f := fracciones[i]
			p, entra := placaSola(sueltas, f.Largo, f.Ancho, sierra)
			if !entra {
				continue
			}
			// Las del mismo precio: la de menos pasadas.
			for j := i + 1; j < len(fracciones) && fracciones[j].Factor == f.Factor; j++ {
				if q, ok := placaSola(sueltas, fracciones[j].Largo, fracciones[j].Ancho, sierra); ok && q.Pasadas < p.Pasadas {
					f, p = fracciones[j], q
				}
			}
			elegida, sola, reubicar = f, p, true
			break
		}
		if reubicar {
			// Del renglón suelto al del despiece.
			for k := range sola.Placas[0].Piezas {
				sola.Placas[0].Piezas[k].Indice = origen[sola.Placas[0].Piezas[k].Indice]
			}
			sola.Placas[0].Numero = placa.Numero
		}
		sola.Placas[0].SeVendeEntera = true
		// Al peso, como la ficha y el mostrador (fraccion.Precio).
		precio := PrecioDeFraccion(d.PrecioPorPlaca, elegida, d.PctMedia)
		c.Placas = append(c.Placas, PlacaAComprar{Fraccion: elegida, Precio: precio, Pasadas: sola.Pasadas, Piezas: len(placa.Piezas), Plano: sola})
		c.SubtotalMaterial = redondear(c.SubtotalMaterial + precio)
		c.Pasadas += sola.Pasadas
	}

	conCanto := make([]PiezaConCanto, len(d.Piezas))
	for i, p := range d.Piezas {
		conCanto[i] = PiezaConCanto{p.LargoMm, p.AnchoMm, p.Cantidad, p.CantoLargo, p.CantoAncho}
	}
	c.MetrosCanto = MetrosDeTapacanto(conCanto)
	c.SubtotalCorte = redondear(float64(float64(c.Pasadas) * d.PrecioPorPasada))
	c.SubtotalCanto = redondear(float64(c.MetrosCanto * d.PrecioPorMetroCanto))
	c.Total = redondear(c.SubtotalMaterial + c.SubtotalCorte + c.SubtotalCanto)

	if len(plano.Placas) == 0 {
		c.Faltan = append(c.Faltan, "Cargá el despiece: sin piezas no hay plano ni precio.")
	}
	if n := len(plano.NoEntran); n == 1 {
		c.Faltan = append(c.Faltan, "Hay una pieza que no entra en la placa.")
	} else if n > 1 {
		c.Faltan = append(c.Faltan, "Hay piezas que no entran en la placa.")
	}
	return c
}
