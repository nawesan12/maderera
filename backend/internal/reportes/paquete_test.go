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

// «El contador me pide todo el mes» (casos de la dueña, 20): un .zip con
// las ocho planillas del mes, y solo lo del estudio: el cheque del circuito
// B no aparece.
func TestPaqueteDelMes(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	s := Nuevo(pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	s.ahora = func() time.Time { return time.Date(2026, 12, 20, 15, 0, 0, 0, time.UTC) }
	if _, err := pool.Exec(ctx, `INSERT INTO cheques (sentido, numero, banco, librador, fecha_pago, importe, circuito, created_at) VALUES
		('recibido', '00011111', 'Provincia', 'Pérez SRL', '2026-11-20 15:00:00+00', 150000, 'blanco', '2026-11-05 15:00:00+00'),
		('recibido', '00022222', 'Nación', 'Otro', '2026-11-21 15:00:00+00', 90000, 'negro', '2026-11-06 15:00:00+00'),
		('recibido', '00033333', 'Galicia', 'De otro mes', '2026-10-21 15:00:00+00', 1000, 'blanco', '2026-10-06 15:00:00+00')`); err != nil {
		t.Fatal(err)
	}
	// Uno anulado: va en la lista, pero no en el total.
	if _, err := pool.Exec(ctx, `INSERT INTO cheques (sentido, numero, banco, librador, fecha_pago, importe, circuito, estado, created_at) VALUES
		('recibido', '00044444', 'Provincia', 'Anulado SA', '2026-11-22 15:00:00+00', 70000, 'blanco', 'anulado', '2026-11-07 15:00:00+00')`); err != nil {
		t.Fatal(err)
	}
	// Casos, 42: la retención de Ingresos Brutos que trajo la constructora va
	// al paquete; la anulada y la de otro mes, no.
	var cliente string
	if err := pool.QueryRow(ctx, `INSERT INTO customers (nombre, razon_social, cuit) VALUES ('Sur', 'Constructora Sur SA', '30712345671') RETURNING id`).Scan(&cliente); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO retenciones_sufridas (customer_id, numero, impuesto, codigo_regimen, base, alicuota, importe, fecha, anulada_at) VALUES
		($1, 'IIBB-000310', 'iibb', '9', 500000, 2.5, 12500, '2026-11-10 15:00:00+00', NULL),
		($1, 'GAN-000999', 'ganancias', '78', 500000, 2, 10000, '2026-11-11 15:00:00+00', now()),
		($1, 'IIBB-000200', 'iibb', '9', 100000, 2.5, 2500, '2026-10-11 15:00:00+00', NULL)`, cliente); err != nil {
		t.Fatal(err)
	}
	// La de un cobro que el recibo mandó entero al B tampoco: el paquete es
	// lo del estudio.
	var reciboB string
	if err := pool.QueryRow(ctx, `INSERT INTO receipts (numero, customer_id, recibido_de, total, origen, reparto_b, reparto_deudores, reparto_anticipo)
		VALUES ('REC-0900', $1, 'Sur', 80000, 'panel', 80000, 0, 0) RETURNING id`, cliente).Scan(&reciboB); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO retenciones_sufridas (customer_id, numero, impuesto, codigo_regimen, base, alicuota, importe, fecha, receipt_id)
		VALUES ($1, 'IIBB-000777', 'iibb', '9', 80000, 2.5, 2000, '2026-11-12 15:00:00+00', $2)`, cliente, reciboB); err != nil {
		t.Fatal(err)
	}
	// Quinta tanda, 85: hoy hay 10 placas; el 3/12 se vendieron 3, así que al
	// cierre de noviembre había 13, a $ 100 de costo.
	var variante, sucursal string
	if err := pool.QueryRow(ctx, `WITH c AS (INSERT INTO categories (slug, name, description) VALUES ('placas', 'Placas', '') RETURNING id),
		p AS (INSERT INTO products (slug, name, category_id, description, unit) SELECT 'fenolico', 'Fenólico', id, '', 'placa' FROM c RETURNING id)
		INSERT INTO product_variants (product_id, sku, label) SELECT id, 'FEN18', '18 mm' FROM p RETURNING id`).Scan(&variante); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO branches (slug, name, sort_order) VALUES ('casa-central', 'Casa Central', 1) RETURNING id`).Scan(&sucursal); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO inventory (variant_id, branch_id, qty) VALUES ($1, $2, 10)`, variante, sucursal); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO variant_costs (variant_id, costo_promedio) VALUES ($1, 100)`, variante); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO inventory_movements (variant_id, branch_id, type, qty, note, created_at)
		VALUES ($1, $2, 'venta', -3, 'Mostrador', '2026-12-03 15:00:00+00')`, variante, sucursal); err != nil {
		t.Fatal(err)
	}
	// El costo subió de 80 a 100 después del cierre: al 30/11 valía 80.
	if _, err := pool.Exec(ctx, `INSERT INTO cost_history (variant_id, costo_anterior, costo_nuevo, cantidad_anterior, cantidad_nueva, created_at)
		VALUES ($1, 80, 100, 13, 23, '2026-12-05 12:00:00+00')`, variante); err != nil {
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
	var nombres []string
	var cheques, retenciones, existencias string
	for _, f := range z.File {
		nombres = append(nombres, f.Name)
		if strings.HasPrefix(f.Name, "4-cheques") {
			cheques = textoDelXlsx(t, f)
		}
		if strings.HasPrefix(f.Name, "9-retenciones") {
			retenciones = textoDelXlsx(t, f)
		}
		if strings.HasPrefix(f.Name, "10-existencias") {
			existencias = textoDelXlsx(t, f)
		}
	}
	if !strings.Contains(retenciones, "IIBB-000310") || !strings.Contains(retenciones, "Constructora Sur SA") ||
		strings.Contains(retenciones, "GAN-000999") || strings.Contains(retenciones, "IIBB-000200") ||
		strings.Contains(retenciones, "IIBB-000777") {
		t.Errorf("retenciones: %s", retenciones)
	}
	quiere := []string{"1-ventas-por-producto-2026-11.xlsx", "2-libro-iva-ventas-2026-11.xlsx", "3-libro-iva-compras-2026-11.xlsx",
		"4-cheques-2026-11.xlsx", "5-cajas-2026-11.xlsx", "6-asientos-2026-11.xlsx", "7-deudores-2026-11.xlsx", "8-cuentas-a-pagar-2026-11.xlsx",
		"9-retenciones-sufridas-2026-11.xlsx", "10-existencias-2026-11.xlsx"}
	if strings.Join(nombres, ",") != strings.Join(quiere, ",") {
		t.Errorf("archivos: %v", nombres)
	}
	if !strings.Contains(existencias, "Fenólico") || !strings.Contains(existencias, "<v>13</v>") || !strings.Contains(existencias, "<v>1040</v>") {
		t.Errorf("existencias: %s", existencias)
	}
	if !strings.Contains(cheques, "00011111") || !strings.Contains(cheques, "Pérez SRL") {
		t.Errorf("falta el cheque del mes: %s", cheques)
	}
	if strings.Contains(cheques, "00022222") {
		t.Error("el cheque del circuito B está en el paquete del contador")
	}
	if strings.Contains(cheques, "00033333") {
		t.Error("está el cheque de otro mes")
	}
	if !strings.Contains(cheques, "00044444") || !strings.Contains(cheques, "Total sin anulados") ||
		!strings.Contains(cheques, "<v>150000</v>") || strings.Contains(cheques, "<v>220000</v>") {
		t.Errorf("el total de los cheques suma el anulado: %s", cheques)
	}
}

// textoDelXlsx es todo el XML de un .xlsx que viene adentro del .zip.
func textoDelXlsx(t *testing.T, f *zip.File) string {
	t.Helper()
	r, err := f.Open()
	if err != nil {
		t.Fatal(err)
	}
	crudo, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	x, err := zip.NewReader(bytes.NewReader(crudo), int64(len(crudo)))
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	for _, h := range x.File {
		rh, err := h.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rh)
		out.Write(b)
	}
	return out.String()
}
