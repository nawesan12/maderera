package pagos

import (
	"context"
	"strings"
	"testing"

	"mjbj/internal/cobros"
	"mjbj/internal/limites"
	"mjbj/internal/sqlc"
)

// **La transferencia de un pedido por más de lo que falta** (el caso que la
// revisión del 28/12 dejó abierto). La del portal iba siempre por lo que
// faltaba y la de WhatsApp no se podía cargar por más: si el cliente había
// transferido de más, eso no quedaba en ningún lado. Ahora el cliente dice
// cuánto transfirió, y al acreditarla el pago queda por lo que falta y lo de
// más, a favor en la cuenta del cliente con su recibo, o, sin cliente, la
// conciliación dice que hay que devolverlo. Lo mismo si mientras esperaba la
// verificación se cobró otra parte del pedido.
func TestLaTransferenciaDeMasDeUnPedido(t *testing.T) {
	e := armar(t, false)
	ctx := context.Background()
	ses := e.vendedora(t, "marina@prueba.test")
	x := Extras{Lim: limites.Nuevo(sqlc.New(e.pool), silencio), Disco: e.disco}
	pdf := func(s string) *Archivo { return &Archivo{Datos: []byte("%PDF-1.4 " + s), Tipo: "application/pdf"} }
	cliente := e.id(t, `insert into customers (nombre, tipo) values ('Carpintería Sur', 'particular') returning id`)
	saldo := func() float64 {
		return e.numero(t, `select coalesce(sum(monto), 0)::float8 from account_movements where customer_id = $1`, cliente)
	}
	conCliente := func(numero string) (string, string) {
		pedido, token := e.pedido(t, numero)
		if _, err := e.pool.Exec(ctx, `update orders set customer_id = $2 where id = $1`, pedido, cliente); err != nil {
			t.Fatal(err)
		}
		return pedido, token
	}
	pagoDe := func(pedido string) string {
		return e.texto(t, `select id::text from payments where order_id = $1 and estado = 'en_revision'`, pedido)
	}
	estadoPago := func(pedido string) string {
		return e.texto(t, `select estado_pago::text from orders where id = $1`, pedido)
	}

	// Lo que no es un importe se frena con qué hacer.
	_, token := e.pedido(t, "PED-3000")
	if _, err := e.s.SubirComprobantePor(ctx, x, "PED-3000", token, "mucho", nil, pdf("mal")); !strings.Contains(textoDelError(err), "Poné cuánto transferiste.") {
		t.Errorf("el importe mal: %v", textoDelError(err))
	}

	// Con cliente, desde el portal: $ 250.000 de un pedido de $ 204.732.
	pedido, token := conCliente("PED-3001")
	if _, err := e.s.SubirComprobantePor(ctx, x, "PED-3001", token, "250.000", nil, pdf("de más")); err != nil {
		t.Fatal(err)
	}
	pago := pagoDe(pedido)
	if m := e.numero(t, `select monto::float8 from payments where id = $1`, pago); m != 250000 {
		t.Errorf("el comprobante va por %v, no por lo que dijo el cliente", m)
	}
	r, err := e.s.Conciliar(ctx, ses, pago, "aprobar", nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Aviso == nil || !strings.Contains(*r.Aviso, "le quedan a favor en la cuenta corriente, con el recibo REC-") ||
		!strings.Contains(*r.Aviso, "$ 45.268") {
		t.Errorf("el aviso de la conciliación: %v", r.Aviso)
	}
	if m := e.numero(t, `select monto::float8 from payments where id = $1 and estado = 'aprobado'`, pago); m != 204732 || estadoPago(pedido) != "pagado" {
		t.Errorf("el pago quedó por %v (quiere lo que faltaba), pedido %s", m, estadoPago(pedido))
	}
	if sd := saldo(); sd != -45268 {
		t.Errorf("a favor: saldo %v (quiere -45268)", sd)
	}
	if got := e.texto(t, `select r.total::text || ' ' || (r.order_id is null)::text || ' ' || r.concepto from receipts r where r.customer_id = $1`, cliente); got !=
		"45268.00 true A favor: lo de más de la transferencia del pedido PED-3001" {
		t.Errorf("el recibo de lo de más: %s", got)
	}
	if nota := e.texto(t, `select nota from order_status_history where order_id = $1 order by created_at desc limit 1`, pedido); !strings.Contains(nota, "de más, a favor del cliente con el recibo REC-") {
		t.Errorf("el historial del pedido: %s", nota)
	}

	// Sin cliente: el pago queda por lo que falta y la conciliación dice que
	// hay que devolver lo de más.
	pedido, token = e.pedido(t, "PED-3002")
	if _, err := e.s.SubirComprobantePor(ctx, x, "PED-3002", token, "210000", nil, pdf("sin cliente")); err != nil {
		t.Fatal(err)
	}
	r, err = e.s.Conciliar(ctx, ses, pagoDe(pedido), "aprobar", nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Aviso == nil || !strings.Contains(*r.Aviso, "devolvele $ 5.268 a Juan.") {
		t.Errorf("sin cliente, el aviso: %v", r.Aviso)
	}
	if m := e.numero(t, `select monto::float8 from payments where order_id = $1`, pedido); m != 204732 || estadoPago(pedido) != "pagado" {
		t.Errorf("sin cliente, el pago quedó por %v, pedido %s", m, estadoPago(pedido))
	}

	// Por WhatsApp, por más de lo que falta: se carga y pasa lo mismo.
	conversacion := e.id(t, `insert into whatsapp_conversaciones (wa_jid) values ('5492235550000@s.whatsapp.net') returning id`)
	mensaje := e.id(t, `insert into whatsapp_mensajes (conversacion_id, direccion) values ($1, 'entrante') returning id`, conversacion)
	pedido, _ = conCliente("PED-3003")
	pago, err = e.s.CargarComprobanteRecibido(ctx, x, ComprobanteRecibido{Pedido: pedido, Importe: 214732, MensajeID: mensaje, Sesion: ses, Archivo: pdf("whatsapp")})
	if err != nil {
		t.Fatalf("por WhatsApp, de más: %v", textoDelError(err))
	}
	antes := saldo()
	if _, err := e.s.Conciliar(ctx, ses, pago, "aprobar", nil); err != nil {
		t.Fatal(err)
	}
	if sd := saldo(); sd != antes-10000 || estadoPago(pedido) != "pagado" {
		t.Errorf("por WhatsApp: saldo %v (quiere %v), pedido %s", sd, antes-10000, estadoPago(pedido))
	}

	// Se cobró una seña mientras la transferencia esperaba: lo que trajo de
	// más que lo que quedaba también queda a favor, y el pedido no queda
	// cobrado dos veces.
	pedido, token = conCliente("PED-3004")
	if _, err := e.s.SubirComprobante(ctx, x, "PED-3004", token, nil, pdf("por todo")); err != nil {
		t.Fatal(err)
	}
	pago = pagoDe(pedido)
	if _, err := cobros.Nuevo(e.pool, silencio).CobrarAClienteEn(ctx, ses, cliente, pedido, "", `[{"medio":"transferencia","importe":"4732"}]`, "sena-3004", ""); err != nil {
		t.Fatal(err)
	}
	antes = saldo()
	if _, err := e.s.Conciliar(ctx, ses, pago, "aprobar", nil); err != nil {
		t.Fatal(err)
	}
	cobrado := e.numero(t, `select (select coalesce(sum(monto), 0) from payments where order_id = $1 and estado = 'aprobado')
		+ (select coalesce(sum(total), 0) from receipts where order_id = $1 and estado = 'emitido')`, pedido)
	if sd := saldo(); sd != antes-4732 || cobrado != 204732 || estadoPago(pedido) != "pagado" {
		t.Errorf("con la seña en el medio: saldo %v (quiere %v), cobrado %v, pedido %s", sd, antes-4732, cobrado, estadoPago(pedido))
	}
}
