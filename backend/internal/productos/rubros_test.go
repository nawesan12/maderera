package productos

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// Renombrar, ordenar, pasar a otra categoría y borrar una subcategoría
// (pedido de la clienta del 8/12/2026), con lo que no se tiene que poder.
func TestEditarRubros(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	ven := e.staff(t, "vendedor@prueba.test", "vendedor")
	dep := e.staff(t, "deposito@prueba.test", "deposito")
	u := e.srv.URL + "/api/v1/admin/"

	var otra string
	_ = e.pool.QueryRow(ctx, `insert into categories (slug, name, description) values ('ferreteria', 'Ferretería', '') returning id`).Scan(&otra)

	crear := func(cat, nombre string) string {
		t.Helper()
		c, b := pedir(t, ven, "POST", u+"rubros", map[string]string{"categoryId": cat, "name": nombre})
		if c != 201 {
			t.Fatalf("crear %s: %d %s", nombre, c, b)
		}
		var r struct{ ID string }
		_ = json.Unmarshal([]byte(b), &r)
		return r.ID
	}
	fen, mdf, mel := crear(e.cat, "Fenolicos"), crear(e.cat, "MDF"), crear(e.cat, "Melaminas")

	// Dos productos en Fenólicos, con el rubro también como texto.
	ids := []string{}
	for _, n := range []string{"Fenólico 18", "Fenólico 15"} {
		_, b := pedir(t, ven, "POST", u+"productos", e.ficha(n, map[string]string{"sku": GenerarSlug(n)}))
		var p struct{ ID string }
		_ = json.Unmarshal([]byte(b), &p)
		ids = append(ids, p.ID)
	}
	if _, err := e.pool.Exec(ctx, `update products set subcategory_id = $1, subcategory = 'Fenolicos' where id = any($2)`, fen, ids); err != nil {
		t.Fatal(err)
	}

	// El depósito no entra.
	if c, _ := pedir(t, dep, "PUT", u+"rubros/"+fen, map[string]string{"name": "Fenólicos"}); c != 403 {
		t.Errorf("depósito renombrando: %d", c)
	}

	// Renombrar: el slug queda y el texto de los productos sigue al nombre.
	if c, b := pedir(t, ven, "PUT", u+"rubros/"+fen, map[string]string{"name": "Fenólicos"}); c != 204 {
		t.Fatalf("renombrar: %d %s", c, b)
	}
	var slug, texto string
	_ = e.pool.QueryRow(ctx, `select slug from subcategories where id = $1`, fen).Scan(&slug)
	_ = e.pool.QueryRow(ctx, `select subcategory from products where id = $1`, ids[0]).Scan(&texto)
	if slug != "fenolicos" || texto != "Fenólicos" {
		t.Errorf("después de renombrar: slug %q, texto %q", slug, texto)
	}
	if c, b := pedir(t, ven, "PUT", u+"rubros/"+mdf, map[string]string{"name": "melaminas"}); c != 422 || !strings.Contains(b, "ya tiene una subcategoría") {
		t.Errorf("renombrar a uno que ya está: %d %s", c, b)
	}
	if c, _ := pedir(t, ven, "PUT", u+"rubros/"+mdf, map[string]string{"name": "x"}); c != 422 {
		t.Errorf("nombre corto: %d", c)
	}
	// Crear con el nombre de una renombrada tampoco, aunque el slug esté libre.
	if c, b := pedir(t, ven, "POST", u+"rubros", map[string]string{"categoryId": e.cat, "name": "FENÓLICOS"}); c != 422 {
		t.Errorf("crear repetida por nombre: %d %s", c, b)
	}

	// Ordenar: tienen que venir todas.
	if c, b := pedir(t, ven, "PUT", u+"categorias/"+e.cat+"/orden-de-rubros", map[string][]string{"ids": {mel, fen}}); c != 409 {
		t.Errorf("ordenar con una de menos: %d %s", c, b)
	}
	if c, b := pedir(t, ven, "PUT", u+"categorias/"+e.cat+"/orden-de-rubros", map[string][]string{"ids": {mel, fen, mdf}}); c != 204 {
		t.Fatalf("ordenar: %d %s", c, b)
	}
	_, b := pedir(t, ven, "GET", u+"rubros/por-categoria", nil)
	if i, j, k := strings.Index(b, "Melaminas"), strings.Index(b, "Fenólicos"), strings.Index(b, "MDF"); !(i < j && j < k) {
		t.Errorf("el orden no quedó: %s", b)
	}

	// Mover a Ferretería con sus productos; queda al final de allá.
	if c, b := pedir(t, ven, "POST", u+"rubros/"+fen+"/mover", map[string]string{"categoryId": e.cat}); c != 422 || !strings.Contains(b, "Ya está en esa categoría") {
		t.Errorf("mover a la misma: %d %s", c, b)
	}
	crear(otra, "Tornillos")
	if c, b := pedir(t, ven, "POST", u+"rubros/"+fen+"/mover", map[string]string{"categoryId": otra}); c != 200 || !strings.Contains(b, `quedó en Ferretería con sus 2 productos`) {
		t.Fatalf("mover: %d %s", c, b)
	}
	var cat string
	var orden int
	_ = e.pool.QueryRow(ctx, `select category_id::text from products where id = $1`, ids[0]).Scan(&cat)
	_ = e.pool.QueryRow(ctx, `select sort_order from subcategories where id = $1`, fen).Scan(&orden)
	if cat != otra || orden != 1 {
		t.Errorf("después de mover: categoría %s, orden %d", cat, orden)
	}
	// Si allá ya hay una con la misma dirección, no.
	dup := crear(e.cat, "Fenólicos")
	if c, b := pedir(t, ven, "POST", u+"rubros/"+dup+"/mover", map[string]string{"categoryId": otra}); c != 422 || !strings.Contains(b, "ya tiene una subcategoría") {
		t.Errorf("mover sobre una igual: %d %s", c, b)
	}

	// Borrar: con productos pide destino; con destino los pasa.
	if c, b := pedir(t, ven, "DELETE", u+"rubros/"+fen, nil); c != 409 || !strings.Contains(b, "tiene 2 productos") {
		t.Errorf("borrar con productos: %d %s", c, b)
	}
	if c, _ := pedir(t, ven, "DELETE", u+"rubros/"+fen+"?destino="+fen, nil); c != 422 {
		t.Errorf("borrar pasándolos a sí misma: %d", c)
	}
	if c, b := pedir(t, ven, "DELETE", u+"rubros/"+fen+"?destino="+mdf, nil); c != 200 || !strings.Contains(b, `2 productos pasaron a \"MDF\" de Placas`) {
		t.Fatalf("borrar con destino: %d %s", c, b)
	}
	var rubro string
	_ = e.pool.QueryRow(ctx, `select category_id::text, subcategory_id::text, subcategory from products where id = $1`, ids[0]).Scan(&cat, &rubro, &texto)
	if cat != e.cat || rubro != mdf || texto != "MDF" {
		t.Errorf("el producto después de borrar: %s %s %s", cat, rubro, texto)
	}
	if c, b := pedir(t, ven, "DELETE", u+"rubros/"+mel, nil); c != 200 || !strings.Contains(b, "ya no está") {
		t.Errorf("borrar vacía: %d %s", c, b)
	}
	if c, _ := pedir(t, ven, "DELETE", u+"rubros/"+mel, nil); c != 404 {
		t.Errorf("borrar dos veces: %d", c)
	}

	// La bitácora lo cuenta.
	var n int
	_ = e.pool.QueryRow(ctx, `select count(*) from audit_log where descripcion like '%subcategoría%'`).Scan(&n)
	if n < 8 {
		t.Errorf("bitácora: %d líneas", n)
	}

	// El listado del panel filtra por subcategoría.
	if _, b := pedir(t, ven, "GET", u+"productos?rubro="+mdf, nil); !strings.Contains(b, `"total":2`) {
		t.Errorf("listado por rubro: %s", b)
	}
	if _, b := pedir(t, ven, "GET", u+"productos?rubro=cualquiera", nil); !strings.Contains(b, `"total":0`) {
		t.Errorf("listado por rubro inválido: %s", b)
	}
}
