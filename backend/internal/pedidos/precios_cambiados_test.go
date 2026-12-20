package pedidos

import (
	"net/http"
	"strings"
	"testing"

	"mjbj/internal/sqlc"
)

// Casos del equipo, 21: el presupuesto vigente cuya lista cambió desde que
// se emitió lo dice en la ficha (cuántos renglones y el total de hoy), y al
// pasarlo a pedido «actualizar» sube solo los renglones que cambiaron: el
// descuento puesto a mano en otro se respeta. «Respetar» deja los precios
// del presupuesto, sin PIN. El PDF entra con el token del enlace y sin él
// no.
func TestPresupuestoConPreciosCambiados(t *testing.T) {
	e := armar(t)
	ven, vses := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	general := e.id(t, `insert into price_lists (name, slug, is_default) values ('General', 'general', true) returning id`)
	e.exec(t, `insert into price_list_items (price_list_id, variant_id, price) values ($1, $2, 108000), ($1, $3, 5000)`, general, e.placa, e.otra)
	presupuesto := func() string {
		q := e.id(t, `insert into quotes (numero, contacto_nombre, branch_id, estado, subtotal, total, valido_hasta, created_by_user_id)
			values ('PRE-'||floor(random()*1e6)::text, 'Gómez', $1, 'enviado', 209000, 209000, now() + interval '12 days', $2) returning id`,
			e.sucursal, vses.UserID)
		// La placa se presupuestó a 100.000 (la lista de entonces) y hoy está
		// a 108.000; la otra, con un descuento a mano (4.500 contra 5.000) y
		// la lista igual.
		e.exec(t, `insert into quote_items (quote_id, variant_id, descripcion, unidad, cantidad, precio_unitario, subtotal, orden, precio_lista) values
			($1, $2, 'Fenólico 18 mm', 'placa', 2, 100000, 200000, 0, 100000), ($1, $3, 'Fenólico 12 mm', 'placa', 2, 4500, 9000, 1, 5000)`, q, e.placa, e.otra)
		return q
	}
	u := e.srv.URL + "/api/v1/admin/presupuestos/"

	q := presupuesto()
	c, b := pedir(t, ven, "GET", u+q, nil)
	if c != 200 || !strings.Contains(b, `"vencido":false`) || !strings.Contains(b, `"preciosCambiados":1`) ||
		!strings.Contains(b, `"totalDeHoy":"225000.00"`) || !strings.Contains(b, `"precioDeHoy":"108000.00"`) {
		t.Fatalf("ficha: %d %s", c, b)
	}
	if c, b := pedir(t, ven, "POST", u+q+"/pedido", map[string]any{"precios": "actualizar"}); c != 200 {
		t.Fatalf("actualizar: %d %s", c, b)
	}
	if s := e.texto(t, `select o.total::text || ' ' || o.dejado_de_cobrar::text from orders o where o.quote_id = $1`, q); s != "225000.00 1000.00" { // el descuento a mano sigue medido
		t.Errorf("actualizado: %s", s)
	}
	if s := e.texto(t, `select string_agg(precio_unitario::text, ' ' order by orden) from order_items i join orders o on o.id = i.order_id where o.quote_id = $1`, q); s != "108000.00 4500.00" {
		t.Errorf("renglones: %s", s)
	}

	// Respetar: los del presupuesto, sin pedir el PIN.
	q = presupuesto()
	if c, b := pedir(t, ven, "POST", u+q+"/pedido", map[string]any{"precios": "respetar"}); c != 200 {
		t.Fatalf("respetar: %d %s", c, b)
	}
	if s := e.texto(t, `select o.total::text from orders o where o.quote_id = $1`, q); s != "209000.00" {
		t.Errorf("respetado: %s", s)
	}

	// La lista igual que al emitir: nada que avisar.
	e.exec(t, `update price_list_items set price = 100000 where variant_id = $1`, e.placa)
	q = presupuesto()
	if c, b := pedir(t, ven, "GET", u+q, nil); c != 200 || !strings.Contains(b, `"preciosCambiados":0`) || !strings.Contains(b, `"totalDeHoy":null`) {
		t.Fatalf("sin cambios: %d %s", c, b)
	}

	// El PDF: con el token del enlace, sin sesión; con otro token, no.
	token := e.texto(t, `select public_token::text from quotes where id = $1`, q)
	pdf := e.srv.URL + "/api/v1/presupuestos/" + q + "/pdf"
	if c, _ := pedir(t, http.DefaultClient, "GET", pdf+"?t="+token, nil); c != 200 {
		t.Errorf("con el token: %d", c)
	}
	if c, _ := pedir(t, http.DefaultClient, "GET", pdf+"?t=00000000-0000-0000-0000-000000000000", nil); c != 404 {
		t.Errorf("con otro token: %d", c)
	}
	if c, _ := pedir(t, http.DefaultClient, "GET", pdf, nil); c != 404 {
		t.Errorf("sin token: %d", c)
	}
}
