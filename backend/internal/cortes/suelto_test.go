package cortes

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"mjbj/internal/jsmath"
)

// El corte suelto del panel con una placa del catálogo cobra como la
// calculadora del sitio y el carrito (cierre del 17/12/2026): la fracción que
// alcanza y todas las pasadas. Seguía con la media placa: tres piezas chicas
// se llevaban el material de regalo y cobraban solo el corte.
func TestElSueltoDelCatalogoCobraComoLaCalculadora(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	// La melamina se vende también en mitades y cuartos, con la media al 62,5 %.
	if _, err := e.pool.Exec(ctx, `update products set fracciones = '{1/2,1/4}', precio_media_pct = 62.5
		where id = (select product_id from product_variants where id = $1)`, e.melamina); err != nil {
		t.Fatal(err)
	}
	ven := e.staff(t, "vendedor@prueba.test", "vendedor")
	piezas := []any{pieza(600, 300, 3, "cantoLargo", 1)}
	// Sin cliente: la lista general, la misma que la calculadora del sitio.
	// La media elegida a mano no cuenta: la decide la compra.
	id := alta(t, e, ven, map[string]any{"contactoNombre": "Rodolfo", "materialDescripcion": "Melamina Blanca",
		"variantId": e.melamina, "mitad": "largo", "piezas": piezas})

	// El carrito (la calculadora del sitio) con el mismo despiece.
	code, b := pedir(t, http.DefaultClient, "POST", e.srv.URL+"/api/v1/cortes/cotizar", map[string]any{"variantId": e.melamina,
		"piezas": []any{map[string]any{"largoMm": 600, "anchoMm": 300, "cantidad": 3, "respetaVeta": 0, "cantoLargo": 1, "cantoAncho": 0}}})
	var cot map[string]any
	if code != 200 || json.Unmarshal([]byte(b), &cot) != nil {
		t.Fatalf("cotizar: %d %s", code, b)
	}

	f := leerFicha(t, e, ven, id)
	c := f["cuenta"].(map[string]any)
	compra, _ := f["compra"].(map[string]any)
	if f["modo"] != "suelto" || compra == nil {
		t.Fatalf("la ficha sin compra: %v %v", f["modo"], f["compra"])
	}
	if jsmath.Fijo2(c["total"].(float64)) != cot["total"] || compra["total"] != c["total"] {
		t.Errorf("la ficha cobra %v (compra %v) y la calculadora %v", c["total"], compra["total"], cot["total"])
	}
	placas := compra["placas"].([]any)
	clave := placas[0].(map[string]any)["fraccion"].(map[string]any)["clave"].(string)
	if len(placas) != 1 || clave == "entera" || !strings.HasPrefix(clave, "1/4") {
		t.Errorf("la fracción: %v", placas)
	}
	if c["subtotalPlacas"].(float64) <= 0 || f["pasadasACobrar"].(float64) == 0 || f["pasadasACobrar"] != compra["pasadas"] {
		t.Errorf("material o pasadas: %v %v %v", c, f["pasadasACobrar"], compra["pasadas"])
	}
	// La media pedida a mano no quedó, y el alta guardó lo que se vende y
	// las pasadas de la compra, para el taller.
	if s := e.txt(t, `select coalesce(mitad::text, '-') || ' ' || array_to_string(fracciones, ',') || ' ' || pasadas::text from cutting_orders where id = $1`, id); s != "- "+clave+" "+jsmath.Texto(compra["pasadas"].(float64)) {
		t.Errorf("el corte guardado: %s", s)
	}

	// Al pasarlo a pedido, los renglones son los de la compra: la fracción
	// con su presentación (mueve su parte del stock), las pasadas y el canto.
	code, b = pedir(t, ven, "POST", e.srv.URL+"/api/v1/admin/cortes/"+id+"/pedido", nil)
	var p map[string]string
	if code != 200 || json.Unmarshal([]byte(b), &p) != nil {
		t.Fatalf("a pedido: %d %s", code, b)
	}
	if s := e.txt(t, `select string_agg(coalesce(presentacion, '-') || ' ' || unidad || ' ' || cantidad::text, ', ' order by orden)
		from order_items where order_id = $1`, p["id"]); s != clave+" placa 1.00, - pasada "+jsmath.Fijo2(compra["pasadas"].(float64))+", - m 1.80" {
		t.Errorf("renglones: %s", s)
	}
	if s := e.txt(t, `select total::text from orders where id = $1`, p["id"]); s != cot["total"] {
		t.Errorf("el pedido suma %s y la calculadora %v", s, cot["total"])
	}
	if s := e.txt(t, `select stock_por_unidad::float8::text from order_items where order_id = $1 and variant_id is not null`, p["id"]); s != "0.25" {
		t.Errorf("stock por unidad: %s", s)
	}
	if s := e.txt(t, `select array_to_string(fracciones, ',') from cutting_orders where id = $1`, id); s != clave {
		t.Errorf("fracciones del corte vendido: %s", s)
	}
}

// Un suelto de antes, guardado sobre media placa, se cobra como media (al
// precio de la media del producto) con todas sus pasadas.
func TestElSueltoDeAntesSobreMediaPlaca(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	ven := e.staff(t, "vendedor@prueba.test", "vendedor")
	id := alta(t, e, ven, map[string]any{"contactoNombre": "Rodolfo", "materialDescripcion": "Melamina Blanca",
		"variantId": e.melamina, "piezas": []any{pieza(600, 300, 3)}})
	if _, err := e.pool.Exec(ctx, `update cutting_orders set mitad = 'largo', fracciones = null, pasadas = 0 where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	f := leerFicha(t, e, ven, id)
	compra := f["compra"].(map[string]any)
	placa := compra["placas"].([]any)[0].(map[string]any)
	// 84.500 × 55 % = 46.475.
	if placa["fraccion"].(map[string]any)["clave"] != "1/2-largo" || placa["precio"].(float64) != 46475 {
		t.Errorf("la media de antes: %v", placa)
	}
	if f["pasadasACobrar"].(float64) == 0 || f["cuenta"].(map[string]any)["subtotalCorte"].(float64) == 0 {
		t.Errorf("sin pasadas: %v %v", f["pasadasACobrar"], f["cuenta"])
	}
}
