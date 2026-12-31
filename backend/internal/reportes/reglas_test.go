package reportes

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"mjbj/internal/pruebas"
)

// La ganancia sigue la regla del dueño de los gastos (los atados a una
// factura de compra entran sin IVA), y el descuento del pedido sale siempre
// de las ventas: lo vendido es lo cobrado (31/12/2026, se retiró la regla
// ganancia_descuento).
func TestGananciaSegunLasReglas(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	var pedido, proveedor, factura string
	_ = pool.QueryRow(ctx, `insert into orders (numero, contacto_nombre, subtotal, descuento, total, estado)
		values ('PED-R1', 'Juan', 1210, 121, 1089, 'entregado') returning id`).Scan(&pedido)
	exec(`insert into order_items (order_id, descripcion, unidad, cantidad, precio_unitario, subtotal, alicuota_iva, costo_unitario)
		values ($1, 'Placa', 'unidad', 1, 1210, 1210, 21, 500)`, pedido)
	_ = pool.QueryRow(ctx, `insert into suppliers (nombre) values ('Flete SA') returning id`).Scan(&proveedor)
	_ = pool.QueryRow(ctx, `insert into purchase_invoices (supplier_id, tipo, punto_venta, numero, fecha_emision, neto, iva21, total)
		values ($1, 'factura_a', 1, 1, current_date, 100, 21, 121) returning id`, proveedor).Scan(&factura)
	exec(`insert into expenses (fecha, categoria, descripcion, importe, medio, purchase_invoice_id)
		values (current_date, 'flete', 'Flete', 121, 'efectivo', $1)`, factura)
	// Una factura B: su IVA no da crédito fiscal.
	var facturaB string
	_ = pool.QueryRow(ctx, `insert into purchase_invoices (supplier_id, tipo, punto_venta, numero, fecha_emision, neto, iva21, total)
		values ($1, 'factura_b', 1, 2, current_date, 100, 21, 121) returning id`, proveedor).Scan(&facturaB)
	exec(`insert into expenses (fecha, categoria, descripcion, importe, medio, purchase_invoice_id)
		values (current_date, 'flete', 'Flete B', 121, 'efectivo', $1)`, facturaB)

	s := Nuevo(pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	desde := time.Now().AddDate(0, 0, -1)
	hasta := time.Now().AddDate(0, 0, 1)
	// El día en UTC, como el current_date de la base de pruebas: con el de la
	// máquina, entre las 21 y las 24 de Buenos Aires el gasto de hoy caía
	// fuera del rango y la prueba fallaba según la hora.
	dia := func(t time.Time) time.Time {
		t = t.UTC()
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	}

	r, err := s.ResultadoEntre(ctx, desde, hasta, dia(desde), dia(hasta))
	if err != nil {
		t.Fatal(err)
	}
	// El IVA de la factura A es crédito fiscal: no es gasto (mes simulado,
	// M2S2-003). El de la B, sí, con la regla de arranque.
	if r.VentasNetas != 900 || r.Gastos != 221 || r.Resultado != 179 {
		t.Fatalf("como siempre: %+v", r)
	}

	exec(`update site_settings set valor = 'sin_iva' where clave = 'ganancia_gastos'`)
	r, _ = s.ResultadoEntre(ctx, desde, hasta, dia(desde), dia(hasta))
	if r.VentasNetas != 900 || r.Gastos != 200 || r.Resultado != 200 {
		t.Fatalf("con las reglas: %+v", r)
	}
}
