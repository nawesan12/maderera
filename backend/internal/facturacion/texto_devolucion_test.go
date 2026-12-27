package facturacion

import (
	"testing"

	"mjbj/internal/formato"
)

// Jornada del vendedor, 8: el aviso decía solo «Devolución registrada.».
func TestTextoDeLaDevolucion(t *testing.T) {
	plata := formato.Importe(1640)
	casos := []struct{ destino, nota, quiero string }{
		{DevolverPorCaja, "Nota de crédito B 0003-00000012", "Devolución registrada: " + plata + " en efectivo de la caja, con la Nota de crédito B 0003-00000012."},
		{DevolverPorCuenta, "", "Devolución registrada: " + plata + " a la cuenta corriente."},
		{DevolverLaDeuda, "", "Devolución registrada: " + plata + " descontados de lo que falta cobrar."},
		{DevolverAFavor, "", "Devolución registrada: " + plata + " como saldo a favor en su cuenta."},
		{"", "", "Devolución registrada: " + plata + "."},
	}
	for _, c := range casos {
		if got := TextoDeLaDevolucion(1640, ComoVuelveLaPlata(c.destino), c.nota); got != c.quiero {
			t.Errorf("%q: %q, quería %q", c.destino, got, c.quiero)
		}
	}
}
