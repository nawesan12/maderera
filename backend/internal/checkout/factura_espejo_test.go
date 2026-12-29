package checkout

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"mjbj/internal/fiscal"
)

// La pantalla (lib/checkout/factura.ts) repite las provincias, las
// condiciones y los mensajes de Go para marcar el campo antes del viaje. Si
// uno cambia y el otro no, la pantalla deja pasar lo que Go rechaza (o al
// revés): esto los compara.
func TestFacturaElFrenteDiceLoMismo(t *testing.T) {
	crudo, err := os.ReadFile("../../../lib/checkout/factura.ts")
	if err != nil {
		t.Fatal(err)
	}
	ts := string(crudo)
	bloque := func(nombre string) []string {
		t.Helper()
		m := regexp.MustCompile(`(?s)export const ` + nombre + ` = \[(.*?)\]`).FindStringSubmatch(ts)
		if m == nil {
			t.Fatalf("no encontré %s en factura.ts", nombre)
		}
		var out []string
		for _, x := range regexp.MustCompile(`"([^"]+)"`).FindAllStringSubmatch(m[1], -1) {
			out = append(out, x[1])
		}
		return out
	}
	if got := bloque("PROVINCIAS"); strings.Join(got, "|") != strings.Join(fiscal.Provincias, "|") {
		t.Fatalf("provincias:\nts %v\ngo %v", got, fiscal.Provincias)
	}
	if got := bloque("CONDICIONES_CON_CUIT"); strings.Join(got, "|") != strings.Join(fiscal.CondicionesConCuit, "|") {
		t.Fatalf("condiciones: ts %v, go %v", got, fiscal.CondicionesConCuit)
	}
	for _, m := range []string{MsjFacturaCuit, MsjFacturaCuitLargo, MsjFacturaCuitMal, MsjFacturaConDni, MsjFacturaRazon,
		MsjFacturaCondicion, MsjFacturaCalle, MsjFacturaLocalidad, MsjFacturaProvincia, MsjFacturaCodigo, MsjFacturaCorreo} {
		if !strings.Contains(ts, `"`+m+`"`) {
			t.Fatalf("factura.ts no tiene el mensaje de Go %q", m)
		}
	}
}
