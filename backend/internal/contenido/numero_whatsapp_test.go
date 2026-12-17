package contenido

import "testing"

// El número de los botones de WhatsApp queda con el 9 de celular, como lo
// escriba la dueña (panel sin objeciones, 17/12/2026).
func TestNumeroDeWhatsAppConElNueve(t *testing.T) {
	casos := map[string]string{
		"223 590-3118":       "5492235903118",
		"0223 15-590-3118":   "5492235903118",
		"+54 9 223 590-3118": "5492235903118",
		"54 223 590-3118":    "5492235903118",
		"5492235903118":      "5492235903118",
		"11 4555-1234":       "5491145551234",
		"+598 99 123 456 7":  "598991234567",
		"":                   "",
	}
	for entrada, quiere := range casos {
		if got, ok := NumeroDeWhatsApp(entrada); !ok || got != quiere {
			t.Errorf("%q → %q %v, quería %q", entrada, got, ok, quiere)
		}
	}
	for _, mal := range []string{"abc", "123", "590-3118x"} {
		if _, ok := NumeroDeWhatsApp(mal); ok {
			t.Errorf("%q pasó", mal)
		}
	}
}
