package entregas

import (
	"strings"
	"testing"

	"mjbj/internal/sqlc"
)

// Lo que vuelve en el camión (casos del portal y el reparto, 15 y 16): «no
// había nadie» en una parada anula el remito sin firmar, devuelve la
// mercadería reservada, el pedido a «listo» y lo saca del viaje; «el camión
// no sigue» hace lo mismo con todas las que faltan y no toca la entregada.
func TestLoQueVuelveEnElCamion(t *testing.T) {
	e := armar(t)
	ven, _ := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	dep, _ := e.staff(t, "deposito@prueba.test", sqlc.StaffRoleDeposito)
	a, a1, a2 := e.pedido(t, "PED-3001", "listo", nil)
	b, b1, b2 := e.pedido(t, "PED-3002", "listo", nil)
	c, c1, c2 := e.pedido(t, "PED-3003", "listo", nil)
	e.exec(t, `update orders set tipo_entrega = 'envio', direccion_entrega = 'Alem 100' where id in ($1, $2, $3)`, a, b, c)
	e.exec(t, `insert into order_status_history (order_id, estado) values ($1, 'listo'), ($2, 'listo'), ($3, 'listo')`, a, b, c)
	viaje := e.uno(t, `insert into viajes_de_reparto (fecha, chofer) values (current_date, 'Walter') returning id::text`)
	e.exec(t, `insert into paradas_de_reparto (viaje_id, order_id, orden) values ($1, $2, 1), ($1, $3, 2), ($1, $4, 3)`, viaje, a, b, c)
	u := e.srv.URL + "/api/v1/admin/remitos"
	for _, p := range [][3]string{{a, a1, a2}, {b, b1, b2}, {c, c1, c2}} {
		if code, cuerpo := pedir(t, ven, "POST", u, map[string]any{"orderId": p[0], "tipo": "envio", "cantidades": cantidades(p[1], "10", p[2], "4")}); code != 200 {
			t.Fatalf("despachar: %d %s", code, cuerpo)
		}
	}
	_, reservadoAntes := e.stock(t, e.variante)
	// La primera parada se entrega.
	e.firmar(t, "REM-0001")

	url := e.srv.URL + "/api/v1/admin/reparto/viajes/" + viaje + "/sin-entregar"
	if code, cuerpo := pedir(t, dep, "POST", url, map[string]any{"pedido": b, "motivo": " "}); code != 422 {
		t.Fatalf("sin motivo: %d %s", code, cuerpo)
	}
	code, cuerpo := pedir(t, dep, "POST", url, map[string]any{"pedido": b, "motivo": "No había nadie"})
	if code != 200 || !strings.Contains(cuerpo, "PED-3002 vuelve al depósito") {
		t.Fatalf("no había nadie: %d %s", code, cuerpo)
	}
	if estado, nota := e.estadoYNota(t, b); estado != "listo" || !strings.Contains(nota, "volvió al depósito") {
		t.Fatalf("el pedido vuelve a listo: %q %q", estado, nota)
	}
	if n := e.uno(t, `select count(*)::text from order_status_history where order_id = $1 and nota like '%No se entregó en el viaje del %: No había nadie%'`, b); n == "0" {
		t.Fatal("el motivo no quedó en el historial")
	}
	if n := e.uno(t, `select count(*)::text from paradas_de_reparto where order_id = $1`, b); n != "0" {
		t.Fatal("sigue en el viaje: no se puede sumar a otro")
	}
	if est := e.uno(t, `select estado::text from deliveries where numero = 'REM-0002'`); est != "anulada" {
		t.Fatalf("el remito del camión: %s", est)
	}
	// La mercadería vuelve reservada para el cliente (la de B volvió).
	if _, reservado := e.stock(t, e.variante); reservado == reservadoAntes {
		t.Fatalf("la reserva no volvió: %s", reservado)
	}
	// Otra vez el mismo: ya no está en el viaje.
	if code, _ := pedir(t, dep, "POST", url, map[string]any{"pedido": b, "motivo": "No había nadie"}); code != 422 {
		t.Fatalf("dos veces: %d", code)
	}

	// El camión no sigue: vuelve C, A (entregada) queda.
	code, cuerpo = pedir(t, dep, "POST", url, map[string]any{"motivo": "El camión no pudo seguir"})
	if code != 200 || !strings.Contains(cuerpo, `"PED-3003"`) || strings.Contains(cuerpo, "PED-3001") {
		t.Fatalf("el camión no sigue: %d %s", code, cuerpo)
	}
	if estado, _ := e.estadoYNota(t, a); estado != "entregado" {
		t.Fatalf("la entregada: %s", estado)
	}
	if n := e.uno(t, `select count(*)::text from paradas_de_reparto where viaje_id = $1`, viaje); n != "1" {
		t.Fatalf("en el viaje queda la entregada: %s", n)
	}
	if code, _ := pedir(t, dep, "POST", url, map[string]any{"motivo": "El camión no pudo seguir"}); code != 422 {
		t.Fatalf("ya no queda nada: %d", code)
	}
}
