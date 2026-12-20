package pedidos

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"

	"mjbj/internal/auth"
	"mjbj/internal/entregas"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// Las carreras que el TS tenía y Go no. Cada una se corrió sin el arreglo
// (sin el FOR UPDATE de la fila, o sin el candado de la serie) y falló: ver
// docs/go/progreso.md, tanda 5.

func aLaVez(n int, f func(i int)) {
	var wg sync.WaitGroup
	listos := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-listos
			f(i)
		}(i)
	}
	close(listos)
	wg.Wait()
}

// presupuesto carga uno con `cantidad` de la placa y devuelve su id.
func (e *entorno) presupuesto(t *testing.T, ses *auth.Sesion, cantidad float64) string {
	t.Helper()
	alta := e.alta("Concurrencia", cantidad, nil)
	r, err := e.s.CrearPresupuesto(context.Background(), ses, alta["cabecera"].(map[string]any), alta["lineas"].([]any), false)
	if err != nil {
		t.Fatal(err)
	}
	return r.ID
}

func (e *entorno) pedido(t *testing.T, ses *auth.Sesion, cantidad float64) string {
	t.Helper()
	r, err := e.s.ConvertirEnPedido(context.Background(), ses, e.presupuesto(t, ses, cantidad))
	if err != nil {
		t.Fatal(err)
	}
	return r.ID
}

func esProblema(err error, estado int) bool {
	var p *plataforma.Problema
	return errors.As(err, &p) && p.Estado == estado
}

// Veinte presupuestos distintos pasan a pedido a la vez: veinte números
// seguidos, sin huecos ni repetidos (el candado de la serie de pedidos).
func TestConversionesSimultaneasNumeranSinHuecos(t *testing.T) {
	e := armar(t)
	_, ses := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	ids := make([]string, 20)
	for i := range ids {
		ids[i] = e.presupuesto(t, ses, 1)
	}
	numeros := make([]string, 20)
	errs := make([]error, 20)
	aLaVez(20, func(i int) {
		r, err := e.s.ConvertirEnPedido(context.Background(), ses, ids[i])
		errs[i] = err
		if err == nil {
			numeros[i] = r.Numero
		}
	})
	for _, err := range errs {
		if err != nil {
			t.Fatalf("una conversión falló: %v", err)
		}
	}
	sort.Slice(numeros, func(a, b int) bool { return numeros[a] < numeros[b] })
	for i, n := range numeros {
		if want := fmt.Sprintf("PED-%d", 1000+i); n != want {
			t.Fatalf("números: %v", numeros)
		}
	}
	if r := e.reservado(t, e.placa); r != 20 {
		t.Errorf("reservado: %v", r)
	}
}

// La misma conversión diez veces a la vez da un solo pedido, y la
// mercadería se reserva una vez. En el TS el «ya existe» se miraba afuera de
// la transacción: salían varios pedidos del mismo presupuesto.
func TestLaMismaConversionDosVecesEsUnPedido(t *testing.T) {
	e := armar(t)
	_, ses := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	id := e.presupuesto(t, ses, 4)
	var mu sync.Mutex
	bien, repetidos := 0, 0
	aLaVez(10, func(int) {
		_, err := e.s.ConvertirEnPedido(context.Background(), ses, id)
		mu.Lock()
		defer mu.Unlock()
		switch {
		case err == nil:
			bien++
		case esProblema(err, 422):
			repetidos++
		default:
			t.Errorf("error inesperado: %v", err)
		}
	})
	if n := e.numero(t, `select count(*) from orders where quote_id = $1`, id); n != 1 || bien != 1 || repetidos != 9 {
		t.Fatalf("pedidos: %v (bien %d, repetidos %d)", n, bien, repetidos)
	}
	if r := e.reservado(t, e.placa); r != 4 {
		t.Errorf("reservado: %v, tendría que ser 4", r)
	}
}

// Diez cancelaciones del mismo pedido a la vez liberan una sola vez y dejan
// una sola línea en el historial. Otro pedido reserva la misma placa: si se
// liberara dos veces, se comería su reserva (el tope en cero no lo taparía).
// Sin el FOR UPDATE la reserva igual se libera una vez —el UPDATE de la fila
// del pedido ya ordena a las dos— pero el historial junta 2 a 10
// «cancelado»: es lo que hacía el TS.
func TestCancelarDosVecesLiberaUnaSola(t *testing.T) {
	e := armar(t)
	_, ses := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	e.pedido(t, ses, 10)
	id := e.pedido(t, ses, 3)
	if r := e.reservado(t, e.placa); r != 13 {
		t.Fatalf("reservado al empezar: %v", r)
	}
	aLaVez(10, func(int) {
		_, err := e.s.Cancelar(context.Background(), ses, id, nil)
		if err != nil && !esProblema(err, 422) {
			t.Errorf("error inesperado: %v", err)
		}
	})
	if r := e.reservado(t, e.placa); r != 10 {
		t.Errorf("reservado: %v, tendría que ser 10", r)
	}
	if n := e.numero(t, `select count(*) from order_status_history where order_id = $1 and estado = 'cancelado'`, id); n != 1 {
		t.Errorf("cancelaciones en el historial: %v", n)
	}
}

// Avanzar y cancelar a la vez: o se cancela un pedido ya avanzado, o el
// avance llega tarde y se rechaza. Nunca un pedido vivo con la mercadería
// liberada (el TS leía el estado afuera de la transacción y el avance pisaba
// la cancelación).
func TestAvanzarYCancelarALaVez(t *testing.T) {
	e := armar(t)
	_, ses := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	for vuelta := 0; vuelta < 15; vuelta++ {
		id := e.pedido(t, ses, 1)
		aLaVez(2, func(i int) {
			var err error
			if i == 0 {
				_, err = e.s.Avanzar(context.Background(), ses, id, "", retira)
			} else {
				_, err = e.s.Cancelar(context.Background(), ses, id, nil)
			}
			if err != nil && !esProblema(err, 422) {
				t.Errorf("error inesperado: %v", err)
			}
		})
		var estado string
		_ = e.pool.QueryRow(context.Background(), `select estado::text from orders where id = $1`, id).Scan(&estado)
		activas := e.numero(t, `select count(*) from stock_reservations where order_id = $1 and estado = 'activa'`, id)
		if (estado == "cancelado") != (activas == 0) {
			t.Fatalf("vuelta %d: el pedido quedó %s con %v reservas activas", vuelta, estado, activas)
		}
	}
	if r := e.reservado(t, e.placa); r != 0 {
		t.Errorf("reservado al final: %v", r)
	}
}

// Tres «avanzar» a la vez sobre un pedido de retiro: cada estado una sola
// vez en el historial (en el TS, tres veces «preparando»).
func TestAvanzarALaVezNoRepiteEstados(t *testing.T) {
	e := armar(t)
	_, ses := e.staff(t, "deposito@prueba.test", sqlc.StaffRoleDeposito)
	_, ven := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	id := e.pedido(t, ven, 1)
	e.exec(t, `update orders set estado_pago = 'pagado' where id = $1`, id)
	aLaVez(3, func(int) {
		if _, err := e.s.Avanzar(context.Background(), ses, id, "", retira); err != nil {
			t.Errorf("avanzar: %v", err)
		}
	})
	filas, _ := e.pool.Query(context.Background(), `select estado::text from order_status_history where order_id = $1 order by created_at`, id)
	var estados []string
	for filas.Next() {
		var s string
		_ = filas.Scan(&s)
		estados = append(estados, s)
	}
	filas.Close()
	if fmt.Sprint(estados) != "[pendiente preparando listo entregado]" {
		t.Errorf("historial: %v", estados)
	}
}

// Bug: cancelar un pedido a cuenta corriente dejaba la deuda en la cuenta.
// Ahora la devuelve, una sola vez aunque se cancele diez veces a la vez. Y
// una venta del mostrador no se cancela desde Pedidos: se anula desde el
// mostrador, que devuelve stock, efectivo y deuda.
func TestCancelarDevuelveLaDeudaUnaVez(t *testing.T) {
	e := armar(t)
	_, ses := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	cliente := e.id(t, `insert into customers (nombre) values ('Juan') returning id`)
	pedido := e.id(t, `insert into orders (numero, customer_id, contacto_nombre, branch_id, origen, medio_pago, total, estado)
		values ('P-2026-0001', $1, 'Juan', $2, 'tienda', 'cuenta_corriente', 1210, 'pendiente') returning id`, cliente, e.sucursal)
	e.exec(t, `insert into account_movements (customer_id, tipo, monto, detalle, referencia) values ($1, 'compra', 1210, 'Pedido P-2026-0001', 'P-2026-0001')`, cliente)
	aLaVez(10, func(int) {
		_, err := e.s.Cancelar(context.Background(), ses, pedido, nil)
		if err != nil && !esProblema(err, 422) {
			t.Errorf("error inesperado: %v", err)
		}
	})
	if s := e.numero(t, `select coalesce(sum(monto), 0) from account_movements where customer_id = $1`, cliente); s != 0 {
		t.Errorf("la deuda del pedido cancelado tiene que volver a cero: %v", s)
	}
	if n := e.numero(t, `select count(*) from account_movements where customer_id = $1 and tipo = 'nota_credito'`, cliente); n != 1 {
		t.Errorf("notas de crédito: %v", n)
	}

	venta := e.id(t, `insert into orders (numero, customer_id, contacto_nombre, branch_id, origen, medio_pago, total, estado, clave_mostrador)
		values ('M-1', $1, 'Juan', $2, 'mostrador', 'cuenta_corriente', 500, 'entregado', 'clave-m-1') returning id`, cliente, e.sucursal)
	_, err := e.s.Cancelar(context.Background(), ses, venta, nil)
	var p *plataforma.Problema
	if !errors.As(err, &p) || !strings.Contains(p.Error(), "anulala desde el mostrador") {
		t.Errorf("cancelar una venta del mostrador: %v", err)
	}
}

// Pasar un presupuesto a «enviado» deja un solo aviso en la cola, aunque
// lleguen diez clics a la vez: el estado anterior se lee con la fila
// bloqueada. Pasar a otro estado no avisa; volver a «enviado» desde otro, sí.
func TestPasarAEnviadoAvisaUnaVez(t *testing.T) {
	e := armar(t)
	_, ses := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	id := e.presupuesto(t, ses, 1)
	avisos := func() float64 {
		return e.numero(t, `select count(*) from trabajos where tipo = 'presupuesto.enviado' and carga->>'quoteId' = $1`, id)
	}
	ctx := context.Background()
	// Diez a la vez a «revisión»: no avisa, y de paso deja abiertas las
	// conexiones del pool (si no, el primer clic termina antes de que los
	// otros consigan una y la carrera no se ve).
	errs := make([]error, 10)
	clics := func(estado string) {
		t.Helper()
		aLaVez(10, func(i int) {
			_, errs[i] = e.s.CambiarEstadoPresupuesto(ctx, ses, id, estado)
		})
		for _, err := range errs {
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	clics("revision")
	if n := avisos(); n != 0 {
		t.Fatalf("a revisión avisó: %v", n)
	}
	clics("enviado")
	if n := avisos(); n != 1 {
		t.Fatalf("diez clics en «enviado»: %v avisos", n)
	}
	if _, err := e.s.CambiarEstadoPresupuesto(ctx, ses, id, "aceptado"); err != nil {
		t.Fatal(err)
	}
	if n := avisos(); n != 1 {
		t.Fatalf("aceptar avisó: %v", n)
	}
	if _, err := e.s.CambiarEstadoPresupuesto(ctx, ses, id, "enviado"); err != nil {
		t.Fatal(err)
	}
	if n := avisos(); n != 2 {
		t.Fatalf("de nuevo a «enviado»: %v avisos", n)
	}
	// Uno que no existe sigue dando 404, sin encolar nada.
	if _, err := e.s.CambiarEstadoPresupuesto(ctx, ses, "00000000-0000-4000-8000-000000000000", "enviado"); !esProblema(err, 404) {
		t.Fatalf("no existe: %v", err)
	}
}

// Bug: un pedido con remito (entregado, o con un retiro parcial) se podía
// cancelar desde Pedidos; devolvía la deuda y la mercadería quedaba afuera.
// Ahora pide anular el remito primero; con el remito anulado, se cancela.
func TestNoSeCancelaUnPedidoConRemito(t *testing.T) {
	e := armar(t)
	_, ses := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	id := e.pedido(t, ses, 1)
	remito := e.id(t, `insert into deliveries (numero, order_id) values ('R-0001-00000001', $1) returning id`, id)
	_, err := e.s.Cancelar(context.Background(), ses, id, nil)
	var p *plataforma.Problema
	if !errors.As(err, &p) || !strings.Contains(p.Error(), "R-0001-00000001") {
		t.Fatalf("cancelar con remito vigente: %v", err)
	}
	e.exec(t, `update deliveries set estado = 'anulada' where id = $1`, remito)
	if _, err := e.s.Cancelar(context.Background(), ses, id, nil); err != nil {
		t.Fatalf("cancelar con el remito anulado: %v", err)
	}
}

// Un pedido pagado en línea no tiene recibo: cancelarlo dejaba la plata del
// cliente adentro (comité final, M2). Con el pago aprobado sin devolver no
// se cancela; el depósito no lo cancela nunca; y con el reintegro completo,
// sí, quien maneja la plata.
func TestCancelarConPagoEnLinea(t *testing.T) {
	e := armar(t)
	_, ven := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	_, dep := e.staff(t, "deposito@prueba.test", sqlc.StaffRoleDeposito)
	pedido := e.id(t, `insert into orders (numero, contacto_nombre, branch_id, origen, medio_pago, total, estado)
		values ('P-2026-0009', 'Juan', $1, 'tienda', 'mercado_pago', 1210, 'pendiente') returning id`, e.sucursal)
	pago := e.id(t, `insert into payments (order_id, tipo, proveedor, medio, monto, estado, acreditado_at)
		values ($1, 'pedido', 'mercado_pago', 'visa', 1210, 'aprobado', now()) returning id`, pedido)
	if _, err := e.s.Cancelar(context.Background(), dep, pedido, nil); !esProblema(err, 403) {
		t.Errorf("el depósito cancela un pedido pagado: %v", err)
	}
	_, err := e.s.Cancelar(context.Background(), ven, pedido, nil)
	if !esProblema(err, 422) || !strings.Contains(err.Error(), "primero devolvé el pago") {
		t.Errorf("cancelar con el pago sin devolver: %v", err)
	}
	// Un reintegro parcial no alcanza.
	e.exec(t, `insert into payment_refunds (payment_id, importe, acumulado) values ($1, 210, 210)`, pago)
	if _, err := e.s.Cancelar(context.Background(), ven, pedido, nil); !esProblema(err, 422) || !strings.Contains(err.Error(), "1.000") {
		t.Errorf("con el reintegro parcial: %v", err)
	}
	e.exec(t, `update payments set estado = 'reintegrado' where id = $1`, pago)
	if _, err := e.s.Cancelar(context.Background(), dep, pedido, nil); !esProblema(err, 403) {
		t.Errorf("el depósito cancela un pedido reintegrado: %v", err)
	}
	if _, err := e.s.Cancelar(context.Background(), ven, pedido, nil); err != nil {
		t.Errorf("con el reintegro completo se cancela: %v", err)
	}
}

// Una transferencia informada que nadie verificó frena la cancelación
// (revisión del carril E): si se aprobaba después, quedaba plata cobrada de
// un pedido cancelado. El depósito no la cancela, y quien maneja la plata
// tiene que resolver el pago primero.
func TestCancelarConTransferenciaEnRevision(t *testing.T) {
	e := armar(t)
	_, ven := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	_, dep := e.staff(t, "deposito@prueba.test", sqlc.StaffRoleDeposito)
	pedido := e.id(t, `insert into orders (numero, contacto_nombre, branch_id, origen, medio_pago, total, estado)
		values ('P-2026-0010', 'Juan', $1, 'tienda', 'transferencia', 1210, 'pendiente') returning id`, e.sucursal)
	pago := e.id(t, `insert into payments (order_id, tipo, proveedor, medio, monto, estado)
		values ($1, 'pedido', 'transferencia', 'transferencia', 1210, 'en_revision') returning id`, pedido)
	if _, err := e.s.Cancelar(context.Background(), dep, pedido, nil); !esProblema(err, 403) {
		t.Errorf("el depósito cancela con la transferencia en revisión: %v", err)
	}
	if _, err := e.s.Cancelar(context.Background(), ven, pedido, nil); !esProblema(err, 422) || !strings.Contains(err.Error(), "en revisión") {
		t.Errorf("cancelar con la transferencia en revisión: %v", err)
	}
	e.exec(t, `update payments set estado = 'rechazado' where id = $1`, pago)
	if _, err := e.s.Cancelar(context.Background(), dep, pedido, nil); err != nil {
		t.Errorf("con la transferencia rechazada se cancela: %v", err)
	}
}

// retira es quien retira en los avances a «entregado» de las pruebas: en un
// retiro el remito pide quién retira y su documento.
var retira = func() entregas.Receptor {
	n, d := "Juan Pérez", "30111222"
	return entregas.Receptor{Nombre: &n, Documento: &d}
}()

// M2S1-098: «Por correo» de un presupuesto que ya salió (por WhatsApp) manda
// solo el correo, una vez, y no cambia el estado. M2S4-066: con el pedido
// cancelado se puede rechazar; con uno vivo, no.
func TestPorCorreoDeUnoEnviadoYRechazarSinPedidoVivo(t *testing.T) {
	e := armar(t)
	_, ses := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	id := e.presupuesto(t, ses, 1)
	ctx := context.Background()
	correos := func() float64 {
		return e.numero(t, `select count(*) from trabajos where tipo = 'presupuesto.correo' and carga->>'quoteId' = $1`, id)
	}
	if _, err := e.s.CambiarEstadoPresupuesto(ctx, ses, id, "enviado"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.CambiarEstadoPresupuesto(ctx, ses, id, "enviado"); err != nil || correos() != 0 {
		t.Fatalf("un segundo «enviado» mandó correo: %v %v", err, correos())
	}
	// El segundo clic no dice que lo mandó (mes 23, admin-atencion-Natención-4).
	for i, quiero := range []string{"Le mandamos el presupuesto por correo.", "El correo con el presupuesto ya salió hace un momento."} {
		r, err := e.s.CambiarEstadoPresupuestoConMotivo(ctx, ses, id, "enviado", MotivoPorCorreo)
		if err != nil || r.Estado != "enviado" || r.Ok != quiero {
			t.Fatalf("por correo %d: %+v %v", i+1, r, err)
		}
	}
	if n := correos(); n != 1 {
		t.Fatalf("dos clics en «Por correo»: %v correos", n)
	}

	pedido := e.id(t, `insert into orders (numero, contacto_nombre, estado, total, quote_id) values ('PED-9001', 'x', 'pendiente', 1, $1) returning id`, id)
	if _, err := e.s.CambiarEstadoPresupuestoConMotivo(ctx, ses, id, "rechazado", "Otro"); err == nil {
		t.Fatal("se rechazó con un pedido vivo")
	}
	e.exec(t, `update orders set estado = 'cancelado' where id = $1`, pedido)
	if _, err := e.s.CambiarEstadoPresupuestoConMotivo(ctx, ses, id, "rechazado", "Ya no lo necesita"); err != nil {
		t.Fatalf("con el pedido cancelado no se rechaza: %v", err)
	}
	p, err := e.s.Presupuesto(ctx, id)
	if err != nil || len(p.PedidosCancelados) != 1 || p.PedidosCancelados[0].Numero != "PED-9001" {
		t.Fatalf("pedidos cancelados: %+v %v", p, err)
	}
}

// M2S1-089: el presupuesto dice cuánto hay de cada renglón en cada
// sucursal, y al pasarlo a pedido se elige de dónde sale.
func TestPasarAPedidoDesdeOtraSucursal(t *testing.T) {
	e := armar(t)
	_, ses := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	ctx := context.Background()
	aserradero := e.id(t, `insert into branches (slug, name, sort_order) values ('aserradero', 'Aserradero', 2) returning id`)
	e.exec(t, `update inventory set qty = 0 where variant_id = $1 and branch_id = $2`, e.placa, e.sucursal)
	e.exec(t, `insert into inventory (variant_id, branch_id, qty) values ($1, $2, 30)`, e.placa, aserradero)
	id := e.presupuesto(t, ses, 20)
	p, err := e.s.Presupuesto(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	var central, otro float64 = -1, -1
	for _, d := range p.Items[0].Disponible {
		switch d.Sucursal {
		case "casa-central":
			central = d.Disponible
		case "aserradero":
			otro = d.Disponible
		}
	}
	if central != 0 || otro != 30 || len(p.Items[1].Disponible) != 0 {
		t.Fatalf("disponible: %+v", p.Items)
	}
	r, err := e.s.ConvertirConEntrega(ctx, ses, id, Entrega{Sucursal: "aserradero"})
	if err != nil {
		t.Fatal(err)
	}
	if got := e.numero(t, `select count(*) from orders where id = $1 and branch_id = $2`, r.ID, aserradero); got != 1 {
		t.Fatal("el pedido no salió del aserradero")
	}
	if got := e.numero(t, `select reservado::float8 from inventory where variant_id = $1 and branch_id = $2`, e.placa, aserradero); got != 20 {
		t.Fatalf("reservado en el aserradero: %v", got)
	}
}
