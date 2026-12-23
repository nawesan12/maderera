package pedidos

import (
	"encoding/json"
	"strings"
	"testing"

	"mjbj/internal/sqlc"
)

// **El presupuesto que se vuelve a guardar (revisión del 23/12).** La señal
// se corta después de que Go guardó el presupuesto; la pantalla decía «no se
// guardó» y el segundo toque cargaba otro con el número siguiente. Con la
// clave del formulario, cinco envíos a la vez son uno solo y todos devuelven
// el mismo; la misma clave con otros renglones se rechaza.
func TestElMismoPresupuestoCincoVecesEsUno(t *testing.T) {
	e := armar(t)
	ven, _ := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	u := e.srv.URL + "/api/v1/admin/presupuestos"
	const clave = "1c2d3e4f-5a6b-4c7d-8e9f-0a1b2c3d4e5f"
	cuerpo := e.alta("Juan Pérez", 3, nil)
	cuerpo["clave"] = clave
	const n = 5
	ids := make([]string, n)
	aLaVez(n, func(i int) {
		c, b := pedir(t, ven, "POST", u, cuerpo)
		if c != 200 {
			t.Errorf("presupuesto %d: %d %s", i, c, b)
			return
		}
		var r struct{ ID string }
		_ = json.Unmarshal([]byte(b), &r)
		ids[i] = r.ID
	})
	if q := e.numero(t, `select count(*) from quotes`); q != 1 {
		t.Fatalf("presupuestos: %v", q)
	}
	for _, id := range ids {
		if id != ids[0] || id == "" {
			t.Fatalf("ids distintos: %v", ids)
		}
	}

	// La misma clave con otra cantidad: no es el reintento.
	otro := e.alta("Juan Pérez", 4, nil)
	otro["clave"] = clave
	if c, b := pedir(t, ven, "POST", u, otro); c != 409 || !strings.Contains(b, "ya se guardó como P-") ||
		!strings.Contains(b, "con otros datos") {
		t.Fatalf("otros datos: %d %s", c, b)
	}
	// Sin clave, como antes: cada envío es otro.
	for range 2 {
		if c, b := pedir(t, ven, "POST", u, e.alta("Juan Pérez", 3, nil)); c != 200 {
			t.Fatalf("sin clave: %d %s", c, b)
		}
	}
	if q := e.numero(t, `select count(*) from quotes`); q != 3 {
		t.Fatalf("sin clave: %v", q)
	}
}

// La búsqueda de pedidos trae los 300 más nuevos y uno más si hay más
// (revisión del 23/12): antes cortaba en 300 y la pantalla no sabía que
// quedaban afuera.
func TestLaBusquedaDePedidosAvisaElTope(t *testing.T) {
	e := armar(t)
	if _, err := e.pool.Exec(t.Context(), `insert into orders (numero, contacto_nombre, created_at)
		select 'PED-' || lpad(n::text, 5, '0'), 'Juan', now() - n * interval '1 minute' from generate_series(1, 305) n`); err != nil {
		t.Fatal(err)
	}
	v, err := e.s.ListarPedidos(t.Context(), Filtros{Busqueda: "PED-"})
	if err != nil {
		t.Fatal(err)
	}
	if len(v) != TopeSinVista+1 || v[0].Numero != "PED-00001" {
		t.Fatalf("trajo %d, el primero %s", len(v), v[0].Numero)
	}
	if v, _ = e.s.ListarPedidos(t.Context(), Filtros{Busqueda: "PED-0000"}); len(v) != 9 {
		t.Fatalf("con pocos: %d", len(v))
	}
}
