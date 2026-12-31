package pedidos

import (
	"encoding/json"
	"strings"
	"testing"

	"mjbj/internal/sqlc"
)

// Duplicar (o corregir) un presupuesto con media placa (recorrido del
// 31/12): el formulario del panel volvía a mandar los renglones sin la
// fracción, y la media placa quedaba como placa entera al precio de la
// media; al pasarlo a pedido reservaba y entregaba la placa entera. Ahora
// la fracción viaja, se guarda, la ficha la devuelve y el pedido descuenta
// media.
func TestLaMediaPlacaSigueSiendoMediaAlDuplicar(t *testing.T) {
	e := armar(t)
	ven, ses := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	e.exec(t, `update products set unit = 'placa', forma_de_venta = 'entera_o_media'
		where id = (select product_id from product_variants where id = $1)`, e.placa)
	u := e.srv.URL + "/api/v1/admin/presupuestos"
	lineas := []any{
		map[string]any{"variantId": e.placa, "descripcion": "Fenólico 18 mm — Media placa, al largo", "unidad": "placa", "cantidad": 2,
			"precioUnitario": 52813, "presentacion": "media_largo"},
		map[string]any{"variantId": e.placa, "descripcion": "Fenólico 18 mm", "unidad": "placa", "cantidad": 1,
			"precioUnitario": 84500},
	}
	// Una fracción que no existe no entra (decisión del 31/12: antes se
	// descartaba en silencio y quedaba la placa entera).
	if c, b := pedir(t, ven, "POST", u, map[string]any{"cabecera": map[string]any{"contactoNombre": "Carpintería López", "branchId": e.sucursal},
		"lineas": []any{map[string]any{"variantId": e.placa, "descripcion": "Fenólico 18 mm", "unidad": "placa", "cantidad": 1,
			"precioUnitario": 84500, "presentacion": "un-cachito"}}}); c != 422 || !strings.Contains(b, "no existe") {
		t.Errorf("fracción inventada: %d %s", c, b)
	}
	c, b := pedir(t, ven, "POST", u, map[string]any{"cabecera": map[string]any{"contactoNombre": "Carpintería López", "branchId": e.sucursal, "diasValidez": 15},
		"lineas": lineas})
	var r struct{ ID string }
	_ = json.Unmarshal([]byte(b), &r)
	if c != 200 || r.ID == "" {
		t.Fatalf("crear: %d %s", c, b)
	}
	if s := e.texto(t, `select string_agg(coalesce(presentacion, '-'), ',' order by orden) from quote_items where quote_id = $1`, r.ID); s != "media_largo,-" {
		t.Errorf("fracciones guardadas: %s", s)
	}
	// La ficha la devuelve, para que el formulario la vuelva a mandar.
	if _, b := pedir(t, ven, "GET", u+"/"+r.ID, nil); !strings.Contains(b, `"presentacion":"media_largo"`) {
		t.Errorf("ficha: %s", b)
	}
	antes := e.reservado(t, e.placa)
	p, err := e.s.ConvertirEnPedido(t.Context(), ses, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if d := e.reservado(t, e.placa) - antes; d != 2 {
		t.Errorf("reservó %v (2 medias + 1 entera = 2)", d)
	}
	if s := e.texto(t, `select string_agg(trim_scale(stock_por_unidad)::text, ',' order by orden) from order_items where order_id = $1`, p.ID); s != "0.5,1" {
		t.Errorf("factores del pedido: %s", s)
	}
}
