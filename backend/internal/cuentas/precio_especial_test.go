package cuentas

import (
	"context"
	"strings"
	"testing"

	"mjbj/internal/precios"
	"mjbj/internal/sqlc"
)

// «A este cliente grande le hago un precio especial» (casos de la dueña, 12):
// un porcentaje propio desde la ficha es una lista derivada del cliente, y el
// precio de lista que usan el mostrador y los pedidos sale de ahí.
func TestPrecioEspecialDelCliente(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	adm := e.staff(t, "admin@prueba.test", sqlc.StaffRoleAdmin)
	ven := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	u := e.srv.URL + "/api/v1/admin/clientes/"
	uno := func(sql string, args ...any) string {
		t.Helper()
		var s string
		if err := e.pool.QueryRow(ctx, sql, args...).Scan(&s); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return s
	}
	general := uno(`insert into price_lists (slug, name, is_default) values ('general', 'General', true) returning id::text`)
	cat := uno(`insert into categories (slug, name, description) values ('placas', 'Placas', '') returning id`)
	prod := uno(`insert into products (slug, name, category_id, description, unit) values ('fenolico', 'Fenólico', $1, '', 'placa') returning id`, cat)
	placa := uno(`insert into product_variants (product_id, sku, label) values ($1, 'FEN18', '18 mm') returning id::text`, prod)
	if _, err := e.pool.Exec(ctx, `insert into price_list_items (price_list_id, variant_id, price) values ($1, $2, 1000)`, general, placa); err != nil {
		t.Fatal(err)
	}
	constructora := uno(`insert into customers (nombre) values ('Constructora del Sur') returning id::text`)
	otro := uno(`insert into customers (nombre) values ('Otro') returning id::text`)

	precioDe := func(cliente string) float64 {
		t.Helper()
		l, err := precios.ListaDelCliente(ctx, e.pool, &cliente)
		if err != nil {
			t.Fatal(err)
		}
		p, err := precios.PreciosDeLista(ctx, e.pool, []precios.RenglonConVariante{{VariantID: &placa}}, l)
		if err != nil || p[0] == nil {
			t.Fatalf("precio: %v %v", err, p)
		}
		return *p[0]
	}

	if c, _ := pedir(t, ven, "PUT", u+constructora+"/precio", map[string]any{"porcentaje": 10}); c != 403 {
		t.Fatalf("el vendedor pone precios especiales: %d", c)
	}
	if c, b := pedir(t, adm, "PUT", u+constructora+"/precio", map[string]any{"porcentaje": 60}); c != 422 || !strings.Contains(b, "50 %") {
		t.Fatalf("60 %%: %d %s", c, b)
	}
	c, b := pedir(t, adm, "PUT", u+constructora+"/precio", map[string]any{"porcentaje": 10})
	if c != 200 || !strings.Contains(b, "10 % menos") {
		t.Fatalf("10 %%: %d %s", c, b)
	}
	if p := precioDe(constructora); p != 900 {
		t.Errorf("con 10 %% menos: %v", p)
	}
	propia := uno(`select price_list_id::text from customers where id = $1`, constructora)
	// Cambiar el porcentaje usa la misma lista, no crea otra.
	if c, _ := pedir(t, adm, "PUT", u+constructora+"/precio", map[string]any{"porcentaje": 12.5}); c != 200 {
		t.Fatal("12,5 %")
	}
	if p := precioDe(constructora); p != 875 || uno(`select price_list_id::text from customers where id = $1`, constructora) != propia {
		t.Errorf("12,5 %%: %v", p)
	}
	// La de un cliente no se le asigna a otro.
	if c, b := pedir(t, adm, "PUT", u+otro+"/precio", map[string]any{"lista": propia}); c != 422 || !strings.Contains(b, "otro cliente") {
		t.Errorf("la lista de otro: %d %s", c, b)
	}
	// Vuelve a la general.
	if c, _ := pedir(t, adm, "PUT", u+constructora+"/precio", map[string]any{"lista": nil}); c != 200 {
		t.Fatal("a la general")
	}
	if p := precioDe(constructora); p != 1000 {
		t.Errorf("con la general: %v", p)
	}
	if n := uno(`select count(*)::text from audit_log where entidad = 'cliente' and entidad_id = $1`, constructora); n != "3" {
		t.Errorf("bitácora: %s", n)
	}
}
