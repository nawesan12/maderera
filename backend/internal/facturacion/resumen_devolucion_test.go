package facturacion

import (
	"context"
	"testing"
	"time"

	"mjbj/internal/cobros"
	"mjbj/internal/sqlc"
)

// **La devolución a la cuenta lleva de comprobante su nota de crédito.** El
// resumen de cuenta mostraba la factura (la referencia del movimiento, que es
// lo que lo enlaza con la factura). Ahora el renglón trae el comprobante
// aparte, y la referencia sigue siendo la factura (recorrido del contador,
// 2/1/2027).
func TestLaDevolucionALaCuentaMuestraLaNota(t *testing.T) {
	e := armar(t, false)
	ctx := context.Background()
	admin := e.staff(t, "a@mjbj.test", sqlc.StaffRoleAdmin)
	var cliente, pedido, item string
	e.uno(t, `INSERT INTO customers (nombre, condicion_iva) VALUES ('Constructora', 'consumidor_final') RETURNING id`, &cliente)
	e.uno(t, `INSERT INTO orders (numero, contacto_nombre, origen, subtotal, total, medio_pago, customer_id)
		VALUES ('PED-1070', 'Constructora', 'presupuesto', 10000, 10000, 'cuenta_corriente', $1) RETURNING id`, &pedido, cliente)
	e.exec(t, `INSERT INTO order_items (order_id, descripcion, unidad, cantidad, precio_unitario, subtotal)
		VALUES ($1, 'Flete', 'unidad', 2, 5000, 10000)`, pedido)
	if st, b := pedir(t, admin, "POST", e.srv.URL+"/api/v1/admin/facturacion/pedidos/"+pedido+"/facturar", nil); st != 200 {
		t.Fatalf("facturar: %d %s", st, b)
	}
	e.uno(t, `SELECT ii.id FROM invoice_items ii JOIN invoices i ON i.id = ii.invoice_id WHERE i.order_id = $1`, &item, pedido)
	u := e.srv.URL + "/api/v1/admin/facturacion/pedidos/" + pedido + "/devolucion"
	if st, b := pedir(t, admin, "POST", u, map[string]any{"clave": "c1", "motivo": "No se hizo", "renglones": []map[string]any{{"itemId": item, "cantidad": 1}}}); st != 200 {
		t.Fatalf("devolver: %d %s", st, b)
	}
	var factura, nota string
	e.uno(t, `SELECT 'Factura B ' || lpad(punto_venta::text, 4, '0') || '-' || lpad(numero::text, 8, '0') FROM invoices
		WHERE order_id = $1 AND tipo = 'factura_b'`, &factura, pedido)
	e.uno(t, `SELECT 'Nota de crédito B ' || lpad(punto_venta::text, 4, '0') || '-' || lpad(numero::text, 8, '0') FROM invoices
		WHERE order_id = $1 AND tipo = 'nota_credito_b'`, &nota, pedido)

	mirar := func(donde string, movs []cobros.MovimientoDelResumen) {
		t.Helper()
		var dev *cobros.MovimientoDelResumen
		for i := range movs {
			if movs[i].Tipo == "nota_credito" {
				dev = &movs[i]
			} else if movs[i].Comprobante != nil {
				t.Errorf("%s: el renglón %s no es una devolución y trae comprobante %q", donde, movs[i].Tipo, *movs[i].Comprobante)
			}
		}
		if dev == nil {
			t.Fatalf("%s: no está la devolución: %+v", donde, movs)
		}
		if dev.Comprobante == nil || *dev.Comprobante != nota {
			t.Errorf("%s: el comprobante de la devolución es %v, quería %s", donde, dev.Comprobante, nota)
		}
		// La referencia no cambia: es la que enlaza el movimiento con la factura.
		if dev.Referencia == nil || *dev.Referencia != factura {
			t.Errorf("%s: la referencia es %v, quería %s", donde, dev.Referencia, factura)
		}
	}
	r, err := cobros.Resumen(ctx, e.pool, cliente, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	mirar("resumen", r.Movimientos)
	c, err := cobros.DelCliente(ctx, e.pool, cliente, 0)
	if err != nil {
		t.Fatal(err)
	}
	mirar("Mi cuenta", c.Movimientos)
}
