package caja

import (
	"context"

	"mjbj/internal/jsmath"
)

// LoteDelTurno es lo que el posnet tiene que decir al cerrar su lote: las
// ventas con tarjeta del turno, por tarjeta y número de lote (casos del
// mostrador, 22). El Z decía «Débito $ 1.234.000» y el papel del posnet,
// lote por lote y tarjeta por tarjeta: la diferencia de un cupón se buscaba
// con el dedo en la lista de ventas.
type LoteDelTurno struct {
	// Medio es debito o credito.
	Medio string `json:"medio"`
	// Tarjeta es la marca anotada (Visa, Master…), vacía si no se anotó.
	Tarjeta string `json:"tarjeta"`
	// Lote es el número de lote anotado, vacío si no se anotó.
	Lote    string  `json:"lote"`
	Cupones int     `json:"cupones"`
	Total   float64 `json:"total"`
	Pedidos string  `json:"pedidos"`
}

// LotesDelTurno son las ventas con tarjeta del turno, por lote: la misma
// ventana y las mismas ventas que el Z (CierresDeTurnos), sin las vendidas y
// anuladas en el turno, que el posnet también anuló.
func LotesDelTurno(ctx context.Context, c Consultador, sesion string) ([]LoteDelTurno, error) {
	filas, err := c.Query(ctx, `
		SELECT p.medio::text, coalesce(nullif(trim(p.tarjeta), ''), ''), coalesce(nullif(trim(p.nro_lote), ''), ''),
		       count(*)::int, coalesce(sum(p.importe), 0), string_agg(DISTINCT o.numero, ', ' ORDER BY o.numero)
		FROM cash_sessions s
		JOIN orders o ON coalesce(o.caja_branch_id, o.branch_id) = s.branch_id AND o.origen = 'mostrador' AND o.clave_mostrador IS NOT NULL
		     AND o.created_at >= s.abierta_at
		     AND (s.cerrada_at IS NULL OR o.created_at <= s.cerrada_at)
		JOIN order_payments p ON p.order_id = o.id AND p.medio IN ('debito', 'credito')
		WHERE s.id::text = $1 AND NOT `+anuladaEnElTurno+`
		GROUP BY 1, 2, 3
		ORDER BY 1 DESC, 2, 3`, sesion)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	out := []LoteDelTurno{}
	for filas.Next() {
		var l LoteDelTurno
		var total jsmath.Num
		if err := filas.Scan(&l.Medio, &l.Tarjeta, &l.Lote, &l.Cupones, &total, &l.Pedidos); err != nil {
			return nil, err
		}
		l.Total = total.F()
		out = append(out, l)
	}
	return out, filas.Err()
}
