package facturacion

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"mjbj/internal/auth"
	"mjbj/internal/cobros"
	"mjbj/internal/sqlc"
)

// **La factura de un pedido cobrada desde Facturación a la vez que el pedido
// (revisión del 27/12).** El recibo de Facturación no lleva el pedido (queda
// atado por la factura) y leía el saldo antes de abrir la transacción, sin
// tomar nada: con el cobro desde el pedido a la vez, o la misma factura
// cobrada dos veces a la vez, salían dos recibos por el total. Ahora toma el
// pedido y la factura y vuelve a leer el saldo adentro: pasa uno.
func TestLaFacturaYElPedidoCobradosALaVez(t *testing.T) {
	e := armar(t, false)
	ctx := context.Background()
	if _, err := e.ses.AltaDeStaff(ctx, "admin@prueba.test", "una clave larga", "Admin", sqlc.StaffRoleAdmin); err != nil {
		t.Fatal(err)
	}
	var usuario, sucursal string
	e.uno(t, `SELECT id FROM "user" WHERE email = 'admin@prueba.test'`, &usuario)
	e.uno(t, `INSERT INTO branches (slug, name) VALUES ('central', 'Central') RETURNING id`, &sucursal)
	admin := sqlc.StaffRoleAdmin
	ses := &auth.Sesion{UserID: usuario, Rol: sqlc.UserRoleStaff, RolStaff: &admin}
	cob := cobros.Nuevo(e.pool, silencio)

	facturado := func(numero string) (pedido, factura string) {
		t.Helper()
		e.uno(t, `INSERT INTO orders (numero, contacto_nombre, branch_id, origen, estado, medio_pago, total)
			VALUES ($1, 'Juan', $2, 'presupuesto', 'entregado', 'transferencia', 1210) RETURNING id`, &pedido, numero, sucursal)
		r, err := e.s.EmitirParaLaVenta(ctx, PedidoDeComprobante{OrderID: pedido, ReceptorNombre: "Juan", UsuarioID: usuario,
			Lineas: []LineaDeVenta{{Descripcion: "Placa", Unidad: "placa", Cantidad: 2, PrecioUnitario: 605}}})
		if err != nil || r.InvoiceID == nil {
			t.Fatalf("factura: %v %+v", err, r)
		}
		e.exec(t, `UPDATE invoices SET cae = '71234567890123', estado = 'autorizada' WHERE id = $1`, *r.InvoiceID)
		return pedido, *r.InvoiceID
	}
	aLaVez := func(a, b func() error) (error, error) {
		var wg sync.WaitGroup
		var ea, eb error
		listos := make(chan struct{})
		wg.Add(2)
		go func() { defer wg.Done(); <-listos; ea = a() }()
		go func() { defer wg.Done(); <-listos; eb = b() }()
		close(listos)
		wg.Wait()
		return ea, eb
	}
	cobrado := func(pedido string) float64 {
		var n float64
		e.uno(t, `SELECT coalesce(sum(r.total), 0)::float8 FROM receipts r WHERE r.estado = 'emitido' AND (r.order_id = $1
			OR r.id IN (SELECT ip.receipt_id FROM invoice_payments ip JOIN invoices i ON i.id = ip.invoice_id WHERE i.order_id = $1))`, &n, pedido)
		return n
	}
	const partes = `[{"medio":"transferencia","importe":"1210"}]`
	for i := range 8 {
		numero := fmt.Sprintf("PED-30%02d", i)
		pedido, factura := facturado(numero)
		ea, eb := aLaVez(
			func() error { _, err := e.s.Cobrar(ctx, ses, factura, "recibo", "", partes); return err },
			func() error { _, err := cob.CobrarPedido(ctx, ses, pedido, partes, "cobro-"+numero, ""); return err })
		if c := cobrado(pedido); c != 1210 || (ea == nil) == (eb == nil) {
			t.Errorf("%s, la factura y el pedido: cobrado %v; factura: %v, pedido: %v", numero, c, ea, eb)
		}

		numero = fmt.Sprintf("PED-31%02d", i)
		pedido, factura = facturado(numero)
		cobrar := func() error { _, err := e.s.Cobrar(ctx, ses, factura, "recibo", "", partes); return err }
		ea, eb = aLaVez(cobrar, cobrar)
		if c := cobrado(pedido); c != 1210 || (ea == nil) == (eb == nil) {
			t.Errorf("%s, la misma factura dos veces: cobrado %v; %v, %v", numero, c, ea, eb)
		}
	}
}
