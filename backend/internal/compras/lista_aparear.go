package compras

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/formato"
	"mjbj/internal/jsmath"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// AparearCodigo dice que el código con el que el proveedor llama a algo es
// una de nuestras medidas (casos de compras, proveedores y precios, 3 y 4).
//
// La lista se aparea sola por el código guardado o por nuestro SKU, pero el
// código guardado solo nacía de la migración de ISIS: el producto que el
// proveedor trae nuevo, o el que cambió de código, quedaba «No está en el
// catálogo» en cada lista, para siempre, y su costo no se actualizaba
// nunca. Desde la vista previa se elige cuál es nuestro y queda guardado;
// la vista previa siguiente ya lo trae apareado.
//
// Un código del proveedor es una sola medida nuestra: si ya estaba con otra,
// pasa a esta (el proveedor reusó el código). Devuelve cómo se llama la
// medida, para la vista previa.
func (s *Servicio) AparearCodigo(ctx context.Context, ses *auth.Sesion, proveedor, codigo, variante string, unidades float64) (string, error) {
	if unidades == 0 {
		unidades = 1
	}
	if !(unidades > 0) || unidades > 100000 {
		return "", fallo("Cuántas trae: un número mayor que cero.")
	}
	codigo = trimJS(codigo)
	if codigo == "" {
		return "", fallo("Falta el código del proveedor.")
	}
	if plataforma.LargoJS(codigo) > 120 {
		return "", fallo("El código es demasiado largo.")
	}
	if !plataforma.UUIDValido(proveedor) {
		return "", noEncontrado("No existe ese proveedor.")
	}
	if !plataforma.UUIDValido(variante) {
		return "", fallo("Elegí el producto.")
	}
	var nombre, proveedorNombre string
	var antes *string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var estado string
		err := tx.QueryRow(ctx, `SELECT nombre, estado::text FROM suppliers WHERE id = $1`, proveedor).Scan(&proveedorNombre, &estado)
		if errors.Is(err, pgx.ErrNoRows) {
			return noEncontrado("No existe ese proveedor.")
		}
		if err != nil {
			return err
		}
		var activa bool
		err = tx.QueryRow(ctx, `
			SELECT p.name || CASE WHEN v.label <> '' AND v.label <> p.name THEN ' · ' || v.label ELSE '' END, v.active AND p.active
			FROM product_variants v JOIN products p ON p.id = v.product_id WHERE v.id = $1`, variante).Scan(&nombre, &activa)
		if errors.Is(err, pgx.ErrNoRows) {
			return fallo("Ese producto ya no existe.")
		}
		if err != nil {
			return err
		}
		if !activa {
			return fallo(nombre + " está dado de baja: volvé a ponerlo a la venta antes de aparearlo.")
		}
		err = tx.QueryRow(ctx, `
			SELECT p.name || CASE WHEN v.label <> '' AND v.label <> p.name THEN ' · ' || v.label ELSE '' END
			FROM supplier_variant_codes c JOIN product_variants v ON v.id = c.variant_id JOIN products p ON p.id = v.product_id
			WHERE c.supplier_id = $1 AND c.codigo = $2 AND c.variant_id <> $3 FOR UPDATE OF c`, proveedor, codigo, variante).Scan(&antes)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		// El costo que traía el código no se arrastra: era de otra medida.
		_, err = tx.Exec(ctx, `
			INSERT INTO supplier_variant_codes (supplier_id, variant_id, codigo, unidades) VALUES ($1, $2, $3, $4::numeric)
			ON CONFLICT (supplier_id, codigo) DO UPDATE SET variant_id = excluded.variant_id, unidades = excluded.unidades,
			  costo_neto = CASE WHEN supplier_variant_codes.variant_id = excluded.variant_id AND supplier_variant_codes.unidades = excluded.unidades
			                    THEN supplier_variant_codes.costo_neto END,
			  costo_at = CASE WHEN supplier_variant_codes.variant_id = excluded.variant_id AND supplier_variant_codes.unidades = excluded.unidades
			                  THEN supplier_variant_codes.costo_at END`,
			proveedor, variante, codigo, jsmath.ToFixed(unidades, 4))
		return err
	})
	if err != nil {
		return "", err
	}
	texto := "Apareó «" + codigo + "» de " + proveedorNombre + " con " + nombre
	if unidades != 1 {
		texto += " (trae " + formato.Decimal(unidades, 4) + ")"
	}
	if antes != nil {
		texto += " (antes era " + *antes + ")"
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "proveedor", proveedor, texto, map[string]any{"codigo": codigo, "variante": variante})
	return nombre, nil
}
