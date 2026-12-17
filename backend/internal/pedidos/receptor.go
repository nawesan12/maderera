package pedidos

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// A quién propone el remito en «Quién retira» (17/12/2026).
//
// Proponía el contacto del pedido, y el presupuesto armado en el panel pone
// la razón social como contacto: el remito de un retiro salía «Quién retira:
// RF Construcciones SRL», con el DNI de una empresa. Retira una persona, y
// el DNI se le pide a una persona. Se propone el contacto si es una persona;
// si no, el nombre de la ficha si lo es; si ninguno, nada, y el campo vacío
// lo pide.

// sufijoSocietario: lo que termina el nombre de una sociedad («SRL»,
// «S.A.», «SAS», «SACIF», «Ltda.»…) o lo empieza («Cooperativa», «Asociación»).
var sufijoSocietario = regexp.MustCompile(`(?i)(?:^|[\s,.])(?:s\.?\s?r\.?\s?l|s\.?\s?a\.?\s?s|s\.?\s?a(?:\.?\s?[cicfiam]{1,4})?|s\.?\s?h|s\.?\s?c\.?\s?s|ltda|inc|llc)\.?$`)
var empiezaComoSociedad = regexp.MustCompile(`(?i)^(?:cooperativa|asociaci[oó]n|fundaci[oó]n|consorcio|club|municipalidad|sociedad)\b`)

// comparable deja un nombre sin tildes, sin mayúsculas, sin puntos y con
// los espacios juntos: «RF Construcciones S.R.L.» y «rf construcciones srl»
// son el mismo.
func comparable(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		switch {
		case unicode.Is(unicode.Mn, r), r == '.', r == ',':
		case unicode.IsSpace(r):
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// EsSociedad dice si un nombre es el de una empresa y no el de una persona:
// tiene la forma societaria, o es la razón social de la ficha.
func EsSociedad(nombre string, razonSocial *string) bool {
	n := strings.TrimSpace(nombre)
	if sufijoSocietario.MatchString(n) || empiezaComoSociedad.MatchString(n) {
		return true
	}
	return razonSocial != nil && strings.TrimSpace(*razonSocial) != "" && comparable(n) == comparable(*razonSocial)
}

// ReceptorSugerido es el nombre que se propone para «Quién retira»: el
// contacto del pedido si es una persona, si no el nombre de la ficha si lo
// es, y si no "" (el campo queda vacío y se pide).
func ReceptorSugerido(contacto string, nombreFicha, razonSocial *string) string {
	for _, c := range []*string{&contacto, nombreFicha} {
		if c == nil {
			continue
		}
		if n := strings.Join(strings.Fields(*c), " "); n != "" && !EsSociedad(n, razonSocial) {
			return n
		}
	}
	return ""
}
