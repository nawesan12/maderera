package pagos

import "testing"

func TestMotivoParaElCliente(t *testing.T) {
	s := func(v string) *string { return &v }
	casos := []struct {
		entra *string
		sale  *string
	}{
		{nil, nil},
		{s("cc_rejected_insufficient_amount"), s("la tarjeta no tiene saldo suficiente")},
		{s("cc_rejected_algo_nuevo"), nil},
		{s("El proveedor informó $100.00 y el cobro es de $90.00."), s("El proveedor informó $100.00 y el cobro es de $90.00.")},
	}
	for _, c := range casos {
		got := MotivoParaElCliente(c.entra)
		if (got == nil) != (c.sale == nil) || got != nil && *got != *c.sale {
			t.Fatalf("%v: %v", c.entra, got)
		}
	}
}
