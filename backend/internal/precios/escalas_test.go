package precios

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// Los descuentos por cantidad se cargan desde el panel (panel sin
// objeciones, 17/12/2026): antes solo se podían escribir en la base. Solo el
// admin, no en la lista general, y con números que tengan sentido.
func TestEscalasDeVolumenDesdeElPanel(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", "admin")
	ven := e.staff(t, "vendedor@prueba.test", "vendedor")
	u := e.srv.URL + "/api/v1/admin/precios/escalas"
	var cat string
	if err := e.pool.QueryRow(context.Background(), `select id::text from categories limit 1`).Scan(&cat); err != nil {
		t.Fatal(err)
	}

	if c, _ := pedir(t, ven, "POST", u, map[string]string{"listaId": e.profesional, "desde": "10", "porcentaje": "5"}); c != 403 {
		t.Errorf("el vendedor cargó un descuento: %d", c)
	}
	if c, b := pedir(t, adm, "POST", u, map[string]string{"listaId": e.general, "desde": "10", "porcentaje": "5"}); c != 422 || !strings.Contains(b, "lista general") {
		t.Errorf("en la general: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "POST", u, map[string]string{"listaId": e.profesional, "desde": "0", "porcentaje": "80"}); c != 422 || !strings.Contains(b, "unidades") || !strings.Contains(b, "50 %") {
		t.Errorf("números sin sentido: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "POST", u, map[string]string{"listaId": e.profesional, "desde": "10", "porcentaje": "5"}); c != 200 {
		t.Fatalf("toda la lista: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "POST", u, map[string]string{"listaId": e.profesional, "categoriaId": cat, "desde": "20", "porcentaje": "7,5"}); c != 200 {
		t.Fatalf("una categoría: %d %s", c, b)
	}
	_, b := pedir(t, adm, "GET", u, nil)
	var escalas []Escala
	if err := json.Unmarshal([]byte(b), &escalas); err != nil || len(escalas) != 2 {
		t.Fatalf("lista: %s", b)
	}
	if escalas[0].Categoria != nil || escalas[0].Desde != 10 || escalas[1].Categoria == nil || escalas[1].Porcent != 7.5 {
		t.Errorf("orden o valores: %s", b)
	}
	if c, _ := pedir(t, adm, "DELETE", u+"/"+escalas[0].ID, nil); c != 200 {
		t.Errorf("borrar: %d", c)
	}
	if c, _ := pedir(t, adm, "DELETE", u+"/"+escalas[0].ID, nil); c != 404 {
		t.Errorf("borrar dos veces: %d", c)
	}
	var anotadas int
	_ = e.pool.QueryRow(context.Background(), `select count(*)::int from audit_log where descripcion like 'Descuento por cantidad%' or descripcion like 'Borró un descuento por cantidad%'`).Scan(&anotadas)
	if anotadas != 3 {
		t.Errorf("bitácora: %d", anotadas)
	}
}
