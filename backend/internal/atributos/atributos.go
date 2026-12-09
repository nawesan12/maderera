// Package atributos son los atributos de las variantes de un producto
// (migración 00490): qué distingue una variante de otra —la medida, el
// espesor, el color— y cómo se escribe cada uno.
//
// Lo usan la ficha del panel (para armar la etiqueta), el catálogo (el
// selector por atributo de la ficha pública) y el mostrador (la búsqueda por
// cualquiera de ellos). La misma regla está en lib/catalogo/atributos.ts
// para la pantalla, y en SQL en la 00490 para los datos de antes: los tres
// arman la misma etiqueta, y las pruebas de los dos lados usan los mismos
// casos.
package atributos

import (
	"math"
	"slices"
	"strconv"
	"strings"
)

// Las claves, en el orden en que se muestran y se escriben en la etiqueta.
const (
	// Medida es largo × ancho juntos: una placa no se elige por largo y por
	// ancho por separado.
	Medida = "medida"
	// Largo solo: lo que va por tira o por pieza.
	Largo       = "largo"
	Ancho       = "ancho"
	Espesor     = "espesor"
	Material    = "material"
	Color       = "color"
	Terminacion = "terminacion"
	Calidad     = "calidad"
	// Libre es el que nombra cada producto: «Presentación», «Tipo».
	Libre = "libre"
)

// Orden son todas, en el orden de siempre.
var Orden = []string{Medida, Largo, Ancho, Espesor, Material, Color, Terminacion, Calidad, Libre}

// nombres son los de la pantalla. El libre lo nombra el producto.
var nombres = map[string]string{
	Medida: "Medida", Largo: "Largo", Ancho: "Ancho", Espesor: "Espesor", Material: "Material",
	Color: "Color", Terminacion: "Terminación", Calidad: "Tipo o calidad", Libre: "Otro",
}

// Nombre es cómo se titula el atributo; el libre, con el nombre que le dio
// el producto.
func Nombre(clave, libre string) string {
	if clave == Libre && strings.TrimSpace(libre) != "" {
		return strings.TrimSpace(libre)
	}
	return nombres[clave]
}

// Conocido dice si la clave es una de las de Orden.
func Conocido(clave string) bool { return slices.Contains(Orden, clave) }

// Normalizar deja las conocidas, sin repetir y en el orden de siempre. Con
// la medida, el largo y el ancho sueltos sobran: son la misma medida.
func Normalizar(lista []string) []string {
	out := []string{}
	medida := slices.Contains(lista, Medida)
	for _, a := range Orden {
		if !slices.Contains(lista, a) || medida && (a == Largo || a == Ancho) {
			continue
		}
		out = append(out, a)
	}
	return out
}

// Valores es lo que tiene cargado una variante.
type Valores struct {
	LargoMm, AnchoMm                      *int32
	EspesorMm                             *float64
	Material, Color, Terminacion, Calidad string
	Libre                                 string
}

func positivo32(n *int32) bool { return n != nil && *n > 0 }

// unidadesDePlano son las que se miden en plano, largo por ancho.
func unidadesDePlano(unidad string) bool {
	return unidad == "placa" || unidad == "metro_cuadrado" || unidad == "rollo"
}

// Deducir son los atributos de un producto que no los eligió todavía (lo
// cargado antes de la 00490, o desde el Excel o ISIS): los que tiene
// cargados alguna de sus variantes. Lo que se mide en plano usa la medida;
// el resto, el largo y el ancho sueltos.
func Deducir(unidad string, vs []Valores) []string {
	var hayLargo, hayAncho bool
	hay := map[string]bool{}
	for _, v := range vs {
		hayLargo = hayLargo || positivo32(v.LargoMm)
		hayAncho = hayAncho || positivo32(v.AnchoMm)
		hay[Espesor] = hay[Espesor] || v.EspesorMm != nil && *v.EspesorMm > 0
		hay[Material] = hay[Material] || strings.TrimSpace(v.Material) != ""
		hay[Color] = hay[Color] || strings.TrimSpace(v.Color) != ""
		hay[Terminacion] = hay[Terminacion] || strings.TrimSpace(v.Terminacion) != ""
		hay[Calidad] = hay[Calidad] || strings.TrimSpace(v.Calidad) != ""
		hay[Libre] = hay[Libre] || strings.TrimSpace(v.Libre) != ""
	}
	if hayLargo && hayAncho && unidadesDePlano(unidad) {
		hay[Medida] = true
	} else {
		hay[Largo], hay[Ancho] = hayLargo, hayAncho
	}
	out := []string{}
	for _, a := range Orden {
		if hay[a] {
			out = append(out, a)
		}
	}
	return out
}

// Numero es un número como se escribe en la etiqueta: «12,5», «2600».
func Numero(n float64) string {
	n = math.Round(n*1000) / 1000
	return strings.Replace(strconv.FormatFloat(n, 'f', -1, 64), ".", ",", 1)
}

// Metros como se dicen en el corralón: «3,05», «2,40», «18».
func Metros(n float64) string {
	n = math.Round(n*1000) / 1000
	switch {
	case n == math.Trunc(n):
		return strconv.FormatFloat(n, 'f', 0, 64)
	case math.Round(n*100)/100 == n:
		return strings.Replace(strconv.FormatFloat(n, 'f', 2, 64), ".", ",", 1)
	}
	return Numero(n)
}

// Valor es cómo se escribe un atributo de la variante, o "" si no lo tiene.
func Valor(clave string, v Valores) string {
	switch clave {
	case Medida:
		switch l, a := v.LargoMm, v.AnchoMm; {
		case positivo32(l) && positivo32(a):
			if *l >= 5000 {
				return Metros(float64(*l)/1000) + " x " + Metros(float64(*a)/1000) + " m"
			}
			return strconv.Itoa(int(*l)) + " x " + strconv.Itoa(int(*a)) + " mm"
		case positivo32(l):
			return strconv.Itoa(int(*l)) + " mm"
		case positivo32(a):
			return strconv.Itoa(int(*a)) + " mm"
		}
	case Largo:
		if positivo32(v.LargoMm) {
			l := *v.LargoMm
			switch {
			case l >= 1000:
				return Metros(float64(l)/1000) + " m"
			case l%10 == 0:
				return strconv.Itoa(int(l/10)) + " cm"
			}
			return strconv.Itoa(int(l)) + " mm"
		}
	case Ancho:
		if positivo32(v.AnchoMm) {
			return strconv.Itoa(int(*v.AnchoMm)) + " mm"
		}
	case Espesor:
		if v.EspesorMm != nil && *v.EspesorMm > 0 {
			return Numero(*v.EspesorMm) + " mm"
		}
	case Material:
		return strings.TrimSpace(v.Material)
	case Color:
		return strings.TrimSpace(v.Color)
	case Terminacion:
		return strings.TrimSpace(v.Terminacion)
	case Calidad:
		return strings.TrimSpace(v.Calidad)
	case Libre:
		return strings.TrimSpace(v.Libre)
	}
	return ""
}

// Etiqueta es cómo se muestra la variante si nadie le escribió otra cosa:
// los valores de sus atributos, separados por « · ».
func Etiqueta(lista []string, v Valores) string {
	var partes []string
	for _, a := range Normalizar(lista) {
		if t := Valor(a, v); t != "" {
			partes = append(partes, t)
		}
	}
	return strings.Join(partes, " · ")
}

// Buscable es todo lo que distingue a la variante, para que la búsqueda la
// encuentre por cualquier atributo («melamina 18 blanca»), aunque la
// etiqueta sea otra cosa («Tira de 3,05 m»).
func Buscable(v Valores) string {
	var partes []string
	for _, a := range []string{Espesor, Material, Color, Terminacion, Calidad, Libre} {
		if t := Valor(a, v); t != "" {
			partes = append(partes, t)
		}
	}
	return strings.Join(partes, " ")
}
