package compras

import (
	"context"
	"strings"
	"testing"
)

// Casos del depósito, 2 y 3: el camión llega sin remito (el chofer lo trae
// a la tarde) y con dos placas rotas que vuelven con él. Quien recibe deja
// el renglón en lo sano, escribe qué pasó y, cuando aparece, el número del
// remito, sin ver costos. Lo roto queda pendiente en la orden.
func TestElDepositoAnotaElRemitoYLoQuePaso(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", "admin")
	dep := e.staff(t, "deposito@prueba.test", "deposito")
	orden := e.ordenEnviada(t, adm)
	c, b := pedir(t, dep, "POST", e.u+"compras/ordenes/"+orden+"/recibir", map[string]string{"numeroRemito": ""})
	if c != 200 {
		t.Fatalf("recibir sin remito: %d %s", c, b)
	}
	recepcion := idDe(t, b)
	var item string
	_ = e.pool.QueryRow(context.Background(), `select id from goods_receipt_items where receipt_id = $1`, recepcion).Scan(&item)
	costo := e.numero(t, `select costo_unitario::float8 from goods_receipt_items where id = $1`, item)

	c, b = pedir(t, dep, "PUT", e.u+"recepciones/"+recepcion, map[string]any{
		"lineas":       []any{map[string]any{"id": item, "cantidad": 198}},
		"numeroRemito": " R-0001-555 ",
		"notas":        "2 placas rotas, volvieron con el chofer",
	})
	if c != 200 {
		t.Fatalf("corregir: %d %s", c, b)
	}
	var remito, notas string
	_ = e.pool.QueryRow(context.Background(), `select coalesce(numero_remito, ''), coalesce(notas, '') from goods_receipts where id = $1`, recepcion).Scan(&remito, &notas)
	if remito != "R-0001-555" || notas != "2 placas rotas, volvieron con el chofer" {
		t.Errorf("remito %q, notas %q", remito, notas)
	}
	// El costo no lo tocó el depósito.
	if c := e.numero(t, `select costo_unitario::float8 from goods_receipt_items where id = $1`, item); c != costo {
		t.Errorf("costo: %v, antes %v", c, costo)
	}
	// Sin mandar el remito, queda el que estaba.
	if c, b := pedir(t, dep, "PUT", e.u+"recepciones/"+recepcion, map[string]any{"lineas": []any{map[string]any{"id": item, "cantidad": 198}}}); c != 200 {
		t.Fatalf("otra vez: %d %s", c, b)
	}
	_ = e.pool.QueryRow(context.Background(), `select coalesce(numero_remito, '') from goods_receipts where id = $1`, recepcion).Scan(&remito)
	if remito != "R-0001-555" {
		t.Errorf("el remito se borró: %q", remito)
	}

	// Otro borrador del mismo proveedor con el mismo remito: se dice.
	orden2 := e.ordenEnviada(t, adm)
	_, b = pedir(t, dep, "POST", e.u+"compras/ordenes/"+orden2+"/recibir", map[string]string{"numeroRemito": ""})
	otra := idDe(t, b)
	var item2 string
	_ = e.pool.QueryRow(context.Background(), `select id from goods_receipt_items where receipt_id = $1`, otra).Scan(&item2)
	if c, b := pedir(t, dep, "PUT", e.u+"recepciones/"+otra, map[string]any{"lineas": []any{map[string]any{"id": item2, "cantidad": 1}},
		"numeroRemito": "R-0001-555"}); c != 422 || !strings.Contains(b, "Ya hay una recepción con ese remito") {
		t.Errorf("remito repetido: %d %s", c, b)
	}

	if c, b := pedir(t, dep, "POST", e.u+"recepciones/"+recepcion+"/confirmar", nil); c != 200 {
		t.Fatalf("confirmar: %d %s", c, b)
	}
	// Lo roto quedó esperando en la orden.
	if _, b := pedir(t, adm, "GET", e.u+"compras/ordenes/"+orden, nil); !strings.Contains(b, `"estado":"parcial"`) {
		t.Errorf("la orden: %s", b)
	}
}
