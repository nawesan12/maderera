package compras

import (
	"context"
	"testing"
	"time"

	"mjbj/internal/fiscal"
)

// El libro IVA compras de diciembre trae exactamente diciembre, pida a la
// hora que pida (recorrido del contador, 1/1/2027): la del 1/12 entra, la del
// 31/12 entra y la del 1/1 no. Se pide a las 00:30 del 1/1 en hora argentina
// (03:30 UTC) y a las 22 del 31/12 (ya 1/1 en UTC). Las facturas de compra
// guardan el día a medianoche UTC; Next arma el mismo rango con
// leerPeriodoMensual (tests/csv-excel.test.ts).
func TestElLibroDeDiciembreTraeDiciembre(t *testing.T) {
	e := armar(t)
	factura := func(numero int, dia string) {
		e.exec(t, `insert into purchase_invoices (supplier_id, tipo, punto_venta, numero, neto, iva21, iva105, iva27, percepciones, total, fecha_emision, fecha_vencimiento)
			values ($1, 'factura_a', 4, $2, 1000, 210, 0, 0, 0, 1210, $3::date, $3::date)`, e.proveedor, numero, dia)
	}
	factura(1, "2026-11-30")
	factura(2, "2026-12-01")
	factura(3, "2026-12-31")
	factura(4, "2027-01-01")
	s := Nuevo(e.pool, silencio)
	for _, ahora := range []time.Time{
		time.Date(2027, 1, 1, 0, 30, 0, 0, fiscal.Argentina),
		time.Date(2026, 12, 31, 22, 0, 0, 0, fiscal.Argentina),
	} {
		p := LeerPeriodoMensual("2026-12", ahora)
		filas, tot, err := s.LibroIvaCompras(context.Background(), p.Desde, p.Hasta)
		if err != nil {
			t.Fatal(err)
		}
		if len(filas) != 2 || filas[0].Numero != 2 || filas[1].Numero != 3 || tot.Iva21 != 420 {
			t.Errorf("a las %s, diciembre trae %d facturas (%+v)", ahora, len(filas), filas)
		}
		if p := LeerPeriodoMensual("", ahora); ahora.Day() == 1 && p.Clave != "2027-01" {
			t.Errorf("a las 00:30 del 1/1 el mes de hoy es %s", p.Clave)
		}
	}
}
