package cortes

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"mjbj/internal/pruebas"
	"mjbj/internal/reglas"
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
		if err := pool.QueryRow(ctx, `insert into cutting_orders (numero, contacto_nombre, material_descripcion, estado, urgente, branch_id, created_at, placas, pasadas)
			values ($1, 'Pérez', 'MDF 18', $2, $3, $4, $5, 4, 60) returning id`, numero, estado, urgente, suc, ahora.Add(-time.Duration(haceHoras)*time.Hour)).Scan(&id); err != nil {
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
	// Sin historial, con las 5 horas de la regla: 4 placas y 60 pasadas
	// son 77 minutos; a Pérez le quedan el de la máquina por la mitad y
	// tres enteros, más el suyo (346,5 minutos). Hoy, de 10 a 16, entran
	// 225; el jueves 17, el resto.
	if d := l[perez].SaleAprox; d == nil || *d != "2026-12-17" {
		t.Errorf("sin historial Pérez sale %v, quería el jueves 17", d)
	}
	if !strings.Contains(l[perez].Porque, "20 placas y 300 pasadas") || !strings.Contains(l[perez].Porque, "5 h por día") {
		t.Errorf("porqué: %q", l[perez].Porque)
	}
	if d := l[maquina].SaleAprox; d == nil || *d != "2026-12-16" {
		t.Errorf("el de la máquina sale %v, quería hoy", d)
	}

	// Con 3 horas por día (Reglas del negocio): 135 hoy, 180 el jueves y
	// el viernes.
	if err := reglas.Fijar(ctx, pool, reglas.HorasDeCorte, "3"); err != nil {
		t.Fatal(err)
	}
	if l, err = s.LugarEnLaCola(ctx, []string{perez}, ahora); err != nil {
		t.Fatal(err)
	}
	if d := l[perez].SaleAprox; d == nil || *d != "2026-12-18" {
		t.Errorf("con 3 horas Pérez sale %v, quería el viernes 18", d)
	}
	if err := reglas.Fijar(ctx, pool, reglas.HorasDeCorte, "5"); err != nil {
		t.Fatal(err)
	}

	// La dueña cierra Central del jueves 17 al sábado 19 (Cierres y
	// feriados): Pérez sale el lunes 21, y el de la máquina no cambia.
	if _, err := pool.Exec(ctx, `insert into cierres_del_local (desde, hasta, sucursal, motivo) values
		('2026-12-17', '2026-12-19', 'central', 'por inventario'), ('2026-12-01', '2026-12-03', null, 'ya pasó')`); err != nil {
		t.Fatal(err)
	}
	if l, err = s.LugarEnLaCola(ctx, []string{perez, maquina}, ahora); err != nil {
		t.Fatal(err)
	}
	if d := l[perez].SaleAprox; d == nil || *d != "2026-12-21" {
		t.Errorf("con el cierre, Pérez sale %v, quería el lunes 21", d)
	}
	if d := l[maquina].SaleAprox; d == nil || *d != "2026-12-16" {
		t.Errorf("el de la máquina sale %v, quería hoy", d)
	}

	// Uno que se vendiera ahora en Central va detrás de los cinco.
	nuevo, err := s.SiEntraAhora(ctx, central, Trabajo{Placas: 2, Pasadas: 24}, ahora)
	if err != nil {
		t.Fatal(err)
	}
	if nuevo.Antes != 5 || nuevo.SaleAprox == nil || *nuevo.SaleAprox != "2026-12-21" {
		t.Errorf("si entra ahora: %+v", nuevo)
	}
	// Sin sucursal, el de la primera activa: el mismo.
	if sin, err := s.SiEntraAhora(ctx, "", Trabajo{Placas: 2, Pasadas: 24}, ahora); err != nil || sin.Antes != 5 {
		t.Errorf("sin sucursal: %+v %v", sin, err)
	}

	// Un taller más lento que lo configurado: diez días con cola de
	// 40 minutos terminados cada uno. Lo configurado pesa como diez días y
	// el ritmo baja a la mitad del camino, no de golpe.
	for i := 1; i <= 14; i++ {
		dia := time.Date(2026, 12, 16-i, 14, 0, 0, 0, zonaArgentina)
		if dia.Weekday() == time.Sunday || dia.Weekday() == time.Saturday {
			continue
		}
		if _, err := pool.Exec(ctx, `insert into cutting_orders (numero, contacto_nombre, material_descripcion, estado, branch_id, placas, pasadas, created_at, terminado_at)
			values ($1, 'Otro', 'MDF', 'retirado', $2, 5, 20, $3, $4)`, "CRT-H"+dia.Format("0102"), central, dia.AddDate(0, 0, -3), dia); err != nil {
			t.Fatal(err)
		}
	}
	tal, err := s.TallerDe(ctx, central, "central", ahora)
	if err != nil {
		t.Fatal(err)
	}
	// Del 2 al 15 son diez días hábiles, menos el 2 y el 3 (cerrado).
	if tal.Ritmo < 150 || tal.Ritmo > 250 {
		t.Errorf("ritmo con un taller lento: %v", tal.Ritmo)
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
