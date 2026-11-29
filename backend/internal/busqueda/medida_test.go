package busqueda

import (
	"regexp"
	"testing"
)

func TestMedidaPorPor(t *testing.T) {
	re, ok := MedidaPorPor("2X4")
	if !ok {
		t.Fatal("2x4 es una medida")
	}
	// La misma expresión, en la sintaxis de Go (\W y clases son iguales).
	r := regexp.MustCompile("(?i)" + re)
	for texto, quiere := range map[string]bool{
		`2" x 4" x 3.60m`: true,
		`2x4`:             true,
		`Tirante 2 x 4`:   true,
		`1/2" x 4"`:       false,
		`12" x 4"`:        false,
		`2" x 45"`:        false,
		`2" x 4/5"`:       false,
		`1.2" x 4"`:       false,
	} {
		if r.MatchString(texto) != quiere {
			t.Errorf("%q: quería %v", texto, quiere)
		}
	}
	if _, ok := MedidaPorPor("pino"); ok {
		t.Error("pino no es una medida")
	}
}

func TestMedida(t *testing.T) {
	casos := []struct {
		termino, texto string
		encuentra      bool
	}{
		{"18mm", "Tablero Pino 18 mm", true},
		{"18mm", "MDF 18mm", true},
		{"18mm", "MDF 1830 x 2600 - 3 mm", false},
		{"18", "MDF 18 mm", true},
		{"18", "MDF 1830 x 2600 - 3 mm", false},
		{"2.40m", "Zócalo 7cm x 2,40m", true},
		{"7cm", "Zócalo 7 cm x 2,40m", true},
		{"2x4", `Tirante 2" x 4"`, true},
	}
	for _, c := range casos {
		re, ok := Medida(c.termino)
		if !ok {
			t.Fatalf("%q no es una medida", c.termino)
		}
		if got := regexp.MustCompile("(?i)" + re).MatchString(c.texto); got != c.encuentra {
			t.Errorf("%q en %q: %v", c.termino, c.texto, got)
		}
	}
	if _, ok := Medida("392"); ok {
		t.Error("un código de tres cifras se busca como texto")
	}
}
