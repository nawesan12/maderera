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
