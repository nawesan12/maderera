package busqueda

import (
	"regexp"
	"strings"
)

// reMedidaPorPor es una medida escrita de corrido: «2x4», «1x6».
var reMedidaPorPor = regexp.MustCompile(`^(\d{1,4})x(\d{1,4})$`)

// MedidaPorPor dice si el término es una medida escrita de corrido y
// devuelve la expresión de Postgres (para `~*`) que la encuentra escrita
// como se carga: «2" x 4"», «2x4». Ni antes ni después puede haber otra
// cifra o una barra: «2x4» no es el machimbre de 1/2" x 4" (mes 23: lo
// ponía primero en el presupuesto y en el bot).
func MedidaPorPor(termino string) (string, bool) {
	g := reMedidaPorPor.FindStringSubmatch(strings.ToLower(termino))
	if g == nil {
		return "", false
	}
	return `(^|[^0-9/.,])` + g[1] + `\W{0,3}x\W{0,3}` + g[2] + `([^0-9/.,]|$)`, true
}

// reConUnidad es un número pegado a su unidad: «18mm», «3m», «7cm».
var reConUnidad = regexp.MustCompile(`^(\d{1,4}(?:[.,]\d{1,2})?)(mm|cm|m)$`)

// reDosCifras es un número de una o dos cifras: un espesor («18»), no un
// código ni un largo.
var reDosCifras = regexp.MustCompile(`^\d{1,2}$`)

// Medida es MedidaPorPor más las dos formas en que se busca un espesor
// (manual, 28/11/2026): «18mm» encuentra «18 mm» y al revés, y «18» solo
// encuentra el 18 entero, no la placa de 1830 x 2600 de 3 mm. Devuelve la
// expresión para `~*`, o false si el término se busca como texto.
func Medida(termino string) (string, bool) {
	if re, ok := MedidaPorPor(termino); ok {
		return re, true
	}
	t := strings.ToLower(termino)
	if g := reConUnidad.FindStringSubmatch(t); g != nil {
		numero := strings.NewReplacer(".", "[.,]", ",", "[.,]").Replace(g[1])
		return `(^|[^0-9.,])` + numero + `\s*` + g[2] + `([^a-z]|$)`, true
	}
	if reDosCifras.MatchString(t) {
		return `(^|[^0-9.,])` + t + `([^0-9]|$)`, true
	}
	return "", false
}
