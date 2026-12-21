package checkout

import (
	"context"
	"net/http"
	"testing"
)

// El pedido y el presupuesto de la tienda guardan el link con origen de quien
// los hizo (casos de la cuarta tanda, 63); sin la cookie, nada.
func TestElPedidoYElPresupuestoGuardanDeDondeVino(t *testing.T) {
	e := armar(t)
	u := e.srv.URL + "/api/v1/carrito"
	conOrigen := e.anonimo()
	sitio, _ := http.NewRequest("GET", e.srv.URL, nil)
	conOrigen.Jar.SetCookies(sitio.URL, []*http.Cookie{{Name: "mjbj_origen", Value: "instagram", Path: "/"}})

	pedir(t, conOrigen, "POST", u+"/items", map[string]any{"variantId": e.placa, "descripcion": "Fenólico", "cantidad": 1})
	code, b := pedir(t, conOrigen, "POST", u+"/presupuesto", map[string]any{"nombre": "Juan", "email": "juan@prueba.test", "telefono": "2235551234"})
	if code != 200 {
		t.Fatalf("presupuesto: %d %s", code, b)
	}
	p := leer[Presupuesto](t, b)
	code, b = pedir(t, conOrigen, "POST", u+"/confirmar", e.compra(nil))
	if code != 200 {
		t.Fatalf("confirmar: %d %s", code, b)
	}
	c := leer[Compra](t, b)

	sinOrigen := e.anonimo()
	pedir(t, sinOrigen, "POST", u+"/items", map[string]any{"variantId": e.tirante, "descripcion": "Tirante", "cantidad": 1})
	code, b = pedir(t, sinOrigen, "POST", u+"/confirmar", e.compra(map[string]any{"email": "otra@prueba.test"}))
	if code != 200 {
		t.Fatalf("confirmar sin origen: %d %s", code, b)
	}
	c2 := leer[Compra](t, b)

	var deQuote, deOrden, deOtra *string
	ctx := context.Background()
	_ = e.pool.QueryRow(ctx, `select vino_de from quotes where id = $1`, p.QuoteID).Scan(&deQuote)
	_ = e.pool.QueryRow(ctx, `select vino_de from orders where id = $1`, c.PedidoID).Scan(&deOrden)
	_ = e.pool.QueryRow(ctx, `select vino_de from orders where id = $1`, c2.PedidoID).Scan(&deOtra)
	if deQuote == nil || *deQuote != "instagram" || deOrden == nil || *deOrden != "instagram" || deOtra != nil {
		t.Errorf("vino_de: presupuesto %v, pedido %v, sin link %v", deQuote, deOrden, deOtra)
	}
}
