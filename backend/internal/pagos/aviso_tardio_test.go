package pagos

import (
	"context"
	"strings"
	"testing"

	"mjbj/internal/auth"
	"mjbj/internal/sqlc"
)

// **El aviso que llega tarde (casos, 37).** El cliente abrió el pago y
// tardó; mientras tanto el pedido se canceló. Mercado Pago aprueba horas
// después y avisa dos veces: el pago queda en revisión con lo que hay que
// hacer, el pedido sigue cancelado y sin «Pagado», no sale ningún «tu pago
// se acreditó» y el panel no lo deja acreditar. Cuando se devuelve desde
// Mercado Pago, el aviso del reintegro lo deja «reintegrado». Antes el
// pedido cancelado quedaba pagado y la plata, sin nadie que la devolviera.
func TestAvisoTardioDeUnPedidoCancelado(t *testing.T) {
	e := armar(t, true)
	ctx := context.Background()
	pedidoID, token := e.pedido(t, "PED-1040")
	abierto, err := e.s.PagarPedido(ctx, "PED-1040", token, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `update orders set estado = 'cancelado' where id = $1`, pedidoID); err != nil {
		t.Fatal(err)
	}

	e.mp.pago("4040", "approved", "accredited", 204732, abierto.PagoID)
	e.avisarEvento(t, "4040", "req-40a", claveMP, 401)
	e.avisarEvento(t, "4040", "req-40b", claveMP, 402)
	if _, err := e.cola.Procesar(ctx, 20); err != nil {
		t.Fatal(err)
	}
	if est := e.texto(t, `select estado::text from payments where id = $1`, abierto.PagoID); est != "en_revision" {
		t.Fatalf("pago %s", est)
	}
	if m := e.texto(t, `select motivo_rechazo from payments where id = $1`, abierto.PagoID); !strings.Contains(m, "PED-1040 ya cancelado") {
		t.Fatalf("motivo %q", m)
	}
	if est := e.texto(t, `select estado_pago::text || ' ' || estado::text from orders where id = $1`, pedidoID); est != "pendiente cancelado" {
		t.Fatalf("pedido %s", est)
	}
	if n := e.numero(t, `select count(*) from trabajos where tipo = 'pago.resultado'`); n != 0 {
		t.Fatalf("%v avisos de «se acreditó»", n)
	}
	if n := e.numero(t, `select count(*) from payment_events`); n != 2 {
		t.Fatalf("%v avisos guardados", n)
	}

	// Cobranzas lo muestra como de un pedido cancelado, sin «Debe».
	lista, err := e.s.Listar(ctx, "en_revision", nil)
	if err != nil || len(lista) != 1 || !lista[0].PedidoCancelado || lista[0].SaldoCliente != nil {
		t.Fatalf("en Cobranzas: %+v %v", lista, err)
	}
	if _, err := e.ses.AltaDeStaff(ctx, "duena40@prueba.test", "una clave larga", "Sim Dueña", sqlc.StaffRoleAdmin); err != nil {
		t.Fatal(err)
	}
	admin := &auth.Sesion{UserID: e.texto(t, `select id from "user" where email = 'duena40@prueba.test'`)}
	if _, err := e.s.Conciliar(ctx, admin, abierto.PagoID, "aprobar", nil); err == nil || !strings.Contains(err.Error(), "devolvé el pago") {
		t.Fatalf("acreditar a mano: %v", err)
	}
	if est := e.texto(t, `select estado_pago::text from orders where id = $1`, pedidoID); est != "pendiente" {
		t.Fatalf("acreditado a mano: %s", est)
	}

	e.mp.pago("4040", "refunded", "refunded", 204732, abierto.PagoID)
	e.avisarEvento(t, "4040", "req-40c", claveMP, 403)
	if _, err := e.cola.Procesar(ctx, 20); err != nil {
		t.Fatal(err)
	}
	if est := e.texto(t, `select estado::text from payments where id = $1`, abierto.PagoID); est != "reintegrado" {
		t.Fatalf("después de devolver: %s", est)
	}
}

// El aviso tardío de un pedido que sigue vivo lo pone al día: pasa a pagado.
func TestAvisoTardioDeUnPedidoVivo(t *testing.T) {
	e := armar(t, true)
	ctx := context.Background()
	pedidoID, token := e.pedido(t, "PED-1041")
	abierto, _ := e.s.PagarPedido(ctx, "PED-1041", token, nil)
	e.mp.pago("4141", "pending", "pending_contingency", 204732, abierto.PagoID)
	e.avisarEvento(t, "4141", "req-41a", claveMP, 411)
	if _, err := e.cola.Procesar(ctx, 20); err != nil {
		t.Fatal(err)
	}
	e.mp.pago("4141", "approved", "accredited", 204732, abierto.PagoID)
	// El mismo aviso dos veces (el reintento de Mercado Pago) y otro aviso
	// del mismo pago: un solo cobro.
	e.avisarEvento(t, "4141", "req-41b", claveMP, 412)
	e.avisarEvento(t, "4141", "req-41b", claveMP, 412)
	e.avisarEvento(t, "4141", "req-41c", claveMP, 413)
	if _, err := e.cola.Procesar(ctx, 20); err != nil {
		t.Fatal(err)
	}
	if est := e.texto(t, `select estado_pago::text from orders where id = $1`, pedidoID); est != "pagado" {
		t.Fatalf("pedido %s", est)
	}
	if n := e.numero(t, `select count(*) from trabajos where tipo = 'pago.resultado'`); n != 1 {
		t.Fatalf("%v avisos al cliente", n)
	}
}

// Un aviso que vuelve a aprobar un pago ya reintegrado de un mes cerrado lo frena la
// base (MJ001): queda anotado en el aviso para resolver a mano y no se
// reintenta, que no lo arreglaría (23/12/2026).
func TestAvisoSobreUnMesCerradoNoSeReintenta(t *testing.T) {
	e := armar(t, true)
	ctx := context.Background()
	_, token := e.pedido(t, "PED-1041")
	abierto, err := e.s.PagarPedido(ctx, "PED-1041", token, nil)
	if err != nil {
		t.Fatal(err)
	}
	e.mp.pago("4141", "approved", "accredited", 204732, abierto.PagoID)
	e.avisarEvento(t, "4141", "req-41a", claveMP, 411)
	if _, err := e.cola.Procesar(ctx, 20); err != nil {
		t.Fatal(err)
	}
	e.mp.pago("4141", "refunded", "refunded", 204732, abierto.PagoID)
	e.avisarEvento(t, "4141", "req-41r", claveMP, 413)
	if _, err := e.cola.Procesar(ctx, 20); err != nil {
		t.Fatal(err)
	}
	if est := e.texto(t, `select estado::text from payments where id = $1`, abierto.PagoID); est != "reintegrado" {
		t.Fatalf("pago %s", est)
	}
	if _, err := e.pool.Exec(ctx, `insert into meses_cerrados (mes) select mes_de_instante(asentado_at) from payments where id = $1`, abierto.PagoID); err != nil {
		t.Fatal(err)
	}
	// Mercado Pago lo vuelve a dar por aprobado (des-reintegra) después del cierre.
	e.mp.pago("4141", "approved", "accredited", 204732, abierto.PagoID)
	e.avisarEvento(t, "4141", "req-41b", claveMP, 412)
	if _, err := e.cola.Procesar(ctx, 20); err != nil {
		t.Fatal(err)
	}
	if est := e.texto(t, `select estado::text from payments where id = $1`, abierto.PagoID); est != "reintegrado" {
		t.Fatalf("el pago del mes cerrado cambió: %s", est)
	}
	if m := e.texto(t, `select coalesce(string_agg(error, ' '), '') from payment_events`); !strings.Contains(m, "mes cerrado") {
		t.Fatalf("el aviso no dice por qué: %q", m)
	}
	if n := e.numero(t, `select count(*) from trabajos where tipo = 'pago.aviso' and estado <> 'hecho'`); n != 0 {
		t.Fatalf("%v avisos quedaron para reintentar", n)
	}
}
