package compras

import (
	"context"
	"strings"
	"testing"
)

// Casos del equipo, 23: el proveedor mandó de menos y además otra medida.
// El depósito deja el renglón de la orden en lo que llegó, busca lo otro
// sin ver costos y lo suma al borrador; al confirmar entra al stock con el
// costo promedio, la orden queda con lo que falta y ese renglón no la toca.
func TestRecibirOtraMedidaQueNoEstabaEnLaOrden(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", "admin")
	dep := e.staff(t, "deposito@prueba.test", "deposito")
	e.exec(t, `insert into variant_costs (variant_id, cantidad_base, costo_promedio) values ($1, 1, 37)`, e.tornillo)
	orden := e.ordenEnviada(t, adm)
	c, b := pedir(t, dep, "POST", e.u+"compras/ordenes/"+orden+"/recibir", map[string]string{"numeroRemito": "R-23"})
	if c != 200 {
		t.Fatalf("recibir: %d %s", c, b)
	}
	recepcion := idDe(t, b)
	var item string
	_ = e.pool.QueryRow(context.Background(), `select id from goods_receipt_items where receipt_id = $1`, recepcion).Scan(&item)

	// Busca lo que llegó: lo encuentra, sin el costo.
	c, b = pedir(t, dep, "GET", e.u+"compras/mercaderia?texto=TOR", nil)
	if c != 200 || !strings.Contains(b, e.tornillo) || !strings.Contains(b, `"costoActual":null`) {
		t.Fatalf("buscar: %d %s", c, b)
	}
	// Una cantidad en cero no pasa.
	if c, b := pedir(t, dep, "PUT", e.u+"recepciones/"+recepcion, map[string]any{"lineas": []any{map[string]any{"id": item, "cantidad": 120}},
		"nuevas": []any{map[string]any{"variantId": e.tornillo, "cantidad": 0}}}); c != 422 || !strings.Contains(b, "Escribí cuánto vino") {
		t.Errorf("en cero: %d %s", c, b)
	}
	// Con un costo que manda el depósito: no lo toma.
	if c, b := pedir(t, dep, "PUT", e.u+"recepciones/"+recepcion, map[string]any{"lineas": []any{map[string]any{"id": item, "cantidad": 120}},
		"nuevas": []any{map[string]any{"variantId": e.tornillo, "cantidad": 30, "costoUnitario": 1}}}); c != 200 {
		t.Fatalf("sumar: %d %s", c, b)
	}
	if s := e.numero(t, `select costo_unitario::float8 from goods_receipt_items where receipt_id = $1 and variant_id = $2`, recepcion, e.tornillo); s != 37 {
		t.Errorf("costo del renglón sumado: %v", s)
	}
	if c, b := pedir(t, dep, "POST", e.u+"recepciones/"+recepcion+"/confirmar", nil); c != 200 {
		t.Fatalf("confirmar: %d %s", c, b)
	}
	if q := e.numero(t, `select qty::float8 from inventory where variant_id = $1`, e.placa); q != 120 {
		t.Errorf("stock de la placa: %v", q)
	}
	if q := e.numero(t, `select qty::float8 from inventory where variant_id = $1`, e.tornillo); q != 30 {
		t.Errorf("stock de lo que vino de más: %v", q)
	}
	if _, b := pedir(t, adm, "GET", e.u+"compras/ordenes/"+orden, nil); !strings.Contains(b, `"estado":"parcial"`) || !strings.Contains(b, `"cantidadRecibida":"120.0000"`) {
		t.Errorf("la orden: %s", b)
	}
}
