package reportes

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// contadorDeConsultas cuenta las consultas que pasan por un pool.
type contadorDeConsultas struct{ n atomic.Int64 }

func (c *contadorDeConsultas) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.n.Add(1)
	return ctx
}
func (c *contadorDeConsultas) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// Doce meses cerrados y el cierre del decimotercero (revisión del
// 29/12/2026, punto 5): revisarCerrados corría unas tres veces por pedido de
// pendientes, la página pide pendientes y asientos a la vez (dos recálculos
// completos con la revisión fría), y la huella se invalidaba con cualquier
// cambio de site_settings. Mide tiempo y consultas en frío, en caliente, los
// dos pedidos a la vez y después de tocar un ajuste que no mueve asientos.
func TestLaRevisionDeLoCerradoSeHaceUnaVez(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	e.staff(t, "admin@prueba.test", "admin")
	admin := e.id(t, `select id from "user" where email = 'admin@prueba.test'`)
	cliente := e.id(t, `insert into customers (nombre) values ('Obra Norte') returning id`)

	// 2025-10 a 2026-09: un recibo y una factura por mes; octubre de 2026 es
	// el mes abierto (ahoraDePrueba es el 15/10/2026).
	primero := time.Date(2025, 10, 1, 0, 0, 0, 0, time.UTC)
	var meses []string
	for i := 0; i < 12; i++ {
		m := primero.AddDate(0, i, 0)
		meses = append(meses, m.Format("2006-01"))
		dia := time.Date(m.Year(), m.Month(), 10, 11, 0, 0, 0, Argentina)
		e.facturaConCae(t, &cliente, 100+i, 12100, dia.Format(time.RFC3339), nil)
		e.exec(t, `insert into account_movements (customer_id, tipo, monto, referencia, created_at) values ($1, 'compra', 12100, $2, $3)`,
			cliente, fmt.Sprintf("F-%d", 100+i), dia)
		e.recibir(t, &cliente, fmt.Sprintf("REC-%04d", i+1), dia.Add(24*time.Hour).Format(time.RFC3339), [2]any{"transferencia", 12100.0})
	}
	for _, m := range meses {
		if _, err := e.s.CerrarElMes(ctx, m, true, admin, "Marta"); err != nil {
			t.Fatal(m, err)
		}
	}

	// El mismo servicio, con un pool que cuenta las consultas.
	cfg := e.pool.Config()
	cuenta := &contadorDeConsultas{}
	cfg.ConnConfig.Tracer = cuenta
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	s := Nuevo(pool, silencio)
	s.ahora = e.s.ahora
	// Cuántas veces se hace la revisión de verdad y cuántos meses arma.
	var revisiones, armados atomic.Int64
	s.alRevisar = func(n int) {
		revisiones.Add(1)
		armados.Add(int64(n))
	}
	octubre := PeriodoDelCierre("2026-10", ahoraDePrueba)

	enfriar := func() {
		t.Helper()
		e.exec(t, `delete from revision_de_cerrados`)
		e.exec(t, `delete from saldos_de_apertura`)
	}
	pendientes := func(c context.Context) error {
		_, err := s.PendientesDelCierre(c, octubre.Desde, octubre.Hasta)
		return err
	}
	asientos := func(c context.Context) error {
		_, err := s.AsientosDelPeriodo(c, octubre.Desde, octubre.Hasta)
		return err
	}
	type medida struct {
		tiempo                         time.Duration
		consultas, revisiones, armados int64
	}
	medir := func(nombre string, fs ...func(context.Context) error) medida {
		t.Helper()
		cuenta.n.Store(0)
		revisiones.Store(0)
		armados.Store(0)
		empieza := time.Now()
		var wg sync.WaitGroup
		errs := make([]error, len(fs))
		for i, f := range fs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				errs[i] = f(ctx)
			}()
		}
		wg.Wait()
		m := medida{time.Since(empieza), cuenta.n.Load(), revisiones.Load(), armados.Load()}
		for _, err := range errs {
			if err != nil {
				t.Fatal(nombre, err)
			}
		}
		t.Logf("%-44s %8s %6d consultas, %d revisiones, %2d meses armados", nombre, m.tiempo.Round(time.Millisecond), m.consultas, m.revisiones, m.armados)
		return m
	}

	enfriar()
	// Una sola revisión por pedido (antes, tres: el ajuste de los asientos,
	// el de lo acumulado y el aviso), con los doce meses armados.
	if m := medir("pendientes, en frío", pendientes); m.revisiones != 1 || m.armados != 12 {
		t.Errorf("en frío, una revisión que arma los doce meses: %+v", m)
	}
	if m := medir("pendientes, en caliente", pendientes); m.revisiones != 1 || m.armados != 0 {
		t.Errorf("en caliente, una revisión que no arma nada: %+v", m)
	}
	enfriar()
	// Los dos pedidos de la página a la vez arman cada mes una sola vez
	// (antes, dos recálculos completos).
	if m := medir("pendientes y asientos a la vez, en frío", pendientes, asientos); m.armados != 12 {
		t.Errorf("a la vez, cada mes se arma una vez: %+v", m)
	}
	medir("pendientes y asientos a la vez, en caliente", pendientes, asientos)
	// Un ajuste que no mueve asientos no invalida la revisión; uno que sí,
	// la invalida.
	e.exec(t, `insert into site_settings (clave, valor) values ('tienda_activa', 'no')
		on conflict (clave) do update set valor = case when site_settings.valor = 'no' then 'si' else 'no' end`)
	if m := medir("pendientes, tocada la tienda", pendientes); m.armados != 0 {
		t.Errorf("la tienda no mueve asientos: la revisión sigue valiendo: %+v", m)
	}
	e.exec(t, `insert into site_settings (clave, valor) values ('deposito_de_efectivo', 'lo_que_hay')
		on conflict (clave) do update set valor = 'lo_que_hay'`)
	if m := medir("pendientes, tocada la regla de los depósitos", pendientes); m.armados != 12 {
		t.Errorf("la regla de los depósitos mueve asientos: se arma de nuevo: %+v", m)
	}
}
