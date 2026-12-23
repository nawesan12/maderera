package avisos

import "testing"

// El asunto de /admin/avisos lleva el número de lo que se avisa: «Recibimos
// tu pedido» igual para todos los pedidos hacía que Gmail los juntara en una
// sola conversación.
func TestElAsuntoConfiguradoLlevaElNumero(t *testing.T) {
	casos := []struct{ asunto, ref, quiere string }{
		{"Recibimos tu pedido", "PED-1207", "Recibimos tu pedido · PED-1207"},
		{"Tu comprobante", "Factura B 0003-00001234", "Tu comprobante · Factura B 0003-00001234"},
		{"Tu pedido PED-1207 está listo", "PED-1207", "Tu pedido PED-1207 está listo"},
		{"Tu link para entrar", "", "Tu link para entrar"},
	}
	for _, c := range casos {
		if got := AsuntoConReferencia(c.asunto, c.ref); got != c.quiere {
			t.Errorf("%q + %q: %q, quería %q", c.asunto, c.ref, got, c.quiere)
		}
	}
}
