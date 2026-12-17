package checkout

import (
	"context"
	"testing"

	"mjbj/internal/ventas"
)

// Coherencia del 17/12/2026: el descuento por medio de pago de la tienda va
// en los precios de los renglones, como en el mostrador. Antes los
// renglones sumaban $ 62.952 y el total era $ 56.656,80: los reportes por
// producto, por rubro y de margen contaban de más.

func TestRepartirDescuentoCierraAlCentavo(t *testing.T) {
	// 3 × 1.200,50 + 1 × 84.500 + 46.475 (la media) = 134.576,50; −10 %.
	lineas := []lineaDePedido{
		{descripcion: "Tirante", unidad: "unidad", cantidad: 3, precio: 1200.50},
		{descripcion: "Fenólico", unidad: "unidad", cantidad: 1, precio: 84500},
		{descripcion: "Fenólico — media", unidad: "unidad", cantidad: 1, precio: 46475, delCorte: true},
	}
	cu := Cuentas{Subtotal: 134576.5, Descuento: 13457.65, CostoEnvio: 5000}
	cu.Total = cu.Subtotal - cu.Descuento + cu.CostoEnvio
	out, cu2 := RepartirDescuento(lineas, cu)
	suma := 0.0
	for _, l := range out {
		suma = ventas.ACentavos(suma + ventas.ACentavos(l.cantidad*l.precio))
	}
	if suma != ventas.ACentavos(cu2.Total-cu2.CostoEnvio) {
		t.Fatalf("los renglones suman %v y el total sin envío es %v", suma, cu2.Total-cu2.CostoEnvio)
	}
	if cu2.Descuento != 13457.65 || cu2.Subtotal != 134576.5 {
		t.Fatalf("cuentas: %+v", cu2)
	}
	// Lo que no viaja en el precio se conserva: la marca del corte.
	if !out[len(out)-1].delCorte || out[0].delCorte {
		t.Fatalf("la marca del corte se perdió: %+v", out)
	}
	// Sin descuento no se toca nada.
	igual, cu3 := RepartirDescuento(lineas, Cuentas{Subtotal: 134576.5, Total: 134576.5})
	if igual[0].precio != 1200.50 || cu3.Total != 134576.5 {
		t.Fatalf("sin descuento: %+v %+v", igual, cu3)
	}
}

func TestLaCompraGuardaLosRenglonesConElDescuento(t *testing.T) {
	e := armar(t)
	c := e.anonimo()
	u := e.srv.URL + "/api/v1/carrito"
	// 2 placas a $ 84.500 y 7 tirantes a $ 1.200,50: 177.403,50; −10 %.
	pedir(t, c, "POST", u+"/items", map[string]any{"variantId": e.placa, "descripcion": "Fenólico 18 mm", "cantidad": 2})
	pedir(t, c, "POST", u+"/items", map[string]any{"variantId": e.tirante, "descripcion": "Tirante", "cantidad": 7})
	e.exec(t, `insert into payment_discounts (medio, desde_monto, porcentaje, etiqueta) values ('efectivo', 0, 10, '10% por efectivo')`)
	code, b := pedir(t, c, "POST", u+"/confirmar", e.compra(map[string]any{"medioPago": "efectivo"}))
	if code != 200 {
		t.Fatalf("confirmar: %d %s", code, b)
	}
	compra := leer[Compra](t, b)
	var subtotal, descuento, total, renglones float64
	if err := e.pool.QueryRow(context.Background(), `select o.subtotal::float8, o.descuento::float8, o.total::float8,
		(select sum(subtotal)::float8 from order_items where order_id = o.id) from orders o where o.id = $1`, compra.PedidoID).
		Scan(&subtotal, &descuento, &total, &renglones); err != nil {
		t.Fatal(err)
	}
	if subtotal != 177403.5 || descuento != 17740.35 || total != 159663.15 {
		t.Fatalf("importes: %v %v %v", subtotal, descuento, total)
	}
	if renglones != total {
		t.Fatalf("los renglones suman %v y el total es %v", renglones, total)
	}
	// Cada renglón con su precio cobrado: subtotal = cantidad × precio.
	if n := e.numero(t, `select count(*) from order_items where order_id = $1 and subtotal <> round(cantidad * precio_unitario, 2)`, compra.PedidoID); n != 0 {
		t.Fatalf("%v renglones con el subtotal distinto de cantidad × precio", n)
	}
	// La placa a 76.050 (84.500 − 10 %): lo que cuentan los reportes.
	if p := e.numero(t, `select max(precio_unitario)::float8 from order_items where order_id = $1 and variant_id = $2`, compra.PedidoID, e.placa); p != 76050 {
		t.Fatalf("precio de la placa: %v", p)
	}
	// La reserva no cambia: 2 placas.
	if r := e.numero(t, `select reservado::float8 from inventory where variant_id = $1`, e.placa); r != 2 {
		t.Fatalf("reservado %v", r)
	}
}
