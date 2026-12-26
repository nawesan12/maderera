package pagos

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

// El link de Mercado Pago vence con el pedido (la tienda encendida,
// 26/12/2026): sin plazo, un cliente que abría el pago a las 47 h y pagaba a
// las 49 h encontraba el pedido cancelado y la plata quedaba para devolver.
func TestLaPreferenciaVenceConElPedido(t *testing.T) {
	v := time.Date(2027, 1, 5, 14, 30, 0, 0, time.FixedZone("AR", -3*3600))
	c := ArmarPreferencia(SolicitudPreferencia{Referencia: "x", Items: []ItemPreferencia{{Titulo: "a", Cantidad: 1, PrecioUnitario: 10}}, Vence: &v})
	if !c.Expires || c.ExpirationDateTo != "2027-01-05T14:30:00.000-03:00" || c.DateOfExpiration != c.ExpirationDateTo {
		t.Fatalf("plazo: %+v", c)
	}
	sin := ArmarPreferencia(SolicitudPreferencia{Referencia: "x", Items: []ItemPreferencia{{Titulo: "a", Cantidad: 1, PrecioUnitario: 10}}})
	if b, _ := jsonDe(sin); strings.Contains(string(b), "expir") {
		t.Fatalf("sin plazo no manda campos de vencimiento: %s", b)
	}
}

// Un pedido vencido o cancelado no abre un cobro nuevo.
func TestElPedidoCanceladoNoSePaga(t *testing.T) {
	e := armar(t, false)
	pedidoID, token := e.pedido(t, "PED-1006")
	if _, err := e.pool.Exec(context.Background(), `update orders set estado = 'cancelado', vencido_at = now() where id = $1`, pedidoID); err != nil {
		t.Fatal(err)
	}
	c, b := pedir(t, &http.Client{}, "POST", e.srv.URL+"/api/v1/pagos/pedido", map[string]any{"numero": "PED-1006", "token": token})
	if c != 422 || !strings.Contains(b, "ya no está vigente") {
		t.Fatalf("%d %s", c, b)
	}
}
