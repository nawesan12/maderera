package compras

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/plataforma"
)

// Las compras de un producto, en su ficha (casos de compras, proveedores y
// precios, 7): «¿a cuánto lo compré la última vez y a quién?». El costo
// promedio estaba en Precios y lo de cada proveedor solo se veía al armar
// una orden, de a una medida y eligiendo antes el proveedor.

// CompraDelProducto es una recepción confirmada de una de sus medidas.
type CompraDelProducto struct {
	RecepcionID string    `json:"recepcionId"`
	Fecha       time.Time `json:"fecha"`
	SupplierID  string    `json:"supplierId"`
	Proveedor   string    `json:"proveedor"`
	Medida      string    `json:"medida"`
	Cantidad    float64   `json:"cantidad"`
	// Costo es el neto por unidad que se cargó.
	Costo float64 `json:"costo"`
}

// ListaDelProducto es lo que dice la última lista de un proveedor activo.
type ListaDelProducto struct {
	SupplierID string    `json:"supplierId"`
	Proveedor  string    `json:"proveedor"`
	Medida     string    `json:"medida"`
	Codigo     string    `json:"codigo"`
	Costo      float64   `json:"costo"`
	Desde      time.Time `json:"desde"`
}

// ComprasDelProducto son las últimas compras y las listas vigentes.
type ComprasDelProducto struct {
	Ultimas []CompraDelProducto `json:"ultimas"`
	Listas  []ListaDelProducto  `json:"listas"`
}

// ComprasDe arma lo del producto: las últimas 8 recepciones de cualquiera de
// sus medidas y, de cada proveedor activo, el último costo de su lista, del
// más barato al más caro por medida.
func (s *Servicio) ComprasDe(ctx context.Context, producto string) (ComprasDelProducto, error) {
	out := ComprasDelProducto{Ultimas: []CompraDelProducto{}, Listas: []ListaDelProducto{}}
	if !plataforma.UUIDValido(producto) {
		return out, nil
	}
	filas, err := s.pool.Query(ctx, `
		SELECT gr.id::text, gr.fecha, sp.id::text, sp.nombre, coalesce(v.label, ''), gi.cantidad::float8, gi.costo_unitario::float8
		FROM goods_receipt_items gi JOIN goods_receipts gr ON gr.id = gi.receipt_id AND gr.estado = 'confirmada'
		JOIN suppliers sp ON sp.id = gr.supplier_id
		JOIN product_variants v ON v.id = gi.variant_id
		WHERE v.product_id = $1
		ORDER BY gr.fecha DESC, gr.created_at DESC, gi.orden LIMIT 8`, producto)
	if err != nil {
		return out, err
	}
	out.Ultimas, err = pgx.CollectRows(filas, pgx.RowToStructByPos[CompraDelProducto])
	if err != nil {
		return out, err
	}
	filas, err = s.pool.Query(ctx, `
		SELECT x.supplier_id::text, x.nombre, x.medida, x.codigo, x.costo, x.costo_at FROM (
		  SELECT DISTINCT ON (sc.variant_id, sc.supplier_id) sc.supplier_id, sp.nombre, coalesce(v.label, '') AS medida, sc.codigo,
		         sc.costo_neto::float8 AS costo, sc.costo_at, v.sort_order
		  FROM supplier_variant_codes sc JOIN suppliers sp ON sp.id = sc.supplier_id AND sp.estado = 'activo'
		  JOIN product_variants v ON v.id = sc.variant_id
		  WHERE v.product_id = $1 AND sc.costo_neto > 0 AND sc.costo_at IS NOT NULL
		  ORDER BY sc.variant_id, sc.supplier_id, sc.costo_at DESC) x
		ORDER BY x.sort_order, x.medida, x.costo LIMIT 40`, producto)
	if err != nil {
		return out, err
	}
	out.Listas, err = pgx.CollectRows(filas, pgx.RowToStructByPos[ListaDelProducto])
	return out, err
}
