package mostrador

import "testing"

func TestNumeroDeRetazoEnLinea(t *testing.T) {
	v := "variante"
	casos := []struct {
		variante *string
		texto    string
		n        int32
	}{
		{nil, "Retazo R-12 · 600 × 400 mm · Melamina", 12},
		{nil, "Retazo R-7", 7},
		{&v, "Retazo R-12 · 600 × 400 mm", 0},
		{nil, "Flete Retazo R-12", 0},
		{nil, "Retazo R-12a", 0},
		{nil, "retazo r-12", 0},
	}
	for _, c := range casos {
		if n := NumeroDeRetazoEnLinea(c.variante, c.texto); n != c.n {
			t.Errorf("%q: %d", c.texto, n)
		}
	}
}
