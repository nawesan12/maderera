package busqueda

import "unicode"

// Raiz es la palabra sin la terminación de género y número: «blanca»,
// «blancos» y «blanco» buscan «blanc», así «melamina 18 blanca» encuentra la
// variante de color Blanco (la clienta, 8/12/2026). Solo en palabras de
// cinco letras o más: «pino» o «laca» se buscan como están. La misma regla
// está en lib/mostrador/offline/busqueda-local.ts.
func Raiz(t string) string {
	r := []rune(t)
	if len(r) < 5 {
		return t
	}
	for _, c := range r {
		if !unicode.IsLetter(c) {
			return t
		}
	}
	n := len(r)
	vocal := func(c rune) bool { return c == 'a' || c == 'o' || c == 'A' || c == 'O' }
	if n > 5 && (r[n-1] == 's' || r[n-1] == 'S') && vocal(r[n-2]) {
		return string(r[:n-2])
	}
	if vocal(r[n-1]) {
		return string(r[:n-1])
	}
	return t
}
