package checkout

import (
	"net/http"
	"strings"
	"testing"
)

// Coherencia del 17/12/2026: el retiro en una sucursal sin stock se
// rechaza con el mensaje junto al campo, sugiere la otra sucursal si tiene,
// y lo «a pedido» o lo que no controla stock no frena.
func TestRetiroSinStockEnLaSucursal(t *testing.T) {
	e := armar(t)
	aserradero := e.id(t, `insert into branches (slug, name, sort_order) values ('aserradero', 'Aserradero', 1) returning id`)
	// Casa Central: 100 placas, 98 reservadas (quedan 2). El Aserradero: 5.
	e.exec(t, `update inventory set reservado = 98 where variant_id = $1 and branch_id = $2`, e.placa, e.sucursal)
	e.exec(t, `insert into inventory (variant_id, branch_id, qty) values ($1, $2, 5)`, e.placa, aserradero)
	c := e.anonimo()
	u := e.srv.URL + "/api/v1/carrito"
	pedir(t, c, "POST", u+"/items", map[string]any{"variantId": e.placa, "descripcion": "Fenólico 18 mm", "cantidad": 2})
	pedir(t, c, "POST", u+"/items", map[string]any{"variantId": e.placa, "descripcion": "Fenólico 18 mm", "cantidad": 1, "presentacion": "media_largo"})

	// La pista del selector: Casa Central no tiene todo (2,5 contra 2).
	code, b := pedir(t, c, "GET", u+"/retiro", nil)
	if code != 200 {
		t.Fatalf("retiro: %d %s", code, b)
	}
	retiro := leer[[]RetiroEnSucursal](t, b)
	if len(retiro) != 2 || retiro[0].SucursalID != e.sucursal || retiro[0].Alcanza || len(retiro[0].Faltan) != 1 ||
		retiro[0].Faltan[0] != "Fenólico" || !retiro[1].Alcanza {
		t.Fatalf("pista: %+v", retiro)
	}

	code, b = pedir(t, c, "POST", u+"/confirmar", e.compra(nil))
	want := "En Casa Central no hay 2,5 de Fenólico. Elegí retirar en el Aserradero o envío a domicilio."
	if code != 422 || !strings.Contains(b, want) || !strings.Contains(b, `"sucursalId"`) {
		t.Fatalf("sin stock: %d %s", code, b)
	}
	if n := e.numero(t, `select count(*) from orders`); n != 0 {
		t.Fatalf("quedó un pedido: %v", n)
	}
	// Con el stock oculto al público, sin cantidades.
	e.exec(t, `insert into site_settings (clave, valor) values ('stock_visible', 'no') on conflict (clave) do update set valor = 'no'`)
	code, b = pedir(t, c, "POST", u+"/confirmar", e.compra(nil))
	if code != 422 || !strings.Contains(b, "En Casa Central no hay suficiente de Fenólico. Elegí retirar en el Aserradero") || strings.Contains(b, "2,5") {
		t.Fatalf("stock oculto: %d %s", code, b)
	}
	// En el Aserradero alcanza: sale, y la reserva queda ahí.
	code, b = pedir(t, c, "POST", u+"/confirmar", e.compra(map[string]any{"sucursalId": aserradero}))
	if code != 200 {
		t.Fatalf("aserradero: %d %s", code, b)
	}
	if r := e.numero(t, `select reservado::float8 from inventory where variant_id = $1 and branch_id = $2`, e.placa, aserradero); r != 2.5 {
		t.Fatalf("reservado en el aserradero: %v", r)
	}

	// Sin otra sucursal con todo: envío o sacarlo. Y lo «a pedido» no frena.
	c2 := e.anonimo()
	pedir(t, c2, "POST", u+"/items", map[string]any{"variantId": e.placa, "descripcion": "Fenólico 18 mm", "cantidad": 4})
	code, b = pedir(t, c2, "POST", u+"/confirmar", e.compra(map[string]any{"email": "otra@prueba.test"}))
	if code != 422 || !strings.Contains(b, "Elegí envío a domicilio o sacalo del carrito.") {
		t.Fatalf("sin alternativa: %d %s", code, b)
	}
	e.exec(t, `update products set a_pedido = true where id = (select product_id from product_variants where id = $1)`, e.placa)
	if code, b = pedir(t, c2, "POST", u+"/confirmar", e.compra(map[string]any{"email": "otra@prueba.test"})); code != 200 {
		t.Fatalf("a pedido: %d %s", code, b)
	}
}

// Lo que no tiene ninguna fila de inventario no controla stock: no se frena
// por un dato que nunca se cargó. El envío tampoco se frena.
func TestRetiroDeLoQueNoControlaStock(t *testing.T) {
	e := armar(t)
	e.exec(t, `delete from inventory where variant_id = $1`, e.tirante)
	e.exec(t, `update inventory set qty = 0 where variant_id = $1`, e.placa)
	c := e.anonimo()
	u := e.srv.URL + "/api/v1/carrito"
	pedir(t, c, "POST", u+"/items", map[string]any{"variantId": e.tirante, "descripcion": "Tirante", "cantidad": 30})
	if code, b := pedir(t, c, "POST", u+"/confirmar", e.compra(nil)); code != 200 {
		t.Fatalf("sin inventario: %d %s", code, b)
	}
	zona := e.id(t, `insert into shipping_zones (nombre, costo) values ('Centro', 5000) returning id`)
	c2 := e.anonimo()
	pedir(t, c2, "POST", u+"/items", map[string]any{"variantId": e.placa, "descripcion": "Fenólico", "cantidad": 1})
	if code, b := pedir(t, c2, "POST", u+"/confirmar", e.compra(map[string]any{"email": "dos@prueba.test", "entrega": "envio", "zonaId": zona, "direccion": "Calle 1"})); code != 200 {
		t.Fatalf("envío: %d %s", code, b)
	}
}

// Cuatro compras a la vez de las últimas dos placas para retirar en la
// misma sucursal: pasa una sola, y el disponible no queda negativo.
func TestRetiroDeLaUltimaPlacaALaVez(t *testing.T) {
	e := armar(t)
	e.exec(t, `update inventory set qty = 2 where variant_id = $1`, e.placa)
	u := e.srv.URL + "/api/v1/carrito"
	clientes := []*http.Client{e.anonimo(), e.anonimo(), e.anonimo(), e.anonimo()}
	for _, c := range clientes {
		pedir(t, c, "POST", u+"/items", map[string]any{"variantId": e.placa, "descripcion": "Fenólico", "cantidad": 2})
	}
	codigos := make([]int, len(clientes))
	aLaVez(len(clientes), func(i int) {
		codigos[i], _ = pedir(t, clientes[i], "POST", u+"/confirmar", e.compra(map[string]any{"email": "c" + string(rune('a'+i)) + "@prueba.test"}))
	})
	ok := 0
	for _, c := range codigos {
		if c == 200 {
			ok++
		}
	}
	if ok != 1 {
		t.Fatalf("pasaron %d compras de la última placa: %v", ok, codigos)
	}
	if r := e.numero(t, `select (qty - reservado)::float8 from inventory where variant_id = $1`, e.placa); r != 0 {
		t.Fatalf("disponible: %v", r)
	}
}

// Con dos productos que no alcanzan, sin cantidades: «no hay 1 de A ni de
// B» se leía como uno de cada uno.
func TestMensajeSinStockConDosProductos(t *testing.T) {
	central := sucursalConStock{id: "c", nombre: "Casa Central", faltan: []faltante{{nombre: "Deck Grandis", pedido: 1}, {nombre: "Deck PVC", pedido: 2}}}
	aserradero := sucursalConStock{id: "a", nombre: "Aserradero"}
	m := mensajeSinStock(central, []sucursalConStock{central, aserradero}, true)
	if m != "En Casa Central no hay suficiente de Deck Grandis ni de Deck PVC. Elegí retirar en el Aserradero o envío a domicilio." {
		t.Fatal(m)
	}
}
