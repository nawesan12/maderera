package pdf

import "testing"

// La columna «Comprobante» del resumen lleva la nota de crédito de la
// devolución a la cuenta: el número entra entero (con 38 mm se cortaba en
// «Nota de crédito A 0015-0000…»; recorrido del contador, 2/1/2027).
func TestLaNotaEntraEnLaColumnaComprobante(t *testing.T) {
	for _, c := range []string{"Nota de crédito A 0015-00000001", "Nota de débito B 0003-00012345"} {
		if got := resumenRecortar(c, Mm(46)-4); got != c {
			t.Errorf("se corta: %q", got)
		}
	}
}
