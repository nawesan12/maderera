package facturacion

import (
	"testing"

	"mjbj/internal/sqlc"
)

// Un pedido de la tienda con el 10 % por transferencia: los renglones van a
// precio lleno y el descuento en el pedido. La factura sale por lo cobrado.
func TestFacturaDelPedidoConDescuento(t *testing.T) {
	e := armar(t, false)
	admin := e.staff(t, "a@mjbj.test", sqlc.StaffRoleAdmin)
	var pedido string
	e.uno(t, `INSERT INTO orders (numero, contacto_nombre, origen, subtotal, descuento, total, medio_pago)
		VALUES ('PED-1000', 'Ana', 'tienda', 24200, 2420, 21780, 'transferencia') RETURNING id`, &pedido)
	e.exec(t, `INSERT INTO order_items (order_id, descripcion, unidad, cantidad, precio_unitario, subtotal) VALUES ($1, 'Placa', 'unidad', 2, 12100, 24200)`, pedido)
	if st, b := pedir(t, admin, "POST", e.srv.URL+"/api/v1/admin/facturacion/pedidos/"+pedido+"/facturar", nil); st != 200 {
		t.Fatalf("%d %s", st, b)
	}
	var total string
	e.uno(t, `SELECT total::text FROM invoices WHERE order_id = $1`, &total, pedido)
	if total != "21780.00" {
		t.Fatalf("el pedido cobró 21780.00 y la factura sale por %s", total)
	}
}

// Desde el 17/12/2026 la tienda guarda el descuento en el precio de cada
// renglón (como el mostrador): la factura sale igual, por lo cobrado, con
// los renglones tal cual (factor 1) y el envío aparte. PED-1120 del
// recorrido: 2 × 45.495 + 16.092, 10 % por efectivo ya adentro.
func TestFacturaDelPedidoConElDescuentoEnLosRenglones(t *testing.T) {
	e := armar(t, false)
	admin := e.staff(t, "a@mjbj.test", sqlc.StaffRoleAdmin)
	var pedido string
	e.uno(t, `INSERT INTO orders (numero, contacto_nombre, origen, subtotal, descuento, total, costo_envio, medio_pago)
		VALUES ('PED-1001', 'Ana', 'tienda', 118980, 11898, 112082, 5000, 'efectivo') RETURNING id`, &pedido)
	e.exec(t, `INSERT INTO order_items (order_id, descripcion, unidad, cantidad, precio_unitario, subtotal, orden) VALUES
		($1, 'Deck PVC', 'tabla', 2, 45495, 90990, 0), ($1, 'Deck Grandis', 'tabla', 1, 16092, 16092, 1)`, pedido)
	if st, b := pedir(t, admin, "POST", e.srv.URL+"/api/v1/admin/facturacion/pedidos/"+pedido+"/facturar", nil); st != 200 {
		t.Fatalf("%d %s", st, b)
	}
	var total, precios string
	e.uno(t, `SELECT total::text FROM invoices WHERE order_id = $1`, &total, pedido)
	if total != "112082.00" {
		t.Fatalf("el pedido cobró 112082.00 y la factura sale por %s", total)
	}
	e.uno(t, `SELECT string_agg(subtotal::text, ' ' ORDER BY ii.subtotal DESC) FROM invoice_items ii
		JOIN invoices i ON i.id = ii.invoice_id WHERE i.order_id = $1`, &precios, pedido)
	if precios != "90990.00 16092.00 5000.00" {
		t.Fatalf("los renglones de la factura: %s", precios)
	}
}
