package cuentas

import (
	"context"
	"strings"
	"testing"

	"mjbj/internal/sqlc"
)

// Unir dos fichas (31/12/2026), por la API: solo el admin; buscar la otra,
// ver qué se muda y unir eligiendo cuál queda.
func TestUnirFichasPorLaAPI(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	adm := e.staff(t, "admin@prueba.test", sqlc.StaffRoleAdmin)
	ven := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	u := e.srv.URL + "/api/v1/admin/clientes/"
	var uno, dos string
	_ = e.pool.QueryRow(ctx, `insert into customers (nombre, telefono) values ('Herrería Sosa', '223 555-1234') returning id`).Scan(&uno)
	_ = e.pool.QueryRow(ctx, `insert into customers (nombre, email) values ('Juan Sosa', 'juan@sosa.test') returning id`).Scan(&dos)
	_, _ = e.pool.Exec(ctx, `insert into account_movements (customer_id, tipo, monto) values ($1, 'compra', 700)`, dos)

	for _, r := range [][2]string{{"GET", u + uno + "/unir?con=" + dos}, {"GET", u + uno + "/unir/candidatas?busqueda=sosa"}} {
		if c, _ := pedir(t, ven, r[0], r[1], nil); c != 403 {
			t.Errorf("el vendedor %s: %d", r[1], c)
		}
	}
	if c, _ := pedir(t, ven, "POST", u+uno+"/unir", map[string]string{"con": dos, "queda": uno}); c != 403 {
		t.Errorf("el vendedor unió: %d", c)
	}

	c, b := pedir(t, adm, "GET", u+uno+"/unir/candidatas?busqueda=sosa", nil)
	if c != 200 || !strings.Contains(b, dos) || strings.Contains(b, `"id":"`+uno+`"`) {
		t.Fatalf("candidatas: %d %s", c, b)
	}
	c, b = pedir(t, adm, "GET", u+uno+"/unir?con="+dos, nil)
	if c != 200 || !strings.Contains(b, `"saldo":700`) || !strings.Contains(b, `"movimientos":1`) {
		t.Fatalf("vista previa: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "POST", u+uno+"/unir", map[string]string{"con": dos, "queda": "00000000-0000-0000-0000-000000000000"}); c != 422 {
		t.Fatalf("una tercera que queda: %d %s", c, b)
	}
	// Queda la otra: la que se estaba mirando es la que sale.
	c, b = pedir(t, adm, "POST", u+uno+"/unir", map[string]string{"con": dos, "queda": dos})
	if c != 200 || !strings.Contains(b, `"id":"`+dos+`"`) {
		t.Fatalf("unir: %d %s", c, b)
	}
	var activa bool
	var tel string
	_ = e.pool.QueryRow(ctx, `select (select active from customers where id = $1), (select telefono from customers where id = $2)`, uno, dos).Scan(&activa, &tel)
	if activa || tel != "223 555-1234" {
		t.Fatalf("después de unir: activa %v, teléfono %q", activa, tel)
	}
}
