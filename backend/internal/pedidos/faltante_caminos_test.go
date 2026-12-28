package pedidos

import (
	"context"
	"net/http"
	"testing"

	"mjbj/internal/auth"
	"mjbj/internal/entregas"
	"mjbj/internal/sqlc"
)

// Los otros caminos por los que vuelve stock al galpón (27/12/2026): la
// devolución, la corrección que baja una cantidad. Todos pasan por
// faltantes.Reponer, en su transacción, con el aviso al depósito.

// anotarFalta deja `cantidad` del renglón de la placa como faltante.
func (e *entorno) anotarFalta(t *testing.T, dep *http.Client, pedido string, cantidad float64) {
	t.Helper()
	c, b := pedir(t, dep, "POST", e.srv.URL+"/api/v1/admin/pedidos/"+pedido+"/faltante",
		map[string]any{"orderItemId": e.renglonDeLaPlaca(t, pedido), "cantidad": cantidad, "motivo": "no_esta"})
	if c != 200 {
		t.Fatalf("anotar: %d %s", c, b)
	}
}

func (e *entorno) estadoDelFaltante(t *testing.T, pedido string) string {
	t.Helper()
	return e.texto(t, `select estado || ' ' || (cantidad - repuesto)::text from pedido_faltantes where order_id = $1`, pedido)
}

// retirar saca `cantidad` de la placa con un remito.
func (e *entorno) retirar(t *testing.T, admin *auth.Sesion, pedido string, cantidad float64) {
	t.Helper()
	nombre, dni := "Juan Pérez", "30111222"
	if _, err := entregas.Nuevo(e.pool, silencio).CrearEntrega(context.Background(), admin, entregas.FormRemito{OrderID: pedido, Tipo: "retiro",
		ReceptorNombre: &nombre, ReceptorDocumento: &dni,
		Lineas: []entregas.LineaAEntregar{{OrderItemID: e.renglonDeLaPlaca(t, pedido), Cantidad: cantidad}}}); err != nil {
		t.Fatal(err)
	}
}

// El cliente trae dos placas que se llevó: vuelven al galpón y completan
// al pedido que esperaba esa medida.
func TestDevolucionAlStockCompletaAlQueEspera(t *testing.T) {
	e := armar(t)
	dep, _ := e.staff(t, "deposito@prueba.test", sqlc.StaffRoleDeposito)
	ven, ses := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	_, admin := e.staff(t, "admin@prueba.test", sqlc.StaffRoleAdmin)
	espera := e.pedido(t, ses, 3)
	trae := e.pedido(t, ses, 2)
	e.exec(t, `update inventory set qty = 5 where variant_id = $1`, e.placa)
	e.retirar(t, admin, trae, 2)
	e.exec(t, `update orders set estado = 'preparando' where id = $1`, espera)
	e.anotarFalta(t, dep, espera, 2)
	if f, r := e.fisico(t, e.placa), e.reservado(t, e.placa); f != 1 || r != 1 {
		t.Fatalf("antes de la devolución: físico %v, reservado %v", f, r)
	}
	numero := e.texto(t, `select numero from orders where id = $1`, trae)
	cuerpo := map[string]any{"renglones": []any{map[string]any{"orderItemId": e.renglonDeLaPlaca(t, trae), "cantidad": 2}},
		"motivo": "Le sobraron", "clave": "d-1"}
	if c, b := pedir(t, ven, "POST", e.srv.URL+"/api/v1/admin/pedidos/"+trae+"/devolucion", cuerpo); c != 200 {
		t.Fatalf("devolver: %d %s", c, b)
	}
	if f, r := e.fisico(t, e.placa), e.reservado(t, e.placa); f != 3 || r != 3 {
		t.Errorf("después de la devolución: físico %v, reservado %v (quería 3 y 3)", f, r)
	}
	if s := e.texto(t, `select estado || ' · ' || resolucion from pedido_faltantes where order_id = $1`, espera); s != "repuesto · Llegó con la devolución de "+numero {
		t.Errorf("faltante: %s", s)
	}
	if n := e.numero(t, `select count(*) from trabajos where tipo = 'pedido.repuesto'`); n != 1 {
		t.Errorf("aviso al depósito: %v", n)
	}
	if n := e.numero(t, `select count(*) from order_status_history where order_id = $1 and nota = 'Ya no le falta nada: vuelve a preparar'`, espera); n != 1 {
		t.Errorf("historial: %v", n)
	}
	if c, b := pedir(t, dep, "POST", e.srv.URL+"/api/v1/admin/pedidos/"+espera+"/avanzar?desde=preparando", nil); c != 200 {
		t.Fatalf("listo después de la devolución: %d %s", c, b)
	}
}

// Dos pedidos esperan la misma medida y otro devuelve tres de su acopio:
// lo que deja de estar apartado va primero al más viejo, que se completa;
// el segundo recibe lo que queda y sigue esperando el resto.
func TestDevolucionDelAcopioVaAlMasViejo(t *testing.T) {
	e := armar(t)
	dep, _ := e.staff(t, "deposito@prueba.test", sqlc.StaffRoleDeposito)
	ven, ses := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	primero := e.pedido(t, ses, 2)
	segundo := e.pedido(t, ses, 2)
	acopio := e.pedido(t, ses, 3)
	e.exec(t, `update inventory set qty = 7 where variant_id = $1`, e.placa)
	e.anotarFalta(t, dep, primero, 2)
	e.anotarFalta(t, dep, segundo, 2)
	if f, r := e.fisico(t, e.placa), e.reservado(t, e.placa); f != 3 || r != 3 {
		t.Fatalf("antes: físico %v, reservado %v", f, r)
	}
	cuerpo := map[string]any{"renglones": []any{map[string]any{"orderItemId": e.renglonDeLaPlaca(t, acopio), "cantidad": 3}},
		"motivo": "Cambió de idea", "clave": "d-2"}
	if c, b := pedir(t, ven, "POST", e.srv.URL+"/api/v1/admin/pedidos/"+acopio+"/devolucion", cuerpo); c != 200 {
		t.Fatalf("devolver: %d %s", c, b)
	}
	if s := e.estadoDelFaltante(t, primero); s != "repuesto 0.000" {
		t.Errorf("el primero: %s", s)
	}
	if s := e.estadoDelFaltante(t, segundo); s != "abierto 1.000" {
		t.Errorf("el segundo: %s", s)
	}
	// El físico no se mueve (no salió del galpón); la reserva pasa de uno a
	// los otros.
	if f, r := e.fisico(t, e.placa), e.reservado(t, e.placa); f != 3 || r != 3 {
		t.Errorf("después: físico %v, reservado %v (quería 3 y 3)", f, r)
	}
	if n := e.numero(t, `select count(*) from trabajos where tipo = 'pedido.repuesto'`); n != 1 {
		t.Errorf("aviso al depósito: %v (solo el que se completó)", n)
	}
}

// La corrección baja la cantidad de un pedido: lo que libera completa al
// que esperaba.
func TestCorreccionQueLiberaCompletaAlQueEspera(t *testing.T) {
	e := armar(t)
	dep, _ := e.staff(t, "deposito@prueba.test", sqlc.StaffRoleDeposito)
	ven, ses := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	espera := e.pedido(t, ses, 3)
	baja := e.pedido(t, ses, 4)
	e.exec(t, `update inventory set qty = 7 where variant_id = $1`, e.placa)
	e.anotarFalta(t, dep, espera, 2)
	if f, r := e.fisico(t, e.placa), e.reservado(t, e.placa); f != 5 || r != 5 {
		t.Fatalf("antes: físico %v, reservado %v", f, r)
	}
	numero := e.texto(t, `select numero from orders where id = $1`, baja)
	cuerpo := map[string]any{"renglones": []any{map[string]any{"orderItemId": e.renglonDeLaPlaca(t, baja), "cantidad": 1, "precioUnitario": 84500}},
		"motivo": "Lleva una sola"}
	if c, b := pedir(t, ven, "POST", e.srv.URL+"/api/v1/admin/pedidos/"+baja+"/correccion", cuerpo); c != 200 {
		t.Fatalf("corregir: %d %s", c, b)
	}
	if s := e.texto(t, `select estado || ' · ' || resolucion from pedido_faltantes where order_id = $1`, espera); s != "repuesto · Llegó con la corrección de "+numero {
		t.Errorf("faltante: %s", s)
	}
	// 1 del corregido + 3 del que esperaba.
	if f, r := e.fisico(t, e.placa), e.reservado(t, e.placa); f != 5 || r != 4 {
		t.Errorf("después: físico %v, reservado %v (quería 5 y 4)", f, r)
	}
	if n := e.numero(t, `select coalesce(sum(cantidad), 0) from stock_reservations where order_id = $1 and estado = 'activa'`, espera); n != 3 {
		t.Errorf("reservado para el que esperaba: %v", n)
	}
	if n := e.numero(t, `select count(*) from trabajos where tipo = 'pedido.repuesto'`); n != 1 {
		t.Errorf("aviso al depósito: %v", n)
	}
}
