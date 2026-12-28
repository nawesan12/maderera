package pedidos

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"mjbj/internal/auth"
	"mjbj/internal/compras"
	"mjbj/internal/entregas"
	"mjbj/internal/sqlc"
	"mjbj/internal/stock"
)

// El faltante desde el pedido (la jornada del depósito, 27/12/2026): el
// depósito, preparando, descubre que falta algo que estaba reservado para
// ese mismo pedido.

func (e *entorno) renglonDeLaPlaca(t *testing.T, pedido string) string {
	t.Helper()
	return e.texto(t, `select id::text from order_items where order_id = $1 and variant_id is not null`, pedido)
}

func (e *entorno) fisico(t *testing.T, variante string) float64 {
	return e.numero(t, `select qty::float8 from inventory where variant_id = $1 and branch_id = $2`, variante, e.sucursal)
}

func aMapa(t *testing.T, v any) map[string]any {
	t.Helper()
	b, _ := json.Marshal(v)
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// Faltante → aviso → recepción que lo resuelve.
func TestFaltanteYLaRecepcionLoResuelve(t *testing.T) {
	e := armar(t)
	dep, _ := e.staff(t, "deposito@prueba.test", sqlc.StaffRoleDeposito)
	_, ven := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	pedido := e.pedido(t, ven, 5)
	e.exec(t, `update inventory set qty = 5 where variant_id = $1`, e.placa)
	e.exec(t, `update orders set estado = 'listo' where id = $1`, pedido)
	renglon := e.renglonDeLaPlaca(t, pedido)
	u := e.srv.URL + "/api/v1/admin/pedidos/" + pedido

	// Más de lo que lleva, no.
	if c, b := pedir(t, dep, "POST", u+"/faltante", map[string]any{"orderItemId": renglon, "cantidad": 6, "motivo": "rota"}); c != 422 ||
		!strings.Contains(b, "quedan 5 por entregar") {
		t.Fatalf("de más: %d %s", c, b)
	}
	c, b := pedir(t, dep, "POST", u+"/faltante", map[string]any{"orderItemId": renglon, "cantidad": 2, "motivo": "rota", "nota": "golpeada"})
	if c != 200 || !strings.Contains(b, "espera mercadería: falta 2") {
		t.Fatalf("anotar: %d %s", c, b)
	}
	// El físico y la reserva bajan juntos: lo disponible queda en 0, nada
	// negativo.
	if f, r := e.fisico(t, e.placa), e.reservado(t, e.placa); f != 3 || r != 3 {
		t.Fatalf("físico %v, reservado %v: tenían que quedar en 3", f, r)
	}
	// El movimiento, con su motivo, para el libro y las pérdidas.
	if n := e.texto(t, `select note from inventory_movements where variant_id = $1 and type = 'egreso'`, e.placa); !strings.HasPrefix(n, "Rotura en el pedido PED-") ||
		!strings.Contains(n, "(5 → 3) · golpeada") {
		t.Errorf("movimiento: %s", n)
	}
	if concepto, ref := stock.ConceptoDe("egreso", e.texto(t, `select note from inventory_movements where variant_id = $1 and type = 'egreso'`, e.placa), "faltante"); concepto != "Rotura" || !strings.HasPrefix(ref, "PED-") {
		t.Errorf("concepto: %s %s", concepto, ref)
	}
	// Listo ya no está: vuelve a preparando, con su renglón en el historial.
	if s := e.texto(t, `select estado::text from orders where id = $1`, pedido); s != "preparando" {
		t.Errorf("estado: %s", s)
	}
	if n := e.numero(t, `select count(*) from order_status_history where order_id = $1 and nota like 'Espera mercadería: falta 2 % (rota, Casa Central) · golpeada'`, pedido); n != 1 {
		t.Errorf("historial del faltante: %v", n)
	}
	// El aviso al vendedor y a administración, en la cola.
	if n := e.numero(t, `select count(*) from trabajos where tipo = 'pedido.faltante'`); n != 1 {
		t.Errorf("aviso en la cola: %v", n)
	}
	// La ficha lo dice, con el WhatsApp para el cliente ya armado.
	_, ficha := pedir(t, dep, "GET", u, nil)
	if !strings.Contains(ficha, `"motivo":"rota"`) || !strings.Contains(ficha, "nos encontramos con que falta 2") {
		t.Errorf("ficha: %s", ficha)
	}
	// No se marca listo hasta que llegue.
	if c, b := pedir(t, dep, "POST", u+"/avanzar?desde=preparando", nil); c != 422 || !strings.Contains(b, "Espera mercadería") {
		t.Fatalf("listo con faltante: %d %s", c, b)
	}
	// «Para preparar» no lo cuenta; «Espera mercadería» sí, en el tablero.
	lista, err := e.s.ListarPedidos(context.Background(), Filtros{Estado: EstadoEsperaMercaderia})
	if err != nil || len(lista) != 1 || len(lista[0].EsperaMercaderia) != 1 || lista[0].EsperaMercaderia[0].Pendiente != 2 {
		t.Fatalf("tablero: %v %+v", err, lista)
	}

	// Llega la mercadería del proveedor: la reserva vuelve al pedido.
	adm := &auth.Sesion{UserID: e.texto(t, `select id from "user" where email = 'deposito@prueba.test'`)}
	rol := sqlc.StaffRoleAdmin
	adm.RolStaff = &rol
	prov := e.id(t, `insert into suppliers (nombre, cuit, condicion_iva) values ('Tableros del Sur', '30711112223', 'responsable_inscripto') returning id`)
	com := compras.Nuevo(e.pool, silencio)
	rec, err := com.CrearRecepcion(context.Background(), adm, aMapa(t, map[string]any{"supplierId": prov, "branchId": e.sucursal, "numeroRemito": "0001-00000077",
		"lineas": []any{map[string]any{"variantId": e.placa, "cantidad": 4, "costoUnitario": 25000, "alicuotaIva": 21}}}))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := com.ConfirmarRecepcion(context.Background(), adm, rec); err != nil {
		t.Fatal(err)
	}
	if f, r := e.fisico(t, e.placa), e.reservado(t, e.placa); f != 7 || r != 5 {
		t.Fatalf("después de la recepción: físico %v, reservado %v", f, r)
	}
	if s := e.texto(t, `select estado || ' · ' || resolucion from pedido_faltantes where order_id = $1`, pedido); s != "repuesto · Llegó con el remito 0001-00000077" {
		t.Errorf("faltante: %s", s)
	}
	if n := e.numero(t, `select count(*) from trabajos where tipo = 'pedido.repuesto'`); n != 1 {
		t.Errorf("aviso al depósito: %v", n)
	}
	if c, b := pedir(t, dep, "POST", u+"/avanzar?desde=preparando", nil); c != 200 {
		t.Fatalf("listo después de la recepción: %d %s", c, b)
	}
}

// Dos pedidos esperando lo mismo: lo que entra va primero al más viejo, y
// lo que no alcanza deja al segundo esperando el resto.
func TestDosPedidosEsperanLoMismo(t *testing.T) {
	e := armar(t)
	dep, ses := e.staff(t, "deposito@prueba.test", sqlc.StaffRoleDeposito)
	primero := e.pedido(t, ses, 3)
	segundo := e.pedido(t, ses, 3)
	e.exec(t, `update inventory set qty = 6 where variant_id = $1`, e.placa)
	for _, p := range []string{primero, segundo} {
		if c, b := pedir(t, dep, "POST", e.srv.URL+"/api/v1/admin/pedidos/"+p+"/faltante",
			map[string]any{"orderItemId": e.renglonDeLaPlaca(t, p), "cantidad": 2, "motivo": "no_esta"}); c != 200 {
			t.Fatalf("anotar: %d %s", c, b)
		}
	}
	if f, r := e.fisico(t, e.placa), e.reservado(t, e.placa); f != 2 || r != 2 {
		t.Fatalf("físico %v, reservado %v", f, r)
	}
	// Aparecen 3 al contar de nuevo (un ajuste que suma).
	st := stock.Nuevo(e.pool, silencio)
	if _, err := st.AjustarCon(context.Background(), ses, stock.Ajuste{Variante: e.placa, Sucursal: "casa-central", Delta: 3, Motivo: "ingreso"}); err != nil {
		t.Fatal(err)
	}
	if s := e.texto(t, `select estado from pedido_faltantes where order_id = $1`, primero); s != "repuesto" {
		t.Errorf("el primero: %s", s)
	}
	if s := e.texto(t, `select estado || ' ' || (cantidad - repuesto)::text from pedido_faltantes where order_id = $1`, segundo); s != "abierto 1.000" {
		t.Errorf("el segundo: %s", s)
	}
	if r := e.reservado(t, e.placa); r != 5 {
		t.Errorf("reservado: %v", r)
	}
	// Se cancela el primero: lo que libera completa al segundo.
	if _, err := e.s.Cancelar(context.Background(), ses, primero, nil); err != nil {
		t.Fatal(err)
	}
	if s := e.texto(t, `select estado from pedido_faltantes where order_id = $1`, segundo); s != "repuesto" {
		t.Errorf("el segundo después de cancelar el primero: %s", s)
	}
	if r := e.reservado(t, e.placa); r != 3 {
		t.Errorf("reservado al final: %v", r)
	}
}

// Faltante → se cambia por otro producto con la corrección.
func TestFaltanteCambiadoPorOtroProducto(t *testing.T) {
	e := armar(t)
	dep, _ := e.staff(t, "deposito@prueba.test", sqlc.StaffRoleDeposito)
	ven, ses := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	pedido := e.pedido(t, ses, 3)
	e.exec(t, `update inventory set qty = 3 where variant_id = $1`, e.placa)
	renglon := e.renglonDeLaPlaca(t, pedido)
	u := e.srv.URL + "/api/v1/admin/pedidos/" + pedido
	if c, b := pedir(t, dep, "POST", u+"/faltante", map[string]any{"orderItemId": renglon, "cantidad": 3, "motivo": "mal_contado"}); c != 200 {
		t.Fatalf("anotar: %d %s", c, b)
	}
	// El depósito no corrige (no maneja plata).
	cuerpo := map[string]any{"renglones": []any{map[string]any{"orderItemId": renglon, "cantidad": 0, "precioUnitario": 84500}},
		"nuevos": []any{map[string]any{"variantId": e.otra, "descripcion": "Fenólico 12 mm", "unidad": "unidad", "cantidad": 3, "precioUnitario": 84500}},
		"motivo": "No hay de 18: lleva de 12"}
	if c, _ := pedir(t, dep, "POST", u+"/correccion", cuerpo); c != 403 {
		t.Fatalf("depósito corrigiendo: %d", c)
	}
	if c, b := pedir(t, ven, "POST", u+"/correccion", cuerpo); c != 200 {
		t.Fatalf("corregir: %d %s", c, b)
	}
	if s := e.texto(t, `select estado || ' · ' || resolucion from pedido_faltantes where order_id = $1`, pedido); s != "cambiado · Se cambió con la corrección: No hay de 18: lleva de 12" {
		t.Errorf("faltante: %s", s)
	}
	// La placa de 18 no volvió al físico ni quedó reservada; la de 12 sí.
	if f, r := e.fisico(t, e.placa), e.reservado(t, e.placa); f != 0 || r != 0 {
		t.Errorf("la de 18: físico %v, reservado %v", f, r)
	}
	if r := e.reservado(t, e.otra); r != 3 {
		t.Errorf("la de 12 reservada: %v", r)
	}
	if c, b := pedir(t, dep, "POST", u+"/avanzar", nil); c != 200 {
		t.Fatalf("a preparar: %d %s", c, b)
	}
	if c, b := pedir(t, dep, "POST", u+"/avanzar", nil); c != 200 {
		t.Fatalf("listo: %d %s", c, b)
	}
}

// Faltante → se saca el renglón de un pedido cobrado, con la devolución.
func TestFaltanteSacadoDeUnPedidoCobrado(t *testing.T) {
	e := armar(t)
	dep, _ := e.staff(t, "deposito@prueba.test", sqlc.StaffRoleDeposito)
	ven, ses := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	pedido := e.pedido(t, ses, 2)
	cliente := e.id(t, `insert into customers (nombre) values ('Lucía Sim') returning id`)
	e.exec(t, `update orders set customer_id = $2, medio_pago = null, estado = 'preparando' where id = $1`, pedido, cliente)
	e.exec(t, `update inventory set qty = 2 where variant_id = $1`, e.placa)
	total := e.numero(t, `select total from orders where id = $1`, pedido)
	u := e.srv.URL + "/api/v1/admin/pedidos/" + pedido
	if c, b := pedir(t, ven, "POST", u+"/cobro", map[string]any{"partes": `[{"medio":"transferencia","importe":"` + texto2(total) + `"}]`, "clave": "c-1"}); c != 200 {
		t.Fatalf("cobrar: %d %s", c, b)
	}
	renglon := e.renglonDeLaPlaca(t, pedido)
	if c, b := pedir(t, dep, "POST", u+"/faltante", map[string]any{"orderItemId": renglon, "cantidad": 2, "motivo": "rota"}); c != 200 {
		t.Fatalf("anotar: %d %s", c, b)
	}
	cuerpo := map[string]any{"renglones": []any{map[string]any{"orderItemId": renglon, "cantidad": 2}}, "motivo": "Se rompieron, no hay más",
		"clave": "d-1", "destino": "afuera"}
	if c, b := pedir(t, ven, "POST", u+"/devolucion", cuerpo); c != 200 {
		t.Fatalf("devolver: %d %s", c, b)
	}
	if s := e.texto(t, `select estado from pedido_faltantes where order_id = $1`, pedido); s != "sacado" {
		t.Errorf("faltante: %s", s)
	}
	// Lo que se rompió no vuelve al galpón: la devolución no lo suma.
	if f, r := e.fisico(t, e.placa), e.reservado(t, e.placa); f != 0 || r != 0 {
		t.Errorf("físico %v, reservado %v", f, r)
	}
	if n := e.numero(t, `select count(*) from inventory_movements where variant_id = $1 and type = 'devolucion'`, e.placa); n != 0 {
		t.Errorf("movimientos de devolución: %v", n)
	}
	if n := e.numero(t, `select count(*) from receipt_refunds`); n != 1 {
		t.Errorf("la plata vuelve por el recibo: %v", n)
	}
}

// Falta una parte: lo demás del renglón sale con un remito; lo que falta, no.
func TestFaltaParcialSaleLoQueHay(t *testing.T) {
	e := armar(t)
	dep, ses := e.staff(t, "deposito@prueba.test", sqlc.StaffRoleDeposito)
	pedido := e.pedido(t, ses, 5)
	e.exec(t, `update orders set estado = 'preparando' where id = $1`, pedido)
	e.exec(t, `update inventory set qty = 5 where variant_id = $1`, e.placa)
	renglon := e.renglonDeLaPlaca(t, pedido)
	if c, b := pedir(t, dep, "POST", e.srv.URL+"/api/v1/admin/pedidos/"+pedido+"/faltante",
		map[string]any{"orderItemId": renglon, "cantidad": 2, "motivo": "no_esta"}); c != 200 {
		t.Fatalf("anotar: %d %s", c, b)
	}
	// Entrega un admin: el pedido no está cobrado.
	_, admin := e.staff(t, "admin@prueba.test", sqlc.StaffRoleAdmin)
	ent := entregas.Nuevo(e.pool, silencio)
	nombre, dni := "Juan Pérez", "30111222"
	remito := func(cantidad float64) error {
		_, err := ent.CrearEntrega(context.Background(), admin, entregas.FormRemito{OrderID: pedido, Tipo: "retiro",
			ReceptorNombre: &nombre, ReceptorDocumento: &dni, Lineas: []entregas.LineaAEntregar{{OrderItemID: renglon, Cantidad: cantidad}}})
		return err
	}
	if err := remito(4); err == nil || !strings.Contains(err.Error(), "espera mercadería: faltan 2; ahora pueden salir 3") {
		t.Fatalf("4 de 5 con 2 faltando: %v", err)
	}
	if err := remito(3); err != nil {
		t.Fatalf("3 de 5: %v", err)
	}
	// Lo que queda es lo que falta: no está listo para retirar.
	if st := e.texto(t, `select estado::text from orders where id = $1`, pedido); st != "preparando" {
		t.Errorf("después de retirar lo que había: %s", st)
	}
	if f, r := e.fisico(t, e.placa), e.reservado(t, e.placa); f != 0 || r != 0 {
		t.Errorf("después del remito: físico %v, reservado %v", f, r)
	}
	// Lo que falta sigue esperando, y no se puede anotar más que eso.
	if c, b := pedir(t, dep, "POST", e.srv.URL+"/api/v1/admin/pedidos/"+pedido+"/faltante",
		map[string]any{"orderItemId": renglon, "cantidad": 1, "motivo": "no_esta"}); c != 422 || !strings.Contains(b, "ya está anotado todo") {
		t.Fatalf("anotar de más: %d %s", c, b)
	}
}
