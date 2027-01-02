package facturacion

import (
	"context"
	"testing"

	"mjbj/internal/sqlc"
)

// La factura sin CAE de una venta anulada no suma en el encabezado de
// Facturación ni en el resumen: son ventas que no existen (M2S2-034).
func TestLaFacturaSinCAEDeUnaVentaAnuladaNoSuma(t *testing.T) {
	e := armar(t, false)
	admin := e.staff(t, "a@mjbj.test", sqlc.StaffRoleAdmin)
	var pedido string
	e.uno(t, `INSERT INTO orders (numero, contacto_nombre, origen, subtotal, total, estado, estado_pago, medio_pago)
		VALUES ('PED-1043', 'Ana', 'mostrador', 188000, 188000, 'entregado', 'pendiente', 'efectivo') RETURNING id`, &pedido)
	e.exec(t, `INSERT INTO order_items (order_id, descripcion, unidad, cantidad, precio_unitario, subtotal) VALUES ($1, 'Placa', 'unidad', 1, 188000, 188000)`, pedido)
	if st, b := pedir(t, admin, "POST", e.srv.URL+"/api/v1/admin/facturacion/pedidos/"+pedido+"/facturar", nil); st != 200 {
		t.Fatalf("facturar: %d %s", st, b)
	}
	if st, b := pedir(t, admin, "POST", e.srv.URL+"/api/v1/admin/facturacion/comprobantes", manual(consumidor(), [4]string{"Flete", "1", "9000", "21"})); st != 200 {
		t.Fatalf("manual: %d %s", st, b)
	}
	e.exec(t, `UPDATE orders SET estado = 'cancelado' WHERE id = $1`, pedido)
	_, b := pedir(t, admin, "GET", e.srv.URL+"/api/v1/admin/facturacion/comprobantes/pagina", nil)
	if p := leerJSON[PaginaDeComprobantes](t, b); p.Suma != 9000 || p.Cantidad != 1 || p.Total != 2 {
		t.Fatalf("encabezado: %s", b)
	}
	r, err := e.s.ResumenDe(context.Background(), nil, nil)
	if err != nil || r.TotalMes != 9000 {
		t.Fatalf("resumen: %+v %v", r, err)
	}
}

// **La factura anulada con su nota da cero, no la nota en negativo.** Una
// factura de $ 12.100 con CAE y otra de $ 9.000 que se anula con su nota de
// crédito: el encabezado, la tarjeta del período y el débito tienen que dar
// lo del libro IVA ($ 12.100 y su IVA). Antes la anulada no sumaba y su nota
// sí restaba: $ 3.100 y el débito por debajo del libro (recorrido del
// contador, 2/1/2027).
func TestLaAnuladaConSuNotaDaCero(t *testing.T) {
	e := armar(t, true)
	admin := e.staff(t, "a@mjbj.test", sqlc.StaffRoleAdmin)
	var ids []string
	for _, precio := range []string{"12100", "9000"} {
		st, b := pedir(t, admin, "POST", e.srv.URL+"/api/v1/admin/facturacion/comprobantes", manual(consumidor(), [4]string{"Placa", "1", precio, "21"}))
		if st != 200 {
			t.Fatalf("manual: %d %s", st, b)
		}
		id := leerJSON[map[string]string](t, b)["invoiceId"]
		autorizarPorAPI(t, e, admin, id)
		ids = append(ids, id)
	}
	st, b := pedir(t, admin, "POST", e.srv.URL+"/api/v1/admin/facturacion/comprobantes/"+ids[1]+"/anular", map[string]string{"motivo": "Se facturó dos veces"})
	if st != 200 {
		t.Fatalf("anular: %d %s", st, b)
	}
	conCAE(t, e, leerJSON[map[string]string](t, b)["invoiceId"])
	_, b = pedir(t, admin, "GET", e.srv.URL+"/api/v1/admin/facturacion/comprobantes/pagina", nil)
	if p := leerJSON[PaginaDeComprobantes](t, b); p.Suma != 12100 || p.Cantidad != 3 {
		t.Fatalf("encabezado: %s", b)
	}
	r, err := e.s.ResumenDe(context.Background(), nil, nil)
	if err != nil || r.TotalMes != 12100 || r.CantidadMes != 3 || r.IvaMes != 2100 {
		t.Fatalf("resumen: %+v %v", r, err)
	}
}

// **La nota que espera el CAE resta igual.** Factura B con CAE de un pedido
// que se cancela, y la nota de crédito sale con ARCA caído (sin CAE, a la
// espera del reintento): el mes da cero. Antes la regla de «lo sin CAE de una
// venta anulada no cuenta» dejaba afuera también a la nota, y el mes sumaba
// entera la venta cancelada (revisión, 2/1/2027).
func TestLaNotaSinCAEDeUnaVentaCanceladaResta(t *testing.T) {
	e := armar(t, true)
	admin := e.staff(t, "a@mjbj.test", sqlc.StaffRoleAdmin)
	var pedido string
	e.uno(t, `INSERT INTO orders (numero, contacto_nombre, origen, subtotal, total, estado, estado_pago, medio_pago)
		VALUES ('PED-1044', 'Ana', 'mostrador', 188000, 188000, 'entregado', 'pendiente', 'efectivo') RETURNING id`, &pedido)
	e.exec(t, `INSERT INTO order_items (order_id, descripcion, unidad, cantidad, precio_unitario, subtotal) VALUES ($1, 'Placa', 'unidad', 1, 188000, 188000)`, pedido)
	st, b := pedir(t, admin, "POST", e.srv.URL+"/api/v1/admin/facturacion/pedidos/"+pedido+"/facturar", nil)
	if st != 200 {
		t.Fatalf("facturar: %d %s", st, b)
	}
	factura := leerJSON[map[string]string](t, b)["invoiceId"]
	var tieneCAE bool
	e.uno(t, `SELECT cae IS NOT NULL FROM invoices WHERE id = $1`, &tieneCAE, factura)
	if !tieneCAE {
		autorizarPorAPI(t, e, admin, factura)
	}
	conCAE(t, e, factura)
	var tipo string
	e.uno(t, `SELECT tipo::text FROM invoices WHERE id = $1`, &tipo, factura)
	if tipo != "factura_b" {
		t.Fatalf("tipo: %s", tipo)
	}
	e.exec(t, `UPDATE orders SET estado = 'cancelado' WHERE id = $1`, pedido)
	e.sim.Caer(true)
	st, b = pedir(t, admin, "POST", e.srv.URL+"/api/v1/admin/facturacion/comprobantes/"+factura+"/anular", map[string]string{"motivo": "Se canceló la venta"})
	if st != 200 {
		t.Fatalf("anular: %d %s", st, b)
	}
	nota := leerJSON[map[string]string](t, b)["invoiceId"]
	var notaConCAE bool
	e.uno(t, `SELECT cae IS NOT NULL FROM invoices WHERE id = $1`, &notaConCAE, nota)
	if notaConCAE {
		t.Fatal("con ARCA caído la nota tenía que quedar sin CAE")
	}
	_, b = pedir(t, admin, "GET", e.srv.URL+"/api/v1/admin/facturacion/comprobantes/pagina", nil)
	if p := leerJSON[PaginaDeComprobantes](t, b); p.Suma != 0 || p.Cantidad != 2 {
		t.Fatalf("encabezado: %s", b)
	}
	r, err := e.s.ResumenDe(context.Background(), nil, nil)
	if err != nil || r.TotalMes != 0 || r.CantidadMes != 2 {
		t.Fatalf("resumen: %+v %v", r, err)
	}
}
