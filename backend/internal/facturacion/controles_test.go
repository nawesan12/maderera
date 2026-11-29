package facturacion

import (
	"context"
	"strings"
	"testing"
	"time"
)

// Los controles del libro IVA ventas: un comprobante sin CAE, una A con un
// CUIT que no verifica y un salto en la numeración (falta la 3). Con el mes
// limpio, ninguno.
func TestControlesDelLibro(t *testing.T) {
	e := armar(t, false)
	ctx := context.Background()
	factura := func(numero int, cuit, estado string, conCae bool) {
		cae := "NULL"
		if conCae {
			cae = "'76000000000001'"
		}
		e.exec(t, `insert into invoices (tipo, punto_venta, numero, receptor_nombre, receptor_cuit, neto, iva21, iva105, iva27, tributos, total, estado,
			fecha_emision, created_at, cae) values ('factura_a', 3, $1, 'Carpintería Ledesma', nullif($2, ''), 100, 21, 0, 0, 0, 121, $3,
			'2026-10-05T15:00:00Z', '2026-10-05T15:00:00Z', `+cae+`)`, numero, cuit, estado)
	}
	desde := time.Date(2026, 10, 1, 3, 0, 0, 0, time.UTC)
	hasta := time.Date(2026, 11, 1, 2, 59, 59, 0, time.UTC)

	factura(1, "30-58944525-9", "autorizada", true)
	factura(2, "30-58944525-9", "autorizada", true)
	if c, err := e.s.ControlesDelLibro(ctx, desde, hasta); err != nil || len(c) != 0 {
		t.Fatalf("un mes limpio: %+v %v", c, err)
	}

	factura(4, "30-58944525-8", "autorizada", true) // CUIT que no verifica, y falta la 3
	factura(5, "30-58944525-9", "emitida", false)   // esperando el CAE
	c, err := e.s.ControlesDelLibro(ctx, desde, hasta)
	if err != nil {
		t.Fatal(err)
	}
	var claves []string
	for _, x := range c {
		claves = append(claves, x.Clave+": "+x.Casos[0].Texto)
	}
	quiero := []string{
		"sin-cae: Factura A 0003-00000005 · Carpintería Ledesma",
		"cuit: Factura A 0003-00000004 · Carpintería Ledesma",
		"numeracion: Factura A 0003: falta el 3",
	}
	if strings.Join(claves, "\n") != strings.Join(quiero, "\n") {
		t.Fatalf("controles:\n%s", strings.Join(claves, "\n"))
	}
}
