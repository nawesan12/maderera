package pedidos

import (
	"context"
	"testing"

	"mjbj/internal/sqlc"
)

// Los pedidos de la tienda y del bot que nadie paga se cancelan solos al
// vencer el plazo y liberan la mercadería (revisión de seguridad, 22/12):
// antes quedaban «pendiente» con la reserva para siempre. Lo que cargó el
// personal, lo que está en revisión de pago, la cuenta corriente y lo que
// todavía no venció no se tocan.
func TestPedidosSinPagarVencenYLiberanElStock(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	_, ses := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)

	// Un pedido «de la tienda»: lo arma la conversión (reserva la placa) y
	// se lo deja como lo deja el checkout o el bot.
	deLaTienda := func(cantidad float64, medio, hace string) string {
		id := e.pedido(t, ses, cantidad)
		e.exec(t, `update orders set origen = 'tienda', medio_pago = $2::medio_pago, estado_pago = 'pendiente', created_by_user_id = null,
			quote_id = null, created_at = now() - $3::interval where id = $1`, id, medio, hace)
		return id
	}
	bot := deLaTienda(1, "mercado_pago", "49 hours")
	transferencia := deLaTienda(2, "transferencia", "3 days")
	enRevision := deLaTienda(4, "transferencia", "3 days")
	e.exec(t, `insert into payments (order_id, tipo, proveedor, monto, estado) values ($1, 'pedido', 'transferencia', 100, 'en_revision')`, enRevision)
	reciente := deLaTienda(8, "mercado_pago", "47 hours")
	alRetirar := deLaTienda(16, "efectivo", "3 days")
	aCuenta := deLaTienda(32, "cuenta_corriente", "30 days")
	// Del panel: un pedido que pasó de un presupuesto (origen presupuesto)
	// y uno de la tienda que cargó alguien del personal.
	delPanel := e.pedido(t, ses, 64)
	e.exec(t, `update orders set created_at = now() - interval '30 days' where id = $1`, delPanel)
	cargadoPorElPersonal := deLaTienda(128, "mercado_pago", "30 days")
	e.exec(t, `update orders set created_by_user_id = $2 where id = $1`, cargadoPorElPersonal, ses.UserID)
	if r := e.reservado(t, e.placa); r != 255 {
		t.Fatalf("reservado al empezar: %v", r)
	}

	vencidos, err := e.s.VencerSinPagar(ctx, ConfigVencimiento{Horas: 48, HorasAlRetirar: 168})
	if err != nil {
		t.Fatal(err)
	}
	if len(vencidos) != 2 {
		t.Fatalf("vencieron %d pedidos, tendrían que ser 2 (el del bot y la transferencia): %+v", len(vencidos), vencidos)
	}
	estado := func(id string) string { return e.texto(t, `select estado::text from orders where id = $1`, id) }
	for _, id := range []string{bot, transferencia} {
		if estado(id) != "cancelado" {
			t.Errorf("el pedido %s quedó %s", id, estado(id))
		}
		if e.numero(t, `select count(*) from orders where id = $1 and vencido_at is not null`, id) != 1 {
			t.Errorf("el pedido %s no quedó marcado vencido", id)
		}
		if n := e.numero(t, `select count(*) from order_status_history where order_id = $1 and estado = 'cancelado' and nota like 'Venció sin pagar%'`, id); n != 1 {
			t.Errorf("historial del vencido %s: %v", id, n)
		}
		if n := e.numero(t, `select count(*) from trabajos where tipo = 'pedido.estado' and carga->>'orderId' = $1 and carga->>'estado' = 'cancelado'`, id); n != 1 {
			t.Errorf("aviso al cliente del vencido %s: %v", id, n)
		}
		if n := e.numero(t, `select count(*) from audit_log where entidad = 'pedido' and entidad_id = $1 and descripcion like '%Venció sin pagar%'`, id); n != 1 {
			t.Errorf("bitácora del vencido %s: %v", id, n)
		}
	}
	for _, id := range []string{enRevision, reciente, alRetirar, aCuenta, delPanel, cargadoPorElPersonal} {
		if estado(id) != "pendiente" {
			t.Errorf("el pedido %s no tenía que vencer y quedó %s", id, estado(id))
		}
	}
	if r := e.reservado(t, e.placa); r != 252 {
		t.Errorf("reservado después de vencer: %v, tendría que ser 252 (se liberan 1 + 2)", r)
	}

	// El que se paga al retirar vence a la semana; con 0 horas, nunca.
	e.exec(t, `update orders set created_at = now() - interval '8 days' where id = $1`, alRetirar)
	if v, err := e.s.VencerSinPagar(ctx, ConfigVencimiento{Horas: 48, HorasAlRetirar: 0}); err != nil || len(v) != 0 {
		t.Fatalf("con el plazo al retirar apagado venció igual: %+v %v", v, err)
	}
	if v, err := e.s.VencerSinPagar(ctx, ConfigVencimiento{Horas: 48, HorasAlRetirar: 168}); err != nil || len(v) != 1 || v[0].ID != alRetirar {
		t.Fatalf("el de pagar al retirar a los 8 días: %+v %v", v, err)
	}
	// Una segunda vuelta no hace nada: ya están cancelados.
	if v, err := e.s.VencerSinPagar(ctx, ConfigVencimiento{Horas: 48, HorasAlRetirar: 168}); err != nil || len(v) != 0 {
		t.Fatalf("segunda vuelta: %+v %v", v, err)
	}
	if n := e.numero(t, `select count(*) from order_status_history where order_id = $1 and estado = 'cancelado'`, bot); n != 1 {
		t.Errorf("cancelaciones del pedido del bot: %v", n)
	}
}
