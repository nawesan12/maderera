package productos

import (
	"context"
	"strings"
	"testing"

	"mjbj/internal/sqlc"
)

// Casos de la dueña, 2: desde la ficha, un toque deja el producto a la venta,
// para consultar u oculto; queda en la bitácora y el depósito no puede.
func TestEnElSitio(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	var id string
	if err := e.pool.QueryRow(ctx, `insert into products (slug, name, category_id, description) values ('osb', 'OSB', $1, '') returning id`, e.cat).Scan(&id); err != nil {
		t.Fatal(err)
	}
	adm := e.staff(t, "admin-sitio@prueba.test", sqlc.StaffRoleAdmin)
	dep := e.staff(t, "deposito-sitio@prueba.test", sqlc.StaffRoleDeposito)
	u := e.srv.URL + "/api/v1/admin/productos/" + id
	estado := func() (bool, bool) {
		var activo, consulta bool
		if err := e.pool.QueryRow(ctx, `select active, solo_consulta from products where id = $1`, id).Scan(&activo, &consulta); err != nil {
			t.Fatal(err)
		}
		return activo, consulta
	}
	if c, _ := pedir(t, dep, "POST", u+"/en-el-sitio", map[string]string{"modo": "oculto"}); c != 403 {
		t.Errorf("el depósito lo cambió: %d", c)
	}
	if c, b := pedir(t, adm, "POST", u+"/en-el-sitio", map[string]string{"modo": "consulta"}); c != 204 {
		t.Fatalf("consulta: %d %s", c, b)
	}
	if a, c := estado(); !a || !c {
		t.Errorf("consulta: activo %v, consulta %v", a, c)
	}
	if _, b := pedir(t, adm, "GET", u, nil); !strings.Contains(b, `"soloConsulta":true`) {
		t.Errorf("la ficha no lo dice: %s", b)
	}
	if c, _ := pedir(t, adm, "POST", u+"/en-el-sitio", map[string]string{"modo": "oculto"}); c != 204 {
		t.Fatal(c)
	}
	if a, c := estado(); a || c {
		t.Errorf("oculto: activo %v, consulta %v", a, c)
	}
	if c, _ := pedir(t, adm, "POST", u+"/en-el-sitio", map[string]string{"modo": "vende"}); c != 204 {
		t.Fatal(c)
	}
	if a, c := estado(); !a || c {
		t.Errorf("vende: activo %v, consulta %v", a, c)
	}
	if c, _ := pedir(t, adm, "POST", u+"/en-el-sitio", map[string]string{"modo": "otro"}); c != 400 && c != 422 {
		t.Errorf("modo inválido: %d", c)
	}
	var n int
	_ = e.pool.QueryRow(ctx, `select count(*) from audit_log where entidad = 'producto' and entidad_id = $1`, id).Scan(&n)
	if n != 3 {
		t.Errorf("en la bitácora: %d", n)
	}
}

// Casos de la dueña, 6: el orden de las fotos se elige desde el teléfono, de
// a un lugar; en los bordes no pasa nada.
func TestMoverImagen(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	var prod string
	if err := e.pool.QueryRow(ctx, `insert into products (slug, name, category_id, description) values ('mdf', 'MDF', $1, '') returning id`, e.cat).Scan(&prod); err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 3)
	for i := range ids {
		if err := e.pool.QueryRow(ctx, `insert into product_images (product_id, url, sort_order) values ($1, $2, $3) returning id`,
			prod, "/subidas/f"+string(rune('a'+i))+".webp", i).Scan(&ids[i]); err != nil {
			t.Fatal(err)
		}
	}
	adm := e.staff(t, "admin-fotos@prueba.test", sqlc.StaffRoleAdmin)
	orden := func() string {
		var o string
		_ = e.pool.QueryRow(ctx, `select string_agg(url, ',' order by sort_order) from product_images where product_id = $1`, prod).Scan(&o)
		return o
	}
	mover := func(id string, hacia int) int {
		c, _ := pedir(t, adm, "POST", e.srv.URL+"/api/v1/admin/imagenes/"+id+"/mover", map[string]int{"hacia": hacia})
		return c
	}
	if c := mover(ids[2], -1); c != 200 {
		t.Fatal(c)
	}
	if o := orden(); o != "/subidas/fa.webp,/subidas/fc.webp,/subidas/fb.webp" {
		t.Errorf("después de subir la c: %s", o)
	}
	if c := mover(ids[2], -1); c != 200 || orden() != "/subidas/fc.webp,/subidas/fa.webp,/subidas/fb.webp" {
		t.Errorf("la c principal: %d %s", c, orden())
	}
	if c := mover(ids[2], -1); c != 200 || orden() != "/subidas/fc.webp,/subidas/fa.webp,/subidas/fb.webp" {
		t.Errorf("en el borde no cambia: %d %s", c, orden())
	}
	if c := mover(ids[0], 2); c != 400 && c != 422 {
		t.Errorf("dos lugares: %d", c)
	}
}
