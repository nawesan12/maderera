package pedidos

import (
	"context"
	"testing"
	"time"

	"mjbj/internal/entregas"
	"mjbj/internal/faltantes"
	"mjbj/internal/reservas"
	"mjbj/internal/sqlc"
)

// Los candados del faltante (revisión del 27/12/2026): quien repone tiene el
// stock y escribe en el pedido que esperaba (su historial, su reserva, su
// faltante), mientras otro tiene la fila de ese pedido y espera el mismo
// stock (un remito, otro faltante, una cancelación). Con FOR UPDATE sobre
// orders, la clave foránea de esas escrituras (FOR KEY SHARE) esperaba al
// otro, y el otro al stock: 40P01. Y la cancelación cerraba los faltantes
// antes de pedir el stock: Reponer, con el stock, esperaba esas filas.

// esperarQueEspere espera a que alguna conexión esté esperando un candado
// del stock (pg_advisory_xact_lock).
func (e *entorno) esperarQueEspere(t *testing.T) {
	t.Helper()
	hasta := time.Now().Add(10 * time.Second)
	for time.Now().Before(hasta) {
		var n int
		if err := e.pool.QueryRow(context.Background(), `select count(*) from pg_locks where locktype = 'advisory' and not granted`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("nadie quedó esperando el stock")
}

// reponerMientras: entra mercadería de la placa (con el candado del stock
// tomado) mientras `otro` corre en una goroutine y queda esperando ese
// stock con la fila del pedido tomada. Reponer, en la transacción de la
// entrada, no se tiene que trabar con él. deadlock_timeout corto en la
// entrada: si hubiera un ciclo, la víctima sería ella (y no el otro, que
// reintenta solo).
func (e *entorno) reponerMientras(t *testing.T, otro func() error) {
	t.Helper()
	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SET LOCAL deadlock_timeout = '50ms'`); err != nil {
		t.Fatal(err)
	}
	stock := reservas.Stock{Variante: e.placa, Sucursal: e.sucursal}
	if err := reservas.BloquearEnOrden(ctx, tx, []reservas.Stock{stock}); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE inventory SET qty = qty + 2 WHERE variant_id = $1 AND branch_id = $2`, e.placa, e.sucursal); err != nil {
		t.Fatal(err)
	}
	listo := make(chan error, 1)
	go func() { listo <- otro() }()
	e.esperarQueEspere(t)
	if _, err := faltantes.Reponer(ctx, tx, []reservas.Stock{stock}, nil, "la prueba"); err != nil {
		t.Fatalf("Reponer se trabó con quien tiene el pedido: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-listo:
		if err != nil {
			t.Fatalf("el otro: %v", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("el otro no terminó")
	}
}

// esperando deja un pedido de 3 placas con 2 faltando (físico 1, reservada 1).
func (e *entorno) esperando(t *testing.T) string {
	t.Helper()
	cliente, ses := e.staff(t, "deposito@prueba.test", sqlc.StaffRoleDeposito)
	pedido := e.pedido(t, ses, 3)
	e.exec(t, `update inventory set qty = 3 where variant_id = $1`, e.placa)
	e.exec(t, `update orders set estado = 'preparando' where id = $1`, pedido)
	e.anotarFalta(t, cliente, pedido, 2)
	if f, r := e.fisico(t, e.placa), e.reservado(t, e.placa); f != 1 || r != 1 {
		t.Fatalf("antes: físico %v, reservado %v", f, r)
	}
	return pedido
}

// El depósito anota otro faltante del mismo pedido mientras entra lo que
// esperaba.
func TestReponerNoSeTrabaConOtroFaltante(t *testing.T) {
	e := armar(t)
	pedido := e.esperando(t)
	_, ses := e.staff(t, "deposito2@prueba.test", sqlc.StaffRoleDeposito)
	renglon := e.renglonDeLaPlaca(t, pedido)
	e.reponerMientras(t, func() error {
		_, err := faltantes.Nuevo(e.pool, silencio).Anotar(context.Background(), ses, pedido, faltantes.Pedido{OrderItemID: renglon, Cantidad: 1, Motivo: "rota"})
		return err
	})
	if s := e.texto(t, `select string_agg(estado || ' ' || (cantidad - repuesto)::text, ', ' order by created_at) from pedido_faltantes where order_id = $1`, pedido); s != "repuesto 0.000, abierto 1.000" {
		t.Errorf("faltantes: %s", s)
	}
}

// Sale con un remito lo que hay mientras entra lo que esperaba.
func TestReponerNoSeTrabaConElRemito(t *testing.T) {
	e := armar(t)
	pedido := e.esperando(t)
	_, admin := e.staff(t, "admin@prueba.test", sqlc.StaffRoleAdmin)
	renglon := e.renglonDeLaPlaca(t, pedido)
	nombre, dni := "Juan Pérez", "30111222"
	e.reponerMientras(t, func() error {
		_, err := entregas.Nuevo(e.pool, silencio).CrearEntrega(context.Background(), admin, entregas.FormRemito{OrderID: pedido, Tipo: "retiro",
			ReceptorNombre: &nombre, ReceptorDocumento: &dni, Lineas: []entregas.LineaAEntregar{{OrderItemID: renglon, Cantidad: 1}}})
		return err
	})
	if s := e.estadoDelFaltante(t, pedido); s != "repuesto 0.000" {
		t.Errorf("faltante: %s", s)
	}
	if f, r := e.fisico(t, e.placa), e.reservado(t, e.placa); f != 2 || r != 2 {
		t.Errorf("después: físico %v, reservado %v (quería 2 y 2)", f, r)
	}
}

// Se cancela el pedido mientras entra lo que esperaba: la cancelación toma
// el stock antes de cerrar sus faltantes.
func TestReponerNoSeTrabaConLaCancelacion(t *testing.T) {
	e := armar(t)
	pedido := e.esperando(t)
	_, ven := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	e.reponerMientras(t, func() error {
		_, err := e.s.Cancelar(context.Background(), ven, pedido, nil)
		return err
	})
	if s := e.texto(t, `select estado::text from orders where id = $1`, pedido); s != "cancelado" {
		t.Errorf("pedido: %s", s)
	}
	if f, r := e.fisico(t, e.placa), e.reservado(t, e.placa); f != 3 || r != 0 {
		t.Errorf("después: físico %v, reservado %v (quería 3 y 0)", f, r)
	}
}
