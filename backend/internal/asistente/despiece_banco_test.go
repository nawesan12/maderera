package asistente

import (
	"strings"
	"testing"
)

// Las formas del banco de conversaciones del bot (dur-40 a dur-42, dur-67 y
// dur-74, 21/12/2026): la cantidad pegada, la tabla con guion, el canto por
// lados, el material sin basura y las medidas encadenadas.
func TestLeerDespieceComoSeEscribe(t *testing.T) {
	casos := []struct {
		texto, enlace, material string
		espesor                 int
		dudosa                  bool
	}{
		{"80 x 50 x4 en melamina blanca 18", "800x500x4", "melamina blanca", 18, false},
		{"4u 800x500 mdf 18 canto 1 lado", "800x500x4c10", "mdf", 18, false},
		{"4u 800x500 y 2u 1200x450 mdf 18 canto 2 lados", "800x500x4c20_1200x450x2c20", "mdf", 18, false},
		{"melamina blanca 18\n600 x 400 - 2\n350 x 300 - 6\n1200 x 450 - 1\ntodo con canto", "600x400x2c20_350x300x6c20_1200x450x1c20", "melamina blanca", 18, false},
		{"necesito cortar 4 pies al de 80 x 52 x 120 x 45 en melamina blanca de 18 con canto", "", "melamina blanca", 18, true},
	}
	for _, c := range casos {
		d := LeerDespiece(Corregir(Normalizar(c.texto)))
		if d == nil {
			t.Errorf("%q: sin despiece", c.texto)
			continue
		}
		if c.enlace != "" && EnlaceDelDespiece(*d) != "/corte#piezas="+c.enlace+"&material="+strings.ReplaceAll(c.material, " ", "+") {
			t.Errorf("%q: %s", c.texto, EnlaceDelDespiece(*d))
		}
		if d.Material != c.material || d.EspesorMm != c.espesor || d.Dudosa != c.dudosa {
			t.Errorf("%q: material %q, espesor %d, dudosa %v", c.texto, d.Material, d.EspesorMm, d.Dudosa)
		}
	}
}
