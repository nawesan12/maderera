package contenido

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Casos de la dueña, 3: «este fin de semana, 20 % con Banco Provincia». La
// promo con fecha de inicio no sale antes, sale dentro del período y se va
// sola al vencer; la que pone la maderera lleva su porcentaje (el mostrador
// la aplica) y la del banco nunca.
func TestPromoConVentanaYPorcentaje(t *testing.T) {
	e := armar(t)
	adm := e.cliente(t, "admin-promos@prueba.test", "admin")
	anon := &http.Client{}
	u := e.srv.URL + "/api/v1/"
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `delete from bank_promotions`); err != nil {
		t.Fatal(err)
	}
	hoy := time.Now().In(argentina)
	dia := func(n int) string { return hoy.AddDate(0, 0, n).Format("2006-01-02") }
	crear := func(campos map[string]string) (int, string) {
		t.Helper()
		c, b := pedir(t, adm, "POST", u+"admin/contenido/promos", armarFormulario(campos, nil))
		return c, string(b)
	}
	if c, b := crear(map[string]string{"medio": "Banco Provincia", "titulo": "20 % de descuento", "quienPaga": "nosotros",
		"porcentaje": "20", "vigenciaDesde": dia(0), "vigenciaHasta": dia(1), "activo": "on"}); c != 204 {
		t.Fatalf("crear la de hoy: %d %s", c, b)
	}
	if c, b := crear(map[string]string{"medio": "Banco Nación", "titulo": "Más adelante", "quienPaga": "banco",
		"porcentaje": "30", "vigenciaDesde": dia(5), "vigenciaHasta": dia(6), "activo": "on"}); c != 204 {
		t.Fatalf("crear la programada: %d %s", c, b)
	}
	if c, b := crear(map[string]string{"medio": "MODO", "titulo": "Vencida", "quienPaga": "banco",
		"vigenciaDesde": dia(-5), "vigenciaHasta": dia(-1), "activo": "on"}); c != 204 {
		t.Fatalf("crear la vencida: %d %s", c, b)
	}
	// Termina antes de empezar, o un porcentaje imposible: no.
	if c, b := crear(map[string]string{"medio": "Banco X", "titulo": "Al revés", "quienPaga": "banco", "vigenciaDesde": dia(3), "vigenciaHasta": dia(1)}); c != 422 || !strings.Contains(b, "antes de empezar") {
		t.Errorf("al revés: %d %s", c, b)
	}
	if c, b := crear(map[string]string{"medio": "Banco X", "titulo": "Demasiado", "quienPaga": "nosotros", "porcentaje": "150"}); c != 422 {
		t.Errorf("150 %%: %d %s", c, b)
	}

	_, crudo := pedir(t, anon, "GET", u+"contenido/promos", nil)
	var vigentes []PromoVigente
	if err := json.Unmarshal(crudo, &vigentes); err != nil {
		t.Fatal(err, string(crudo))
	}
	if len(vigentes) != 1 || vigentes[0].Medio != "Banco Provincia" {
		t.Fatalf("vigentes: %+v", vigentes)
	}
	if p := vigentes[0].Porcentaje; p == nil || *p != 20 {
		t.Errorf("el porcentaje de la que pone la maderera: %v", p)
	}

	// Llega el día de la programada: sale sola. Y la del banco no trae
	// porcentaje aunque se haya escrito (no se descuenta en el mostrador).
	if _, err := e.pool.Exec(ctx, `update bank_promotions set vigencia_desde = now() - interval '1 hour' where medio = 'Banco Nación'`); err != nil {
		t.Fatal(err)
	}
	_, crudo = pedir(t, anon, "GET", u+"contenido/promos", nil)
	vigentes = nil
	_ = json.Unmarshal(crudo, &vigentes)
	if len(vigentes) != 2 {
		t.Fatalf("con la programada ya empezada: %+v", vigentes)
	}
	for _, p := range vigentes {
		if p.Medio == "Banco Nación" && p.Porcentaje != nil {
			t.Errorf("la del banco trae porcentaje: %v", *p.Porcentaje)
		}
	}
	// Vence la de hoy: se va sola.
	if _, err := e.pool.Exec(ctx, `update bank_promotions set vigencia_hasta = now() - interval '1 minute' where medio = 'Banco Provincia'`); err != nil {
		t.Fatal(err)
	}
	_, crudo = pedir(t, anon, "GET", u+"contenido/promos", nil)
	vigentes = nil
	_ = json.Unmarshal(crudo, &vigentes)
	if len(vigentes) != 1 || vigentes[0].Medio != "Banco Nación" {
		t.Errorf("después de vencer: %+v", vigentes)
	}
}

// Casos de la dueña, 5: «cerramos por vacaciones». El cierre se anuncia una
// semana antes, se dice mientras dura y deja de salir solo; solo el admin lo
// carga, y queda en la bitácora.
func TestCierresDelLocal(t *testing.T) {
	e := armar(t)
	adm := e.cliente(t, "admin-cierres@prueba.test", "admin")
	dep := e.cliente(t, "deposito-cierres@prueba.test", "deposito")
	anon := &http.Client{}
	u := e.srv.URL + "/api/v1/"
	hoy := time.Now().In(argentina)
	dia := func(n int) string { return hoy.AddDate(0, 0, n).Format("2006-01-02") }
	crear := func(c *http.Client, cuerpo map[string]any) (int, string) {
		t.Helper()
		s, b := pedir(t, c, "POST", u+"admin/contenido/cierres", cuerpo)
		return s, string(b)
	}
	if s, _ := crear(dep, map[string]any{"desde": dia(1), "hasta": dia(2)}); s != 403 {
		t.Errorf("el depósito cargó un cierre: %d", s)
	}
	if s, b := crear(adm, map[string]any{"desde": dia(3), "hasta": dia(1)}); s != 422 || !strings.Contains(b, "antes de empezar") {
		t.Errorf("al revés: %d %s", s, b)
	}
	if s, b := crear(adm, map[string]any{"desde": dia(-3), "hasta": dia(-1)}); s != 422 {
		t.Errorf("uno que ya pasó: %d %s", s, b)
	}
	if s, b := crear(adm, map[string]any{"desde": dia(0), "hasta": dia(1), "sucursal": "aserradero", "motivo": "por inventario"}); s != 200 {
		t.Fatalf("el de hoy: %d %s", s, b)
	}
	if s, b := crear(adm, map[string]any{"desde": dia(4), "hasta": dia(10), "motivo": "por vacaciones"}); s != 200 {
		t.Fatalf("el de la semana que viene: %d %s", s, b)
	}
	if s, b := crear(adm, map[string]any{"desde": dia(20), "hasta": dia(21)}); s != 200 {
		t.Fatalf("el lejano: %d %s", s, b)
	}
	if s, b := crear(adm, map[string]any{"desde": dia(1), "hasta": dia(1), "sucursal": "no-existe"}); s != 422 {
		t.Errorf("sucursal que no existe: %d %s", s, b)
	}
	// El horario reducido (quinta tanda, 83): la hora se valida.
	if s, b := crear(adm, map[string]any{"desde": dia(30), "hasta": dia(30), "cierraA": "25"}); s != 422 || !strings.Contains(b, "entre las 8 y las 22") {
		t.Errorf("hora mala: %d %s", s, b)
	}

	_, crudo := pedir(t, anon, "GET", u+"contenido/cierres", nil)
	var avisar []Cierre
	if err := json.Unmarshal(crudo, &avisar); err != nil {
		t.Fatal(err, string(crudo))
	}
	if len(avisar) != 2 {
		t.Fatalf("el sitio avisa los de hoy y la semana, no el lejano: %+v", avisar)
	}
	if avisar[0].Fase != "durante" || avisar[0].SucursalNombre == nil || *avisar[0].SucursalNombre != "Aserradero" || avisar[0].Vuelta != dia(2) {
		t.Errorf("el de hoy: %+v", avisar[0])
	}
	if avisar[1].Fase != "antes" || avisar[1].Sucursal != nil || avisar[1].Motivo != "por vacaciones" {
		t.Errorf("el de la semana que viene: %+v", avisar[1])
	}

	// Pasado el último día deja de salir solo.
	if _, err := e.pool.Exec(context.Background(), `update cierres_del_local set desde = desde - 5, hasta = hasta - 5 where sucursal = 'aserradero'`); err != nil {
		t.Fatal(err)
	}
	_, crudo = pedir(t, anon, "GET", u+"contenido/cierres", nil)
	avisar = nil
	_ = json.Unmarshal(crudo, &avisar)
	if len(avisar) != 1 || avisar[0].Motivo != "por vacaciones" {
		t.Errorf("tras terminar el de hoy: %+v", avisar)
	}

	// El panel ve todos, y borrar deja rastro en la bitácora.
	_, crudo = pedir(t, adm, "GET", u+"admin/contenido/cierres", nil)
	var todos []Cierre
	_ = json.Unmarshal(crudo, &todos)
	if len(todos) != 3 {
		t.Fatalf("el panel: %+v", todos)
	}
	if s, _ := pedir(t, adm, "DELETE", u+"admin/contenido/cierres/"+todos[len(todos)-1].ID, nil); s != 204 {
		t.Errorf("borrar: %d", s)
	}
	var anotados int
	if err := e.pool.QueryRow(context.Background(), `select count(*) from audit_log where entidad = 'cierre_local'`).Scan(&anotados); err != nil {
		t.Fatal(err)
	}
	if anotados != 4 {
		t.Errorf("en la bitácora: %d líneas, se esperaban 3 altas y 1 baja", anotados)
	}
}

// Casos, quinta tanda, 83: «el 24 abrimos hasta las 13» se guarda con su
// hora y el sitio la recibe.
func TestHorarioReducido(t *testing.T) {
	e := armar(t)
	adm := e.cliente(t, "admin-reducido@prueba.test", "admin")
	u := e.srv.URL + "/api/v1/"
	manana := time.Now().In(argentina).AddDate(0, 0, 1).Format("2006-01-02")
	if s, b := pedir(t, adm, "POST", u+"admin/contenido/cierres", map[string]any{"desde": manana, "hasta": manana, "motivo": "por Nochebuena", "cierraA": "13"}); s != 200 {
		t.Fatalf("crear: %d %s", s, b)
	}
	_, crudo := pedir(t, &http.Client{}, "GET", u+"contenido/cierres", nil)
	var avisar []Cierre
	_ = json.Unmarshal(crudo, &avisar)
	if len(avisar) != 1 || avisar[0].CierraA == nil || *avisar[0].CierraA != "13:00" || avisar[0].Motivo != "por Nochebuena" {
		t.Fatalf("el sitio: %s", crudo)
	}
}

