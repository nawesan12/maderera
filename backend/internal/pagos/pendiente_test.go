package pagos

import (
	"net/http"
	"testing"
)

// Caso 33: el pago queda pendiente (efectivo en un punto de pago) y se
// acredita horas después; el aviso repetido no cobra dos veces.
func TestPendienteQueSeAcreditaTarde(t *testing.T) {
	e := armar(t, false)
	pedidoID, token := e.pedido(t, "PED-1005")
	anon := &http.Client{}
	_, b := pedir(t, anon, "POST", e.srv.URL+"/api/v1/pagos/pedido", map[string]any{"numero": "PED-1005", "token": token})
	abierto := leer[CobroAbierto](t, b)

	if c, b := pedir(t, anon, "POST", e.srv.URL+"/api/v1/pagos/demo/"+abierto.PagoID, map[string]any{"decision": "pendiente"}); c != 200 {
		t.Fatalf("%d %s", c, b)
	}
	if est := e.texto(t, `select estado::text from payments where id = $1`, abierto.PagoID); est != "pendiente" {
		t.Fatalf("pago %s", est)
	}
	if est := e.texto(t, `select estado_pago::text from orders where id = $1`, pedidoID); est == "pagado" {
		t.Fatal("pendiente no es pagado")
	}
	// El cobro pendiente se sigue pudiendo cerrar: llega el aprobado, dos veces.
	for i := 0; i < 2; i++ {
		if c, b := pedir(t, anon, "POST", e.srv.URL+"/api/v1/pagos/demo/"+abierto.PagoID, map[string]any{"decision": "aprobar"}); c != 200 {
			t.Fatalf("%d %s", c, b)
		}
	}
	if est := e.texto(t, `select estado_pago::text from orders where id = $1`, pedidoID); est != "pagado" {
		t.Fatal(est)
	}
	if n := e.numero(t, `select count(*) from payments where order_id = $1 and estado = 'aprobado'`, pedidoID); n != 1 {
		t.Fatalf("%v cobros aprobados", n)
	}
}
