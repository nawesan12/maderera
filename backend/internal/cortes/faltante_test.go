package cortes

import (
	"context"
	"testing"

	"mjbj/internal/auth"
	"mjbj/internal/sqlc"
)

// El corte terminado de una venta del mostrador que espera mercadería (el
// depósito anotó que falta una placa): no pasa sola a «listo» ni le avisa
// al cliente; el historial dice que espera.
func TestElCorteTerminadoNoPoneListoSiFaltaAlgo(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	s := Nuevo(e.pool, silencio)
	rol := sqlc.StaffRoleAdmin
	ses := &auth.Sesion{UserID: "", Rol: sqlc.UserRoleStaff, RolStaff: &rol}
	pedido := e.pedido(t, "PED-1300", map[string]any{"variante": e.melamina, "descripcion": "Melamina", "unidad": "placa", "cantidad": 2, "precio": 84500})
	e.exec(t, `update orders set origen = 'mostrador', estado = 'preparando' where id = $1`, pedido)
	e.exec(t, `insert into pedido_faltantes (order_id, order_item_id, variant_id, branch_id, descripcion, unidad, cantidad, motivo)
		select oi.order_id, oi.id, oi.variant_id, (select id from branches order by sort_order limit 1), oi.descripcion, oi.unidad, 1, 'rota'
		from order_items oi where oi.order_id = $1 and oi.variant_id is not null`, pedido)
	corte := e.txt(t, `insert into cutting_orders (numero, order_id, contacto_nombre, material_descripcion, estado, variant_id, placas)
		values ('CRT-40', $1, 'Gómez', 'Melamina', 'en-proceso', $2, 1) returning id::text`, pedido, e.melamina)
	if _, err := s.Avanzar(ctx, ses, corte, "en-proceso", false); err != nil {
		t.Fatal(err)
	}
	if st := e.txt(t, `select estado::text from orders where id = $1`, pedido); st != "preparando" {
		t.Errorf("con el faltante abierto: %s", st)
	}
	if n := e.txt(t, `select count(*)::text from trabajos where tipo = 'pedido.estado'`); n != "0" {
		t.Errorf("aviso al cliente: %s", n)
	}
	if n := e.txt(t, `select count(*)::text from order_status_history where order_id = $1 and nota = 'Corte CRT-40 terminado · espera mercadería'`, pedido); n != "1" {
		t.Errorf("historial: %s", n)
	}
}
