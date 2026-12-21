package mostrador

import (
	"strings"

	"mjbj/internal/busqueda"
	"mjbj/internal/ventas"
)

// NombresDelGalpon son los nombres que les dicen los carpinteros (objeciones
// de los empleados, E-02): «fibrofácil 18», «multilaminado», «durlock». En el
// catálogo están como MDF, Fenólico y Placa de Yeso, y el mostrador no
// encontraba nada. La clave es la raíz de la palabra (sin tildes ni
// terminación, busqueda.Raiz) y el valor, la palabra del catálogo.
//
// Es la misma tabla que NOMBRES_DEL_GALPON de
// lib/mostrador/nombres-del-galpon.ts, que busca en la copia local del
// navegador: si se agrega una, va en los dos.
var NombresDelGalpon = map[string]string{
	"fibrofacil":   "mdf",
	"fibroplus":    "mdf",
	"fibr":         "mdf",
	"multilaminad": "fenolico",
	"multilamin":   "fenolico",
	"terciad":      "fenolico",
	"compensad":    "fenolico",
	"plywood":      "fenolico",
	"durlock":      "yeso",
	"drywall":      "yeso",
	"machiembr":    "machimbre",
	"eucalipt":     "saligna",
	"sinusoidal":   "acanalada",
	"tapacant":     "canto",
}

// ConNombresDelCatalogo es lo escrito con los nombres del galpón cambiados
// por los del catálogo, o "" si ninguna palabra es del galpón. Se busca así
// solo cuando lo escrito no trae nada: un producto que se llame «Terciado»
// se sigue encontrando por su nombre.
func ConNombresDelCatalogo(texto string) string {
	palabras := strings.Fields(ventas.Normalizar(texto))
	cambio := false
	for i, p := range palabras {
		if otra, ok := NombresDelGalpon[busqueda.Raiz(p)]; ok {
			palabras[i] = otra
			cambio = true
		}
	}
	if !cambio {
		return ""
	}
	return strings.Join(palabras, " ")
}
