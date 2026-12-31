package checkout

import (
	"strings"
	"testing"
)

// Un precio que sube con la página de la compra abierta no se confirma a
// ciegas (recorrido de la compra web, 31/12/2026): el formulario manda el
// total que mostraba, y si ahora es más alto Go no crea el pedido.
func TestElTotalQueSubioNoSeConfirmaACiegas(t *testing.T) {
	e := armar(t)
	c := e.anonimo()
	u := e.srv.URL + "/api/v1/carrito"
	pedir(t, c, "POST", u+"/items", map[string]any{"variantId": e.tirante, "descripcion": "Tirante", "cantidad": 2})
	_, b := pedir(t, c, "GET", u, nil)
	visto := leer[Carrito](t, b).Subtotal
	if visto <= 0 {
		t.Fatalf("total del carrito: %v (%s)", visto, b)
	}
	// Sube el precio con la página abierta.
	e.exec(t, `update price_list_items set price = price * 1.5 where variant_id = $1`, e.tirante)
	compra := func(total any) map[string]any {
		m := e.compra(map[string]any{"medioPago": "efectivo"})
		m["totalVisto"] = total
		return m
	}
	code, b := pedir(t, c, "POST", u+"/confirmar", compra(visto))
	if code != 422 || !strings.Contains(b, "Cambió el precio de algo del carrito") {
		t.Fatalf("subió y confirmó: %d %s", code, b)
	}
	if n := e.numero(t, `select count(*) from orders`); n != 0 {
		t.Fatalf("quedaron %v pedidos", n)
	}
	// Con el total nuevo a la vista, sí; vacío o sin el campo, como antes.
	_, b = pedir(t, c, "GET", u, nil)
	nuevo := leer[Carrito](t, b).Subtotal
	if code, b := pedir(t, c, "POST", u+"/confirmar", compra(nuevo)); code != 200 {
		t.Fatalf("con el total nuevo: %d %s", code, b)
	}
	pedir(t, c, "POST", u+"/items", map[string]any{"variantId": e.tirante, "descripcion": "Tirante", "cantidad": 1})
	if code, b := pedir(t, c, "POST", u+"/confirmar", compra("")); code != 200 {
		t.Fatalf("sin total visto: %d %s", code, b)
	}
}
