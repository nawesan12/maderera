package reportes

import (
	"context"
	"time"

	"mjbj/internal/catalogo"
	"mjbj/internal/jsmath"
)

// Las series para gráficos que pide el conector de Claude (internal/conector,
// 29/12/2026): lo mismo que Reportes, cortado por día, semana o mes, y el
// stock valorizado. Salen de los mismos hechos de venta (hechosDeVenta) y con
// los mismos filtros (condiciones): al contador, solo lo facturado entero.

// PuntoDeVentas es un tramo de la serie.
type PuntoDeVentas struct {
	// Desde es el primer día del tramo (AAAA-MM-DD, hora argentina).
	Desde       string  `json:"desde"`
	Total       float64 `json:"total"`
	Operaciones float64 `json:"operaciones"`
}

// Pasos son los tramos posibles de una serie.
var Pasos = []string{"dia", "semana", "mes"}

// SerieDeVentas es lo vendido en el período, tramo a tramo (los tramos sin
// ventas en cero si el período tiene principio).
func (s *Servicio) SerieDeVentas(ctx context.Context, p Periodo, f Filtros, paso string) ([]PuntoDeVentas, error) {
	unidad := map[string]string{"dia": "day", "semana": "week", "mes": "month"}[paso]
	if unidad == "" {
		unidad, paso = "day", "dia"
	}
	where, args := condiciones(p, f)
	rs, err := s.lectura.Query(ctx, `
		SELECT to_char(date_trunc('`+unidad+`', o.fecha AT TIME ZONE 'America/Argentina/Buenos_Aires'), 'YYYY-MM-DD'),
		       sum(o.monto), sum(o.operaciones)
		FROM `+hechosDeVenta+` o WHERE `+where+` GROUP BY 1 ORDER BY 1`, args...)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	hay := map[string]PuntoDeVentas{}
	var orden []string
	for rs.Next() {
		var d string
		var total, ops jsmath.Num
		if err := rs.Scan(&d, &total, &ops); err != nil {
			return nil, err
		}
		hay[d] = PuntoDeVentas{Desde: d, Total: jsmath.Redondear2(total.F()), Operaciones: ops.F()}
		orden = append(orden, d)
	}
	if err := rs.Err(); err != nil {
		return nil, err
	}
	if p.Desde == nil {
		out := make([]PuntoDeVentas, len(orden))
		for i, d := range orden {
			out[i] = hay[d]
		}
		return out, nil
	}
	fin := s.ahora()
	if p.Hasta != nil && p.Hasta.Before(fin) {
		fin = p.Hasta.Add(-time.Nanosecond)
	}
	out := []PuntoDeVentas{}
	for t := inicioDelTramo(p.Desde.In(Argentina), paso); !t.After(fin.In(Argentina)); t = siguienteTramo(t, paso) {
		d := t.Format("2006-01-02")
		if v, ok := hay[d]; ok {
			out = append(out, v)
		} else {
			out = append(out, PuntoDeVentas{Desde: d})
		}
		if len(out) > 800 {
			break
		}
	}
	return out, nil
}

func inicioDelTramo(t time.Time, paso string) time.Time {
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, Argentina)
	switch paso {
	case "semana":
		// date_trunc('week') empieza el lunes.
		return d.AddDate(0, 0, -((int(d.Weekday()) + 6) % 7))
	case "mes":
		return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, Argentina)
	}
	return d
}

func siguienteTramo(t time.Time, paso string) time.Time {
	switch paso {
	case "semana":
		return t.AddDate(0, 0, 7)
	case "mes":
		return t.AddDate(0, 1, 0)
	}
	return t.AddDate(0, 0, 1)
}

// FilaDeStockValorizado es un grupo del stock valorizado al costo.
type FilaDeStockValorizado struct {
	Clave    string  `json:"clave"`
	Etiqueta string  `json:"etiqueta"`
	Medidas  int     `json:"medidas"`
	Unidades float64 `json:"unidades"`
	// Valor es el stock al costo de reposición sin IVA (el promedio, o el
	// último de la lista del proveedor: catalogo.CostoDeAjuste, el mismo que
	// valoriza las existencias del cierre). Lo que no tiene costo no suma y
	// se cuenta en SinCosto.
	Valor    float64 `json:"valor"`
	SinCosto int     `json:"sinCosto"`
}

// StockValorizado es el stock de hoy (lo físico positivo) al costo, por
// sucursal o por categoría.
func (s *Servicio) StockValorizado(ctx context.Context, por string) ([]FilaDeStockValorizado, error) {
	grupo := `coalesce(b.id::text, '-'), coalesce(b.name, 'Sin sucursal')`
	if por == "categoria" {
		grupo = `coalesce(c.id::text, 'sin-categoria'), coalesce(c.name, 'Sin categoría')`
	}
	rs, err := s.lectura.Query(ctx, `
		SELECT `+grupo+`, count(DISTINCT x.variant_id)::int, sum(x.qty)::float8,
		       coalesce(sum(x.qty * x.costo) FILTER (WHERE x.costo > 0), 0)::float8,
		       count(DISTINCT x.variant_id) FILTER (WHERE coalesce(x.costo, 0) <= 0)::int
		FROM (SELECT i.variant_id, i.branch_id, i.qty, `+catalogo.CostoDeAjuste("i.variant_id")+` AS costo
		      FROM inventory i WHERE i.qty > 0) x
		JOIN product_variants v ON v.id = x.variant_id
		JOIN products p ON p.id = v.product_id
		LEFT JOIN categories c ON c.id = p.category_id
		LEFT JOIN branches b ON b.id = x.branch_id
		GROUP BY 1, 2 ORDER BY 5 DESC`)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	out := []FilaDeStockValorizado{}
	for rs.Next() {
		var f FilaDeStockValorizado
		if err := rs.Scan(&f.Clave, &f.Etiqueta, &f.Medidas, &f.Unidades, &f.Valor, &f.SinCosto); err != nil {
			return nil, err
		}
		f.Valor = jsmath.Redondear2(f.Valor)
		out = append(out, f)
	}
	return out, rs.Err()
}

// PeriodoDe es el período de una clave de los reportes (mes si no es
// ninguna) a esta hora.
func (s *Servicio) PeriodoDe(clave string) Periodo {
	return ResolverPeriodo(LeerPeriodo(clave), s.ahora())
}
