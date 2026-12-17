package pedidos

import (
	"testing"

	"mjbj/internal/sqlc"
)

// Coherencia del 17/12/2026: la tienda guarda los renglones con el
// descuento por medio de pago adentro y el subtotal de lista en el pedido,
// como el mostrador. La devolución sin factura devuelve lo pagado (el neto
// del renglón) y no vuelve a descontar.
func TestLaDevolucionDeUnPedidoDeLaTiendaDevuelveLoPagado(t *testing.T) {
	e := armar(t)
	ven, ses := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	pedido := e.pedido(t, ses, 3)
	// Como lo guarda checkout.Confirmar: 3 × 84.500 = 253.500 de lista, 10 %
	// por efectivo repartido en el precio (76.050), total 228.150.
	e.exec(t, `insert into payment_discounts (medio, desde_monto, porcentaje, etiqueta, activo) values ('efectivo', 0, 10, '10% por efectivo', true)`)
	e.exec(t, `update order_items set precio_unitario = 76050, subtotal = 228150 where order_id = $1 and variant_id is not null`, pedido)
	e.exec(t, `update orders set origen = 'tienda', medio_pago = 'efectivo', subtotal = 253500, descuento = 25350, total = 228150,
		descuento_motivo = '10% por efectivo' where id = $1`, pedido)
	placa := e.texto(t, `select id::text from order_items where order_id = $1 and variant_id is not null`, pedido)
	datos, err := e.s.DatosDeDevolucion(t.Context(), pedido)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range datos.Renglones {
		if d.OrderItemID == placa && d.Neto != 228150 {
			t.Errorf("neto en el diálogo: %v (el descuento se restó dos veces)", d.Neto)
		}
	}
	u := e.srv.URL + "/api/v1/admin/pedidos/" + pedido + "/devolucion"
	cuerpo := map[string]any{"renglones": []any{map[string]any{"orderItemId": placa, "cantidad": 3}}, "motivo": "Sin abrir", "clave": "tienda-neta"}
	if c, b := pedir(t, ven, "POST", u, cuerpo); c != 200 {
		t.Fatalf("devolver: %d %s", c, b)
	}
	if v := e.texto(t, `select string_agg(importe::text, ' ') from devoluciones where order_id = $1`, pedido); v != "228150.00" {
		t.Errorf("devolvió %q y se pagó 228150.00", v)
	}
}
