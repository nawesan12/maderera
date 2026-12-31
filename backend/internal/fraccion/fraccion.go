// Package fraccion es la regla única del precio de un pedazo de placa (la
// clienta, 8/12/2026): cada fracción cuesta su parte de la entera con el
// recargo de la media del producto (con la media al 62,5 %, un 25 % encima),
// nunca más que la entera, y al peso.
//
// Antes la cuenta vivía en tres lados: la calculadora del sitio cobraba las
// fracciones nuevas (cortes.ArmarCompra), y el carrito, el mostrador y la
// ficha seguían con la media placa y el corte sin cargo. Ahora todos llaman
// a este paquete: la calculadora, el carrito, el mostrador, la ficha, los
// precios del cliente y el stock.
//
// Es una hoja (solo math y jsmath) para que lo puedan importar cortes,
// ventas y precios sin ciclos.
//
// La presentación de un renglón dice qué fracción es: «media_largo» y
// «media_ancho» siguen siendo las de la media (hay renglones, presupuestos y
// mostradores sin conexión con esos nombres), y las demás usan la clave de
// la fracción de cortes: «1/3-largo», «1/4-cruz»…
package fraccion

import (
	"math"

	"mjbj/internal/jsmath"
)

// PctMediaPorOmision es el precio de la media placa, en % de la entera: un
// 25 % sobre su parte (la clienta, 8/12/2026).
const PctMediaPorOmision = 62.5

// Factor es cuánto del precio de la entera cuesta una parte: la misma
// proporción que la media del producto. Nunca más que la entera.
func Factor(parte, pctMedia float64) float64 {
	if parte >= 1 {
		return 1
	}
	if pctMedia <= 0 || math.IsNaN(pctMedia) {
		pctMedia = PctMediaPorOmision
	}
	return math.Min(1, float64(parte*pctMedia)/50)
}

// Precio es lo que sale una parte de una placa de precioEntera, al peso. La
// media es la cuenta de siempre (precio × pct / 100), escrita igual para que
// dé lo mismo hasta el último bit.
func Precio(precioEntera, parte, pctMedia float64) float64 {
	if parte >= 1 {
		return precioEntera
	}
	if pctMedia <= 0 || math.IsNaN(pctMedia) {
		pctMedia = PctMediaPorOmision
	}
	if parte == 0.5 {
		return math.Min(precioEntera, jsmath.Round(float64(precioEntera*pctMedia)/100))
	}
	return math.Min(precioEntera, jsmath.Round(float64(precioEntera*Factor(parte, pctMedia))))
}

// Las fracciones que se venden, como las guarda products.fracciones.
var QueSeVenden = []string{"1/2", "1/3", "2/3", "1/4", "3/4"}

// simbolos es cómo se escribe cada fracción en un renglón: «½», «⅓»…
var simbolos = map[string]string{"1/2": "½", "1/3": "⅓", "2/3": "⅔", "1/4": "¼", "3/4": "¾"}

// Simbolo es la fracción escrita corta («⅓»), o la clave si no se conoce.
func Simbolo(base string) string {
	if s, ok := simbolos[base]; ok {
		return s
	}
	return base
}

// Base es la fracción de una presentación («1/3» de «1/3-ancho»); "" si no es
// ninguna.
func Base(p *string) string {
	if !Es(p) {
		return ""
	}
	return presentaciones[*p].base
}

// QueVende son las fracciones que vende una placa partida, en el orden de la
// ficha: la media siempre, las demás si el producto las tiene.
func QueVende(fracciones []string) []string {
	out := []string{"1/2"}
	for _, f := range QueSeVenden[1:] {
		for _, x := range fracciones {
			if x == f {
				out = append(out, f)
				break
			}
		}
	}
	return out
}

// presentacion describe una presentación: de qué fracción es y cómo se dice.
type presentacion struct {
	base   string  // «1/3»
	parte  float64 // 1/3
	nombre string  // «Un tercio de placa, a lo largo»
	corto  string  // «⅓ a lo largo»
}

var presentaciones = map[string]presentacion{
	"media_largo": {"1/2", 0.5, "Media placa, al largo", "½ a lo largo"},
	"media_ancho": {"1/2", 0.5, "Media placa, al ancho", "½ al ancho"},
	"1/3-largo":   {"1/3", 1.0 / 3, "Un tercio de placa, a lo largo", "⅓ a lo largo"},
	"1/3-ancho":   {"1/3", 1.0 / 3, "Un tercio de placa, al ancho", "⅓ al ancho"},
	"2/3-largo":   {"2/3", 2.0 / 3, "Dos tercios de placa, a lo largo", "⅔ a lo largo"},
	"2/3-ancho":   {"2/3", 2.0 / 3, "Dos tercios de placa, al ancho", "⅔ al ancho"},
	"1/4-largo":   {"1/4", 0.25, "Un cuarto de placa, a lo largo", "¼ a lo largo"},
	"1/4-ancho":   {"1/4", 0.25, "Un cuarto de placa, al ancho", "¼ al ancho"},
	"1/4-cruz":    {"1/4", 0.25, "Un cuarto de placa, en cruz", "¼ en cruz"},
	"3/4-largo":   {"3/4", 0.75, "Tres cuartos de placa, a lo largo", "¾ a lo largo"},
	"3/4-ancho":   {"3/4", 0.75, "Tres cuartos de placa, al ancho", "¾ al ancho"},
}

// Presentaciones son las que acepta un renglón, en el orden de la ficha.
var Presentaciones = []string{
	"media_largo", "media_ancho", "1/3-largo", "1/3-ancho", "2/3-largo", "2/3-ancho",
	"1/4-largo", "1/4-ancho", "1/4-cruz", "3/4-largo", "3/4-ancho",
}

// Es dice si p es una presentación conocida.
func Es(p *string) bool {
	if p == nil {
		return false
	}
	_, ok := presentaciones[*p]
	return ok
}

// Parte es la parte de la placa de una presentación (1 si no es ninguna).
func Parte(p *string) float64 {
	if p == nil {
		return 1
	}
	if x, ok := presentaciones[*p]; ok {
		return x.parte
	}
	return 1
}

// Nombre es cómo se dice en el renglón: «Media placa, al largo».
func Nombre(p *string) string {
	if p == nil {
		return ""
	}
	return presentaciones[*p].nombre
}

// Corto es cómo se dice en una línea angosta: «⅓ a lo largo».
func Corto(p *string) string {
	if p == nil {
		return ""
	}
	return presentaciones[*p].corto
}

// Admitida dice si el producto vende esa presentación. La media se vende en
// toda placa que se vende partida (es lo de siempre); las demás, solo si el
// producto tiene esa fracción en products.fracciones.
func Admitida(p *string, fracciones []string) bool {
	if !Es(p) {
		return false
	}
	base := presentaciones[*p].base
	if base == "1/2" {
		return true
	}
	for _, f := range fracciones {
		if f == base {
			return true
		}
	}
	return false
}

// DeClave es la presentación de una fracción de cortes («1/2-largo» es
// «media_largo»); nil para la entera o una clave desconocida.
func DeClave(clave string) *string {
	var p string
	switch clave {
	case "1/2-largo":
		p = "media_largo"
	case "1/2-ancho":
		p = "media_ancho"
	default:
		p = clave
	}
	if _, ok := presentaciones[p]; !ok {
		return nil
	}
	return &p
}
