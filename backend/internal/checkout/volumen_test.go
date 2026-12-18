package checkout

import (
	"reflect"
	"testing"
)

// Los tramos que muestra la ficha son los que aplica el carrito: la escala
// de la medida le gana a la de la categoría y esa a la de todo el catálogo,
// y un escalón que no cambia el porcentaje no se repite.
func TestTramosDeVolumen(t *testing.T) {
	p := func(s string) *string { return &s }
	escalas := []EscalaDeVolumen{
		{ID: "1", DesdeCantidad: 10, Porcentaje: 3},                          // todo el catálogo
		{ID: "2", CategoryID: p("placas"), DesdeCantidad: 10, Porcentaje: 5}, // la categoría
		{ID: "3", CategoryID: p("placas"), DesdeCantidad: 50, Porcentaje: 8},
		{ID: "4", VariantID: p("fen18"), DesdeCantidad: 20, Porcentaje: 12}, // la medida
		{ID: "5", CategoryID: p("molduras"), DesdeCantidad: 5, Porcentaje: 4},
		{ID: "6", CategoryID: p("placas"), DesdeCantidad: 100, Porcentaje: 0}, // apagada
	}
	casos := []struct {
		variante, categoria string
		quiero              []TramoDeVolumen
	}{
		// Una placa cualquiera: 5 % desde 10 y 8 % desde 50.
		{"mdf", "placas", []TramoDeVolumen{{10, 5}, {50, 8}}},
		// La FEN18 tiene la suya desde 20: antes, la de la categoría.
		{"fen18", "placas", []TramoDeVolumen{{10, 5}, {20, 12}}},
		// Otra categoría sin escala propia: la general.
		{"tirante", "maderas", []TramoDeVolumen{{10, 3}}},
		// Molduras: 4 % desde 5; desde 10 sigue la suya, más específica.
		{"zocalo", "molduras", []TramoDeVolumen{{5, 4}}},
	}
	for _, c := range casos {
		got := TramosDeVolumen(escalas, p(c.variante), p(c.categoria))
		if !reflect.DeepEqual(got, c.quiero) {
			t.Errorf("%s/%s: %+v, quiero %+v", c.variante, c.categoria, got, c.quiero)
		}
		// Lo que dice cada tramo es lo que cobra el carrito con esa cantidad.
		for _, tr := range got {
			if d := DescuentoPorVolumen(escalas, ContextoDescuento{VariantID: p(c.variante), CategoryID: p(c.categoria), Cantidad: tr.Desde}); d != tr.Porcentaje {
				t.Errorf("%s: el carrito da %v con %v", c.variante, d, tr.Desde)
			}
		}
	}
	if got := TramosDeVolumen(nil, p("x"), p("y")); len(got) != 0 {
		t.Errorf("sin escalas: %+v", got)
	}
}

// La ruta la usa solo el servidor de Next, con la lista de la sesión, y
// trae solo las medidas que tienen algún tramo.
func TestEscalasPorVarianteDeUnaLista(t *testing.T) {
	e := armar(t)
	anon := e.anonimo()
	pro := e.id(t, `insert into price_lists (slug, name) values ('profesional', 'Profesional') returning id`)
	cat := e.id(t, `select category_id::text from products where slug = 'fenolico'`)
	e.exec(t, `insert into volume_discounts (price_list_id, category_id, desde_cantidad, porcentaje, activo) values ($1, $2, 10, 5, true)`, pro, cat)
	e.exec(t, `insert into volume_discounts (price_list_id, variant_id, desde_cantidad, porcentaje, activo) values ($1, $2, 40, 9, false)`, pro, e.placa)
	u := e.srv.URL + "/api/v1/interno/escalas-de-volumen?lista=" + pro
	if c, _ := pedir(t, anon, "GET", u, nil); c != 403 {
		t.Fatalf("sin el secreto: %d", c)
	}
	c, b := pedir(t, anon, "GET", u, nil, "Authorization", "Bearer "+secretoInterno)
	m := leer[map[string][]TramoDeVolumen](t, b)
	if c != 200 || len(m) != 2 || !reflect.DeepEqual(m[e.placa], []TramoDeVolumen{{10, 5}}) || !reflect.DeepEqual(m[e.tirante], []TramoDeVolumen{{10, 5}}) {
		t.Fatalf("tramos: %d %s", c, b)
	}
	// La general no tiene escalas; una lista que no es un id, tampoco.
	general := e.id(t, `select id::text from price_lists where slug = 'general'`)
	for _, l := range []string{general, "cualquiera"} {
		if c, b := pedir(t, anon, "GET", e.srv.URL+"/api/v1/interno/escalas-de-volumen?lista="+l, nil, "Authorization", "Bearer "+secretoInterno); c != 200 || b != "{}\n" {
			t.Fatalf("%s: %d %s", l, c, b)
		}
	}
}
