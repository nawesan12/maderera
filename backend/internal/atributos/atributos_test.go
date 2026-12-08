package atributos

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

type valoresJSON struct {
	LargoMm, AnchoMm                             *int32
	EspesorMm                                    *float64
	Material, Color, Terminacion, Calidad, Libre string
}

func (v valoresJSON) valores() Valores {
	return Valores{LargoMm: v.LargoMm, AnchoMm: v.AnchoMm, EspesorMm: v.EspesorMm, Material: v.Material,
		Color: v.Color, Terminacion: v.Terminacion, Calidad: v.Calidad, Libre: v.Libre}
}

// Los casos son los mismos de tests/atributos.test.ts: la pantalla y Go
// arman la misma etiqueta.
func TestCasosCompartidos(t *testing.T) {
	b, err := os.ReadFile("../../testdata/atributos/casos.json")
	if err != nil {
		t.Fatal(err)
	}
	var casos struct {
		Etiquetas []struct {
			Atributos []string
			V         valoresJSON
			Etiqueta  string
		}
		Deducir []struct {
			Unidad    string
			Vs        []valoresJSON
			Atributos []string
		}
	}
	if err := json.Unmarshal(b, &casos); err != nil {
		t.Fatal(err)
	}
	for _, c := range casos.Etiquetas {
		if got := Etiqueta(c.Atributos, c.V.valores()); got != c.Etiqueta {
			t.Errorf("Etiqueta(%v, %+v) = %q, quería %q", c.Atributos, c.V, got, c.Etiqueta)
		}
	}
	for _, c := range casos.Deducir {
		var vs []Valores
		for _, v := range c.Vs {
			vs = append(vs, v.valores())
		}
		if got := Deducir(c.Unidad, vs); !slices.Equal(got, c.Atributos) {
			t.Errorf("Deducir(%s) = %v, quería %v", c.Unidad, got, c.Atributos)
		}
	}
}

func TestNormalizar(t *testing.T) {
	if got := Normalizar([]string{"color", "medida", "largo", "color", "x"}); !slices.Equal(got, []string{"medida", "color"}) {
		t.Errorf("Normalizar = %v", got)
	}
	if got := Nombre(Libre, " Presentación "); got != "Presentación" {
		t.Errorf("Nombre libre = %q", got)
	}
	if got := Nombre(Libre, ""); got != "Otro" {
		t.Errorf("Nombre libre vacío = %q", got)
	}
}
