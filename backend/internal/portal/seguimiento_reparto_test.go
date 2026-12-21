package portal

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

// Con envío y ya en un viaje, el seguimiento dice el día del reparto (casos
// del cliente web, 11); entregado, ya no.
func TestSeguimientoDiceElDiaDelReparto(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	var token, pedido string
	if err := e.pool.QueryRow(ctx, `insert into orders (numero, contacto_nombre, total, subtotal, medio_pago, estado, estado_pago,
		tipo_entrega, direccion_entrega, public_token) values ('PED-2001', 'Lucía', 1000, 1000, 'transferencia', 'preparando', 'pagado',
		'envio', 'Rivadavia 1234', gen_random_uuid()) returning public_token::text, id`).Scan(&token, &pedido); err != nil {
		t.Fatal(err)
	}
	leer := func() Seguimiento {
		t.Helper()
		codigo, cuerpo := pedir(t, http.DefaultClient, "GET", e.srv.URL+"/api/v1/pedidos/PED-2001/seguimiento?t="+token, nil)
		if codigo != 200 {
			t.Fatalf("%d %s", codigo, cuerpo)
		}
		var s Seguimiento
		if err := json.Unmarshal([]byte(cuerpo), &s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	if s := leer(); s.RepartoEl != nil {
		t.Errorf("sin viaje: %v", *s.RepartoEl)
	}
	var viaje string
	if err := e.pool.QueryRow(ctx, `insert into viajes_de_reparto (fecha) values ('2026-12-22') returning id`).Scan(&viaje); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `insert into paradas_de_reparto (viaje_id, order_id, orden) values ($1, $2, 1)`, viaje, pedido); err != nil {
		t.Fatal(err)
	}
	if s := leer(); s.RepartoEl == nil || *s.RepartoEl != "2026-12-22" {
		t.Errorf("con viaje: %+v", s.RepartoEl)
	}
	if _, err := e.pool.Exec(ctx, `update orders set estado = 'entregado' where id = $1`, pedido); err != nil {
		t.Fatal(err)
	}
	if s := leer(); s.RepartoEl != nil {
		t.Errorf("entregado: %v", *s.RepartoEl)
	}
}
