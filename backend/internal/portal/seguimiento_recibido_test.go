package portal

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

// Recorrido del reparto (29/12/2026): un envío partido decía «Listo» con
// las 6 placas a quien acababa de firmar 4. Cada renglón dice lo que ya se
// llevó con un remito entregado; lo preparado o anulado no cuenta.
func TestSeguimientoDiceLoRecibido(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	var token, pedido, renglon string
	if err := e.pool.QueryRow(ctx, `insert into orders (numero, contacto_nombre, total, subtotal, medio_pago, estado, estado_pago,
		tipo_entrega, direccion_entrega, public_token) values ('PED-2101', 'Jorge', 1000, 1000, 'efectivo', 'listo', 'pagado',
		'envio', 'Colón 3850', gen_random_uuid()) returning public_token::text, id`).Scan(&token, &pedido); err != nil {
		t.Fatal(err)
	}
	if err := e.pool.QueryRow(ctx, `insert into order_items (order_id, descripcion, unidad, cantidad, precio_unitario, subtotal, orden)
		values ($1, 'MDF 18 mm', 'placa', 6, 100, 600, 1) returning id`, pedido).Scan(&renglon); err != nil {
		t.Fatal(err)
	}
	for _, r := range []struct{ numero, estado, cantidad string }{{"REM-0101", "entregada", "4"}, {"REM-0102", "anulada", "2"}, {"REM-0103", "preparada", "1"}} {
		var remito string
		if err := e.pool.QueryRow(ctx, `insert into deliveries (numero, order_id, tipo, estado) values ($1, $2, 'envio', $3) returning id`,
			r.numero, pedido, r.estado).Scan(&remito); err != nil {
			t.Fatal(err)
		}
		if _, err := e.pool.Exec(ctx, `insert into delivery_items (delivery_id, order_item_id, cantidad) values ($1, $2, $3)`, remito, renglon, r.cantidad); err != nil {
			t.Fatal(err)
		}
	}
	codigo, cuerpo := pedir(t, http.DefaultClient, "GET", e.srv.URL+"/api/v1/pedidos/PED-2101/seguimiento?t="+token, nil)
	if codigo != 200 {
		t.Fatalf("%d %s", codigo, cuerpo)
	}
	var s Seguimiento
	if err := json.Unmarshal([]byte(cuerpo), &s); err != nil {
		t.Fatal(err)
	}
	if len(s.Items) != 1 || s.Items[0].Recibido != "4.00" {
		t.Fatalf("lo recibido: %+v", s.Items)
	}
}
