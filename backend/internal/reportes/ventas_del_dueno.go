package reportes

import (
	"context"
	"time"
)

// «¿Cuánto vendimos hoy? ¿Y contra el mes pasado?» (casos de la dueña, 8).
//
// El inicio tenía un solo número de ventas, el del mes, y lo comparaba con
// el mes pasado **entero**: el 5 del mes siempre daba −80 %. Acá van hoy, la
// semana y el mes, cada uno contra el mismo lapso anterior cortado en el
// mismo momento (TramoAnterior), y partidos por sucursal y por vendedor.
//
// **Son los números de Reportes, no otros.** Cada tramo es ReporteDeVentas
// con el período «hoy», «semana» o «mes» —los mismos hechos de venta, la
// misma regla de cuándo cuenta una venta, las facturas manuales sumadas como
// en el encabezado de Reportes—, y cada tarjeta lleva a Reportes con ese
// período y ese corte: la cifra de una pantalla es la de la otra.

// VentaPorQuien es una sucursal o un vendedor de un tramo.
type VentaPorQuien struct {
	Clave       string  `json:"clave"`
	Nombre      string  `json:"nombre"`
	Total       float64 `json:"total"`
	Operaciones float64 `json:"operaciones"`
}

// TramoDeVentas es lo vendido en hoy, esta semana o este mes.
type TramoDeVentas struct {
	Tramo string `json:"tramo"`
	// Total es con IVA, como el encabezado de Reportes (con las facturas
	// hechas a mano sin pedido).
	Total       float64 `json:"total"`
	Operaciones float64 `json:"operaciones"`
	// Anterior es el mismo lapso antes, hasta el mismo momento; Variacion,
	// en por ciento con un decimal (nil sin nada vendido antes).
	Anterior      float64         `json:"anterior"`
	AnteriorDesde time.Time       `json:"anteriorDesde"`
	AnteriorHasta time.Time       `json:"anteriorHasta"`
	Variacion     *float64        `json:"variacion"`
	PorSucursal   []VentaPorQuien `json:"porSucursal"`
	PorVendedor   []VentaPorQuien `json:"porVendedor"`
	// AnioPasado es, solo en el mes, el mismo mes del año pasado hasta el
	// mismo día y hora («este diciembre contra el anterior», casos, quinta
	// tanda, 81); VariacionAnual, en por ciento (nil sin ventas entonces).
	AnioPasado      *float64   `json:"anioPasado,omitempty"`
	AnioPasadoDesde *time.Time `json:"anioPasadoDesde,omitempty"`
	VariacionAnual  *float64   `json:"variacionAnual,omitempty"`
}

// VentasDelDueno son los tres tramos, en ese orden.
type VentasDelDueno struct {
	Tramos []TramoDeVentas `json:"tramos"`
}

// totalComoReportes es el total del encabezado de Reportes.
func totalComoReportes(r ReporteDeVentas) float64 {
	return r.Totales.Total + r.Totales.ManualesConIva
}

func porQuien(filas []FilaDeReporte) []VentaPorQuien {
	out := make([]VentaPorQuien, 0, len(filas))
	for _, f := range filas {
		out = append(out, VentaPorQuien{Clave: f.Clave, Nombre: f.Etiqueta, Total: f.Total, Operaciones: f.Cantidad})
	}
	return out
}

// VentasDelDueno arma hoy, la semana y el mes a `ahora`.
func (s *Servicio) VentasDelDueno(ctx context.Context, ahora time.Time) (VentasDelDueno, error) {
	out := VentasDelDueno{Tramos: []TramoDeVentas{}}
	for _, tramo := range []string{"hoy", "semana", "mes"} {
		p := ResolverPeriodo(tramo, ahora)
		desde := InicioDelTramo(tramo, ahora)
		antesDesde, antesHasta := TramoAnterior(tramo, desde, ahora)
		suc, err := s.ReporteDeVentas(ctx, "sucursal", p, Filtros{})
		if err != nil {
			return out, err
		}
		ven, err := s.ReporteDeVentas(ctx, "vendedor", p, Filtros{})
		if err != nil {
			return out, err
		}
		antes, err := s.ReporteDeVentas(ctx, "sucursal", Periodo{Clave: tramo, Desde: &antesDesde, Hasta: &antesHasta}, Filtros{})
		if err != nil {
			return out, err
		}
		t := TramoDeVentas{
			Tramo:         tramo,
			Total:         totalComoReportes(suc),
			Operaciones:   suc.Totales.Cantidad,
			Anterior:      totalComoReportes(antes),
			AnteriorDesde: antesDesde,
			AnteriorHasta: antesHasta,
			PorSucursal:   porQuien(suc.Filas),
			PorVendedor:   porQuien(ven.Filas),
		}
		t.Variacion = Variacion(t.Total, t.Anterior)
		if tramo == "mes" {
			apDesde, apHasta := desde.AddDate(-1, 0, 0), ahora.AddDate(-1, 0, 0)
			ap, err := s.ReporteDeVentas(ctx, "sucursal", Periodo{Clave: tramo, Desde: &apDesde, Hasta: &apHasta}, Filtros{})
			if err != nil {
				return out, err
			}
			total := totalComoReportes(ap)
			t.AnioPasado, t.AnioPasadoDesde = &total, &apDesde
			t.VariacionAnual = Variacion(t.Total, total)
		}
		out.Tramos = append(out.Tramos, t)
	}
	return out, nil
}
