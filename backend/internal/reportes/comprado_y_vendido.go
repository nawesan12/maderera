package reportes

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Lo comprado contra lo vendido de cada medida en un mes (casos de compras,
// proveedores y precios, 22). La pregunta de la dueña es «este mes compré 200
// placas de fenólico, ¿cuántas vendí?»: Reportes decía lo vendido y Compras
// lo comprado, en dos pantallas y con dos períodos distintos.
//
// Lo comprado son las recepciones confirmadas del mes, al costo neto que se
// cargó, menos lo que se le devolvió al proveedor ese mes. Lo vendido son los
// mismos hechos que Reportes «Por producto» (renglonesVendidos: lo devuelto
// por el cliente resta en el mes en que volvió), neto de IVA. Mezcla los dos
// circuitos, como la reposición: el contador no entra.

// FilaCompradoVendido es una medida con lo que entró y lo que salió.
type FilaCompradoVendido struct {
	VariantID     string  `json:"variantId"`
	ProductID     string  `json:"productId"`
	Producto      string  `json:"producto"`
	Medida        string  `json:"medida"`
	Unidad        string  `json:"unidad"`
	Comprado      float64 `json:"comprado"`
	CostoComprado float64 `json:"costoComprado"`
	Vendido       float64 `json:"vendido"`
	VentaNeta     float64 `json:"ventaNeta"`
	// Stock es el físico de hoy en todas las sucursales.
	Stock float64 `json:"stock"`
}

// CompradoYVendido es el mes elegido con sus medidas, de la que más plata
// movió a la que menos.
type CompradoYVendido struct {
	Mes           string                `json:"mes"`
	Filas         []FilaCompradoVendido `json:"filas"`
	CostoComprado float64               `json:"costoComprado"`
	VentaNeta     float64               `json:"ventaNeta"`
	HayMas        bool                  `json:"hayMas"`
}

// TopeCompradoVendido es cuántas medidas se muestran: con la búsqueda se
// llega a cualquiera.
const TopeCompradoVendido = 150

// CompradoYVendidoDelMes arma el cruce. `buscar` acota por nombre, medida o
// SKU.
func (s *Servicio) CompradoYVendidoDelMes(ctx context.Context, p PeriodoMensual, buscar string) (CompradoYVendido, error) {
	desde := time.Date(p.Anio, time.Month(p.Mes), 1, 0, 0, 0, 0, Argentina)
	hasta := desde.AddDate(0, 1, 0)
	out := CompradoYVendido{Mes: p.Clave, Filas: []FilaCompradoVendido{}}
	patron := ""
	if b := strings.TrimSpace(buscar); b != "" {
		if len([]rune(b)) > 100 {
			b = string([]rune(b)[:100])
		}
		patron = "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(b) + "%"
	}
	filas, err := s.pool.Query(ctx, `
		WITH entro AS (
		  SELECT gi.variant_id, gi.cantidad AS cantidad, gi.cantidad * gi.costo_unitario AS costo
		  FROM goods_receipt_items gi JOIN goods_receipts gr ON gr.id = gi.receipt_id
		  WHERE gr.estado = 'confirmada' AND gr.fecha >= $1 AND gr.fecha < $2
		  UNION ALL
		  SELECT ri.variant_id, -ri.cantidad, -(ri.cantidad * ri.costo_unitario)
		  FROM purchase_return_items ri WHERE ri.created_at >= $1 AND ri.created_at < $2
		), comprado AS (
		  SELECT variant_id, sum(cantidad) AS cantidad, sum(costo) AS costo FROM entro GROUP BY 1
		), vendido AS (
		  SELECT oi.variant_id, sum(oi.cantidad) AS cantidad, sum(`+netoDelRenglon+`) AS neto
		  FROM `+renglonesFiltradosDelPeriodo("o.fecha >= $1 AND o.fecha < $2")+`
		  WHERE o.fecha >= $1 AND o.fecha < $2 AND oi.variant_id IS NOT NULL
		  GROUP BY 1
		)
		SELECT v.id::text, p.id::text, p.name, coalesce(v.label, ''), p.unit::text,
		       coalesce(c.cantidad, 0)::float8, round(coalesce(c.costo, 0), 2)::float8,
		       coalesce(ve.cantidad, 0)::float8, round(coalesce(ve.neto, 0), 2)::float8,
		       coalesce((SELECT sum(i.qty) FROM inventory i WHERE i.variant_id = v.id), 0)::float8,
		       count(*) OVER ()::int
		FROM comprado c FULL JOIN vendido ve ON ve.variant_id = c.variant_id
		JOIN product_variants v ON v.id = coalesce(c.variant_id, ve.variant_id)
		JOIN products p ON p.id = v.product_id
		WHERE $3 = '' OR p.name ILIKE $3 OR v.label ILIKE $3 OR v.sku ILIKE $3 OR (p.name || ' ' || v.label) ILIKE $3
		ORDER BY greatest(abs(coalesce(c.costo, 0)), abs(coalesce(ve.neto, 0))) DESC, p.name, v.sort_order
		LIMIT $4`, desde, hasta, patron, TopeCompradoVendido)
	if err != nil {
		return out, err
	}
	total := 0
	out.Filas, err = pgx.CollectRows(filas, func(f pgx.CollectableRow) (FilaCompradoVendido, error) {
		var x FilaCompradoVendido
		err := f.Scan(&x.VariantID, &x.ProductID, &x.Producto, &x.Medida, &x.Unidad, &x.Comprado, &x.CostoComprado,
			&x.Vendido, &x.VentaNeta, &x.Stock, &total)
		return x, err
	})
	if err != nil {
		return out, err
	}
	out.HayMas = total > len(out.Filas)
	// Los totales, de todo el mes (o de lo buscado), no solo de lo que entra
	// en la pantalla.
	err = s.pool.QueryRow(ctx, `
		SELECT round(coalesce((SELECT sum(gi.cantidad * gi.costo_unitario) FROM goods_receipt_items gi JOIN goods_receipts gr ON gr.id = gi.receipt_id
		         JOIN product_variants v ON v.id = gi.variant_id JOIN products p ON p.id = v.product_id
		         WHERE gr.estado = 'confirmada' AND gr.fecha >= $1 AND gr.fecha < $2
		           AND ($3 = '' OR p.name ILIKE $3 OR v.label ILIKE $3 OR v.sku ILIKE $3 OR (p.name || ' ' || v.label) ILIKE $3)), 0)
		     - coalesce((SELECT sum(ri.cantidad * ri.costo_unitario) FROM purchase_return_items ri
		         JOIN product_variants v ON v.id = ri.variant_id JOIN products p ON p.id = v.product_id
		         WHERE ri.created_at >= $1 AND ri.created_at < $2
		           AND ($3 = '' OR p.name ILIKE $3 OR v.label ILIKE $3 OR v.sku ILIKE $3 OR (p.name || ' ' || v.label) ILIKE $3)), 0), 2)::float8,
		       round(coalesce((SELECT sum(`+netoDelRenglon+`) FROM `+renglonesFiltradosDelPeriodo("o.fecha >= $1 AND o.fecha < $2")+`
		         JOIN product_variants v ON v.id = oi.variant_id JOIN products p ON p.id = v.product_id
		         WHERE o.fecha >= $1 AND o.fecha < $2
		           AND ($3 = '' OR p.name ILIKE $3 OR v.label ILIKE $3 OR v.sku ILIKE $3 OR (p.name || ' ' || v.label) ILIKE $3)), 0), 2)::float8`,
		desde, hasta, patron).Scan(&out.CostoComprado, &out.VentaNeta)
	return out, err
}
