package mostrador

import (
	"strings"
	"testing"

	"mjbj/internal/sqlc"
)

// El presupuesto cuyo pedido se canceló vuelve a venderse en el mostrador
// (recorrido de stock, 31/12), como ya se vuelve a pasar a pedido desde el
// panel: el mostrador decía «ya se pasó al pedido PED-…» aunque ese pedido
// estuviera cancelado, y el presupuesto quedaba trabado.
func TestElPresupuestoDeUnPedidoCanceladoSeVendeEnElMostrador(t *testing.T) {
	e := armar(t)
	ven := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	var quote string
	if err := e.pool.QueryRow(t.Context(), `insert into quotes (numero, contacto_nombre, estado, subtotal, total)
		values ('P-2026-0021', 'Valeria Torres', 'aceptado', 90001, 90001) returning id::text`).Scan(&quote); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(t.Context(), `insert into quote_items (quote_id, variant_id, descripcion, unidad, cantidad, precio_unitario, subtotal)
		values ($1, $2, 'Fenólico 18 mm', 'placa', 2, 45000.5, 90001)`, quote, e.placa); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(t.Context(), `insert into orders (numero, quote_id, contacto_nombre, estado, origen, subtotal, total)
		values ('PED-0900', $1, 'Valeria Torres', 'cancelado', 'presupuesto', 90001, 90001)`, quote); err != nil {
		t.Fatal(err)
	}
	if st, _, b := pedir(t, ven, "GET", e.u+"/api/v1/mostrador/presupuestos/P-2026-0021", nil); st != 200 {
		t.Fatalf("traer: %d %s", st, b)
	}
	v := e.venta("transferencia", e.lineaPlaca(2))
	v["presupuestoId"] = quote
	if st, m, b := pedir(t, ven, "POST", e.u+"/api/v1/mostrador/ventas", v); st != 200 || m["ok"] != true {
		t.Fatalf("cobrar: %d %s", st, b)
	}
	// Vendido, ya no: lo frena la venta viva.
	if st, _, b := pedir(t, ven, "GET", e.u+"/api/v1/mostrador/presupuestos/P-2026-0021", nil); st != 422 || !strings.Contains(b, "ya se pasó al pedido PED-") || strings.Contains(b, "PED-0900") {
		t.Errorf("otra vez: %d %s", st, b)
	}
}
