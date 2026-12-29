package pagos

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"mjbj/internal/auth"
	"mjbj/internal/cobros"
	"mjbj/internal/formato"
	"mjbj/internal/limites"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

func (e *entorno) vendedora(t *testing.T, correo string) *auth.Sesion {
	t.Helper()
	if _, err := e.ses.AltaDeStaff(context.Background(), correo, "una clave larga", "Marina", sqlc.StaffRoleAdmin); err != nil {
		t.Fatal(err)
	}
	return &auth.Sesion{UserID: e.texto(t, `select id from "user" where email = $1`, correo), Nombre: "Marina"}
}

// **Mercado Pago y el cobro a mano, a la vez (casos sin señal y a la vez,
// 13).** El cliente paga el pedido en Mercado Pago mientras Marina se lo
// cobra en el mostrador. Antes el pedido quedaba cobrado dos veces y nadie
// se enteraba: el aviso de Mercado Pago no miraba lo que ya se había
// cobrado. Ahora, con el pedido bloqueado de los dos lados, gana uno: si el
// recibo llegó primero, el pago queda en revisión con «devolvé el pago desde
// Mercado Pago» y no se puede acreditar a mano; si llegó primero Mercado
// Pago, el recibo dice «ya está cobrado». Nunca los dos.
func TestMercadoPagoYElCobroAManoALaVez(t *testing.T) {
	e := armar(t, true)
	ctx := context.Background()
	cob := cobros.Nuevo(e.pool, silencio)
	ses := e.vendedora(t, "marina@prueba.test")

	// Primero en orden: el recibo, después el aviso.
	pedidoID, token := e.pedido(t, "PED-1300")
	abierto, err := e.s.PagarPedido(ctx, "PED-1300", token, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cob.CobrarPedido(ctx, ses, pedidoID, `[{"medio":"transferencia","importe":"204732"}]`, "cobro-1300", ""); err != nil {
		t.Fatalf("cobro a mano: %v", err)
	}
	e.mp.pago("1300", "approved", "accredited", 204732, abierto.PagoID)
	e.avisarEvento(t, "1300", "req-1300", claveMP, 1300)
	if _, err := e.cola.Procesar(ctx, 20); err != nil {
		t.Fatal(err)
	}
	if est := e.texto(t, `select estado::text from payments where id = $1`, abierto.PagoID); est != "en_revision" {
		t.Fatalf("pago %s", est)
	}
	if m := e.texto(t, `select motivo_rechazo from payments where id = $1`, abierto.PagoID); !strings.Contains(m, "PED-1300 ya cobrado") {
		t.Fatalf("motivo %q", m)
	}
	if n := e.numero(t, `select count(*) from trabajos where tipo = 'pago.resultado'`); n != 0 {
		t.Fatalf("%v avisos de «se acreditó»", n)
	}
	if _, err := e.s.Conciliar(ctx, ses, abierto.PagoID, "aprobar", nil); err == nil || !strings.Contains(err.Error(), "devolvé el pago") {
		t.Fatalf("acreditar a mano: %v", err)
	}

	// A la vez, diez pedidos: en cada uno gana uno solo.
	monto := 204732.0
	for i := range 10 {
		numero := fmt.Sprintf("PED-14%02d", i)
		pedido, tok := e.pedido(t, numero)
		ab, err := e.s.PagarPedido(ctx, numero, tok, nil)
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		var errCobro error
		listos := make(chan struct{})
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-listos
			_, errCobro = cob.CobrarPedido(ctx, ses, pedido, `[{"medio":"transferencia","importe":"204732"}]`, "cobro-"+numero, "")
		}()
		go func() {
			defer wg.Done()
			<-listos
			if _, err := e.s.Acreditar(ctx, ab.PagoID, &PagoRemoto{ID: "mp-" + numero, Estado: Aprobado, Monto: &monto, Crudo: []byte(`{}`)}); err != nil {
				t.Errorf("%s: acreditar: %v", numero, err)
			}
		}()
		close(listos)
		wg.Wait()
		pago := e.texto(t, `select estado::text from payments where id = $1`, ab.PagoID)
		recibos := e.numero(t, `select count(*) from receipts where order_id = $1 and estado = 'emitido'`, pedido)
		switch {
		case pago == "aprobado" && recibos == 0 && strings.Contains(textoDelError(errCobro), "ya está cobrado"):
		case pago == "en_revision" && recibos == 1 && errCobro == nil:
		default:
			t.Errorf("%s: pago %s, %v recibos, cobro: %v", numero, pago, recibos, errCobro)
		}
	}
}

// **La transferencia que ya se cobró con un recibo (revisión del 23/12).**
// Marina vio la transferencia en el banco y cobró el pedido con un recibo
// «transferencia»; después el cliente subió el comprobante y la
// administración lo concilia. Casi siempre es la misma plata: el aviso
// decía «devolvele la plata al cliente». Ahora nombra el recibo y dice que
// primero se fije si es la misma.
func TestLaTransferenciaYaCobradaNombraElRecibo(t *testing.T) {
	e := armar(t, true)
	ctx := context.Background()
	cob := cobros.Nuevo(e.pool, silencio)
	ses := e.vendedora(t, "marina@prueba.test")
	pedidoID, _ := e.pedido(t, "PED-1500")
	r, err := cob.CobrarPedido(ctx, ses, pedidoID, `[{"medio":"transferencia","importe":"204732"}]`, "cobro-1500", "")
	if err != nil {
		t.Fatalf("cobro a mano: %v", err)
	}
	pago := e.texto(t, `INSERT INTO payments (order_id, tipo, proveedor, medio, monto, estado)
		VALUES ($1, 'pedido', 'transferencia', 'transferencia', 204732, 'en_revision') RETURNING id::text`, pedidoID)
	_, err = e.s.Conciliar(ctx, ses, pago, "aprobar", nil)
	recibo := e.texto(t, `select numero from receipts where order_id = $1`, pedidoID)
	if err == nil || !strings.Contains(err.Error(), "ya cobrado con el recibo "+recibo+" (transferencia)") ||
		!strings.Contains(err.Error(), "Fijate primero si es la misma transferencia") {
		t.Fatalf("conciliar: %v (recibo %s, %+v)", err, recibo, r)
	}
	if est := e.texto(t, `select estado::text from payments where id = $1`, pago); est != "en_revision" {
		t.Fatalf("pago %s", est)
	}
	if n := e.numero(t, `select count(*) from receipts where order_id = $1`, pedidoID); n != 1 {
		t.Fatalf("recibos: %v", n)
	}
}

// textoDelError es el mensaje con los de cada campo (el cobro los devuelve
// como un problema de la API).
func textoDelError(err error) string {
	if err == nil {
		return ""
	}
	var p *plataforma.Problema
	if errors.As(err, &p) {
		return fmt.Sprint(p.Titulo, p.Detalle, p.Errores)
	}
	return err.Error()
}

// **El cliente paga el precio de antes (casos sin señal y a la vez, 16).**
// Abrió Mercado Pago con el pedido en $ 204.732; mientras pagaba, el
// vendedor lo corrigió a $ 224.732. Mercado Pago aprueba los $ 204.732 que
// se le pidieron. Antes el pedido quedaba «Pagado» con $ 20.000 sin cobrar.
// Ahora queda pendiente, y el historial dice cuánto falta y por qué.
func TestElPagoOnlineConElPrecioDeAntes(t *testing.T) {
	e := armar(t, true)
	ctx := context.Background()
	pedidoID, token := e.pedido(t, "PED-1500")
	abierto, err := e.s.PagarPedido(ctx, "PED-1500", token, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `update orders set total = total + 20000, subtotal = subtotal + 20000 where id = $1`, pedidoID); err != nil {
		t.Fatal(err)
	}
	e.mp.pago("1500", "approved", "accredited", 204732, abierto.PagoID)
	e.avisarEvento(t, "1500", "req-1500", claveMP, 1500)
	if _, err := e.cola.Procesar(ctx, 20); err != nil {
		t.Fatal(err)
	}
	if est := e.texto(t, `select estado::text from payments where id = $1`, abierto.PagoID); est != "aprobado" {
		t.Fatalf("pago %s", est)
	}
	if est := e.texto(t, `select estado_pago::text from orders where id = $1`, pedidoID); est != "pendiente" {
		t.Fatalf("el pedido quedó %s con $ 20.000 sin cobrar", est)
	}
	nota := e.texto(t, `select nota from order_status_history where order_id = $1 and nota like 'Cobro%' order by created_at desc limit 1`, pedidoID)
	if !strings.Contains(nota, "falta cobrar "+formato.Importe(20000)) {
		t.Fatalf("historial: %q", nota)
	}
}

// **El cobro a cuenta atado a un pedido, a la vez con los otros cobros del
// pedido (revisión del 27/12).** Desde la ficha del cliente se cobra «a
// cuenta» eligiendo el pedido: el recibo queda atado a él. Ese camino leía el
// pedido sin tomarlo y no miraba lo ya cobrado; lo frenaba de rebote el FOR
// UPDATE de los otros (la clave foránea del recibo lo esperaba), y con FOR
// NO KEY UPDATE ya no. Medido: contra el cobro desde el pedido salían dos
// recibos por el total; contra Mercado Pago, el pago aprobado y el recibo; y
// la transferencia conciliada más el resto a cuenta, a la vez, dejaban el
// pedido sin «pagado».
func TestElCobroACuentaDelPedidoALaVez(t *testing.T) {
	e := armar(t, true)
	ctx := context.Background()
	cob := cobros.Nuevo(e.pool, silencio)
	ses := e.vendedora(t, "marina@prueba.test")
	cliente := e.id(t, `insert into customers (nombre, tipo) values ('Carpintería Norte', 'particular') returning id`)
	pedidoDe := func(numero string) (string, string) {
		id, tok := e.pedido(t, numero)
		if _, err := e.pool.Exec(ctx, `update orders set customer_id = $2 where id = $1`, id, cliente); err != nil {
			t.Fatal(err)
		}
		return id, tok
	}
	aCuenta := func(pedido, importe, clave string) error {
		_, err := cob.CobrarAClienteEn(ctx, ses, cliente, pedido, "", `[{"medio":"transferencia","importe":"`+importe+`"}]`, clave, "")
		return err
	}
	aLaVez := func(a, b func()) {
		var wg sync.WaitGroup
		listos := make(chan struct{})
		wg.Add(2)
		go func() { defer wg.Done(); <-listos; a() }()
		go func() { defer wg.Done(); <-listos; b() }()
		close(listos)
		wg.Wait()
	}
	recibos := func(pedido string) float64 {
		return e.numero(t, `select count(*) from receipts where order_id = $1 and estado = 'emitido'`, pedido)
	}

	// En orden: lo ya cobrado no se cobra otra vez a cuenta, ni más de lo
	// que falta.
	pedido, _ := pedidoDe("PED-1600")
	if _, err := cob.CobrarPedido(ctx, ses, pedido, `[{"medio":"transferencia","importe":"204732"}]`, "cobro-1600", ""); err != nil {
		t.Fatal(err)
	}
	if err := aCuenta(pedido, "204732", "a-cuenta-1600"); !strings.Contains(textoDelError(err), "ya está cobrado") {
		t.Errorf("a cuenta de un pedido cobrado: %v", err)
	}
	// Con la tarjeta, que se pasa por lo que falta (una transferencia de
	// más le queda a favor: TestLaTransferenciaDeMasDeUnPedido y
	// cobros.TestElChequeDeMasDeUnPedidoDeContado).
	pedido, _ = pedidoDe("PED-1601")
	if _, err := cob.CobrarAClienteEn(ctx, ses, cliente, pedido, "", `[{"medio":"tarjeta_debito","importe":"300000"}]`, "a-cuenta-1601", ""); !strings.Contains(textoDelError(err), "no se puede cobrar más") {
		t.Errorf("a cuenta por más de lo que falta: %v", err)
	}

	for i := range 10 {
		// (A) Contra el cobro desde el pedido: un solo recibo.
		numero := fmt.Sprintf("PED-17%02d", i)
		pedido, _ := pedidoDe(numero)
		var errA, errB error
		aLaVez(func() { errA = aCuenta(pedido, "204732", "a-cuenta-"+numero) },
			func() {
				_, errB = cob.CobrarPedido(ctx, ses, pedido, `[{"medio":"transferencia","importe":"204732"}]`, "cobro-"+numero, "")
			})
		if n := recibos(pedido); n != 1 || (errA == nil) == (errB == nil) {
			t.Errorf("%s contra el cobro del pedido: %v recibos, a cuenta: %v, del pedido: %v", numero, n, errA, errB)
		}

		// (B) Contra Mercado Pago: o el pago o el recibo.
		numero = fmt.Sprintf("PED-18%02d", i)
		pedido, tok := pedidoDe(numero)
		ab, err := e.s.PagarPedido(ctx, numero, tok, nil)
		if err != nil {
			t.Fatal(err)
		}
		monto := 204732.0
		var errCobro error
		aLaVez(func() { errCobro = aCuenta(pedido, "204732", "a-cuenta-"+numero) },
			func() {
				if _, err := e.s.Acreditar(ctx, ab.PagoID, &PagoRemoto{ID: "mp-" + numero, Estado: Aprobado, Monto: &monto, Crudo: []byte(`{}`)}); err != nil {
					t.Errorf("%s: acreditar: %v", numero, err)
				}
			})
		pago := e.texto(t, `select estado::text from payments where id = $1`, ab.PagoID)
		switch n := recibos(pedido); {
		case pago == "aprobado" && n == 0 && strings.Contains(textoDelError(errCobro), "ya está cobrado"):
		case pago == "en_revision" && n == 1 && errCobro == nil:
		default:
			t.Errorf("%s contra Mercado Pago: pago %s, %v recibos, a cuenta: %v", numero, pago, n, errCobro)
		}

		// (C) La transferencia conciliada y el resto a cuenta: pagado.
		numero = fmt.Sprintf("PED-19%02d", i)
		pedido, _ = pedidoDe(numero)
		transferencia := e.texto(t, `INSERT INTO payments (order_id, customer_id, tipo, proveedor, medio, monto, estado)
			VALUES ($1, $2, 'pedido', 'transferencia', 'transferencia', 120000, 'en_revision') RETURNING id::text`, pedido, cliente)
		var errConciliar error
		aLaVez(func() { errCobro = aCuenta(pedido, "84732", "a-cuenta-"+numero) },
			func() { _, errConciliar = e.s.Conciliar(ctx, ses, transferencia, "aprobar", nil) })
		if errCobro != nil || errConciliar != nil {
			t.Errorf("%s: a cuenta: %v, conciliar: %v", numero, errCobro, errConciliar)
		}
		if est := e.texto(t, `select estado_pago::text from orders where id = $1`, pedido); est != "pagado" {
			t.Errorf("%s: la transferencia y el resto a cuenta dejaron el pedido %s", numero, est)
		}
	}
}

// **Dos comprobantes del mismo pedido a la vez (revisión del 27/12).** El
// cliente sube la transferencia desde la página del pedido mientras alguien
// del panel carga la misma, que llegó por WhatsApp. El portal no tomaba el
// pedido: quedaban dos transferencias «verificando». Ahora pasa una, y el
// comprobante del portal va por lo que falta, no por el total.
func TestDosComprobantesDelMismoPedidoALaVez(t *testing.T) {
	e := armar(t, false)
	ctx := context.Background()
	ses := e.vendedora(t, "marina@prueba.test")
	x := Extras{Lim: limites.Nuevo(sqlc.New(e.pool), silencio), Disco: e.disco}
	conversacion := e.id(t, `insert into whatsapp_conversaciones (wa_jid) values ('5492235550000@s.whatsapp.net') returning id`)
	for i := range 10 {
		numero := fmt.Sprintf("PED-20%02d", i)
		pedido, token := e.pedido(t, numero)
		mensaje := e.id(t, `insert into whatsapp_mensajes (conversacion_id, direccion) values ($1, 'entrante') returning id`, conversacion)
		var errPortal, errWA error
		var wg sync.WaitGroup
		listos := make(chan struct{})
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-listos
			_, errPortal = e.s.SubirComprobante(ctx, x, numero, token, nil, &Archivo{Datos: []byte("%PDF-1.4 portal"), Tipo: "application/pdf"})
		}()
		go func() {
			defer wg.Done()
			<-listos
			_, errWA = e.s.CargarComprobanteRecibido(ctx, x, ComprobanteRecibido{Pedido: pedido, Importe: 204732, MensajeID: mensaje, Sesion: ses,
				Archivo: &Archivo{Datos: []byte("%PDF-1.4 whatsapp"), Tipo: "application/pdf"}})
		}()
		close(listos)
		wg.Wait()
		if n := e.numero(t, `select count(*) from payments where order_id = $1 and estado = 'en_revision'`, pedido); n != 1 || (errPortal == nil) == (errWA == nil) {
			t.Errorf("%s: %v transferencias en revisión; portal: %v, WhatsApp: %v", numero, n, errPortal, errWA)
		}
	}

	// Con una seña cobrada, el portal informa lo que falta.
	cob := cobros.Nuevo(e.pool, silencio)
	cliente := e.id(t, `insert into customers (nombre, tipo) values ('Carpintería Sur', 'particular') returning id`)
	pedido, token := e.pedido(t, "PED-2100")
	if _, err := e.pool.Exec(ctx, `update orders set customer_id = $2 where id = $1`, pedido, cliente); err != nil {
		t.Fatal(err)
	}
	if _, err := cob.CobrarAClienteEn(ctx, ses, cliente, pedido, "", `[{"medio":"transferencia","importe":"4732"}]`, "sena-2100", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.SubirComprobante(ctx, x, "PED-2100", token, nil, &Archivo{Datos: []byte("%PDF-1.4 resto"), Tipo: "application/pdf"}); err != nil {
		t.Fatal(err)
	}
	if m := e.numero(t, `select monto::float8 from payments where order_id = $1`, pedido); m != 200000 {
		t.Errorf("el comprobante del portal va por %v, no por lo que falta", m)
	}

	// Una transferencia rechazada antes no frena la nueva (revisión del
	// 28/12): no está en revisión, y la nueva va por todo lo que falta.
	pedido, token = e.pedido(t, "PED-2102")
	if _, err := e.pool.Exec(ctx, `insert into payments (order_id, tipo, proveedor, medio, monto, estado)
		values ($1, 'pedido', 'transferencia', 'transferencia', 204732, 'rechazado')`, pedido); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `update orders set estado_pago = 'rechazado' where id = $1`, pedido); err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.SubirComprobante(ctx, x, "PED-2102", token, nil, &Archivo{Datos: []byte("%PDF-1.4 otra vez"), Tipo: "application/pdf"}); err != nil {
		t.Fatalf("después de una rechazada: %v", err)
	}
	if m := e.numero(t, `select monto::float8 from payments where order_id = $1 and estado = 'en_revision'`, pedido); m != 204732 {
		t.Errorf("después de una rechazada, el comprobante va por %v", m)
	}
	// Y con esa en revisión, otra dice qué pasa.
	if _, err := e.s.SubirComprobante(ctx, x, "PED-2102", token, nil, &Archivo{Datos: []byte("%PDF-1.4 tercera"), Tipo: "application/pdf"}); !strings.Contains(textoDelError(err), "lo estamos verificando") {
		t.Errorf("con una en revisión: %v", textoDelError(err))
	}
}
