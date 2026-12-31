package checkout

import "testing"

// Decisión de Nahuel (31/12/2026): un cliente dado de baja pasa a la lista
// general también en el carrito. Lo que tenía cargado al precio de su lista
// se lee desactualizado y «Actualizar precios» lo lleva al de la general.
func TestElDadoDeBajaCompraALaGeneral(t *testing.T) {
	e := armar(t)
	c, ses := e.web(t, "baja@prueba.test")
	gremio := e.id(t, `insert into price_lists (slug, name) values ('gremio-baja', 'Gremio') returning id`)
	e.exec(t, `insert into price_list_items (price_list_id, variant_id, price) values ($1, $2, 70000)`, gremio, e.placa)
	e.exec(t, `update customers set price_list_id = $2, tipo = 'profesional' where user_id = $1`, ses.UserID, gremio)
	u := e.srv.URL + "/api/v1/carrito"
	pedir(t, c, "POST", u+"/items", map[string]any{"variantId": e.placa, "descripcion": "Fenólico", "cantidad": 1})
	_, b := pedir(t, c, "GET", u, nil)
	if car := leer[Carrito](t, b); len(car.Items) != 1 || *car.Items[0].PrecioActual != 70000 {
		t.Fatalf("activo, el de su lista: %s", b)
	}

	e.exec(t, `update customers set baja_at = now(), estado = 'inactivo' where user_id = $1`, ses.UserID)
	_, b = pedir(t, c, "GET", u, nil)
	car := leer[Carrito](t, b)
	if *car.Items[0].PrecioActual != 84500 || car.ConPrecioDesactualizado != 1 {
		t.Fatalf("dado de baja, el carrito sigue con su lista: %s", b)
	}
	pedir(t, c, "POST", u+"/precios", nil)
	_, b = pedir(t, c, "GET", u, nil)
	if car = leer[Carrito](t, b); car.ConPrecioDesactualizado != 0 || car.Subtotal != 84500 {
		t.Fatalf("actualizado: %s", b)
	}
}
