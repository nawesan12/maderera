package cortes

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"mjbj/internal/auth"
	"mjbj/internal/pedidos"
	"mjbj/internal/sqlc"
)

// **El corte de un pedido que se cancela a la vez** (revisión del 28/12). El
// alta no tomaba el pedido: la clave foránea del corte pide FOR KEY SHARE,
// que no espera al FOR NO KEY UPDATE de Cancelar, y el corte quedaba en la
// cola de la máquina con el pedido cancelado. Ahora lo toma: gana uno, y si
// gana la cancelación el alta dice por qué no.
func TestElCorteDeUnPedidoQueSeCancela(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	ven := e.staff(t, "vendedor@prueba.test", "vendedor")
	admin := sqlc.StaffRoleAdmin
	ses := &auth.Sesion{UserID: e.txt(t, `select id from "user" where email = 'vendedor@prueba.test'`), Rol: sqlc.UserRoleStaff, RolStaff: &admin}
	ped := pedidos.Nuevo(e.pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	placa := map[string]any{"variante": e.melamina, "descripcion": "Melamina Blanca", "unidad": "placa", "cantidad": 1, "precio": 84500}
	// Un pedido del teléfono: la venta del mostrador se anula desde el
	// mostrador, no se cancela.
	nuevoPedido := func(numero string) string {
		id := e.pedido(t, numero, placa)
		if _, err := e.pool.Exec(ctx, `update orders set origen = 'telefono' where id = $1`, id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	cortesVivos := func(pedido string) int {
		var n int
		if err := e.pool.QueryRow(ctx, `select count(*) from cutting_orders where order_id = $1 and estado <> 'cancelado'`, pedido).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// En orden: el pedido ya cancelado no recibe cortes.
	pedido := nuevoPedido("PED-4000")
	if _, err := ped.Cancelar(ctx, ses, pedido, nil); err != nil {
		t.Fatal(err)
	}
	if code, b := pedir(t, ven, "POST", e.srv.URL+"/api/v1/admin/cortes", melamina(e, "orderId", pedido)); code != 422 ||
		!strings.Contains(b, "El pedido PED-4000 está cancelado") {
		t.Errorf("al pedido cancelado: %d %s", code, b)
	}

	// La cancelación tomada y sin terminar: el alta espera y la ve.
	pedido = nuevoPedido("PED-4001")
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Si algo falla antes del Commit, la conexión vuelve igual: sin esto,
	// la limpieza de la base esperaba para siempre.
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `select 1 from orders where id = $1 for no key update`, pedido); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `update orders set estado = 'cancelado' where id = $1`, pedido); err != nil {
		t.Fatal(err)
	}
	listo := make(chan struct{})
	var code int
	var cuerpo string
	go func() {
		defer close(listo)
		code, cuerpo = pedir(t, ven, "POST", e.srv.URL+"/api/v1/admin/cortes", melamina(e, "orderId", pedido))
	}()
	// Esperar a que el alta esté trabada en el pedido.
	for intento := 0; ; intento++ {
		if intento > 2000 {
			t.Fatal("el alta no llegó a esperar al pedido")
		}
		var esperando bool
		if err := e.pool.QueryRow(ctx, `select exists (select 1 from pg_stat_activity
			where wait_event_type = 'Lock' and query ilike '%FROM orders WHERE id = $1 FOR NO KEY UPDATE%')`).Scan(&esperando); err != nil {
			t.Fatal(err)
		}
		if esperando {
			break
		}
		select {
		case <-listo:
			t.Fatalf("el alta no esperó a la cancelación: %d %s", code, cuerpo)
		case <-time.After(5 * time.Millisecond):
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	<-listo
	if code != 422 || !strings.Contains(cuerpo, "está cancelado") || cortesVivos(pedido) != 0 {
		t.Errorf("con la cancelación a la vez: %d %s, %d cortes", code, cuerpo, cortesVivos(pedido))
	}

	// Las dos de verdad, a la vez: gana una y la otra termina bien. Si gana
	// el alta, la cancelación encuentra el corte en la cola y lo anula con
	// el pedido; si gana la cancelación, el alta dice por qué no. Nunca un
	// corte vivo de un pedido cancelado, un error ni un bloqueo mutuo.
	for i := range 10 {
		numero := fmt.Sprintf("PED-41%02d", i)
		pedido := nuevoPedido(numero)
		var wg sync.WaitGroup
		empezar := make(chan struct{})
		var codigo int
		var respuesta string
		var errCancelar error
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-empezar
			codigo, respuesta = pedir(t, ven, "POST", e.srv.URL+"/api/v1/admin/cortes", melamina(e, "orderId", pedido))
		}()
		go func() {
			defer wg.Done()
			<-empezar
			_, errCancelar = ped.Cancelar(ctx, ses, pedido, nil)
		}()
		close(empezar)
		wg.Wait()
		if errCancelar != nil {
			t.Errorf("%s: cancelar: %v", numero, errCancelar)
		}
		switch {
		case codigo == 200 && cortesVivos(pedido) == 0:
		case codigo == 422 && strings.Contains(respuesta, "está cancelado") && cortesVivos(pedido) == 0:
		default:
			t.Errorf("%s: alta %d %s, %d cortes", numero, codigo, respuesta, cortesVivos(pedido))
		}
	}
}

// **Cancelar un pedido con su corte en la cola** (el caso que quedó abierto
// el 28/12). Cancelar no miraba los cortes: el taller seguía con la placa de
// un pedido cancelado. Ahora el corte en la cola se anula con el pedido (y
// la pantalla del taller lo ve en vivo), y el que ya está en la máquina, o
// terminado, frena la cancelación con qué hacer. A la vez con el taller que
// lo empieza, gana uno: o se anula con el pedido, o el pedido sigue.
func TestCancelarUnPedidoConSuCorte(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	ven := e.staff(t, "vendedor@prueba.test", "vendedor")
	admin := sqlc.StaffRoleAdmin
	ses := &auth.Sesion{UserID: e.txt(t, `select id from "user" where email = 'vendedor@prueba.test'`), Rol: sqlc.UserRoleStaff, RolStaff: &admin}
	ped := pedidos.Nuevo(e.pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	taller := Nuevo(e.pool, silencio)
	placa := map[string]any{"variante": e.melamina, "descripcion": "Melamina Blanca", "unidad": "placa", "cantidad": 1, "precio": 84500}
	conCorte := func(numero string) (string, string, string) {
		t.Helper()
		pedido := e.pedido(t, numero, placa)
		if _, err := e.pool.Exec(ctx, `update orders set origen = 'telefono' where id = $1`, pedido); err != nil {
			t.Fatal(err)
		}
		if code, b := pedir(t, ven, "POST", e.srv.URL+"/api/v1/admin/cortes", melamina(e, "orderId", pedido)); code != 200 {
			t.Fatalf("%s: el alta del corte: %d %s", numero, code, b)
		}
		var corte, nro string
		if err := e.pool.QueryRow(ctx, `select id::text, numero from cutting_orders where order_id = $1`, pedido).Scan(&corte, &nro); err != nil {
			t.Fatal(err)
		}
		return pedido, corte, nro
	}
	estado := func(sql, id string) string { return e.txt(t, sql, id) }
	const delCorte = `select estado::text from cutting_orders where id = $1`
	const delPedido = `select estado::text from orders where id = $1`

	// En la cola: se anula con el pedido, con el motivo, y el aviso lo dice.
	pedido, corte, nro := conCorte("PED-4200")
	r, err := ped.Cancelar(ctx, ses, pedido, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.Ok, "PED-4200 cancelado.") || !strings.Contains(r.Ok, "Se anuló el corte "+nro+", que estaba en la cola del taller.") {
		t.Errorf("el aviso: %q", r.Ok)
	}
	if got := e.txt(t, `select estado::text || ' · ' || coalesce(motivo_anulado, '') from cutting_orders where id = $1`, corte); got != "cancelado · Se canceló el pedido PED-4200" {
		t.Errorf("el corte: %s", got)
	}

	// En la máquina: la cancelación frena con qué hacer, y nada cambia.
	pedido, corte, nro = conCorte("PED-4201")
	if _, err := taller.Avanzar(ctx, ses, corte, "en-cola", false); err != nil {
		t.Fatal(err)
	}
	if _, err := ped.Cancelar(ctx, ses, pedido, nil); err == nil ||
		!strings.Contains(fmt.Sprint(err), "El corte "+nro+" ya está en la máquina: terminalo o anulalo primero.") {
		t.Errorf("en la máquina: %v", err)
	}
	if estado(delPedido, pedido) == "cancelado" || estado(delCorte, corte) != "en-proceso" {
		t.Errorf("en la máquina: pedido %s, corte %s", estado(delPedido, pedido), estado(delCorte, corte))
	}
	// Terminado, tampoco.
	if _, err := taller.Avanzar(ctx, ses, corte, "en-proceso", false); err != nil {
		t.Fatal(err)
	}
	if _, err := ped.Cancelar(ctx, ses, pedido, nil); err == nil || !strings.Contains(fmt.Sprint(err), "ya está terminado") {
		t.Errorf("terminado: %v", err)
	}

	// A la vez con el taller que lo empieza: gana uno y el otro lo ve.
	for i := range 10 {
		numero := fmt.Sprintf("PED-43%02d", i)
		pedido, corte, _ := conCorte(numero)
		var wg sync.WaitGroup
		empezar := make(chan struct{})
		var errCancelar, errTaller error
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-empezar
			_, errCancelar = ped.Cancelar(ctx, ses, pedido, nil)
		}()
		go func() {
			defer wg.Done()
			<-empezar
			_, errTaller = taller.Avanzar(ctx, ses, corte, "en-cola", false)
		}()
		close(empezar)
		wg.Wait()
		p, c := estado(delPedido, pedido), estado(delCorte, corte)
		switch {
		case errCancelar == nil && p == "cancelado" && c == "cancelado" && errTaller != nil && strings.Contains(fmt.Sprint(errTaller), "ya estaba cancelado"):
		case errTaller == nil && c == "en-proceso" && p != "cancelado" && strings.Contains(fmt.Sprint(errCancelar), "ya está en la máquina"):
		default:
			t.Errorf("%s: pedido %s, corte %s; cancelar: %v, taller: %v", numero, p, c, errCancelar, errTaller)
		}
	}
}
