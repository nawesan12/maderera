package avisos

import (
	"strings"
	"testing"
)

// Revisión del 29/12, punto 6: el correo del recibo que dejó algo a favor
// dice cuánto se aplicó al pedido y cuánto quedó a favor. Sin nada a favor,
// el de siempre (el golden de ReciboEmitido no cambia).
func TestElCorreoDelReciboDiceLoAplicadoYLoAFavor(t *testing.T) {
	saldo := -50000.0
	c := ReciboConLoDeMas("https://mjbj.test", "Juan", "REC-0001", 150000, "Cheque", &saldo, "PED-1", 50000)
	for _, quiere := range []string{"Aplicado a PED-1", "Quedó a tu favor"} {
		if !strings.Contains(c.Texto, quiere) || !strings.Contains(c.HTML, quiere) {
			t.Errorf("falta %q:\n%s", quiere, c.Texto)
		}
	}
	sin := ReciboEmitido("https://mjbj.test", "Juan", "REC-0001", 150000, "Cheque", &saldo)
	if strings.Contains(sin.Texto, "Aplicado a") || strings.Contains(sin.Texto, "Quedó a tu favor") {
		t.Errorf("sin nada a favor dice lo aplicado:\n%s", sin.Texto)
	}
}
