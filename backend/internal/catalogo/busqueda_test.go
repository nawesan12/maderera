package catalogo

import (
	"context"
	"reflect"
	"testing"
)

func TestTerminosDeBusqueda(t *testing.T) {
	casos := map[string][]string{
		"fenolico 18 mm":        {"fenolico", "18mm"},
		"placa de 18":           {"placa", "18"},
		"mdf 15mm.":             {"mdf", "15mm"},
		"tirante 3 metros":      {"tirante", "3m"},
		"pino 2x4":              {"pino", "2x4"},
		"m.d.f":                 {"mdf"},
		"o.s.b. 18":             {"osb", "18"},
		"machimbre 1/2 pulgada": {"machimbre", "1/2"},
	}
	for entrada, quiero := range casos {
		if got := terminosDeBusqueda(entrada); !reflect.DeepEqual(got, quiero) {
			t.Errorf("%q: %v, quiero %v", entrada, got, quiero)
		}
	}
	if r := raizDeBusqueda("pinos"); r != "pino" {
		t.Errorf("pinos: %q", r)
	}
	if r := raizDeBusqueda("tablones"); r != "tablon" {
		t.Errorf("tablones: %q", r)
	}
}

// Caso 32: las búsquedas típicas del cliente encuentran el producto.
func TestBusquedasDelCliente(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	q := func(sql string, args ...any) string {
		var id string
		if err := e.pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return id
	}
	cat := q(`insert into categories (slug, name, description) values ('placas', 'Placas', '') returning id`)
	fen := q(`insert into products (slug, name, category_id, description) values ('fenolico', 'Fenólico', $1, 'Placa para encofrado') returning id`, cat)
	mdf := q(`insert into products (slug, name, category_id, description) values ('mdf', 'MDF', $1, '') returning id`, cat)
	yeso := q(`insert into products (slug, name, category_id, description) values ('yeso', 'Placa de Yeso', $1, '') returning id`, cat)
	mel := q(`insert into products (slug, name, category_id, description) values ('melamina', 'Melamina', $1, '') returning id`, cat)
	q(`insert into product_variants (product_id, sku, label) values ($1, 'F18', '2440 x 1220 mm · 18 mm') returning id`, fen)
	q(`insert into product_variants (product_id, sku, label) values ($1, 'M3', '2600 x 1830 mm · 3 mm') returning id`, mdf)
	q(`insert into product_variants (product_id, sku, label) values ($1, 'Y12', '1200 x 2400 mm · 12,5 mm') returning id`, yeso)
	q(`insert into product_variants (product_id, sku, label) values ($1, 'MB18', 'Blanco · 18 mm') returning id`, mel)
	// Casos del cliente web (1 y 15): lo que dice «Usos» y la forma
	// («plancha») al lado del material.
	q(`update products set usos = 'Muebles de baño y cocina' where id = $1 returning id`, mel)
	tab := q(`insert into categories (slug, name, description) values ('tableros', 'Tableros', '') returning id`)
	chp := q(`insert into products (slug, name, category_id, description) values ('chapadur', 'Chapadur', $1, '') returning id`, tab)
	q(`insert into product_variants (product_id, sku, label) values ($1, 'CH3', '3 mm') returning id`, chp)
	// Clientes del sitio (2/1/2027): la pulgada del machimbre.
	mac := q(`insert into products (slug, name, category_id, description) values ('machimbre', 'Machimbre Pino', $1, '') returning id`, tab)
	q(`insert into product_variants (product_id, sku, label) values ($1, 'MA12', '1/2" x 4"') returning id`, mac)
	q(`insert into price_lists (slug, name, is_default) values ('general', 'General', true) returning id`)
	general, err := Nuevo(e.pool).General(ctx)
	if err != nil {
		t.Fatal(err)
	}
	casos := map[string][]string{
		"fenolico 18mm":       {"fenolico"},
		"fenolico 18 mm":      {"fenolico"},
		"Fenólicos":           {"fenolico"},
		"multilaminado":       {"fenolico"},
		"terciado 18":         {"fenolico"},
		"fenolco":             {"fenolico"},
		"fibrofacil":          {"mdf"},
		"durlock":             {"yeso"},
		"melamina blanca":     {"melamina"},
		"melaminas":           {"melamina"},
		"fenolico 15 mm":      {},
		"osb":                 {},
		"melamina baño":       {"melamina"},
		"Plancha de chapadur": {"chapadur"},
		"placa de yeso":       {"yeso"},
		"machimbre 1/2":       {"machimbre"},
		"machimbre 3/4":       {},
		"m.d.f":               {"mdf"},
	}
	for b, quiero := range casos {
		ps, err := Nuevo(e.pool).Claves(ctx, Filtros{Busqueda: b, Aproximada: true}, general)
		if err != nil {
			t.Fatalf("%q: %v", b, err)
		}
		got := []string{}
		for _, p := range ps {
			got = append(got, p.Slug)
		}
		if !reflect.DeepEqual(got, quiero) {
			t.Errorf("%q: %v, quiero %v", b, got, quiero)
		}
	}
}

// Con una búsqueda, lo que la nombra va primero (clientes del sitio, 2/1).
func TestOrdenDeLaBusqueda(t *testing.T) {
	ps := []ProductoListado{
		{ID: "1", Name: "Fenólico"},
		{ID: "2", Name: "Bisagra Cierre Suave"},
		{ID: "4", Name: "Placa de Yeso"},
		{ID: "3", Name: "Laca Poliuretánica"},
	}
	ordenar(ps, Filtros{Busqueda: "laca"})
	if ps[0].ID != "3" {
		t.Fatalf("laca: primero %q", ps[0].Name)
	}
	ordenar(ps, Filtros{Busqueda: "barniz"})
	if ps[0].ID != "3" {
		t.Fatalf("barniz (sinónimo): primero %q", ps[0].Name)
	}
	ordenar(ps, Filtros{})
	if ps[0].Name != "Bisagra Cierre Suave" {
		t.Fatalf("sin búsqueda, por nombre: %q", ps[0].Name)
	}
}
