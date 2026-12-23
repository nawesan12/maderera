package reportes

import (
	"context"
	"reflect"
	"testing"
	"time"

	"mjbj/internal/reglas"
)

// El paquete del mes lee los hechos de las cuentas una sola vez, hasta ahora,
// y reparte hasta el fin del mes con los de hasta ahí (loteDeEventos): sale
// lo mismo que leyéndolos de nuevo hasta ese instante, campo por campo, con
// señas que se aplican después, un pase del B al facturar, una seña que
// espera el CAE y un recibo anulado en otro mes.
func TestElLoteReparteIgual(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	if err := reglas.Fijar(ctx, e.pool, reglas.CobroAntesDeFacturar, "anticipos"); err != nil {
		t.Fatal(err)
	}
	paz := e.id(t, `insert into customers (nombre) values ('Paz') returning id`)
	pedido := e.pedido(t, "PED-1107", e.central, "entregado", "mostrador", time.Date(2026, 8, 3, 12, 0, 0, 0, Argentina), &paz)
	e.exec(t, `update orders set total = 824440 where id = $1`, pedido)
	e.exec(t, `insert into order_status_history (order_id, estado, created_at) values ($1, 'entregado', '2026-08-03T15:00:00Z')`, pedido)
	e.reciboDe(t, &paz, &pedido, "REC-0037", "2026-08-04T15:00:00Z", [2]any{"transferencia", 824440.0})
	e.facturaConCae(t, &paz, 71, 824440, "2026-09-05T15:00:00Z", &pedido)

	cons := e.id(t, `insert into customers (nombre) values ('Constructora') returning id`)
	e.exec(t, `insert into invoices (tipo, punto_venta, numero, receptor_nombre, neto, iva21, iva105, iva27, tributos, total, estado,
		fecha_emision, created_at, customer_id) values ('factura_a', 15, 9, 'Constructora', 623966.94, 131033.06, 0, 0, 0, 755000, 'emitida',
		'2026-08-05T15:00:00Z', '2026-08-05T15:00:00Z', $1)`, cons)
	e.reciboDe(t, &cons, nil, "REC-0040", "2026-08-06T15:00:00Z", [2]any{"transferencia", 500000.0}, [2]any{"efectivo", 268000.0})
	e.facturaConCae(t, &cons, 72, 120000, "2026-09-10T15:00:00Z", nil)
	anulado, _ := e.reciboDe(t, &cons, nil, "REC-0041", "2026-09-12T15:00:00Z", [2]any{"efectivo", 50000.0})
	e.exec(t, `update receipts set estado = 'anulado', anulado_at = '2026-10-02T15:00:00Z' where id = $1`, anulado)

	l, err := e.s.conLoteDeEventos(ctx, ahoraDePrueba)
	if err != nil {
		t.Fatal(err)
	}
	for _, mes := range []string{"2026-07", "2026-08", "2026-09", "2026-10"} {
		p := PeriodoDelCierre(mes, ahoraDePrueba)
		_, ihasta := instantes(p.Desde, p.Hasta)
		if ihasta.After(ahoraDePrueba) {
			ihasta = ahoraDePrueba
		}
		leido, err := e.s.repartoHasta(ctx, ihasta)
		if err != nil {
			t.Fatal(err)
		}
		delLote, err := e.s.repartoHasta(l, ihasta)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(leido, delLote) {
			t.Fatalf("%s: el reparto del lote no es el leído:\n%+v\n---\n%+v", mes, leido, delLote)
		}
		if mes == "2026-09" && len(leido.Aplicaciones) == 0 && len(leido.Pases) == 0 {
			t.Fatalf("la prueba no tiene ni aplicaciones ni pases: %+v", leido)
		}
	}
}
