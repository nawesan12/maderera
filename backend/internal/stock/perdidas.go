package stock

import (
	"context"
	"strings"
	"time"

	"mjbj/internal/jsmath"
)

// «¿Cuánto perdimos este año en roturas y robos?» (casos, quinta tanda, 95 y
// 96). Cada baja a mano ya quedaba en el libro de movimientos con su motivo
// en la nota («Rotura desde Stock (5 → 3)») y el costo congelado del día
// (CostoDeAjuste): acá se suman, al costo, por motivo, por mes y renglón por
// renglón. Solo lo que restó: lo que sobró al contar no compensa una rotura.

// PerdidaPorMotivo es lo perdido por un motivo en el año.
type PerdidaPorMotivo struct {
	Motivo    string  `json:"motivo"`
	Valor     float64 `json:"valor"`
	Renglones int     `json:"renglones"`
}

// PerdidaDelMes es lo perdido en un mes («2026-03»).
type PerdidaDelMes struct {
	Mes   string  `json:"mes"`
	Valor float64 `json:"valor"`
}

// RenglonDePerdida es una baja.
type RenglonDePerdida struct {
	ID       string    `json:"id"`
	Fecha    time.Time `json:"fecha"`
	Producto string    `json:"producto"`
	Medida   string    `json:"medida"`
	Sucursal string    `json:"sucursal"`
	Motivo   string    `json:"motivo"`
	Cantidad float64   `json:"cantidad"`
	// Valor es la cantidad por el costo del día; nil si no había costo.
	Valor   *float64 `json:"valor"`
	Quien   *string  `json:"quien"`
	Detalle *string  `json:"detalle"`
}

// PerdidasDelAnio es la pantalla entera.
type PerdidasDelAnio struct {
	Anio      int                `json:"anio"`
	Total     float64            `json:"total"`
	SinCosto  int                `json:"sinCosto"`
	PorMotivo []PerdidaPorMotivo `json:"porMotivo"`
	PorMes    []PerdidaDelMes    `json:"porMes"`
	Renglones []RenglonDePerdida `json:"renglones"`
}

// motivoDePerdida es, en SQL, el motivo de una baja según su nota; NULL si
// no es una pérdida (una venta, una entrega, un traslado).
const motivoDePerdida = `CASE
	WHEN m.note LIKE 'Rotura desde Stock%' THEN 'Rotura'
	WHEN m.note LIKE 'Rotura en el taller%' THEN 'Rotura'
	WHEN m.note LIKE 'Rotura en el pedido%' THEN 'Rotura'
	WHEN m.note LIKE 'Faltante en el pedido%' THEN 'Faltante'
	WHEN m.note LIKE 'Conteo en el pedido%' THEN 'Diferencia al contar'
	WHEN m.note LIKE 'Robo desde Stock%' THEN 'Robo'
	WHEN m.note LIKE 'Faltante desde Stock%' THEN 'Faltante'
	WHEN m.note LIKE 'Conteo desde Stock%' THEN 'Diferencia al contar'
	WHEN m.note LIKE 'Inventario INV-%' THEN 'Inventario'
END`

// Perdidas arma el año `anio` (hora argentina); sucursal es un slug o "".
func (s *Servicio) Perdidas(ctx context.Context, anio int, sucursal string) (PerdidasDelAnio, error) {
	ar, _ := time.LoadLocation("America/Argentina/Buenos_Aires")
	desde := time.Date(anio, 1, 1, 0, 0, 0, 0, ar)
	hasta := desde.AddDate(1, 0, 0)
	out := PerdidasDelAnio{Anio: anio, PorMotivo: []PerdidaPorMotivo{}, PorMes: []PerdidaDelMes{}, Renglones: []RenglonDePerdida{}}
	rs, err := s.pool.Query(ctx, `
		WITH bajas AS (
			SELECT m.id, m.created_at, `+motivoDePerdida+` AS motivo, -m.qty::float8 AS cantidad,
			       CASE WHEN m.costo_unitario IS NULL THEN NULL ELSE round(-m.qty * m.costo_unitario, 2)::float8 END AS valor,
			       p.name AS producto, v.label AS medida, b.name AS sucursal, u.name AS quien, m.note
			FROM inventory_movements m
			JOIN product_variants v ON v.id = m.variant_id
			JOIN products p ON p.id = v.product_id
			JOIN branches b ON b.id = m.branch_id
			LEFT JOIN "user" u ON u.id = m.created_by_user_id
			WHERE m.type = 'egreso' AND m.qty < 0 AND m.created_at >= $1 AND m.created_at < $2
			  AND ($3 = '' OR b.slug = $3)
		)
		SELECT id::text, created_at, motivo, cantidad, valor, producto, medida, sucursal, quien, note
		FROM bajas WHERE motivo IS NOT NULL ORDER BY created_at DESC`, desde, hasta, sucursal)
	if err != nil {
		return out, err
	}
	defer rs.Close()
	porMotivo := map[string]*PerdidaPorMotivo{}
	porMes := map[string]float64{}
	for rs.Next() {
		var r RenglonDePerdida
		var nota *string
		if err := rs.Scan(&r.ID, &r.Fecha, &r.Motivo, &r.Cantidad, &r.Valor, &r.Producto, &r.Medida, &r.Sucursal, &r.Quien, &nota); err != nil {
			return out, err
		}
		r.Detalle = detalleDeLaBaja(nota)
		m := porMotivo[r.Motivo]
		if m == nil {
			m = &PerdidaPorMotivo{Motivo: r.Motivo}
			porMotivo[r.Motivo] = m
		}
		m.Renglones++
		if r.Valor == nil {
			out.SinCosto++
		} else {
			m.Valor = jsmath.Redondear2(m.Valor + *r.Valor)
			out.Total = jsmath.Redondear2(out.Total + *r.Valor)
			porMes[r.Fecha.In(ar).Format("2006-01")] += *r.Valor
		}
		if len(out.Renglones) < 300 {
			out.Renglones = append(out.Renglones, r)
		}
	}
	if err := rs.Err(); err != nil {
		return out, err
	}
	for _, nombre := range []string{"Rotura", "Robo", "Faltante", "Diferencia al contar", "Inventario"} {
		if m := porMotivo[nombre]; m != nil {
			out.PorMotivo = append(out.PorMotivo, *m)
		}
	}
	for mes := desde; mes.Before(hasta); mes = mes.AddDate(0, 1, 0) {
		clave := mes.Format("2006-01")
		out.PorMes = append(out.PorMes, PerdidaDelMes{Mes: clave, Valor: jsmath.Redondear2(porMes[clave])})
	}
	return out, nil
}

// detalleDeLaBaja es lo que la nota dice además del motivo y el «antes →
// después»: la denuncia del robo, el traslado que no llegó, el inventario.
func detalleDeLaBaja(nota *string) *string {
	if nota == nil {
		return nil
	}
	n := *nota
	if i := strings.Index(n, ") · "); i >= 0 {
		d := n[i+len(") · "):]
		return &d
	}
	if strings.HasPrefix(n, "Inventario ") {
		if j := strings.Index(n, " ("); j > 11 {
			d := n[:j]
			return &d
		}
	}
	return nil
}
