package reportes

import (
	"encoding/json"
	"testing"
	"time"
)

// Los tramos: hoy desde la medianoche argentina, la semana desde el lunes y
// el anterior cortado en el mismo momento, sin meterse en el tramo de ahora.
func TestTramosYSuAnterior(t *testing.T) {
	art := func(a, m, d, h int) time.Time { return time.Date(a, time.Month(m), d, h, 0, 0, 0, Argentina) }
	casos := []struct {
		tramo                 string
		ahora                 time.Time
		desde, antesD, antesH time.Time
	}{
		// Jueves 15/10 a las 12.
		{"hoy", art(2026, 10, 15, 12), art(2026, 10, 15, 0), art(2026, 10, 8, 0), art(2026, 10, 8, 12)},
		{"semana", art(2026, 10, 15, 12), art(2026, 10, 12, 0), art(2026, 10, 5, 0), art(2026, 10, 8, 12)},
		{"mes", art(2026, 10, 15, 12), art(2026, 10, 1, 0), art(2026, 9, 1, 0), art(2026, 9, 15, 12)},
		// El domingo es el último día de la semana, no el primero.
		{"semana", art(2026, 12, 20, 9), art(2026, 12, 14, 0), art(2026, 12, 7, 0), art(2026, 12, 13, 9)},
		// El 31 de marzo contra febrero entero, sin pasarse a marzo.
		{"mes", art(2027, 3, 31, 18), art(2027, 3, 1, 0), art(2027, 2, 1, 0), art(2027, 3, 1, 0)},
		// Hoy, contra el mismo día de la semana pasada (un miércoles con otro).
		{"hoy", art(2027, 3, 31, 18), art(2027, 3, 31, 0), art(2027, 3, 24, 0), art(2027, 3, 24, 18)},
		// A medianoche UTC todavía es el día anterior en la Argentina.
		{"hoy", time.Date(2026, 10, 16, 1, 0, 0, 0, time.UTC), art(2026, 10, 15, 0), art(2026, 10, 8, 0), art(2026, 10, 8, 22)},
	}
	for _, c := range casos {
		d := InicioDelTramo(c.tramo, c.ahora)
		ad, ah := TramoAnterior(c.tramo, d, c.ahora)
		if !d.Equal(c.desde) || !ad.Equal(c.antesD) || !ah.Equal(c.antesH) {
			t.Errorf("%s %v: %v %v %v, quería %v %v %v", c.tramo, c.ahora, d, ad, ah, c.desde, c.antesD, c.antesH)
		}
		p := ResolverPeriodo(c.tramo, c.ahora)
		if p.Desde == nil || !p.Desde.Equal(d) || p.Hasta != nil {
			t.Errorf("%s: el período de Reportes no es el mismo tramo: %+v", c.tramo, p)
		}
	}
	// El año pasado entero, contra el anterior (casos, quinta tanda, 82).
	ap := ResolverPeriodo("anio-pasado", art(2027, 1, 2, 10))
	if ap.Etiqueta != "El año pasado" || !ap.Desde.Equal(art(2026, 1, 1, 0)) || !ap.Hasta.Equal(art(2027, 1, 1, 0)) ||
		!ap.AnteriorDesde.Equal(art(2025, 1, 1, 0)) || ClaveDelArchivo(ap) != "2026" {
		t.Errorf("el año pasado: %+v", ap)
	}
	if LeerPeriodo("hoy") != "hoy" || LeerPeriodo("semana") != "semana" || LeerPeriodo("ayer") != "mes" {
		t.Error("LeerPeriodo no acepta hoy y semana")
	}
}

// Hoy, la semana y el mes del inicio: contra el mismo lapso anterior hasta
// la misma hora, partidos por sucursal, y con el mismo total que Reportes
// con ese período (casos de la dueña, 8).
func TestVentasDelDueno(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", "admin")
	ven := e.staff(t, "vendedor@prueba.test", "vendedor")
	placa, _ := e.catalogo(t)
	art := func(m, d, h int) time.Time { return time.Date(2026, time.Month(m), d, h, 0, 0, 0, Argentina) }
	venta := func(n, suc string, cuando time.Time, monto float64) {
		e.pedido(t, n, suc, "entregado", "mostrador", cuando, nil, [4]any{placa, 1.0, monto, nil})
	}
	// Hoy es el jueves 15/10 a las 12.
	venta("H-1", e.central, art(10, 15, 10), 1000)
	venta("H-2", e.aserradero, art(10, 15, 11), 500)
	venta("S-1", e.central, art(10, 13, 9), 200)  // martes: esta semana
	venta("M-1", e.central, art(10, 1, 9), 300)   // el 1.º: este mes
	venta("A-1", e.central, art(10, 8, 9), 400)   // el jueves pasado antes de las 12: hoy y la semana pasada
	venta("A-2", e.central, art(10, 9, 9), 4444)  // viernes pasado: fuera
	venta("A-3", e.central, art(9, 15, 9), 750)   // el mes pasado antes de las 12
	venta("A-4", e.central, art(9, 15, 14), 9999) // el 15/9 a la tarde: fuera
	venta("A-5", e.central, art(9, 10, 9), 100)
	// Octubre del año pasado: hasta el 15 a las 12 entra; después, no
	// (casos, quinta tanda, 81).
	venta("Y-1", e.central, time.Date(2025, 10, 3, 9, 0, 0, 0, Argentina), 3422)
	venta("Y-2", e.central, time.Date(2025, 10, 20, 9, 0, 0, 0, Argentina), 8888)

	if c, _, _ := pedir(t, ven, e.u+"inicio/ventas"); c != 403 {
		t.Fatalf("el vendedor ve las ventas del inicio: %d", c)
	}
	_, b, _ := pedir(t, adm, e.u+"inicio/ventas")
	var v VentasDelDueno
	if err := json.Unmarshal([]byte(b), &v); err != nil || len(v.Tramos) != 3 {
		t.Fatalf("%v %s", err, b)
	}
	quiero := []struct {
		tramo           string
		total, anterior float64
		variacion       float64
	}{{"hoy", 1500, 400, 275}, {"semana", 1700, 400, 325}, {"mes", 6844, 850, 705.2}}
	for i, q := range quiero {
		g := v.Tramos[i]
		if g.Tramo != q.tramo || g.Total != q.total || g.Anterior != q.anterior || g.Variacion == nil || *g.Variacion != q.variacion {
			t.Errorf("%s: %+v (variación %v)", q.tramo, g, g.Variacion)
		}
		// El mismo número que Reportes con ese período.
		_, rb, _ := pedir(t, adm, e.u+"reportes/ventas?corte=sucursal&periodo="+q.tramo)
		var r ReporteDeVentas
		_ = json.Unmarshal([]byte(rb), &r)
		if r.Totales.Total+r.Totales.ManualesConIva != g.Total {
			t.Errorf("%s: el inicio dice %v y Reportes %v", q.tramo, g.Total, r.Totales.Total)
		}
	}
	mes := v.Tramos[2]
	if mes.AnioPasado == nil || *mes.AnioPasado != 3422 || mes.VariacionAnual == nil || *mes.VariacionAnual != 100 ||
		mes.AnioPasadoDesde == nil || !mes.AnioPasadoDesde.Equal(time.Date(2025, 10, 1, 0, 0, 0, 0, Argentina)) {
		t.Errorf("el mes contra el del año pasado: %+v %v", mes.AnioPasado, mes.VariacionAnual)
	}
	if v.Tramos[0].AnioPasado != nil {
		t.Error("hoy no lleva el año pasado")
	}
	hoy := v.Tramos[0]
	if len(hoy.PorSucursal) != 2 || hoy.PorSucursal[0].Nombre != "Casa Central" || hoy.PorSucursal[0].Total != 1000 ||
		hoy.PorSucursal[1].Total != 500 || len(hoy.PorVendedor) == 0 {
		t.Errorf("hoy por sucursal y vendedor: %+v / %+v", hoy.PorSucursal, hoy.PorVendedor)
	}
}
