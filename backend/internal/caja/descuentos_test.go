package caja

import (
	"context"
	"slices"
	"testing"
	"time"

	"mjbj/internal/pruebas"
)

// Casos, 52: la dueña ve los descuentos del mes por vendedor: cuánto dejó de
// cobrar cada uno, cuánto firmó un admin y quién. Sin las ventas anuladas ni
// las de otro mes.
func TestDescuentosDelMesPorVendedor(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `INSERT INTO "user" (id, name, email, email_verified, created_at, updated_at) VALUES
		('ana', 'Ana', 'ana@x.test', true, now(), now()), ('beto', 'Beto', 'beto@x.test', true, now(), now()),
		('duena', 'Dueña', 'duena@x.test', true, now(), now())`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO orders (numero, contacto_nombre, origen, subtotal, total, medio_pago, created_by_user_id,
		dejado_de_cobrar, autorizado_por, created_at, estado) VALUES
		('PED-1', 'x', 'mostrador', 1000, 900, 'efectivo', 'ana', 100, NULL, '2026-11-10 15:00:00+00', 'entregado'),
		('PED-2', 'x', 'mostrador', 10000, 8000, 'efectivo', 'ana', 2000, 'duena', '2026-11-11 15:00:00+00', 'entregado'),
		('PED-3', 'x', 'mostrador', 1000, 950, 'efectivo', 'beto', 50, NULL, '2026-11-12 15:00:00+00', 'entregado'),
		('PED-4', 'x', 'mostrador', 1000, 500, 'efectivo', 'beto', 500, NULL, '2026-11-12 15:00:00+00', 'cancelado'),
		('PED-5', 'x', 'mostrador', 1000, 500, 'efectivo', 'beto', 500, NULL, '2026-10-12 15:00:00+00', 'entregado')`); err != nil {
		t.Fatal(err)
	}
	desde, hasta := MesArgentino("2026-11", time.Now())
	v, err := NuevoPanel(pool, silencio).DescuentosPorPersona(ctx, desde, hasta)
	if err != nil {
		t.Fatal(err)
	}
	if len(v) != 2 || v[0].Quien != "Ana" || v[0].Ventas != 2 || v[0].DejadoDeCobrar != 2100 || v[0].Autorizado != 2000 ||
		!slices.Equal(v[0].Autorizaron, []string{"Dueña"}) || v[1].Quien != "Beto" || v[1].DejadoDeCobrar != 50 || len(v[1].Autorizaron) != 0 {
		t.Fatalf("descuentos: %+v", v)
	}
}
