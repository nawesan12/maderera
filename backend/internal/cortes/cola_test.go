package cortes

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"mjbj/internal/pruebas"
)

// «¿Cuándo sale el corte de Pérez?» (casos de la dueña, 18): cuántos hay
// antes en su taller, con los urgentes primero, y el día estimado.
func TestLugarEnLaCola(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	s := Nuevo(pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	var central, otra string
	if err := pool.QueryRow(ctx, `insert into branches (slug, name, sort_order) values ('central', 'Central', 0) returning id`).Scan(&central); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `insert into branches (slug, name, sort_order) values ('otra', 'Otra', 1) returning id`).Scan(&otra); err != nil {
		t.Fatal(err)
	}
	// Miércoles 16/12/2026 a las 10, hora argentina.
	ahora := time.Date(2026, 12, 16, 13, 0, 0, 0, time.UTC)
	alta := func(numero, estado, sucursal string, urgente int, haceHoras int) string {
		t.Helper()
		var id string
		var suc any
		if sucursal != "" {
			suc = sucursal
		}
		if err := pool.QueryRow(ctx, `insert into cutting_orders (numero, contacto_nombre, material_descripcion, estado, urgente, branch_id, created_at)
			values ($1, 'Pérez', 'MDF 18', $2, $3, $4, $5) returning id`, numero, estado, urgente, suc, ahora.Add(-time.Duration(haceHoras)*time.Hour)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	maquina := alta("CRT-1", "en-proceso", central, 0, 50)
	viejo := alta("CRT-2", "en-cola", central, 0, 40)
	// Sin sucursal va al taller de la primera activa: Central.
	sinSucursal := alta("CRT-3", "en-cola", "", 0, 30)
	perez := alta("CRT-4", "en-cola", central, 0, 20)
	urgente := alta("CRT-5", "en-cola", central, 1, 1)
	deOtra := alta("CRT-6", "en-cola", otra, 0, 60)
	terminado := alta("CRT-7", "terminado", central, 0, 70)

	l, err := s.LugarEnLaCola(ctx, []string{maquina, viejo, sinSucursal, perez, urgente, deOtra, terminado}, ahora)
	if err != nil {
		t.Fatal(err)
	}
	quiere := map[string]int{maquina: 0, urgente: 1, viejo: 2, sinSucursal: 3, perez: 4, deOtra: 0}
	for id, antes := range quiere {
		if got, ok := l[id]; !ok || got.Antes != antes {
			t.Errorf("%s: %+v, quería %d antes", id, got, antes)
		}
	}
	if _, ok := l[terminado]; ok {
		t.Error("un terminado figura en la cola")
	}
	if l[perez].SaleAprox != nil {
		t.Errorf("sin nada terminado en dos semanas estimó %v", *l[perez].SaleAprox)
	}

	// Doce terminados en dos semanas: uno por día de trabajo.
	if _, err := pool.Exec(ctx, `insert into cutting_orders (numero, contacto_nombre, material_descripcion, estado, branch_id, terminado_at)
		select 'CRT-T' || g, 'Otro', 'MDF', 'retirado', $1, $2::timestamptz - g * interval '1 day' from generate_series(1, 12) g`, central, ahora); err != nil {
		t.Fatal(err)
	}
	if l, err = s.LugarEnLaCola(ctx, []string{perez, maquina}, ahora); err != nil {
		t.Fatal(err)
	}
	// Cuatro antes, uno por día: el lunes 21 (el domingo no se corta).
	if d := l[perez].SaleAprox; d == nil || *d != "2026-12-21" {
		t.Errorf("Pérez sale %v, quería el lunes 21", d)
	}
	if d := l[maquina].SaleAprox; d == nil || *d != "2026-12-16" {
		t.Errorf("el de la máquina sale %v, quería hoy", d)
	}

	// La dueña cierra Central del jueves 17 al sábado 19 (Cierres y
	// feriados): Pérez sale el jueves 24, y el de la máquina no
	// cambia (semana del 2/1/2027).
	if _, err := pool.Exec(ctx, `insert into cierres_del_local (desde, hasta, sucursal, motivo) values
		('2026-12-17', '2026-12-19', 'central', 'por inventario'), ('2026-12-01', '2026-12-10', null, 'ya pasó')`); err != nil {
		t.Fatal(err)
	}
	if l, err = s.LugarEnLaCola(ctx, []string{perez, maquina}, ahora); err != nil {
		t.Fatal(err)
	}
	if d := l[perez].SaleAprox; d == nil || *d != "2026-12-24" {
		t.Errorf("con el cierre, Pérez sale %v, quería el jueves 24", d)
	}
	if d := l[maquina].SaleAprox; d == nil || *d != "2026-12-16" {
		t.Errorf("el de la máquina sale %v, quería hoy", d)
	}
}

// El día estimado salta los domingos y los feriados de fecha fija.
func TestDiaEstimadoSaltaFeriados(t *testing.T) {
	// Miércoles 23/12/2026, doce terminados en dos semanas: uno por día.
	ahora := time.Date(2026, 12, 23, 13, 0, 0, 0, time.UTC)
	for antes, quiere := range map[int]string{0: "2026-12-23", 1: "2026-12-24", 2: "2026-12-26", 3: "2026-12-28"} {
		if d, ok := DiaEstimado(antes, 12, ahora, nil); !ok || d.Format("2006-01-02") != quiere {
			t.Errorf("%d antes: %v, quería %s", antes, d, quiere)
		}
	}
	// Pedido el 25/12 (feriado), el primero sale el 26.
	if d, _ := DiaEstimado(0, 12, time.Date(2026, 12, 25, 13, 0, 0, 0, time.UTC), nil); d.Format("2006-01-02") != "2026-12-26" {
		t.Errorf("desde el feriado: %v", d)
	}
}

// Los cortes de una misma venta nacen con el mismo created_at: la cola y el
// día estimado los ordenan por número (antes el estimado iba por el uuid y
// CRT-11 salía después que CRT-12). Recorrido del taller del 1/1.
func TestLosCortesDeUnaVentaVanPorNumero(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	s := Nuevo(pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	var central string
	if err := pool.QueryRow(ctx, `insert into branches (slug, name, sort_order) values ('central', 'Central', 0) returning id`).Scan(&central); err != nil {
		t.Fatal(err)
	}
	ahora := time.Date(2027, 1, 4, 13, 0, 0, 0, time.UTC)
	// Los uuid al revés del número, a propósito.
	ids := map[string]string{"CRT-9": "f0000000-0000-4000-8000-000000000009", "CRT-10": "c0000000-0000-4000-8000-000000000010",
		"CRT-11": "10000000-0000-4000-8000-000000000011", "CRT-12": "00000000-0000-4000-8000-000000000012"}
	for _, n := range []string{"CRT-9", "CRT-10", "CRT-11", "CRT-12"} {
		if _, err := pool.Exec(ctx, `insert into cutting_orders (id, numero, contacto_nombre, material_descripcion, estado, branch_id, created_at)
			values ($1, $2, 'Carpintería Ruiz', 'Melamina 18', 'en-cola', $3, $4)`, ids[n], n, central, ahora.Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	l, err := s.LugarEnLaCola(ctx, []string{ids["CRT-9"], ids["CRT-10"], ids["CRT-11"], ids["CRT-12"]}, ahora)
	if err != nil {
		t.Fatal(err)
	}
	for i, n := range []string{"CRT-9", "CRT-10", "CRT-11", "CRT-12"} {
		if l[ids[n]].Antes != i {
			t.Errorf("%s tiene %d antes, quería %d", n, l[ids[n]].Antes, i)
		}
	}
	lista, err := s.Listar(ctx, "", "en-cola")
	if err != nil {
		t.Fatal(err)
	}
	var orden []string
	for _, c := range lista {
		orden = append(orden, c.Numero)
	}
	if strings.Join(orden, ",") != "CRT-9,CRT-10,CRT-11,CRT-12" {
		t.Errorf("la cola: %v", orden)
	}
}
