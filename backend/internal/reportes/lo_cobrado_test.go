package reportes

import (
	"context"
	"io"
	"log/slog"
	"math"
	"testing"
	"time"

	"mjbj/internal/pruebas"
)

// Lo vendido es lo cobrado (recorrido de reportes, 31/12/2026). El
// presupuesto pasado a pedido guarda los renglones a lista y el 10 % en
// efectivo en el pedido; el mostrador lo reparte en los renglones. Reportes
// sumaba los renglones crudos: el descuento del presupuesto contaba como
// vendido y como margen, y «Vendido sin IVA» no cerraba con la factura (que
// ya lo repartía). Ahora, por producto, por vendedor y en la ganancia, lo
// mismo: lo cobrado sin el envío, sin IVA. Y el pedido así cancelado
// después de vendido resta lo mismo que sumó.
func TestLoVendidoEsLoCobrado(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	pedido := func(numero string, subtotal, descuento, envio, total float64, renglones ...[2]float64) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, `insert into orders (numero, contacto_nombre, subtotal, descuento, costo_envio, total, estado)
			values ($1, 'Juan', $2, $3, $4, $5, 'entregado') returning id`, numero, subtotal, descuento, envio, total).Scan(&id); err != nil {
			t.Fatal(err)
		}
		for _, r := range renglones {
			exec(`insert into order_items (order_id, descripcion, unidad, cantidad, precio_unitario, subtotal, alicuota_iva, costo_unitario)
				values ($1, 'Placa', 'unidad', 1, $2, $2, 21, $3)`, id, r[0], r[1])
		}
		return id
	}
	// Del presupuesto: renglones a lista (1210 + 2420), 10 % afuera, $ 500
	// de envío. Cobrado sin envío: 3267 → 2700 sin IVA.
	pedido("PED-P1", 3630, 363, 500, 3767, [2]float64{1210, 500}, [2]float64{2420, 1000})
	// Del mostrador: el 10 % ya en el renglón (1089 de 1210).
	pedido("PED-M1", 1210, 121, 0, 1089, [2]float64{1089, 500})
	// Del presupuesto, cancelado después de vendido: suma y resta lo mismo.
	c := pedido("PED-P2", 1210, 121, 0, 1089, [2]float64{1210, 500})
	exec(`update orders set estado = 'cancelado', cancelado_at = now() + interval '1 minute' where id = $1`, c)

	s := Nuevo(pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	p := s.PeriodoDe("mes")
	const quiere = 2700.0 + 900.0
	cerca := func(a, b float64) bool { return math.Abs(a-b) < 0.01 }

	for _, corte := range []string{"producto", "vendedor"} {
		r, err := s.ReporteDeVentas(ctx, corte, p, Filtros{})
		if err != nil {
			t.Fatal(err)
		}
		if !cerca(r.Totales.NetoVenta, quiere) {
			t.Errorf("%s: vendido sin IVA %v, quería %v (lo cobrado)", corte, r.Totales.NetoVenta, quiere)
		}
		suma := 0.0
		for _, f := range r.Filas {
			suma += f.NetoVenta
		}
		if !cerca(suma, quiere) {
			t.Errorf("%s: las filas suman %v sin IVA, quería %v", corte, suma, quiere)
		}
		// El margen sale de lo cobrado: 3600 − 2000 de costo.
		if m := r.Totales.MargenDelTotal(); m == nil || !cerca(*m, 1600) {
			t.Errorf("%s: margen %v, quería 1600", corte, m)
		}
	}
	r, err := s.ReporteDeVentas(ctx, "producto", p, Filtros{})
	if err != nil {
		t.Fatal(err)
	}
	// Por producto, con IVA: lo cobrado de los renglones (sin el envío).
	if !cerca(r.Totales.Renglones, 3267+1089) {
		t.Errorf("renglones con IVA: %v", r.Totales.Renglones)
	}

	desde := time.Now().AddDate(0, 0, -1)
	hasta := time.Now().AddDate(0, 0, 1)
	dia := func(t time.Time) time.Time {
		t = t.UTC()
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	}
	g, err := s.ResultadoEntre(ctx, desde, hasta, dia(desde), dia(hasta))
	if err != nil {
		t.Fatal(err)
	}
	if !cerca(g.VentasNetas, quiere) || g.ConDescuento {
		t.Errorf("ganancia: vendido %v, quería %v: %+v", g.VentasNetas, quiere, g)
	}
}
