package pagos

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mjbj/internal/auth"
	"mjbj/internal/limites"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

func estadoDelError(err error) int {
	var p *plataforma.Problema
	if errors.As(err, &p) {
		return p.Estado
	}
	if err != nil {
		return http.StatusInternalServerError
	}
	return http.StatusOK
}

// **El cliente elegía el monto sin tope** (revisión de seguridad del 29/12).
// Transfería $ 100.000, escribía 1.000.000 y, si se aprobaba, le quedaban
// $ 900.000 a favor; un error de tipeo honesto daba lo mismo. Y 1e10 daba
// 500: `payments.monto` es numeric(12,2). Ahora lo informado tiene techo
// (TopeDeLoInformado) y lo que pasa, se carga por WhatsApp.
func TestElTopeDeLoQueInformaElCliente(t *testing.T) {
	e := armar(t, false)
	ctx := context.Background()
	x := Extras{Lim: limites.Nuevo(sqlc.New(e.pool), silencio), Disco: e.disco}
	pdf := func(s string) *Archivo { return &Archivo{Datos: []byte("%PDF-1.4 " + s), Tipo: "application/pdf"} }

	// Lo absurdo da 422, no 500.
	_, token := e.pedido(t, "PED-3200")
	for _, monto := range []string{"10000000000", fmt.Sprintf("%.0f", 1e300), "1e300"} {
		_, err := e.s.SubirComprobantePor(ctx, x, "PED-3200", token, monto, nil, pdf("absurdo "+monto[:5]))
		if got := estadoDelError(err); got != http.StatusUnprocessableEntity {
			t.Errorf("%s…: %d (quiere 422) %v", monto[:5], got, textoDelError(err))
		}
	}
	// Falta $ 204.732: el doble es el techo ($ 409.464 < falta + $ 500.000).
	_, err := e.s.SubirComprobantePor(ctx, x, "PED-3200", token, "409.465", nil, pdf("de más"))
	if got := textoDelError(err); estadoDelError(err) != http.StatusUnprocessableEntity ||
		!strings.Contains(got, "Si transferiste más de $ 409.464, avisanos por WhatsApp y lo cargamos nosotros.") {
		t.Errorf("pasado el doble: %s", got)
	}
	if _, err := e.s.SubirComprobantePor(ctx, x, "PED-3200", token, "409.464", nil, pdf("justo")); err != nil {
		t.Errorf("el doble justo se informa: %v", textoDelError(err))
	}

	// Un pedido de $ 2.000.000: el techo es lo que falta más $ 500.000.
	pedido, token := e.pedido(t, "PED-3201")
	if _, err := e.pool.Exec(ctx, `update orders set subtotal = 2000000, total = 2000000 where id = $1`, pedido); err != nil {
		t.Fatal(err)
	}
	_, err = e.s.SubirComprobantePor(ctx, x, "PED-3201", token, "2.500.001", nil, pdf("grande"))
	if got := textoDelError(err); !strings.Contains(got, "Si transferiste más de $ 2.500.000,") {
		t.Errorf("pasado lo que falta más $ 500.000: %s", got)
	}

	// Por WhatsApp lo carga la casa: sin NaN ni infinito, y con techo.
	ses := e.vendedora(t, "marina@prueba.test")
	conversacion := e.id(t, `insert into whatsapp_conversaciones (wa_jid) values ('5492235550001@s.whatsapp.net') returning id`)
	pedido, _ = e.pedido(t, "PED-3202")
	for i, importe := range []float64{math.NaN(), math.Inf(1), 1e10, 1e300, TechoDeLoQueCargaLaCasa + 1} {
		mensaje := e.id(t, `insert into whatsapp_mensajes (conversacion_id, direccion) values ($1, 'entrante') returning id`, conversacion)
		_, err := e.s.CargarComprobanteRecibido(ctx, x, ComprobanteRecibido{Pedido: pedido, Importe: importe, MensajeID: mensaje, Sesion: ses,
			Archivo: pdf(fmt.Sprint("whatsapp ", i))})
		if got := estadoDelError(err); got != http.StatusUnprocessableEntity {
			t.Errorf("por WhatsApp, %v: %d (quiere 422) %v", importe, got, textoDelError(err))
		}
	}
	if n := e.numero(t, `select count(*)::float8 from payments where order_id = $1`, pedido); n != 0 {
		t.Errorf("se cargaron %v comprobantes absurdos", n)
	}
}

// **El depósito informaba transferencias con cualquier monto** (revisión de
// seguridad del 29/12): `autorizado` deja pasar a todo el que entra a
// Pedidos. El personal que informa una transferencia es el que cobra
// (roles.ManejanPlata), como el camino de WhatsApp.
func TestElDepositoNoInformaTransferencias(t *testing.T) {
	e := armar(t, false)
	ctx := context.Background()
	x := Extras{Lim: limites.Nuevo(sqlc.New(e.pool), silencio), Disco: e.disco}
	pdf := &Archivo{Datos: []byte("%PDF-1.4 deposito"), Tipo: "application/pdf"}
	pedido, _ := e.pedido(t, "PED-3210")
	deposito := sqlc.StaffRoleDeposito
	ses := &auth.Sesion{UserID: "deposito-1", Nombre: "Depósito", Rol: sqlc.UserRoleStaff, RolStaff: &deposito}
	_, err := e.s.SubirComprobantePor(ctx, x, "PED-3210", "", "204732", ses, pdf)
	if got := estadoDelError(err); got != http.StatusForbidden {
		t.Errorf("el depósito informó una transferencia: %d %v", got, textoDelError(err))
	}
	if got := textoDelError(err); !strings.Contains(got, "pasale el comprobante") {
		t.Errorf("el depósito no sabe qué hacer: %q", got)
	}
	if n := e.numero(t, `select count(*)::float8 from payments where order_id = $1`, pedido); n != 0 {
		t.Errorf("quedaron %v transferencias", n)
	}
	vendedor := sqlc.StaffRoleVendedor
	ses = &auth.Sesion{UserID: "vendedor-1", Nombre: "Vendedor", Rol: sqlc.UserRoleStaff, RolStaff: &vendedor}
	if _, err := e.s.SubirComprobantePor(ctx, x, "PED-3210", "", "204732", ses, pdf); err != nil {
		t.Errorf("quien cobra sí la informa: %v", textoDelError(err))
	}
}

// **La conciliación acredita lo que entró al banco** (revisión de seguridad
// del 29/12). El panel solo aceptaba o rechazaba lo informado: si el cliente
// escribió de más, aprobarla le dejaba lo de más a favor. Ahora quien
// concilia pone lo que vio en el extracto y se acredita eso.
func TestLaConciliacionAcreditaLoQueEntroAlBanco(t *testing.T) {
	e := armar(t, false)
	ctx := context.Background()
	ses := e.vendedora(t, "marina@prueba.test")
	x := Extras{Lim: limites.Nuevo(sqlc.New(e.pool), silencio), Disco: e.disco}
	pdf := func(s string) *Archivo { return &Archivo{Datos: []byte("%PDF-1.4 " + s), Tipo: "application/pdf"} }
	cliente := e.id(t, `insert into customers (nombre, tipo) values ('Carpintería Oeste', 'particular') returning id`)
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
	importe := func(v float64) *float64 { return &v }

	// Informó $ 400.000 y entraron $ 204.732: no le queda nada a favor.
	pedido, token := conCliente("PED-3220")
	if _, err := e.s.SubirComprobantePor(ctx, x, "PED-3220", token, "400000", nil, pdf("de más")); err != nil {
		t.Fatal(err)
	}
	pago := pagoDe(pedido)
	for _, malo := range []float64{0, -5, math.NaN(), math.Inf(1), 1e10} {
		if _, err := e.s.ConciliarPor(ctx, ses, pago, "aprobar", nil, importe(malo)); estadoDelError(err) != http.StatusUnprocessableEntity {
			t.Errorf("acreditó %v: %v", malo, textoDelError(err))
		}
	}
	r, err := e.s.ConciliarPor(ctx, ses, pago, "aprobar", nil, importe(204732))
	if err != nil {
		t.Fatal(textoDelError(err))
	}
	if r.Aviso != nil {
		t.Errorf("no trajo de más: %s", *r.Aviso)
	}
	if m := e.numero(t, `select monto::float8 from payments where id = $1 and estado = 'aprobado'`, pago); m != 204732 {
		t.Errorf("el pago quedó por %v (quiere 204.732)", m)
	}
	if sd := saldo(); sd != 0 {
		t.Errorf("le quedó saldo %v (quiere 0)", sd)
	}
	if e.texto(t, `select estado_pago::text from orders where id = $1`, pedido) != "pagado" {
		t.Errorf("el pedido no quedó pagado")
	}
	if d := e.texto(t, `select descripcion from audit_log where entidad_id = $1 order by created_at desc limit 1`, pago); !strings.Contains(d, "informó $ 400.000") {
		t.Errorf("la bitácora no dice lo informado: %s", d)
	}

	// Informó lo que falta y entró menos: el pedido queda debiendo la
	// diferencia y se puede informar otra.
	pedido, token = conCliente("PED-3221")
	if _, err := e.s.SubirComprobantePor(ctx, x, "PED-3221", token, "", nil, pdf("parcial")); err != nil {
		t.Fatal(err)
	}
	pago = pagoDe(pedido)
	r, err = e.s.ConciliarPor(ctx, ses, pago, "aprobar", nil, importe(100000))
	if err != nil {
		t.Fatal(textoDelError(err))
	}
	if r.Aviso == nil || *r.Aviso != "PED-3221 queda debiendo $\u00a0104.732." {
		t.Errorf("el aviso del pago parcial: %v", r.Aviso)
	}
	if m := e.numero(t, `select monto::float8 from payments where id = $1 and estado = 'aprobado'`, pago); m != 100000 {
		t.Errorf("el pago parcial quedó por %v", m)
	}
	if ep := e.texto(t, `select estado_pago::text from orders where id = $1`, pedido); ep != "pendiente" {
		t.Errorf("el pedido con lo que falta quedó %s (quiere pendiente)", ep)
	}
	if _, err := e.s.SubirComprobantePor(ctx, x, "PED-3221", token, "104.732", nil, pdf("el resto")); err != nil {
		t.Errorf("no se pudo informar el resto: %v", textoDelError(err))
	}
	if _, err := e.s.ConciliarPor(ctx, ses, pagoDe(pedido), "aprobar", nil, nil); err != nil {
		t.Fatal(textoDelError(err))
	}
	if ep := e.texto(t, `select estado_pago::text from orders where id = $1`, pedido); ep != "pagado" {
		t.Errorf("con el resto quedó %s", ep)
	}

	// Entró más que lo informado: lo de más se calcula con lo que entró.
	pedido, token = conCliente("PED-3222")
	if _, err := e.s.SubirComprobantePor(ctx, x, "PED-3222", token, "", nil, pdf("de menos")); err != nil {
		t.Fatal(err)
	}
	antes := saldo()
	r, err = e.s.ConciliarPor(ctx, ses, pagoDe(pedido), "aprobar", nil, importe(214732))
	if err != nil {
		t.Fatal(textoDelError(err))
	}
	if r.Aviso == nil || !strings.Contains(*r.Aviso, "$ 10.000") || saldo() != antes-10000 {
		t.Errorf("lo de más con lo que entró: aviso %v, saldo %v (quiere %v)", r.Aviso, saldo(), antes-10000)
	}

	// La transferencia para la cuenta corriente: el recibo va por lo que
	// entró.
	if _, err := e.pool.Exec(ctx, `insert into account_movements (customer_id, tipo, monto, detalle) values ($1, 'ajuste', 50000, 'Deuda vieja')`, cliente); err != nil {
		t.Fatal(err)
	}
	deuda := e.id(t, `insert into payments (customer_id, tipo, proveedor, medio, monto, estado)
		values ($1, 'deuda', 'transferencia', 'transferencia', 500000, 'en_revision') returning id`, cliente)
	antes = saldo()
	if _, err := e.s.ConciliarPor(ctx, ses, deuda, "aprobar", nil, importe(50000)); err != nil {
		t.Fatal(textoDelError(err))
	}
	if sd := saldo(); sd != antes-50000 {
		t.Errorf("la deuda: saldo %v (quiere %v)", sd, antes-50000)
	}

	// Mercado Pago no se corrige a mano: lo dice el proveedor.
	mp := e.id(t, `insert into payments (customer_id, tipo, proveedor, monto, estado)
		values ($1, 'deuda', 'demo', 1000, 'en_revision') returning id`, cliente)
	if _, err := e.s.ConciliarPor(ctx, ses, mp, "aprobar", nil, importe(900)); estadoDelError(err) != http.StatusUnprocessableEntity {
		t.Errorf("se corrigió un cobro de Mercado Pago: %v", textoDelError(err))
	}
}

// **El tope no corría para «Pagar tu cuenta»** (29/12): el pedido tenía
// techo y la cuenta corriente no. Un cliente que debía $ 100.000 escribía
// 1.000.000 y quedaba «verificando» por eso. Ahora el mismo tope, sobre lo
// que debe la cuenta; sin deuda no se informa; el depósito no informa; y la
// conciliación acredita lo que entró al banco.
func TestElTopeDePagarLaCuenta(t *testing.T) {
	e := armar(t, false)
	ctx := context.Background()
	if _, err := e.ses.AltaDeCliente(ctx, "cuenta-tope@prueba.test", "una clave larga", "Carpintería Sur"); err != nil {
		t.Fatal(err)
	}
	ses, err := e.ses.Entrar(ctx, httptest.NewRecorder(), "cuenta-tope@prueba.test", "una clave larga", "", "", true)
	if err != nil {
		t.Fatal(err)
	}
	cliente := e.id(t, `select id from customers where user_id = $1`, ses.UserID)
	x := Extras{Lim: limites.Nuevo(sqlc.New(e.pool), silencio), Disco: e.disco}
	pdf := func(s string) *Archivo { return &Archivo{Datos: []byte("%PDF-1.4 " + s), Tipo: "application/pdf"} }
	pagos := func() float64 {
		return e.numero(t, `select count(*)::float8 from payments where customer_id = $1`, cliente)
	}
	saldo := func() float64 {
		return e.numero(t, `select coalesce(sum(monto), 0)::float8 from account_movements where customer_id = $1`, cliente)
	}

	// Sin deuda no hay qué pagar.
	_, err = e.s.SubirComprobanteDeDeuda(ctx, x, ses, pdf("sin deuda"), "1000", "transferencia", true)
	if got := textoDelError(err); estadoDelError(err) != http.StatusUnprocessableEntity || !strings.Contains(got, MensajeSinSaldoParaPagar) {
		t.Errorf("sin deuda: %d %q", estadoDelError(err), got)
	}

	if _, err := e.pool.Exec(ctx, `insert into account_movements (customer_id, tipo, monto, referencia) values ($1, 'compra', 100000, 'PED-9')`, cliente); err != nil {
		t.Fatal(err)
	}
	// Lo absurdo da 422, no 500; y pasado el doble, el aviso del tope,
	// aunque confirme y antes de mirar el archivo.
	for _, monto := range []string{"10000000000", "1e300", "200.001"} {
		_, err := e.s.SubirComprobanteDeDeuda(ctx, x, ses, nil, monto, "transferencia", true)
		if got := textoDelError(err); estadoDelError(err) != http.StatusUnprocessableEntity ||
			!strings.Contains(got, "Si transferiste más de $\u00a0200.000, avisanos por WhatsApp") {
			t.Errorf("%s: %d %q", monto, estadoDelError(err), got)
		}
	}
	// Sin importe, eso primero; sin archivo, después.
	if _, err := e.s.SubirComprobanteDeDeuda(ctx, x, ses, nil, "", "transferencia", false); !strings.Contains(textoDelError(err), "importe") {
		t.Errorf("sin importe: %q", textoDelError(err))
	}
	if _, err := e.s.SubirComprobanteDeDeuda(ctx, x, ses, nil, "100000", "transferencia", false); estadoDelError(err) != http.StatusUnprocessableEntity {
		t.Errorf("sin archivo: %d %q", estadoDelError(err), textoDelError(err))
	}
	if n := pagos(); n != 0 {
		t.Fatalf("se informaron %v pagos fuera del tope", n)
	}
	// El doble justo se informa (confirmando que pasa lo que debe).
	if _, err := e.s.SubirComprobanteDeDeuda(ctx, x, ses, pdf("justo"), "200.000", "transferencia", true); err != nil {
		t.Fatalf("el doble justo: %v", textoDelError(err))
	}

	// El depósito no informa pagos, aunque tenga una cuenta de cliente.
	deposito := sqlc.StaffRoleDeposito
	sesDeposito := &auth.Sesion{UserID: ses.UserID, Nombre: "Depósito", Rol: sqlc.UserRoleStaff, RolStaff: &deposito}
	_, err = e.s.SubirComprobanteDeDeuda(ctx, x, sesDeposito, pdf("deposito"), "1000", "transferencia", true)
	if estadoDelError(err) != http.StatusForbidden || !strings.Contains(textoDelError(err), "pasale el comprobante") {
		t.Errorf("el depósito informó: %d %q", estadoDelError(err), textoDelError(err))
	}

	// Se concilia por lo que entró al banco: el recibo y el saldo, por eso.
	pago := e.texto(t, `select id::text from payments where customer_id = $1 and estado = 'en_revision'`, cliente)
	entro := 60000.0
	if _, err := e.s.ConciliarPor(ctx, e.vendedora(t, "marina@prueba.test"), pago, "aprobar", nil, &entro); err != nil {
		t.Fatal(textoDelError(err))
	}
	if m := e.numero(t, `select monto::float8 from payments where id = $1 and estado = 'aprobado'`, pago); m != 60000 {
		t.Errorf("el pago quedó por %v (quiere 60.000)", m)
	}
	if sd := saldo(); sd != 40000 {
		t.Errorf("la cuenta quedó en %v (quiere 40.000)", sd)
	}
	if r := e.numero(t, `select coalesce(sum(total), 0)::float8 from receipts where customer_id = $1`, cliente); r != 60000 {
		t.Errorf("el recibo es de %v (quiere 60.000)", r)
	}
	// Con lo que queda, el tope baja: $ 80.000.
	_, err = e.s.SubirComprobanteDeDeuda(ctx, x, ses, pdf("resto"), "80.001", "transferencia", true)
	if !strings.Contains(textoDelError(err), "$\u00a080.000") {
		t.Errorf("el tope con lo que queda: %q", textoDelError(err))
	}
}

// **Acreditar a mano un cobro de Mercado Pago en revisión** (recorrido del
// 29/12): la conciliación le pisaba el id de Mercado Pago con «manual-…» y
// el medio con «Transferencia», y el aviso decía «Transferencia de …».
func TestAcreditarAManoUnCobroDeMercadoPago(t *testing.T) {
	e := armar(t, false)
	ctx := context.Background()
	ses := e.vendedora(t, "marina@prueba.test")
	pedido, _ := e.pedido(t, "PED-3230")
	pago := e.id(t, `insert into payments (order_id, tipo, proveedor, proveedor_payment_id, medio, monto, estado)
		values ($1, 'pedido', 'mercado_pago', '987654321', 'visa', 204732, 'en_revision') returning id`, pedido)
	r, err := e.s.ConciliarPor(ctx, ses, pago, "aprobar", nil, nil)
	if err != nil {
		t.Fatal(textoDelError(err))
	}
	if !strings.HasPrefix(r.Ok, "Cobro de Mercado Pago por $\u00a0204.732 de PED-3230") || strings.Contains(r.Ok, "Transferencia") {
		t.Errorf("el aviso: %q", r.Ok)
	}
	if got := e.texto(t, `select proveedor_payment_id || '·' || medio || '·' || estado::text from payments where id = $1`, pago); got != "987654321·visa·aprobado" {
		t.Errorf("el cobro quedó %q (quiere 987654321·visa·aprobado)", got)
	}
}
