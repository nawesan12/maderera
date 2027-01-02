package mostrador

import (
	"context"
	"testing"

	"mjbj/internal/entregas"
	"mjbj/internal/ventas"
)

// Tres tercios vendidos sueltos son una placa (recorrido del contador,
// 1/1/2027): un tercio es 0,333 y tres ventas dejaban 0,001 de placa de
// más en el físico. Ahora el stock se asienta en el doceavo y el segundo
// tercio mueve 0,334; el movimiento dice lo que se movió, así la anulación
// devuelve lo mismo. La media y el cuarto siguen justos.
func TestTresTerciosSonUnaPlaca(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	ses := e.sesionDe(t, "tercios@prueba.test")
	if _, err := e.pool.Exec(ctx, `update products set fracciones = '{1/2,1/3,2/3,1/4,3/4}'
		where id = (select product_id from product_variants where id = $1)`, e.placa); err != nil {
		t.Fatal(err)
	}
	p := e.placa
	vender := func(pres string, cantidad float64, acopio bool) string {
		t.Helper()
		pr := pres
		r, err := e.svc.RegistrarVenta(ctx, VentaPedida{Clave: claveDeStock(), BranchID: e.central, ContactoNombre: "CF",
			MedioPago: ventas.Transferencia, Acopio: acopio,
			Lineas: []ventas.LineaDeVenta{{VariantID: &p, Descripcion: "Fenólico", Unidad: "placa", Cantidad: cantidad, PrecioUnitario: 100, Presentacion: &pr}}},
			comoAdmin(ses.UserID), ses.UserID)
		if err != nil || !r.Ok {
			t.Fatalf("venta de %s: %v %+v", pres, err, r)
		}
		return r.OrderID
	}
	inicial, _ := e.fisicoYReservado(t)
	movimientos := func() float64 {
		return e.num(t, `select coalesce(sum(qty), 0)::float8 from inventory_movements where variant_id = $1`, e.placa)
	}
	antes := movimientos()

	// Tres tercios sueltos en el mostrador: una placa justa.
	var pedidos []string
	for range 3 {
		pedidos = append(pedidos, vender("1/3-largo", 1, false))
	}
	if q, _ := e.fisicoYReservado(t); q != inicial-1 {
		t.Fatalf("tres tercios: quedó %v (empezó en %v)", q, inicial)
	}
	if d := ventas.CantidadDeStock(movimientos() - antes); d != -1 {
		t.Errorf("los movimientos suman %v, no -1", d)
	}
	// Se anulan los tres: vuelve la placa entera, sin milésimos sueltos.
	for _, id := range pedidos {
		if an, err := e.svc.Anular(ctx, comoAdmin(ses.UserID), id, PedidoDeAnulacion{Motivo: "prueba", VolvioLaMercaderia: true}); err != nil || !an.Ok {
			t.Fatalf("anular: %v %+v", err, an)
		}
	}
	if q, _ := e.fisicoYReservado(t); q != inicial {
		t.Fatalf("después de anular los tercios: %v (empezó en %v)", q, inicial)
	}

	// Dos tercios y un tercio; cuatro cuartos; dos medias.
	vender("2/3-ancho", 1, false)
	vender("1/3-ancho", 1, false)
	for range 4 {
		vender("1/4-cruz", 1, false)
	}
	vender("media_largo", 2, false)
	if q, _ := e.fisicoYReservado(t); q != inicial-3 {
		t.Fatalf("⅔+⅓, cuatro ¼ y dos ½: quedó %v (quería %v)", q, inicial-3)
	}

	// En acopio: tres tercios apartados son una placa reservada, y al
	// entregarlos el reservado vuelve a cero y el físico baja una.
	ent := entregas.Nuevo(e.pool, silencio)
	base, _ := e.fisicoYReservado(t)
	var acopios []string
	for range 3 {
		acopios = append(acopios, vender("1/3-largo", 1, true))
	}
	if _, r := e.fisicoYReservado(t); r != 1 {
		t.Fatalf("tres tercios en acopio: reservado %v", r)
	}
	for _, id := range acopios {
		if _, err := ent.CrearEntrega(ctx, ses, entregas.FormRemito{OrderID: id, Tipo: "retiro",
			Lineas: []entregas.LineaAEntregar{{OrderItemID: e.primerRenglon(t, id), Cantidad: 1}}}); err != nil {
			t.Fatal(err)
		}
	}
	if q, r := e.fisicoYReservado(t); q != base-1 || r != 0 {
		t.Errorf("entregados los tres: físico %v (quería %v), reservado %v", q, base-1, r)
	}
}

func TestStockTrasMover(t *testing.T) {
	casos := []struct{ actual, delta, queda float64 }{
		{10, -0.333, 9.667}, {9.667, -0.333, 9.333}, {9.333, -0.333, 9},
		{9, 0.333, 9.333}, {9.333, 0.333, 9.667}, {9.667, 0.333, 10},
		{10, -0.5, 9.5}, {10, -0.25, 9.75}, {9.75, -0.75, 9},
		{10, -0.667, 9.333}, {9.333, -0.667, 8.667}, {8.667, -0.667, 8},
		{0, 0.333, 0.333}, {0.333, 0.333, 0.667}, {0.667, 0.333, 1}, // el reservado
		{10, -1, 9}, {10.001, -1, 9.001}, // lo entero no se toca
		{10, -0.199, 9.801},              // lo que se vende por m² tampoco
	}
	for _, c := range casos {
		if got := ventas.StockTrasMover(c.actual, c.delta); got != c.queda {
			t.Errorf("StockTrasMover(%v, %v) = %v, quería %v", c.actual, c.delta, got, c.queda)
		}
	}
}
