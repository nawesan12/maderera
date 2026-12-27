package compras

import (
	"context"
	"math"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/catalogo"
	"mjbj/internal/jsmath"
)

// La orden de compra que se arma sola (casos de la cuarta tanda, 79): lo que
// está «Para reponer» (la misma regla que Stock y el inicio,
// catalogo.ReponerEnFila), agrupado por proveedor habitual y sucursal, con
// una cantidad propuesta. Cada grupo abre la orden nueva ya cargada, que se
// edita antes de guardarla y se le manda al proveedor por WhatsApp o correo
// desde su ficha.

// RenglonParaReponer es una medida de una sucursal que pide reposición.
type RenglonParaReponer struct {
	VariantID   string  `json:"variantId"`
	Descripcion string  `json:"descripcion"`
	Sku         *string `json:"sku"`
	Unidad      string  `json:"unidad"`
	Disponible  float64 `json:"disponible"`
	Minimo      float64 `json:"minimo"`
	// PorLlegar es lo pedido en órdenes enviadas a esa sucursal que todavía
	// no llegó: no se vuelve a pedir.
	PorLlegar float64 `json:"porLlegar"`
	Propuesta float64 `json:"propuesta"`
	// Esperan es cuántos pedidos esperan esta medida en esta sucursal (el
	// depósito anotó que falta, faltantes), y Esperado cuánto, en la unidad
	// de stock: se suma a lo que hay que pedir.
	Esperan  int     `json:"esperan"`
	Esperado float64 `json:"esperado"`
	// Costo es el neto de la última lista del proveedor del grupo, si la
	// mandó; MasBarato, otro proveedor activo cuya última lista lo trae más
	// barato (casos de compras, proveedores y precios, 5): el habitual es el
	// de la última compra, no el que mejor precio tiene hoy.
	Costo     *float64       `json:"costo"`
	MasBarato *OtroProveedor `json:"masBarato"`
}

// OtroProveedor es quién más trae una medida y a cuánto (neto, según su
// última lista).
type OtroProveedor struct {
	ProveedorID string    `json:"proveedorId"`
	Proveedor   string    `json:"proveedor"`
	Costo       float64   `json:"costo"`
	Desde       time.Time `json:"desde"`
}

// costoDeLista es el último costo neto de una medida en la lista de un
// proveedor.
type costoDeLista struct {
	proveedor string
	costo     float64
	desde     time.Time
}

// MasBaratoQue es el proveedor que trae la medida más barata que `costo`
// (el del proveedor del grupo), de los otros; nil si ninguno. Una
// diferencia de menos del 1 % no es más barato: es la misma lista con otro
// redondeo, y cambiar de proveedor por eso no vale el flete.
func MasBaratoQue(proveedor string, costo float64, otros []costoDeLista) *costoDeLista {
	var mejor *costoDeLista
	for i := range otros {
		o := &otros[i]
		if o.proveedor == proveedor || !(o.costo > 0) {
			continue
		}
		if mejor == nil || o.costo < mejor.costo {
			mejor = o
		}
	}
	if mejor == nil || !(costo > 0) || float64(mejor.costo*1.01) >= costo {
		return nil
	}
	return mejor
}

// GrupoParaReponer es una orden posible: un proveedor y una sucursal.
type GrupoParaReponer struct {
	ProveedorID *string              `json:"proveedorId"`
	Proveedor   *string              `json:"proveedor"`
	BranchID    string               `json:"branchId"`
	Sucursal    string               `json:"sucursal"`
	Renglones   []RenglonParaReponer `json:"renglones"`
}

// CantidadPropuesta es lo que se propone pedir: llevar lo disponible al
// doble del mínimo (una vuelta de reposición), menos lo que ya está por
// llegar; sin mínimo (vendido de más), lo que falta para volver a cero.
// Entero hacia arriba: no se compra media chapa.
func CantidadPropuesta(disponible, minimo, porLlegar float64) float64 {
	objetivo := 0.0
	if minimo > 0 {
		objetivo = float64(minimo * 2)
	}
	falta := float64(objetivo-disponible) - porLlegar
	if falta <= 0 {
		return 0
	}
	return math.Ceil(jsmath.Redondear2(falta))
}

// filaParaReponer es un renglón con su sucursal y su proveedor habitual.
type filaParaReponer struct {
	r         RenglonParaReponer
	branch    string
	sucursal  string
	proveedor *string
}

// ParaReponer arma los grupos. Los que no tienen proveedor van al final, en
// su propio grupo por sucursal; cada grupo, lo más urgente arriba (lo que
// menos cubre su mínimo).
func (s *Servicio) ParaReponer(ctx context.Context) ([]GrupoParaReponer, error) {
	filas, err := s.pool.Query(ctx, `
		SELECT v.id, p.name || coalesce(' ' || nullif(v.label, ''), ''), nullif(v.sku, ''), p.unit::text,
		       (i.qty - coalesce(i.reservado, 0))::float8, coalesce(i.min_qty, 0)::float8,
		       coalesce((SELECT sum(oi.cantidad - oi.cantidad_recibida) FROM purchase_order_items oi
		                 JOIN purchase_orders o ON o.id = oi.purchase_order_id
		                 WHERE oi.variant_id = v.id AND o.branch_id = i.branch_id AND o.estado IN ('enviada', 'parcial')
		                   AND oi.cantidad_recibida < oi.cantidad), 0)::float8,
		       b.id, b.name,
		       coalesce((SELECT gr.supplier_id::text FROM goods_receipt_items gi JOIN goods_receipts gr ON gr.id = gi.receipt_id
		                 JOIN suppliers sa ON sa.id = gr.supplier_id AND sa.estado = 'activo'
		                 WHERE gi.variant_id = v.id AND gr.estado = 'confirmada' ORDER BY gr.fecha DESC, gr.created_at DESC LIMIT 1),
		                (SELECT sc.supplier_id::text FROM supplier_variant_codes sc JOIN suppliers sa ON sa.id = sc.supplier_id AND sa.estado = 'activo'
		                 WHERE sc.variant_id = v.id ORDER BY sc.created_at DESC LIMIT 1)),
		       (SELECT count(DISTINCT f.order_id)::int FROM pedido_faltantes f
		        WHERE f.variant_id = v.id AND f.branch_id = i.branch_id AND f.estado = 'abierto'),
		       coalesce((SELECT sum((f.cantidad - f.repuesto) * coalesce(oi.stock_por_unidad, 1)) FROM pedido_faltantes f
		        LEFT JOIN order_items oi ON oi.id = f.order_item_id
		        WHERE f.variant_id = v.id AND f.branch_id = i.branch_id AND f.estado = 'abierto'), 0)::float8
		FROM inventory i
		JOIN branches b ON b.id = i.branch_id AND b.active
		JOIN product_variants v ON v.id = i.variant_id AND v.active
		JOIN products p ON p.id = v.product_id AND p.active
		WHERE (`+catalogo.ReponerEnFila+`
		  OR EXISTS (SELECT 1 FROM pedido_faltantes f WHERE f.variant_id = v.id AND f.branch_id = i.branch_id AND f.estado = 'abierto'))
		ORDER BY b.sort_order, p.name, v.sort_order
		LIMIT 2000`)
	if err != nil {
		return nil, err
	}
	lista, err := pgx.CollectRows(filas, func(f pgx.CollectableRow) (filaParaReponer, error) {
		var x filaParaReponer
		err := f.Scan(&x.r.VariantID, &x.r.Descripcion, &x.r.Sku, &x.r.Unidad, &x.r.Disponible, &x.r.Minimo, &x.r.PorLlegar,
			&x.branch, &x.sucursal, &x.proveedor, &x.r.Esperan, &x.r.Esperado)
		// Lo que esperan los pedidos es como si ya se hubiera vendido.
		x.r.Propuesta = CantidadPropuesta(x.r.Disponible-x.r.Esperado, x.r.Minimo, x.r.PorLlegar)
		return x, err
	})
	if err != nil {
		return nil, err
	}
	costos, err := s.costosDeLista(ctx, lista)
	if err != nil {
		return nil, err
	}
	nombres := map[string]string{}
	{
		f, err := s.pool.Query(ctx, `SELECT id::text, nombre FROM suppliers`)
		if err != nil {
			return nil, err
		}
		for f.Next() {
			var id, n string
			if err := f.Scan(&id, &n); err != nil {
				f.Close()
				return nil, err
			}
			nombres[id] = n
		}
		f.Close()
	}
	grupos := []GrupoParaReponer{}
	indice := map[string]int{}
	for _, x := range lista {
		if x.proveedor != nil {
			for _, c := range costos[x.r.VariantID] {
				if c.proveedor == *x.proveedor {
					v := c.costo
					x.r.Costo = &v
				}
			}
			if x.r.Costo != nil {
				if m := MasBaratoQue(*x.proveedor, *x.r.Costo, costos[x.r.VariantID]); m != nil {
					x.r.MasBarato = &OtroProveedor{ProveedorID: m.proveedor, Proveedor: nombres[m.proveedor], Costo: m.costo, Desde: m.desde}
				}
			}
		}
		clave := x.branch + "|"
		if x.proveedor != nil {
			clave += *x.proveedor
		}
		i, ya := indice[clave]
		if !ya {
			g := GrupoParaReponer{ProveedorID: x.proveedor, BranchID: x.branch, Sucursal: x.sucursal, Renglones: []RenglonParaReponer{}}
			if x.proveedor != nil {
				if n, hay := nombres[*x.proveedor]; hay {
					g.Proveedor = &n
				}
			}
			grupos = append(grupos, g)
			i = len(grupos) - 1
			indice[clave] = i
		}
		grupos[i].Renglones = append(grupos[i].Renglones, x.r)
	}
	cubre := func(r RenglonParaReponer) float64 {
		if r.Minimo <= 0 {
			return -1
		}
		return float64(r.Disponible+r.PorLlegar) / r.Minimo
	}
	for _, g := range grupos {
		sort.SliceStable(g.Renglones, func(a, b int) bool { return cubre(g.Renglones[a]) < cubre(g.Renglones[b]) })
	}
	sort.SliceStable(grupos, func(a, b int) bool {
		x, y := grupos[a], grupos[b]
		if (x.ProveedorID == nil) != (y.ProveedorID == nil) {
			return y.ProveedorID == nil
		}
		return len(x.Renglones) > len(y.Renglones)
	})
	return grupos, nil
}

// costosDeLista es, de cada medida que pide reposición, el último costo neto
// de cada proveedor activo que la trae en su lista.
func (s *Servicio) costosDeLista(ctx context.Context, lista []filaParaReponer) (map[string][]costoDeLista, error) {
	out := map[string][]costoDeLista{}
	ids := make([]string, 0, len(lista))
	for _, x := range lista {
		ids = append(ids, x.r.VariantID)
	}
	if len(ids) == 0 {
		return out, nil
	}
	filas, err := s.pool.Query(ctx, `
		SELECT DISTINCT ON (sc.variant_id, sc.supplier_id) sc.variant_id::text, sc.supplier_id::text, sc.costo_neto::float8, sc.costo_at
		FROM supplier_variant_codes sc JOIN suppliers sa ON sa.id = sc.supplier_id AND sa.estado = 'activo'
		WHERE sc.variant_id = ANY($1::uuid[]) AND sc.costo_neto > 0 AND sc.costo_at IS NOT NULL
		ORDER BY sc.variant_id, sc.supplier_id, sc.costo_at DESC`, ids)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	for filas.Next() {
		var v string
		var c costoDeLista
		if err := filas.Scan(&v, &c.proveedor, &c.costo, &c.desde); err != nil {
			return nil, err
		}
		out[v] = append(out[v], c)
	}
	return out, filas.Err()
}
