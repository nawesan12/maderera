package pagos

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"mjbj/internal/auth"
	"mjbj/internal/sqlc"
)

// La vuelta de Mercado Pago trae el id del pago: si el aviso no llegó, la
// página del pedido lo consulta y lo acredita (recorrido de la compra web,
// 31/12/2026). Un id de otro pedido no toca nada, y el aviso que llega
// después no lo cobra dos veces.
func TestLaVueltaDeMercadoPagoAcreditaSinElAviso(t *testing.T) {
	e := armar(t, true)
	ctx := context.Background()
	pedidoID, token := e.pedido(t, "PED-1001")
	otroID, otroToken := e.pedido(t, "PED-1002")
	anon := &http.Client{}
	abrir := func(numero, tok string) CobroAbierto {
		c, b := pedir(t, anon, "POST", e.srv.URL+"/api/v1/pagos/pedido", map[string]any{"numero": numero, "token": tok})
		if c != 200 {
			t.Fatalf("pagar: %d %s", c, b)
		}
		return leer[CobroAbierto](t, b)
	}
	uno := abrir("PED-1001", token)
	otro := abrir("PED-1002", otroToken)
	e.mp.pago("880001", "approved", "accredited", 204732, uno.PagoID)
	e.mp.pago("880002", "approved", "accredited", 204732, otro.PagoID)

	// Con el pago de otro pedido en la dirección: nada.
	cobro := func(numero, tok, pago string) string {
		c, b := pedir(t, anon, "GET", e.srv.URL+"/api/v1/pagos/pedido/"+numero+"/cobro?t="+tok+"&pago="+pago, nil)
		if c != 200 {
			t.Fatalf("cobro: %d %s", c, b)
		}
		return b
	}
	if b := cobro("PED-1001", token, "880002"); !strings.Contains(b, `"estado":"iniciado"`) {
		t.Fatalf("un pago ajeno cambió el cobro: %s", b)
	}
	if est := e.texto(t, `select estado_pago::text from orders where id = $1`, otroID); est != "pendiente" {
		t.Fatalf("el otro pedido quedó %s", est)
	}
	// Basura en la dirección: tampoco.
	if b := cobro("PED-1001", token, "1%27%20or%201=1"); !strings.Contains(b, `"estado":"iniciado"`) {
		t.Fatalf("basura: %s", b)
	}

	// La vuelta con su pago: acreditado y el pedido pagado, sin aviso.
	if b := cobro("PED-1001", token, "880001"); !strings.Contains(b, `"estado":"aprobado"`) {
		t.Fatalf("la vuelta no acreditó: %s", b)
	}
	if est := e.texto(t, `select estado_pago::text from orders where id = $1`, pedidoID); est != "pagado" {
		t.Fatalf("pedido %s", est)
	}
	// Volver a cargar la página no vuelve a consultar.
	antes := e.mp.consultas.Load()
	cobro("PED-1001", token, "880001")
	if e.mp.consultas.Load() != antes {
		t.Fatal("con el cobro cerrado volvió a consultar")
	}
	// El aviso que llega después: sin cambios, un solo cobro.
	if c := e.avisar(t, "880001", "req-tarde", claveMP); c != 200 {
		t.Fatalf("webhook: %d", c)
	}
	if _, err := e.cola.Procesar(ctx, 20); err != nil {
		t.Fatal(err)
	}
	if n := e.numero(t, `select count(*) from payments where order_id = $1 and estado = 'aprobado'`, pedidoID); n != 1 {
		t.Fatalf("%v cobros aprobados", n)
	}
	if n := e.numero(t, `select count(*) from receipts where order_id = $1`, pedidoID); n > 1 {
		t.Fatalf("%v recibos", n)
	}
}

// «Reconsultar» del panel, con un pago aprobado cuyo aviso no llegó y sin la
// vuelta: lo busca por nuestra referencia. Antes decía «no llegó a pagar».
func TestReconsultarSinAvisoBuscaPorLaReferencia(t *testing.T) {
	e := armar(t, true)
	ctx := context.Background()
	pedidoID, token := e.pedido(t, "PED-1001")
	c, b := pedir(t, &http.Client{}, "POST", e.srv.URL+"/api/v1/pagos/pedido", map[string]any{"numero": "PED-1001", "token": token})
	if c != 200 {
		t.Fatalf("pagar: %d %s", c, b)
	}
	abierto := leer[CobroAbierto](t, b)
	if _, err := e.ses.AltaDeStaff(ctx, "admin@prueba.test", "una clave larga", "Admin", sqlc.StaffRoleAdmin); err != nil {
		t.Fatal(err)
	}
	admin := sqlc.StaffRoleAdmin
	ses := &auth.Sesion{UserID: e.id(t, `select id from "user" where email = 'admin@prueba.test'`), Rol: sqlc.UserRoleStaff, RolStaff: &admin}

	// Sin pago del lado de Mercado Pago: lo de siempre.
	if _, err := e.s.Reconsultar(ctx, ses, abierto.PagoID); err == nil || !strings.Contains(err.Error(), "no llegó a pagar") {
		t.Fatalf("sin pago: %v", err)
	}
	// Uno rechazado y otro aprobado: toma el aprobado.
	e.mp.pago("990001", "rejected", "cc_rejected_other_reason", 204732, abierto.PagoID)
	e.mp.pago("990002", "approved", "accredited", 204732, abierto.PagoID)
	r, err := e.s.Reconsultar(ctx, ses, abierto.PagoID)
	if err != nil || !strings.Contains(r.Ok, "Actualizado") {
		t.Fatalf("reconsultar: %+v %v", r, err)
	}
	if est := e.texto(t, `select estado_pago::text from orders where id = $1`, pedidoID); est != "pagado" {
		t.Fatalf("pedido %s", est)
	}
	if id := e.texto(t, `select proveedor_payment_id from payments where id = $1`, abierto.PagoID); id != "990002" {
		t.Fatalf("pago de Mercado Pago %s", id)
	}
}
