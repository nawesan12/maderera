package mostrador

import "regexp"

// El retazo en el mostrador (casos de la cuarta tanda, 76): la etiqueta del
// retazo lleva «R12»; el buscador lo reconoce y abre la carga a mano con
// «Retazo R-12 · 600 × 400 mm · …», y el precio lo pone quien vende. Ese
// texto es lo que la venta lee para sacarlo de la lista: así anda igual con
// la venta encolada sin conexión.

var retazoEnLinea = regexp.MustCompile(`^Retazo R-(\d{1,9})\b`)

// NumeroDeRetazoEnLinea es el número del retazo de un renglón a mano que
// empieza con «Retazo R-12», o cero.
func NumeroDeRetazoEnLinea(variante *string, descripcion string) int32 {
	if variante != nil {
		return 0
	}
	m := retazoEnLinea.FindStringSubmatch(descripcion)
	if m == nil {
		return 0
	}
	n := int32(0)
	for _, c := range m[1] {
		n = n*10 + int32(c-'0')
	}
	return n
}
