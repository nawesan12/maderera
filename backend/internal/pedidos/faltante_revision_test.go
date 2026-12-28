package pedidos

import (
	"context"
	"strings"
	"testing"

	"mjbj/internal/sqlc"
	"mjbj/internal/stock"
)

// La revisión del faltante desde el pedido (27/12/2026).

// Físico 10, dos reservadas para el pedido y una rota: hay ocho libres en
// el estante. Se da de baja la rota y se aparta otra: el pedido no espera
// mercadería ni se le avisa a nadie.
func TestElFaltanteTomaLoLibreDeLaSucursal(t *testing.T) {
	e := armar(t)
	dep, ses := e.staff(t, "deposito@prueba.test", sqlc.StaffRoleDeposito)
	pedido := e.pedido(t, ses, 2)
	e.exec(t, `update inventory set qty = 10 where variant_id = $1`, e.placa)
	e.exec(t, `update orders set estado = 'listo' where id = $1`, pedido)
	c, b := pedir(t, dep, "POST", e.srv.URL+"/api/v1/admin/pedidos/"+pedido+"/faltante",
		map[string]any{"orderItemId": e.renglonDeLaPlaca(t, pedido), "cantidad": 1, "motivo": "rota"})
	if c != 200 || !strings.Contains(b, "se apartó otro igual del estante") {
		t.Fatalf("anotar: %d %s", c, b)
	}
	if f, r := e.fisico(t, e.placa), e.reservado(t, e.placa); f != 9 || r != 2 {
		t.Errorf("físico %v, reservado %v: quería 9 y 2", f, r)
	}
	if n := e.numero(t, `select coalesce(sum(cantidad), 0) from stock_reservations where order_id = $1 and estado = 'activa'`, pedido); n != 2 {
		t.Errorf("reservado para el pedido: %v", n)
	}
	if n := e.numero(t, `select count(*) from pedido_faltantes where order_id = $1`, pedido); n != 0 {
		t.Errorf("faltantes: %v (no falta nada)", n)
	}
	if n := e.numero(t, `select count(*) from trabajos where tipo = 'pedido.faltante'`); n != 0 {
		t.Errorf("avisos: %v", n)
	}
	if s := e.texto(t, `select estado::text from orders where id = $1`, pedido); s != "listo" {
		t.Errorf("estado: %s", s)
	}
	// La baja sí queda, como pérdida (no como reposición a un cliente).
	if s := e.texto(t, `select documento_tipo || ' ' || qty::text from inventory_movements where variant_id = $1 and type = 'egreso'`, e.placa); s != "faltante -1.000" {
		t.Errorf("movimiento: %s", s)
	}
}

// Faltan dos y hay una libre: se aparta esa y el faltante es por una.
func TestElFaltanteEsSoloPorLoQueNoHay(t *testing.T) {
	e := armar(t)
	dep, ses := e.staff(t, "deposito@prueba.test", sqlc.StaffRoleDeposito)
	pedido := e.pedido(t, ses, 2)
	e.exec(t, `update inventory set qty = 3 where variant_id = $1`, e.placa)
	c, b := pedir(t, dep, "POST", e.srv.URL+"/api/v1/admin/pedidos/"+pedido+"/faltante",
		map[string]any{"orderItemId": e.renglonDeLaPlaca(t, pedido), "cantidad": 2, "motivo": "rota"})
	if c != 200 || !strings.Contains(b, "falta 1 ") || !strings.Contains(b, "Se apartó 1 del estante") {
		t.Fatalf("anotar: %d %s", c, b)
	}
	if f, r := e.fisico(t, e.placa), e.reservado(t, e.placa); f != 1 || r != 1 {
		t.Errorf("físico %v, reservado %v: quería 1 y 1", f, r)
	}
	if s := e.estadoDelFaltante(t, pedido); s != "abierto 1.000" {
		t.Errorf("faltante: %s", s)
	}
	if n := e.numero(t, `select bajo_del_fisico from pedido_faltantes where order_id = $1`, pedido); n != 2 {
		t.Errorf("bajó del físico: %v", n)
	}
	if n := e.numero(t, `select count(*) from trabajos where tipo = 'pedido.faltante'`); n != 1 {
		t.Errorf("avisos: %v", n)
	}
}

// La reserva del renglón repartida en dos sucursales: el físico baja en
// cada una lo mismo que bajó su reserva (bajaba todo en la primera).
func TestElFisicoBajaDondeBajoLaReserva(t *testing.T) {
	e := armar(t)
	dep, ses := e.staff(t, "deposito@prueba.test", sqlc.StaffRoleDeposito)
	aserradero := e.id(t, `insert into branches (slug, name, sort_order) values ('aserradero', 'Aserradero', 2) returning id`)
	pedido := e.pedido(t, ses, 4)
	e.exec(t, `update inventory set qty = 2, reservado = 2 where variant_id = $1 and branch_id = $2`, e.placa, e.sucursal)
	e.exec(t, `insert into inventory (variant_id, branch_id, qty, reservado) values ($1, $2, 2, 2)`, e.placa, aserradero)
	e.exec(t, `update stock_reservations set cantidad = 2 where order_id = $1`, pedido)
	e.exec(t, `insert into stock_reservations (order_id, order_item_id, variant_id, branch_id, cantidad, created_at)
		select order_id, order_item_id, variant_id, $2, 2, created_at + interval '1 second' from stock_reservations where order_id = $1`, pedido, aserradero)
	if c, b := pedir(t, dep, "POST", e.srv.URL+"/api/v1/admin/pedidos/"+pedido+"/faltante",
		map[string]any{"orderItemId": e.renglonDeLaPlaca(t, pedido), "cantidad": 3, "motivo": "no_esta"}); c != 200 {
		t.Fatalf("anotar: %d %s", c, b)
	}
	en := func(suc string) (float64, float64) {
		return e.numero(t, `select qty::float8 from inventory where variant_id = $1 and branch_id = $2`, e.placa, suc),
			e.numero(t, `select reservado::float8 from inventory where variant_id = $1 and branch_id = $2`, e.placa, suc)
	}
	if f, r := en(e.sucursal); f != 0 || r != 0 {
		t.Errorf("Casa Central: físico %v, reservado %v", f, r)
	}
	if f, r := en(aserradero); f != 1 || r != 1 {
		t.Errorf("Aserradero: físico %v, reservado %v: quería 1 y 1", f, r)
	}
	if n := e.numero(t, `select count(*) from inventory_movements where variant_id = $1 and type = 'egreso' and documento_tipo = 'faltante'`, e.placa); n != 2 {
		t.Errorf("movimientos: %v (uno por sucursal)", n)
	}
	if n := e.numero(t, `select bajo_del_fisico from pedido_faltantes where order_id = $1`, pedido); n != 3 {
		t.Errorf("bajó del físico: %v", n)
	}
}

// «Traer de otra sucursal» promete «queda para PED-…»: el traslado lleva el
// pedido, y al recibirlo lo que llega va a ese, aunque otro pedido espere
// la misma medida desde antes.
func TestElTrasladoParaUnPedidoVaAEse(t *testing.T) {
	e := armar(t)
	dep, ses := e.staff(t, "deposito@prueba.test", sqlc.StaffRoleDeposito)
	_, admin := e.staff(t, "admin@prueba.test", sqlc.StaffRoleAdmin)
	aserradero := e.id(t, `insert into branches (slug, name, sort_order) values ('aserradero', 'Aserradero', 2) returning id`)
	e.exec(t, `insert into inventory (variant_id, branch_id, qty) values ($1, $2, 1)`, e.placa, aserradero)
	viejo := e.pedido(t, ses, 1)
	nuevo := e.pedido(t, ses, 1)
	e.exec(t, `update inventory set qty = 2 where variant_id = $1 and branch_id = $2`, e.placa, e.sucursal)
	e.anotarFalta(t, dep, viejo, 1)
	e.anotarFalta(t, dep, nuevo, 1)
	st := stock.Nuevo(e.pool, silencio)
	tr, err := st.CrearTraslado(context.Background(), admin, stock.FormTraslado{OrigenID: aserradero, DestinoID: e.sucursal,
		Nota: "Para el nuevo", PedidoID: nuevo, Renglones: []stock.RenglonDeTraslado{{VariantID: e.placa, Cantidad: "1"}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.RecibirTraslado(context.Background(), admin, tr.ID, stock.RecepcionDeTraslado{}); err != nil {
		t.Fatal(err)
	}
	if s := e.estadoDelFaltante(t, nuevo); s != "repuesto 0.000" {
		t.Errorf("el pedido del traslado: %s", s)
	}
	if s := e.estadoDelFaltante(t, viejo); s != "abierto 1.000" {
		t.Errorf("el más viejo: %s", s)
	}
}

// Un renglón sin reserva (lo que «Sumar al pedido» agrega desde un corte):
// lo roto estaba en el estante de la sucursal de salida y baja de ahí; si
// hay otro libre, se le aparta.
func TestElRenglonSinReservaBajaDeLaSalida(t *testing.T) {
	e := armar(t)
	dep, ses := e.staff(t, "deposito@prueba.test", sqlc.StaffRoleDeposito)
	pedido := e.pedido(t, ses, 2)
	e.exec(t, `delete from stock_reservations where order_id = $1`, pedido)
	e.exec(t, `update inventory set qty = 2, reservado = 0 where variant_id = $1`, e.placa)
	if c, b := pedir(t, dep, "POST", e.srv.URL+"/api/v1/admin/pedidos/"+pedido+"/faltante",
		map[string]any{"orderItemId": e.renglonDeLaPlaca(t, pedido), "cantidad": 1, "motivo": "rota"}); c != 200 {
		t.Fatalf("anotar: %d %s", c, b)
	}
	if f, r := e.fisico(t, e.placa), e.reservado(t, e.placa); f != 1 || r != 1 {
		t.Errorf("físico %v, reservado %v: quería 1 y 1", f, r)
	}
	if n := e.numero(t, `select count(*) from pedido_faltantes where order_id = $1`, pedido); n != 0 {
		t.Errorf("faltantes: %v", n)
	}
}
