package pagos

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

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

// Revisión del 29/12, punto 7: el recibo aparte de lo de más de la
// transferencia quedaba como seña del pedido (el reparto lo veía abierto y
// sin cobrar): cuando el pedido se facturaba con CAE, la seña se le aplicaba
// a la factura que el pago ya cancelaba, Deudores quedaba en −45.268 y el
// saldo a favor desaparecía de Anticipos. Ahora es saldo a favor sin destino.
//
// Punto 4: la transferencia que llega con el pedido ya cobrado entero, de un
// pedido con cliente, queda entera a favor (el pago en cero y un recibo por
// el total). Antes quedaba en revisión con «devolvele la plata» mientras la
// pantalla decía que acreditarla dejaba saldo a favor.
func TestLoDeMasDeLaTransferenciaNoEsSenaDelPedido(t *testing.T) {
	e := armar(t, false)
	ctx := context.Background()
	ses := e.vendedora(t, "marina@prueba.test")
	x := Extras{Lim: limites.Nuevo(sqlc.New(e.pool), silencio), Disco: e.disco}
	pdf := func(s string) *Archivo { return &Archivo{Datos: []byte("%PDF-1.4 " + s), Tipo: "application/pdf"} }
	cliente := e.id(t, `insert into customers (nombre, tipo) values ('Carpintería Norte', 'particular') returning id`)
	saldo := func() float64 {
		return e.numero(t, `select coalesce(sum(monto), 0)::float8 from account_movements where customer_id = $1`, cliente)
	}
	pedido, token := e.pedido(t, "PED-3101")
	if _, err := e.pool.Exec(ctx, `update orders set customer_id = $2 where id = $1`, pedido, cliente); err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.SubirComprobantePor(ctx, x, "PED-3101", token, "250000", nil, pdf("de más")); err != nil {
		t.Fatal(err)
	}
	pago := e.texto(t, `select id::text from payments where order_id = $1 and estado = 'en_revision'`, pedido)
	if _, err := e.s.Conciliar(ctx, ses, pago, "aprobar", nil); err != nil {
		t.Fatal(err)
	}
	// El pedido se factura con CAE, por lo que cobró el pago.
	if _, err := e.pool.Exec(ctx, `insert into invoices (tipo, punto_venta, numero, receptor_nombre, neto, iva21, iva105, iva27, tributos, total, estado,
		fecha_emision, cae, customer_id, order_id) values ('factura_b', 3, 1, 'Carpintería Norte', 169200, 35532, 0, 0, 0, 204732, 'autorizada',
		now() + interval '1 minute', '7612', $1, $2)`, cliente, pedido); err != nil {
		t.Fatal(err)
	}
	motor := func() cobros.ResultadoDelReparto {
		t.Helper()
		ev, err := cobros.CargarEventos(ctx, e.pool, time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC), "c:"+cliente)
		if err != nil {
			t.Fatal(err)
		}
		return cobros.RepartirCobros(ev)
	}
	res := motor()
	if d, a := res.Deudores["c:"+cliente], res.Anticipos["c:"+cliente]; d != 0 || a != 45268 {
		t.Errorf("con la factura del pedido: Deudores %v (quiere 0), Anticipos %v (quiere 45.268, el saldo a favor)", d, a)
	}
	for _, b := range res.Bolsas {
		if len(b.Destinos) != 0 || !b.PorRegla {
			t.Errorf("lo de más quedó atado a algo: %+v", b)
		}
	}

	// Otra transferencia de $ 30.000 del mismo pedido, ya cobrado entero: le
	// queda entera a favor.
	if _, err := e.pool.Exec(ctx, `insert into payments (order_id, customer_id, tipo, proveedor, medio, monto, estado)
		values ($1, $2, 'pedido', 'transferencia', 'transferencia', 30000, 'en_revision')`, pedido, cliente); err != nil {
		t.Fatal(err)
	}
	otro := e.texto(t, `select id::text from payments where order_id = $1 and estado = 'en_revision'`, pedido)
	antes := saldo()
	r, err := e.s.Conciliar(ctx, ses, otro, "aprobar", nil)
	if err != nil {
		t.Fatalf("la transferencia con el pedido ya cobrado: %v", textoDelError(err))
	}
	if aviso := fmt.Sprint(r.Aviso); r.Aviso == nil ||
		!strings.Contains(*r.Aviso, "El pedido ya estaba cobrado: los $ 30.000 de la transferencia le quedan a favor en la cuenta corriente, con el recibo REC-") {
		if r.Aviso != nil {
			aviso = *r.Aviso
		}
		t.Errorf("el aviso: %s", aviso)
	}
	if sd := saldo(); sd != antes-30000 {
		t.Errorf("a favor: saldo %v (quiere %v)", sd, antes-30000)
	}
	if m := e.numero(t, `select monto::float8 from payments where id = $1 and estado = 'aprobado'`, otro); m != 0 {
		t.Errorf("el pago quedó por %v (quiere 0: todo es lo de más)", m)
	}
	if res := motor(); res.Deudores["c:"+cliente] != 0 || res.Anticipos["c:"+cliente] != 75268 {
		t.Errorf("Deudores %v, Anticipos %v (quiere 0 y 75.268)", res.Deudores["c:"+cliente], res.Anticipos["c:"+cliente])
	}
	// Repetir la conciliación no lo vuelve a dejar a favor.
	if _, err := e.s.Conciliar(ctx, ses, otro, "aprobar", nil); err == nil {
		t.Errorf("se acreditó dos veces")
	}
	if sd := saldo(); sd != antes-30000 {
		t.Errorf("después del reintento: saldo %v", sd)
	}
}
