package checkout

import (
	"context"
	"testing"
)

// El corte del carrito se muestra con lo que cuesta hoy, que es lo que cobra
// la compra: antes el carrito mostraba el total guardado al armarlo (que nada
// actualizaba) y la compra cobraba el recalculado con la lista y las tarifas
// vigentes.
func TestElCorteDelCarritoSeMuestraConLoQueSeCobra(t *testing.T) {
	e := armar(t)
	e.exec(t, `update product_variants set largo_mm = 2440, ancho_mm = 1220 where id = $1`, e.placa)
	e.exec(t, `insert into cutting_rates (material, precio_por_pasada) values ('Placas', 1000)`)
	ponerCorte := func(cart string) {
		// El total guardado es viejo a propósito: $1.
		e.exec(t, `insert into cart_cortes (cart_id, variant_id, material_descripcion, placa_largo_mm, placa_ancho_mm, piezas, placas, pasadas, total)
			values ($1, $2, 'Fenólico', 2440, 1220, '[{"largoMm":600,"anchoMm":300,"cantidad":2,"respetaVeta":0}]', 1, 0, '1')`, cart, e.placa)
	}

	c := e.anonimo()
	u := e.srv.URL + "/api/v1/carrito"
	pedir(t, c, "POST", u+"/items", map[string]any{"variantId": e.tirante, "descripcion": "Tirante", "cantidad": 1})
	cart := e.id(t, `select id::text from carts limit 1`)
	ponerCorte(cart)

	_, b := pedir(t, c, "GET", u, nil)
	car := leer[Carrito](t, b)
	if len(car.Cortes) != 1 || car.Cortes[0].Total <= 1 || car.Cortes[0].Pasadas == 0 {
		t.Fatalf("el corte sale con el total guardado: %s", b)
	}
	if car.Subtotal != car.Items[0].Subtotal+car.Cortes[0].Total {
		t.Fatalf("el subtotal no suma el corte vigente: %s", b)
	}

	code, b := pedir(t, c, "POST", u+"/confirmar", e.compra(nil))
	if code != 200 {
		t.Fatalf("confirmar: %d %s", code, b)
	}
	compra := leer[Compra](t, b)
	var total float64
	if err := e.pool.QueryRow(context.Background(), `select total::float8 from orders where id = $1`, compra.PedidoID).Scan(&total); err != nil {
		t.Fatal(err)
	}
	if total != car.Subtotal {
		t.Fatalf("el carrito mostró %v y la compra cobró %v", car.Subtotal, total)
	}

	// Al entrar como profesional, la placa del corte sale con su lista.
	pro, ses := e.web(t, "pro-corte@prueba.test")
	propia := e.id(t, `insert into price_lists (slug, name, porcentaje_sobre_general) values ('gremio', 'Gremio', -10) returning id`)
	e.exec(t, `insert into price_list_items (price_list_id, variant_id, price) values ($1, $2, 70000)`, propia, e.placa)
	e.exec(t, `update customers set price_list_id = $2 where user_id = $1`, ses.UserID, propia)
	pedir(t, pro, "POST", u+"/items", map[string]any{"variantId": e.tirante, "descripcion": "Tirante", "cantidad": 1})
	ponerCorte(e.id(t, `select id::text from carts where user_id = $1`, ses.UserID))
	_, b = pedir(t, pro, "GET", u, nil)
	conLista := leer[Carrito](t, b)
	if len(conLista.Cortes) != 1 || conLista.Cortes[0].Total >= car.Cortes[0].Total {
		t.Fatalf("el corte del profesional no sale con su lista (%v contra %v general): %s", conLista.Cortes[0].Total, car.Cortes[0].Total, b)
	}
}
