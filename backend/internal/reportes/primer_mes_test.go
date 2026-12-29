package reportes

import (
	"context"
	"testing"
)

// El primer mes del selector del cierre (ResumenDelMes.PrimerMes) salía de
// otra cuenta que el de la cadena de meses cerrados y el aviso de los meses
// abiertos (primerMesConMovimientos), y leía los días como instantes: la
// factura de compra o el gasto del 1 de julio (guardados a las 0 del UTC)
// eran, en hora argentina, del 30 de junio a las 21, y la pantalla ofrecía
// junio como primer mes aunque los movimientos empezaban en julio
// (recorrido del cierre, 29/12/2026). Ahora es el mismo mes que la cadena.
func TestElPrimerMesDelCierreEsElDeLaCadena(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	prov := e.id(t, `insert into suppliers (nombre) values ('Faplac') returning id`)
	e.exec(t, `insert into purchase_invoices (supplier_id, tipo, punto_venta, numero, fecha_emision, neto, iva21, total)
		values ($1, 'factura_a', 1, 1, '2026-07-01T00:00:00Z', 10000, 2100, 12100)`, prov)
	e.exec(t, `insert into expenses (fecha, descripcion, importe, medio, circuito) values ('2026-07-01T00:00:00Z', 'Flete', 200, 'efectivo', 'blanco')`)
	p := PeriodoDelCierre("2026-08", e.s.ahora())
	r, err := e.s.ResumenDelMes(ctx, p.Desde, p.Hasta)
	if err != nil {
		t.Fatal(err)
	}
	cadena, err := e.s.primerMesConMovimientos(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if r.PrimerMes != "2026-07" || cadena != "2026-07" {
		t.Errorf("primer mes: pantalla %q, cadena %q; quería 2026-07 en los dos", r.PrimerMes, cadena)
	}
}
