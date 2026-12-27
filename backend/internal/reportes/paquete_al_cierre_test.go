package reportes

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"mjbj/internal/pruebas"
)

// El paquete de un mes ya terminado lleva los deudores al cierre de ese mes:
// armado de nuevo en diciembre, el de noviembre listaba la compra a cuenta de
// diciembre (tres meses simulados).
func TestElPaqueteDeUnMesTerminadoLlevaLosDeudoresAlCierre(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	s := Nuevo(pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	s.ahora = func() time.Time { return time.Date(2026, 12, 20, 15, 0, 0, 0, time.UTC) }
	var noviembre, diciembre string
	if err := pool.QueryRow(ctx, `INSERT INTO customers (nombre, razon_social, cuit) VALUES ('Nov', 'Debe de Noviembre SA', '30712345671') RETURNING id`).Scan(&noviembre); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO customers (nombre, razon_social, cuit) VALUES ('Dic', 'Compra en Diciembre SA', '30698765433') RETURNING id`).Scan(&diciembre); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO account_movements (customer_id, tipo, monto, detalle, created_at) VALUES
		($1, 'nota_debito', 1000, 'Saldo', '2026-11-10 15:00:00+00'), ($2, 'nota_debito', 7000, 'Saldo', '2026-12-05 15:00:00+00')`, noviembre, diciembre); err != nil {
		t.Fatal(err)
	}
	// Y una factura que se hizo el 2/12 con fecha del 28/11 y espera el CAE
	// (la de un pedido de noviembre): noviembre se cerró el 1/12, y al
	// cierre no existía. Con el mes abierto, cuenta (va por su fecha, como en
	// los asientos: TestElPaqueteDeUnMesTerminadoNoPierdeElPedidoACuenta).
	if _, err := pool.Exec(ctx, `INSERT INTO meses_cerrados (mes, cerrado_at) VALUES ('2026-11', '2026-12-01 18:00:00+00')`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `insert into invoices (tipo, punto_venta, numero, receptor_nombre, neto, iva21, iva105, iva27, tributos, total, estado,
		fecha_emision, customer_id, created_at) values ('factura_a', 3, 99, 'Debe de Noviembre SA', 30578.51, 6421.49, 0, 0, 0, 37000, 'emitida',
		'2026-11-28 15:00:00+00', $1, '2026-12-02 15:00:00+00')`, noviembre); err != nil {
		t.Fatal(err)
	}
	b, err := s.PaqueteDelMes(ctx, LeerPeriodoMensual("2026-11", s.ahora(), Argentina))
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range z.File {
		if strings.HasPrefix(f.Name, "7-deudores") {
			if d := textoDelXlsx(t, f); strings.Contains(d, "Compra en Diciembre") || strings.Contains(d, "37000") || strings.Contains(d, "38000") {
				t.Errorf("el paquete de noviembre lista lo de diciembre:\n%s", d)
			}
			return
		}
	}
	t.Fatal("el paquete no tiene deudores")
}

// Lo mismo con las cuentas a pagar: la factura de noviembre que se pagó en
// diciembre sigue en el paquete de noviembre, y la de diciembre no está.
func TestElPaqueteDeUnMesTerminadoLlevaLasCuentasAPagarAlCierre(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	s := Nuevo(pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	s.ahora = func() time.Time { return time.Date(2026, 12, 20, 15, 0, 0, 0, time.UTC) }
	var prov, nov, pago string
	if err := pool.QueryRow(ctx, `INSERT INTO suppliers (nombre, cuit) VALUES ('Tableros', '30711112223') RETURNING id`).Scan(&prov); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO purchase_invoices (supplier_id, tipo, punto_venta, numero, fecha_emision, neto, iva21, total, created_at)
		VALUES ($1, 'factura_a', 4, 111, '2026-11-10', 1000, 210, 1210, '2026-11-10 15:00:00+00') RETURNING id`, prov).Scan(&nov); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO purchase_invoices (supplier_id, tipo, punto_venta, numero, fecha_emision, neto, iva21, total, created_at)
		VALUES ($1, 'factura_a', 4, 222, '2026-12-05', 1000, 210, 1210, '2026-12-05 15:00:00+00')`, prov); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO supplier_movements (supplier_id, tipo, monto, created_at) VALUES ($1, 'factura', 1210, '2026-11-10 15:00:00+00'),
		($1, 'factura', 1210, '2026-12-05 15:00:00+00'), ($1, 'pago', -1210, '2026-12-10 15:00:00+00')`, prov); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO supplier_payments (supplier_id, total, neto, fecha, created_at) VALUES ($1, 1210, 1210, '2026-12-10 15:00:00+00', '2026-12-10 15:00:00+00') RETURNING id`, prov).Scan(&pago); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO supplier_payment_allocations (payment_id, purchase_invoice_id, importe) VALUES ($1, $2, 1210)`, pago, nov); err != nil {
		t.Fatal(err)
	}
	b, err := s.PaqueteDelMes(ctx, LeerPeriodoMensual("2026-11", s.ahora(), Argentina))
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range z.File {
		if strings.HasPrefix(f.Name, "8-cuentas-a-pagar") {
			if d := textoDelXlsx(t, f); !strings.Contains(d, "00000111") || strings.Contains(d, "00000222") {
				t.Errorf("las cuentas a pagar de noviembre:\n%s", d)
			}
			return
		}
	}
	t.Fatal("el paquete no tiene cuentas a pagar")
}
