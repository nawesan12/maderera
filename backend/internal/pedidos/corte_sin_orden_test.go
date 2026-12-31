package pedidos

import (
	"context"
	"strings"
	"testing"

	"mjbj/internal/entregas"
	"mjbj/internal/sqlc"
)

// Un pedido que cobra un corte y no tiene orden de corte (decisión del
// 31/12/2026): el presupuesto del panel suma «Corte de MDF» en pasadas, se
// pasa a pedido y nadie lo manda al taller. No se marca listo ni sale
// hasta mandarlo a cortar o sacar el corte con «Corregir».
func TestPedidoConCorteCobradoYSinOrden(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	_, ses := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	nuevo := func(numero string) (string, string) {
		pedido := e.id(t, `insert into orders (numero, contacto_nombre, branch_id, origen, estado, subtotal, total)
			values ($1, 'Carpintería López', $2, 'telefono', 'preparando', 92420, 92420) returning id`, numero, e.sucursal)
		e.exec(t, `insert into order_items (order_id, variant_id, descripcion, unidad, cantidad, precio_unitario, subtotal)
			values ($1, $2, 'MDF 18 mm', 'unidad', 1, 84500, 84500)`, pedido, e.placa)
		corte := e.id(t, `insert into order_items (order_id, descripcion, unidad, cantidad, precio_unitario, subtotal)
			values ($1, 'Corte de MDF', 'pasada', 6, 1320, 7920) returning id`, pedido)
		return pedido, corte
	}
	recibe := entregas.NuevoReceptor(nil, nil)

	pedido, _ := nuevo("PED-2001")
	_, err := e.s.Avanzar(ctx, ses, pedido, "preparando", recibe)
	if err == nil || !strings.Contains(err.Error(), "PED-2001 "+entregas.CorteNoEstaEnElTaller) || !strings.Contains(err.Error(), "mandalo a cortar") {
		t.Fatalf("listo sin orden de corte: %v", err)
	}
	if f, err := e.s.Pedido(ctx, pedido, false); err != nil || !f.CorteSinOrden {
		t.Errorf("la ficha no lo marca: %v", err)
	}
	if l, err := e.s.ListarPedidos(ctx, Filtros{}); err != nil || len(l) == 0 || !l[0].CorteSinOrden {
		t.Errorf("el tablero no lo marca: %v", err)
	}
	// Tampoco sale con el remito que completa el pedido.
	nombre, dni := "Juan Pérez", "30111222"
	if _, err := entregas.Nuevo(e.pool, silencio).CrearEntrega(ctx, ses, entregas.FormRemito{OrderID: pedido, Tipo: "retiro",
		ReceptorNombre: &nombre, ReceptorDocumento: &dni,
		Lineas: []entregas.LineaAEntregar{{OrderItemID: e.renglonDeLaPlaca(t, pedido), Cantidad: 1}}}); err == nil ||
		!strings.Contains(err.Error(), entregas.CorteNoEstaEnElTaller) {
		t.Errorf("remito sin orden de corte: %v", err)
	}

	// Con la orden de corte en la cola espera el corte; terminado, sale.
	corte := e.id(t, `insert into cutting_orders (numero, order_id, contacto_nombre, material_descripcion, estado, placas)
		values ('CRT-90', $1, 'Carpintería López', 'MDF', 'en-cola', 1) returning id`, pedido)
	if _, err := e.s.Avanzar(ctx, ses, pedido, "preparando", recibe); err == nil || !strings.Contains(err.Error(), "CRT-90") {
		t.Fatalf("con el corte en la cola: %v", err)
	}
	e.exec(t, `update cutting_orders set estado = 'terminado' where id = $1`, corte)
	if _, err := e.s.Avanzar(ctx, ses, pedido, "preparando", recibe); err != nil {
		t.Fatalf("con el corte terminado: %v", err)
	}

	// Un corte anulado no cuenta.
	otro, _ := nuevo("PED-2002")
	e.exec(t, `insert into cutting_orders (numero, order_id, contacto_nombre, material_descripcion, estado, placas)
		values ('CRT-91', $1, 'Carpintería López', 'MDF', 'cancelado', 1)`, otro)
	if _, err := e.s.Avanzar(ctx, ses, otro, "preparando", recibe); err == nil || !strings.Contains(err.Error(), entregas.CorteNoEstaEnElTaller) {
		t.Fatalf("con el corte anulado: %v", err)
	}

	// Sacando el corte del pedido, sale.
	tercero, renglon := nuevo("PED-2003")
	if _, err := e.s.Corregir(ctx, ses, tercero, Correccion{Motivo: "No lo corta", Renglones: []RenglonCorregido{{OrderItemID: renglon, Cantidad: 0, PrecioUnitario: 1320}}}); err != nil {
		t.Fatalf("corregir: %v", err)
	}
	if _, err := e.s.Avanzar(ctx, ses, tercero, "preparando", recibe); err != nil {
		t.Fatalf("sin el corte: %v", err)
	}
}
