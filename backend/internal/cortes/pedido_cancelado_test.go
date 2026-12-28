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
	// el alta, el corte ya estaba cuando se canceló (Cancelar no mira los
	// cortes: es lo de siempre, no lo de a la vez); si gana la cancelación,
	// el alta dice por qué no. Nunca un error ni un bloqueo mutuo.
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
		case codigo == 200 && cortesVivos(pedido) == 1:
		case codigo == 422 && strings.Contains(respuesta, "está cancelado") && cortesVivos(pedido) == 0:
		default:
			t.Errorf("%s: alta %d %s, %d cortes", numero, codigo, respuesta, cortesVivos(pedido))
		}
	}
}
