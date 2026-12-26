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
			if d := textoDelXlsx(t, f); strings.Contains(d, "Compra en Diciembre") {
				t.Errorf("el paquete de noviembre lista lo de diciembre:\n%s", d)
			}
			return
		}
	}
	t.Fatal("el paquete no tiene deudores")
}
