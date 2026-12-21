package reportes

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"
)

// Los números para crecer (casos de la dueña, 46, 49 y 50) dicen lo mismo
// que Reportes: lo más vendido es el «Por producto» de los últimos 90 días,
// y cada sucursal suma su fila de «Por sucursal».
func TestNumerosParaCrecer(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	adm := e.staff(t, "admin@prueba.test", "admin")
	ven := e.staff(t, "vendedor@prueba.test", "vendedor")
	cont := e.staff(t, "contador@prueba.test", "contador")
	placa, tirante := e.catalogo(t)
	pq := e.id(t, `select product_id::text from product_variants where id = $1`, placa)
	quieta := e.id(t, `insert into product_variants (product_id, sku, label) values ($1, 'FEN25', '25 mm') returning id`, pq)
	nueva := e.id(t, `insert into product_variants (product_id, sku, label) values ($1, 'FEN30', '30 mm') returning id`, pq)
	e.exec(t, `update product_variants set created_at = '2025-01-01' where id <> $1`, nueva)
	e.exec(t, `update product_variants set created_at = '2026-10-01' where id = $1`, nueva)
	e.exec(t, `insert into inventory (variant_id, branch_id, qty) values ($1, $2, 7), ($3, $4, 12), ($5, $2, 3)`,
		quieta, e.central, tirante, e.aserradero, nueva)
	e.exec(t, `insert into variant_costs (variant_id, cantidad_base, costo_promedio) values ($1, 10, 400), ($2, 10, 100), ($3, 7, 50.5)`,
		placa, tirante, quieta)

	sur := e.id(t, `insert into customers (nombre, rubro, telefono) values ('Carpintería Sur', 'carpintero', '223 455-0000') returning id`)
	activo := e.id(t, `insert into customers (nombre) values ('Siempre Viene') returning id`)
	una := e.id(t, `insert into customers (nombre) values ('Una Vez') returning id`)
	// Lo de los últimos 90 días.
	p1 := e.pedido(t, "P-1", e.central, "entregado", "mostrador", time.Date(2026, 10, 2, 10, 0, 0, 0, Argentina), &activo,
		[4]any{placa, 2.0, 1210.0, 400.0}, [4]any{tirante, 3.0, 300.0, 100.0})
	p2 := e.pedido(t, "P-2", e.aserradero, "entregado", "mostrador", time.Date(2026, 10, 5, 10, 0, 0, 0, Argentina), &activo,
		[4]any{placa, 1.0, 605.0, 400.0})
	e.facturaConCae(t, &activo, 91, 605, "2026-10-05T14:00:00Z", &p2)
	e.pedido(t, "P-3", e.central, "entregado", "mostrador", time.Date(2026, 9, 1, 10, 0, 0, 0, Argentina), &activo,
		[4]any{tirante, 1.0, 100.0, 100.0})
	// La quieta se vendió en mayo y nunca más.
	e.pedido(t, "Q-1", e.central, "entregado", "mostrador", time.Date(2026, 5, 3, 10, 0, 0, 0, Argentina), &una,
		[4]any{quieta, 1.0, 90.0, 50.5})
	// Carpintería Sur compraba todos los meses y dejó en junio.
	for i, mes := range []time.Month{3, 4, 5, 6} {
		e.pedido(t, "S-"+string(rune('1'+i)), e.central, "entregado", "mostrador", time.Date(2026, mes, 10, 10, 0, 0, 0, Argentina), &sur,
			[4]any{tirante, 10.0, 1000.0, 100.0})
	}
	_ = p1

	// Lo más vendido = Reportes «Por producto», «Últimos 90 días».
	tramo := ResolverPeriodo("trimestre", ahoraDePrueba)
	rep, err := e.s.ReporteDeVentas(ctx, "producto", tramo, Filtros{})
	if err != nil {
		t.Fatal(err)
	}
	mov, err := e.s.ProductosQueSeMueven(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(mov.MasVendidos) != len(rep.Filas) || len(rep.Filas) != 2 {
		t.Fatalf("lo más vendido: %+v, Reportes: %+v", mov.MasVendidos, rep.Filas)
	}
	for i, f := range rep.Filas {
		m := mov.MasVendidos[i]
		if m.VariantID != f.Clave || m.Total != f.Total || m.Unidades != f.Cantidad || m.ProductID == nil || *m.ProductID != pq && f.Clave == placa {
			t.Errorf("fila %d: %+v contra Reportes %+v", i, m, f)
		}
	}
	if mov.MasVendidos[0].VariantID != placa || mov.MasVendidos[0].Total != 1815 {
		t.Errorf("la primera tenía que ser la placa por $ 1.815: %+v", mov.MasVendidos[0])
	}
	// Lo quieto: la de 25 mm (7 × $ 50,50); la nueva no tuvo tiempo.
	if mov.CantidadQuietos != 1 || mov.Quietos[0].VariantID != quieta || mov.Quietos[0].Valor != 353.5 || mov.ValorQuieto != 353.5 ||
		mov.Quietos[0].UltimaVenta == nil || mov.Quietos[0].ProductID != pq {
		t.Fatalf("quietos: %+v", mov)
	}
	// En el aserradero el tirante no se vendió nunca: está quieto ahí.
	ase, err := e.s.ProductosQueSeMueven(ctx, e.aserradero)
	if err != nil {
		t.Fatal(err)
	}
	if len(ase.MasVendidos) != 1 || ase.MasVendidos[0].Total != 605 || ase.CantidadQuietos != 1 || ase.Quietos[0].VariantID != tirante ||
		ase.Quietos[0].Stock != 12 || ase.Quietos[0].Valor != 1200 || ase.Quietos[0].UltimaVenta != nil {
		t.Fatalf("aserradero: %+v", ase)
	}

	// Los que dejaron de comprar: Carpintería Sur, cuatro compras de $ 1.000
	// entre marzo y junio (cuatro meses): $ 1.000 por mes.
	dor, err := e.s.ClientesDormidos(ctx, 90)
	if err != nil {
		t.Fatal(err)
	}
	if len(dor) != 1 || dor[0].ID != sur || dor[0].Compras != 4 || dor[0].PorMes != 1000 || dor[0].UltimoTotal != 1000 ||
		dor[0].Telefono == nil || dor[0].DiasSinComprar < 120 {
		t.Fatalf("dormidos: %+v", dor)
	}
	if dor2, _ := e.s.ClientesDormidos(ctx, 180); len(dor2) != 0 {
		t.Errorf("a 180 días nadie: %+v", dor2)
	}

	// Lado a lado = «Por sucursal» del mismo período.
	mes := ResolverPeriodo("mes", ahoraDePrueba)
	porSuc, err := e.s.ReporteDeVentas(ctx, "sucursal", mes, Filtros{})
	if err != nil {
		t.Fatal(err)
	}
	comp, err := e.s.CompararSucursales(ctx, mes, Filtros{})
	if err != nil {
		t.Fatal(err)
	}
	if len(comp.Sucursales) != 2 || comp.Sucursales[0].ID != e.central || comp.Sucursales[1].ID != e.aserradero {
		t.Fatalf("sucursales: %+v", comp)
	}
	for _, c := range comp.Sucursales {
		var fila *FilaDeReporte
		for i := range porSuc.Filas {
			if porSuc.Filas[i].Clave == c.ID {
				fila = &porSuc.Filas[i]
			}
		}
		if fila == nil || fila.Total != c.Total || fila.Cantidad != c.Operaciones || fila.NetoVenta != c.NetoVenta {
			t.Errorf("%s: %+v contra Reportes %+v", c.Nombre, c, fila)
		}
		if math.Abs(c.Ticket-c.Total/c.Operaciones) > 0.005 {
			t.Errorf("%s: ticket %v", c.Nombre, c.Ticket)
		}
	}
	if c := comp.Sucursales[0]; c.Total != 1510 || c.Operaciones != 1 || len(c.Fuertes) != 2 || c.Fuertes[0].VariantID != placa ||
		c.Margen == nil || math.Abs(*c.Margen-(1510/1.21-1100)) > 0.01 {
		t.Errorf("casa central: %+v", c)
	}

	// Por HTTP: el contador ve solo lo facturado entero (P-2), el vendedor no entra.
	_, b, _ := pedir(t, cont, e.u+"reportes/sucursales?periodo=mes")
	var cc ComparacionDeSucursales
	_ = json.Unmarshal([]byte(b), &cc)
	if len(cc.Sucursales) != 2 || cc.Sucursales[0].Total != 0 || cc.Sucursales[1].Total != 605 {
		t.Errorf("el contador: %s", b)
	}
	if c, _, _ := pedir(t, cont, e.u+"reportes/productos"); c != 403 {
		t.Errorf("el contador entró a lo quieto: %d", c)
	}
	if c, _, _ := pedir(t, ven, e.u+"reportes/clientes-sin-comprar"); c != 403 {
		t.Errorf("el vendedor entró a los clientes: %d", c)
	}
	if c, b, _ := pedir(t, adm, e.u+"reportes/clientes-sin-comprar?dias=90"); c != 200 || !strings.Contains(b, "Carpintería Sur") {
		t.Errorf("clientes: %d %s", c, b)
	}
	if c, b, _ := pedir(t, adm, e.u+"reportes/productos?sucursal="+e.aserradero); c != 200 || !strings.Contains(b, `"cantidadQuietos":1`) {
		t.Errorf("productos: %d %s", c, b)
	}
	c, csv, _ := pedir(t, adm, e.u+"reportes/sucursales/archivo?periodo=mes&formato=csv")
	if c != 200 || !strings.Contains(csv, `"Ticket promedio";1510,00;605,00`) || !strings.Contains(csv, "Fenólico · 18 mm") {
		t.Errorf("csv: %d %q", c, csv)
	}
	if c, x, _ := pedir(t, adm, e.u+"reportes/sucursales/archivo?periodo=mes&formato=xlsx"); c != 200 || !strings.HasPrefix(x, "PK") {
		t.Errorf("xlsx: %d", c)
	}
}
