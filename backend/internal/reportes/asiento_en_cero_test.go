package reportes

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"
)

// La transferencia que llega con el pedido ya cobrado entero queda aprobada
// con el pago en $ 0 (deMasDeLaTransferencia). El cierre la asentaba como un
// cobro más del pedido sin factura: «Cobro del pedido PED-1124» en el diario
// del B, con debe y haber en cero (recorrido del cierre, 29/12/2026). Un
// asiento en cero no existe: ni en el diario, ni en el paquete, ni en lo que
// se congela.
func TestElPagoEnCeroNoDejaAsiento(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	pedido := e.id(t, `insert into orders (numero, contacto_nombre, branch_id, origen, estado, medio_pago, total)
		values ('PED-7002', 'Juan', $1, 'tienda', 'pendiente', 'transferencia', 1000) returning id`, e.central)
	e.exec(t, `insert into payments (order_id, tipo, proveedor, medio, monto, estado, acreditado_at)
		values ($1, 'pedido', 'transferencia', 'transferencia', 1000, 'aprobado', now())`, pedido)
	e.exec(t, `insert into payments (order_id, tipo, proveedor, medio, monto, estado, acreditado_at)
		values ($1, 'pedido', 'transferencia', 'transferencia', 0, 'aprobado', now())`, pedido)
	desde, hasta := time.Now().AddDate(0, 0, -1), time.Now().AddDate(0, 0, 1)
	todos, err := e.s.AsientosDelPeriodo(ctx, desde, hasta)
	if err != nil {
		t.Fatal(err)
	}
	cobros := 0
	for _, a := range todos {
		if strings.Contains(a.Concepto, "PED-7002") {
			cobros++
		}
		if asientoEnCero(a) {
			t.Errorf("asiento en cero: %q %+v", a.Concepto, a.Renglones)
		}
	}
	if cobros != 1 {
		t.Errorf("cobros del pedido: %d, quería 1 (el de $ 1.000): %+v", cobros, todos)
	}
}

// Cualquier otro camino que arme un asiento sin importe (un gasto en $ 0
// traído del sistema anterior, un tramo o un recibo en cero) tampoco lo deja:
// armarAsientos los saca antes de devolverlos.
func TestNingunAsientoEnCero(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	e.exec(t, `insert into expenses (fecha, descripcion, importe, medio, circuito) values (now(), 'Flete del ISIS', 0, 'efectivo', 'blanco'),
		(now(), 'Flete', 200, 'efectivo', 'blanco')`)
	desde, hasta := time.Now().AddDate(0, 0, -1), time.Now().AddDate(0, 0, 1)
	todos, err := e.s.AsientosDelPeriodo(ctx, desde, hasta)
	if err != nil {
		t.Fatal(err)
	}
	if len(todos) != 1 {
		t.Errorf("asientos: %d, quería 1 (el flete de $ 200): %+v", len(todos), todos)
	}
	for _, a := range todos {
		if asientoEnCero(a) {
			t.Errorf("asiento en cero: %q %+v", a.Concepto, a.Renglones)
		}
	}
}

func asientoEnCero(a Asiento) bool {
	for _, r := range a.Renglones {
		if math.Abs(r.Debe) >= toleranciaAsiento || math.Abs(r.Haber) >= toleranciaAsiento {
			return false
		}
	}
	return true
}
