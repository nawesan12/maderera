package pedidos

import (
	"context"
	"testing"

	"mjbj/internal/entregas"
	"mjbj/internal/sqlc"
)

// El acopio a medio retirar que no se termina de retirar (recorrido del
// 31/12): el cliente se llevó una parte con un remito firmado y lo que
// quedaba se devolvió. El stock queda bien (la reserva baja, el físico no
// se toca), pero el pedido seguía «Listo para retirar» sin nada que
// retirar. Queda entregado, y la cancelación sigue frenada por el remito.
func TestElAcopioDevueltoQuedaEntregado(t *testing.T) {
	e := armar(t)
	ven, ses := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	_, admin := e.staff(t, "admin@prueba.test", sqlc.StaffRoleAdmin)
	pedido := e.pedido(t, ses, 5)
	e.exec(t, `update orders set medio_pago = 'transferencia' where id = $1`, pedido)
	renglon := e.texto(t, `select id::text from order_items where order_id = $1 and variant_id is not null`, pedido)
	fisico, reservado := e.fisico(t, e.placa), e.reservado(t, e.placa)

	nombre, dni := "Raúl Méndez", "25123456"
	if _, err := entregas.Nuevo(e.pool, silencio).CrearEntrega(context.Background(), admin, entregas.FormRemito{OrderID: pedido, Tipo: "retiro",
		ReceptorNombre: &nombre, ReceptorDocumento: &dni, Lineas: []entregas.LineaAEntregar{{OrderItemID: renglon, Cantidad: 2}}}); err != nil {
		t.Fatal(err)
	}
	if s := e.texto(t, `select estado::text from orders where id = $1`, pedido); s != "listo" {
		t.Fatalf("después del retiro parcial: %s", s)
	}

	u := e.srv.URL + "/api/v1/admin/pedidos/" + pedido + "/devolucion"
	// Devolver una parte de lo que queda no lo cierra.
	if c, b := pedir(t, ven, "POST", u, map[string]any{"renglones": []any{map[string]any{"orderItemId": renglon, "cantidad": 1}},
		"motivo": "No lo retira", "clave": "acopio-1"}); c != 200 {
		t.Fatalf("devolver uno: %d %s", c, b)
	}
	if s := e.texto(t, `select estado::text from orders where id = $1`, pedido); s != "listo" {
		t.Errorf("con algo por retirar: %s", s)
	}
	// Lo último sí.
	if c, b := pedir(t, ven, "POST", u, map[string]any{"renglones": []any{map[string]any{"orderItemId": renglon, "cantidad": 2}},
		"motivo": "No lo retira", "clave": "acopio-2"}); c != 200 {
		t.Fatalf("devolver lo que queda: %d %s", c, b)
	}
	if s := e.texto(t, `select estado::text from orders where id = $1`, pedido); s != "entregado" {
		t.Errorf("sin nada por retirar: %s", s)
	}
	if n := e.numero(t, `select count(*) from order_status_history where order_id = $1 and estado = 'entregado'
		and nota like '%Devolución: no queda nada por retirar'`, pedido); n != 1 {
		t.Errorf("historial: %v", n)
	}
	// El stock: salieron 2 del galpón y las 5 reservadas se resolvieron.
	if f, r := e.fisico(t, e.placa), e.reservado(t, e.placa); f != fisico-2 || r != reservado-5 {
		t.Errorf("físico %v (quería %v), reservado %v (quería %v)", f, fisico-2, r, reservado-5)
	}
}

// Sin remito (no se llevó nada) devolverlo todo no lo da por entregado.
func TestElAcopioDevueltoSinRetiroNoQuedaEntregado(t *testing.T) {
	e := armar(t)
	ven, ses := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	pedido := e.pedido(t, ses, 2)
	e.exec(t, `update orders set medio_pago = 'transferencia' where id = $1`, pedido)
	renglon := e.texto(t, `select id::text from order_items where order_id = $1 and variant_id is not null`, pedido)
	if c, b := pedir(t, ven, "POST", e.srv.URL+"/api/v1/admin/pedidos/"+pedido+"/devolucion",
		map[string]any{"renglones": []any{map[string]any{"orderItemId": renglon, "cantidad": 2}}, "motivo": "Se arrepintió", "clave": "acopio-3"}); c != 200 {
		t.Fatalf("%d %s", c, b)
	}
	if s := e.texto(t, `select estado::text from orders where id = $1`, pedido); s == "entregado" {
		t.Errorf("quedó entregado sin haberse llevado nada")
	}
}
