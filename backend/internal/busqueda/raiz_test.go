package busqueda

import "testing"

func TestRaiz(t *testing.T) {
	for entra, sale := range map[string]string{
		"blanca": "blanc", "blancos": "blanc", "Blanco": "Blanc", "melamina": "melamin", "negras": "negr",
		"pino": "pino", "laca": "laca", "roble": "roble", "18": "18", "mdf18": "mdf18", "gris": "gris", "placas": "plac",
	} {
		if got := Raiz(entra); got != sale {
			t.Errorf("Raiz(%q) = %q, quería %q", entra, got, sale)
		}
	}
}
