package mostrador

import "testing"

// E-02: el nombre del galpón se cambia por el del catálogo; lo demás queda.
func TestConNombresDelCatalogo(t *testing.T) {
	casos := map[string]string{
		"fibrofácil 18":      "mdf 18",
		"Multilaminado 18mm": "fenolico 18mm",
		"terciados":          "fenolico",
		"placa de durlock":   "placa de yeso",
		"tirante eucalipto":  "tirante saligna",
		"chapa sinusoidal":   "chapa acanalada",
		"melamina blanca 18": "",
		"pino":               "",
	}
	for entrada, quiere := range casos {
		if got := ConNombresDelCatalogo(entrada); got != quiere {
			t.Errorf("%q: quería %q, dio %q", entrada, quiere, got)
		}
	}
}
