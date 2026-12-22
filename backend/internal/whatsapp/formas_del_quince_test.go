package whatsapp

import (
	"slices"
	"testing"
)

// Primera prueba con el número de Meta (22/12/2026): el destinatario
// autorizado era «54 223 15-632-7551» y el bot respondía a «5492236327551».
func TestFormasDelQuince(t *testing.T) {
	got := formasDelQuince("5492236327551")
	if len(got) != 3 || got[0] != "54223156327551" {
		t.Fatalf("Mar del Plata: %q", got)
	}
	if !slices.Contains(formasDelQuince("5491145678901"), "54111545678901") {
		t.Errorf("Buenos Aires (11): %q", formasDelQuince("5491145678901"))
	}
	if !slices.Contains(formasDelQuince("5492266123456"), "542266151234"+"56") {
		t.Errorf("característica de 4: %q", formasDelQuince("5492266123456"))
	}
	for _, otro := range []string{"14155552671", "542236327551", "549223632755"} {
		if f := formasDelQuince(otro); f != nil {
			t.Errorf("%q no es un celular argentino con 9: %q", otro, f)
		}
	}
}
