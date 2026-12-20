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
	b, err := s.PaqueteDelMes(ctx, LeerPeriodoMensual("2026-11", s.ahora(), Argentina))
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	var nombres []string
	var cheques string
	for _, f := range z.File {
		nombres = append(nombres, f.Name)
		if strings.HasPrefix(f.Name, "4-cheques") {
			cheques = textoDelXlsx(t, f)
		}
	}
	quiere := []string{"1-ventas-por-producto-2026-11.xlsx", "2-libro-iva-ventas-2026-11.xlsx", "3-libro-iva-compras-2026-11.xlsx",
		"4-cheques-2026-11.xlsx", "5-cajas-2026-11.xlsx", "6-asientos-2026-11.xlsx", "7-deudores-2026-11.xlsx", "8-cuentas-a-pagar-2026-11.xlsx"}
	if strings.Join(nombres, ",") != strings.Join(quiere, ",") {
		t.Errorf("archivos: %v", nombres)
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
