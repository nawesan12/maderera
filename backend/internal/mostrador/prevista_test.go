package mostrador

import (
	"strings"
	"testing"

	"mjbj/internal/sqlc"
	"mjbj/internal/ventas"
)

// Lo que el diálogo de «Anular» dice antes de confirmar es lo que después
// hace la anulación (casos de la dueña, 13): la plata de la caja, lo que
// vuelve por afuera, la factura que pide nota de crédito, y el motivo cuando
// no se puede.
func TestPreverLaAnulacion(t *testing.T) {
	e := armar(t)
	admin := e.staff(t, "admin@prueba.test", sqlc.StaffRoleAdmin)

	// En efectivo: sale de la caja abierta, vuelve un renglón al stock.
	ef := e.vendidaSinFactura(t, "admin@prueba.test", VentaPedida{MedioPago: ventas.Efectivo, Lineas: placas(e, 2, 1000)})
	st, m, b := pedir(t, admin, "GET", e.u+"/api/v1/mostrador/ventas/"+ef.pedido+"/anular", nil)
	if st != 200 || m["noSePuede"] != "" || m["efectivo"] != 2000.0 || m["cajaAbierta"] != true || m["renglones"] != 1.0 ||
		m["porAfuera"] != 0.0 || m["factura"] != nil {
		t.Fatalf("efectivo: %d %s", st, b)
	}
	// Anulada, ya no se puede, y la plata que dijo es la que salió.
	if st, _, b := pedir(t, admin, "POST", e.u+"/api/v1/mostrador/ventas/"+ef.pedido+"/anular", map[string]any{"motivo": "Se cobró dos veces"}); st != 200 {
		t.Fatalf("anular: %d %s", st, b)
	}
	if s := e.num(t, `select coalesce(sum(monto), 0)::float8 from cash_movements where order_id = $1 and tipo = 'devolucion'`, ef.pedido); s != -2000 {
		t.Fatalf("salió de la caja %v, el diálogo dijo 2000", s)
	}
	_, m, b = pedir(t, admin, "GET", e.u+"/api/v1/mostrador/ventas/"+ef.pedido+"/anular", nil)
	if m["noSePuede"] != "Esa venta ya estaba anulada." {
		t.Fatalf("anulada: %s", b)
	}

	// Con débito y factura con CAE: vuelve por el posnet y pide la nota.
	fa := e.vendidaYFacturada(t, "admin@prueba.test", VentaPedida{MedioPago: ventas.Debito, Lineas: placas(e, 1, 1500),
		Pagos: []ventas.PagoDeVenta{{Medio: ventas.Debito, Importe: 1500, NroLote: ptrTexto("1"), NroCupon: ptrTexto("2")}}})
	_, m, b = pedir(t, admin, "GET", e.u+"/api/v1/mostrador/ventas/"+fa.pedido+"/anular", nil)
	if m["noSePuede"] != "" || m["efectivo"] != 0.0 || m["facturaId"] != fa.factura || m["facturaSinCae"] != false ||
		!strings.HasPrefix(m["factura"].(string), "Factura ") {
		t.Fatalf("con factura: %s", b)
	}

	// Sin caja abierta, una venta en efectivo no se puede: lo dice antes.
	ot := e.vendidaSinFactura(t, "admin@prueba.test", VentaPedida{MedioPago: ventas.Efectivo, Lineas: placas(e, 1, 700)})
	e.exec(t, `update cash_sessions set estado = 'cerrada', cerrada_at = now() where branch_id = $1`, e.central)
	_, m, b = pedir(t, admin, "GET", e.u+"/api/v1/mostrador/ventas/"+ot.pedido+"/anular", nil)
	if !strings.Contains(m["noSePuede"].(string), "no hay caja abierta") {
		t.Fatalf("sin caja: %s", b)
	}
	if st, _, _ := pedir(t, admin, "GET", e.u+"/api/v1/mostrador/ventas/no-existe/anular", nil); st != 200 {
		t.Fatalf("un id roto: %d", st)
	}
}

// El pedido aparte que cobra lo de un corte de otro pedido («Cobrar
// aparte»): anularlo deja lo del corte sin cobrar, y el diálogo lo dice. Antes
// decía «Qué va a pasar» y nada abajo (recorrido del 29/12).
func TestPreverLaAnulacionDelPedidoAparteDeUnCorte(t *testing.T) {
	e := armar(t)
	admin := e.staff(t, "admin@prueba.test", sqlc.StaffRoleAdmin)
	del := e.vendidaSinFactura(t, "admin@prueba.test", VentaPedida{MedioPago: ventas.Efectivo, Lineas: placas(e, 1, 1000)})
	aparte := e.vendidaSinFactura(t, "admin@prueba.test", VentaPedida{MedioPago: ventas.Efectivo, Lineas: placas(e, 1, 100)})
	e.exec(t, `insert into cutting_orders (numero, contacto_nombre, branch_id, variant_id, material_descripcion, placas, pasadas, estado, order_id, cargo_order_id)
		values ('CRT-77', 'Juan', $1, $2, 'Melamina', 1, 4, 'en-cola', $3, $4)`, e.central, e.placa, del.pedido, aparte.pedido)
	_, m, b := pedir(t, admin, "GET", e.u+"/api/v1/mostrador/ventas/"+aparte.pedido+"/anular", nil)
	cobra, _ := m["cobraCortes"].([]any)
	if len(cobra) != 1 || cobra[0] != "CRT-77" || m["cortes"] != 0.0 {
		t.Fatalf("el aparte: %s", b)
	}
	// El pedido del corte no lo cobra: lo tiene.
	_, m, b = pedir(t, admin, "GET", e.u+"/api/v1/mostrador/ventas/"+del.pedido+"/anular", nil)
	if cobra, _ := m["cobraCortes"].([]any); len(cobra) != 0 || m["cortes"] != 1.0 {
		t.Fatalf("el del corte: %s", b)
	}
}

// Recorrido del 29/12: anular una venta cancelaba también el corte que
// estaba en la máquina, y el terminado quedaba colgado de la venta anulada
// mientras la placa cortada volvía al stock. Ahora frena, como Cancelar en
// Pedidos, y el diálogo lo dice antes.
func TestAnularUnaVentaConElCorteFueraDeLaCola(t *testing.T) {
	e := armar(t)
	admin := e.staff(t, "admin@prueba.test", sqlc.StaffRoleAdmin)
	for _, caso := range []struct{ estado, dice string }{
		{"en-proceso", "está en la máquina"},
		{"terminado", "ya está terminado"},
		{"retirado", "ya se retiró"},
	} {
		v := e.vendidaSinFactura(t, "admin@prueba.test", VentaPedida{MedioPago: ventas.Efectivo, Lineas: placas(e, 1, 1000)})
		e.exec(t, `insert into cutting_orders (numero, contacto_nombre, branch_id, variant_id, material_descripcion, placas, pasadas, estado, order_id)
			values ('CRT-'||$4, 'Juan', $1, $2, 'Melamina', 1, 4, $4::estado_corte, $3)`, e.central, e.placa, v.pedido, caso.estado)
		_, m, b := pedir(t, admin, "GET", e.u+"/api/v1/mostrador/ventas/"+v.pedido+"/anular", nil)
		if !strings.Contains(m["noSePuede"].(string), caso.dice) {
			t.Fatalf("%s, la prevista: %s", caso.estado, b)
		}
		if st, _, b := pedir(t, admin, "POST", e.u+"/api/v1/mostrador/ventas/"+v.pedido+"/anular", map[string]any{"motivo": "No lo quiere"}); st == 200 || !strings.Contains(b, caso.dice) {
			t.Fatalf("%s, anular: %d %s", caso.estado, st, b)
		}
		if est := e.txt(t, `select estado::text from cutting_orders where order_id = $1`, v.pedido); est != caso.estado {
			t.Fatalf("%s: el corte quedó %s", caso.estado, est)
		}
	}
}
