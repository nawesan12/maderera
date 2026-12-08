package moldava

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"mjbj/internal/catalogo"
	"mjbj/internal/revalidar"
	"mjbj/internal/sqlc"
)

// Opciones del importador.
type Opciones struct {
	// Probar hace todo y lo deshace al final: dice qué cambiaría.
	Probar bool
	// ApagarFuera da de baja (no borra) los productos de la marca que no
	// están en el catálogo, como los de ejemplo de 2,40 m. Sin esto solo
	// se listan.
	ApagarFuera bool
}

// Resultado cuenta lo que hizo (o, probando, lo que haría).
type Resultado struct {
	RubrosCreados, RubrosActualizados       int
	ProductosCreados, ProductosActualizados int
	MedidasCreadas, MedidasActualizadas     int
	// FueraDelCatalogo son los productos activos de la marca que el
	// catálogo no tiene (nombre y slug).
	FueraDelCatalogo []string
	Apagados         int
}

// Importar carga el catálogo entero en una sola transacción: o entra todo o
// no entra nada.
func Importar(ctx context.Context, pool *pgxpool.Pool, op Opciones) (Resultado, error) {
	var res Resultado
	perfiles, err := Perfiles()
	if err != nil {
		return res, err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return res, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	categoria, err := asegurarCategoria(ctx, tx)
	if err != nil {
		return res, err
	}
	rubros := map[string]string{} // slug → id
	for _, r := range Rubros() {
		var id string
		var creado bool
		// xmax = 0 es la fila recién insertada: así se distingue del update.
		if err := tx.QueryRow(ctx, `INSERT INTO subcategories (category_id, slug, name, sort_order)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (category_id, slug) DO UPDATE SET name = excluded.name, sort_order = excluded.sort_order,
				active = true, updated_at = now()
			RETURNING id, (xmax = 0)`, categoria, r.Slug, r.Nombre, r.Orden).Scan(&id, &creado); err != nil {
			return res, fmt.Errorf("rubro %s: %w", r.Slug, err)
		}
		rubros[r.Slug] = id
		if creado {
			res.RubrosCreados++
		} else {
			res.RubrosActualizados++
		}
	}

	codigos := []string{}
	for _, p := range perfiles {
		if err := cargarPerfil(ctx, tx, p, categoria, rubros[p.Rubro.Slug], &res); err != nil {
			return res, fmt.Errorf("perfil %s: %w", p.Codigo, err)
		}
		for _, m := range p.Medidas() {
			codigos = append(codigos, m.SKU)
		}
	}

	// Lo de la marca que el catálogo no tiene: un producto activo de Moldava
	// sin ninguna medida con un código del catálogo.
	filas, err := tx.Query(ctx, `SELECT p.id::text, p.name, p.slug FROM products p
		WHERE p.active AND lower(coalesce(p.brand, '')) = lower($1)
		  AND NOT EXISTS (SELECT 1 FROM product_variants v WHERE v.product_id = p.id AND v.sku = ANY($2))
		ORDER BY p.name`, Marca, codigos)
	if err != nil {
		return res, err
	}
	var fuera []string
	for filas.Next() {
		var id, nombre, slug string
		if err := filas.Scan(&id, &nombre, &slug); err != nil {
			filas.Close()
			return res, err
		}
		fuera = append(fuera, id)
		res.FueraDelCatalogo = append(res.FueraDelCatalogo, nombre+" ("+slug+")")
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return res, err
	}
	if op.ApagarFuera && len(fuera) > 0 {
		tag, err := tx.Exec(ctx, `UPDATE products SET active = false, updated_at = now() WHERE id = ANY($1::uuid[])`, fuera)
		if err != nil {
			return res, err
		}
		res.Apagados = int(tag.RowsAffected())
	}

	if op.Probar {
		return res, nil // el defer deshace todo
	}
	// Next vuelve a armar el catálogo y /moldava, en la misma transacción.
	if err := revalidar.Encolar(ctx, sqlc.New(tx), revalidar.Aviso{
		Etiquetas: []string{"catalogo"}, Rutas: []string{"/catalogo", "/moldava", "/"},
	}); err != nil {
		return res, err
	}
	return res, tx.Commit(ctx)
}

func asegurarCategoria(ctx context.Context, tx pgx.Tx) (string, error) {
	id, err := unID(ctx, tx, `SELECT id::text FROM categories WHERE slug = $1`, Categoria)
	if err != nil || id != "" {
		return id, err
	}
	err = tx.QueryRow(ctx, `INSERT INTO categories (slug, name, image) VALUES ($1, 'Molduras', $2) RETURNING id::text`,
		Categoria, catalogo.PortadaDe(Categoria)).Scan(&id)
	return id, err
}

// cargarPerfil crea o actualiza el producto de un perfil y sus medidas.
//
// El producto se encuentra por la medida de 3,05 m (su código) o, si no,
// por el slug. Si el código ya está en un producto que tiene además otras
// medidas —ISIS agrupaba varios códigos en un producto—, ese producto no se
// toca: el perfil arma el suyo y se lleva solo sus medidas.
func cargarPerfil(ctx context.Context, tx pgx.Tx, p Perfil, categoria, rubro string, res *Resultado) error {
	medidas := p.Medidas()
	propios := make([]string, len(medidas))
	for i, m := range medidas {
		propios[i] = m.SKU
	}

	producto, err := unID(ctx, tx, `SELECT v.product_id::text FROM product_variants v WHERE v.sku = $1
		AND NOT EXISTS (SELECT 1 FROM product_variants o WHERE o.product_id = v.product_id AND NOT (o.sku = ANY($2)))`,
		p.Codigo, propios)
	if err != nil {
		return err
	}
	if producto == "" {
		if producto, err = unID(ctx, tx, `SELECT id::text FROM products WHERE slug = $1`, p.Slug()); err != nil {
			return err
		}
	}
	if producto == "" {
		if err := tx.QueryRow(ctx, `INSERT INTO products (slug, name, category_id, subcategory_id, subcategory,
				description, brand, unit, alicuota_iva)
			VALUES ($1, $2, $3, $4, $5, $6, $7, 'tira', 21) RETURNING id::text`,
			p.Slug(), p.Nombre(), categoria, rubro, p.Rubro.Nombre, p.Descripcion(), Marca).Scan(&producto); err != nil {
			return err
		}
		res.ProductosCreados++
	} else {
		// Lo que dice el catálogo manda; la descripción solo si está vacía
		// (la pudieron escribir a mano), y ni el estado ni los precios.
		if _, err := tx.Exec(ctx, `UPDATE products SET name = $2, category_id = $3, subcategory_id = $4,
				subcategory = $5, brand = $6, unit = 'tira',
				description = CASE WHEN btrim(description) = '' THEN $7 ELSE description END, updated_at = now()
			WHERE id = $1`, producto, p.Nombre(), categoria, rubro, p.Rubro.Nombre, Marca, p.Descripcion()); err != nil {
			return err
		}
		res.ProductosActualizados++
	}

	for _, m := range medidas {
		variante, err := unID(ctx, tx, `SELECT id::text FROM product_variants WHERE sku = $1`, m.SKU)
		if err != nil {
			return err
		}
		if variante == "" {
			if _, err := tx.Exec(ctx, `INSERT INTO product_variants (product_id, sku, label, largo_mm, ancho_mm,
					espesor_mm, material, sort_order)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
				producto, m.SKU, m.Etiqueta, m.LargoMm, p.AnchoMm, p.EspesorMm, Material, m.Orden); err != nil {
				return err
			}
			res.MedidasCreadas++
			continue
		}
		if _, err := tx.Exec(ctx, `UPDATE product_variants SET product_id = $2, label = $3, largo_mm = $4,
				ancho_mm = $5, espesor_mm = $6, material = $7, sort_order = $8, updated_at = now()
			WHERE id = $1`, variante, producto, m.Etiqueta, m.LargoMm, p.AnchoMm, p.EspesorMm, Material, m.Orden); err != nil {
			return err
		}
		res.MedidasActualizadas++
	}
	return nil
}

func unID(ctx context.Context, tx pgx.Tx, consulta string, args ...any) (string, error) {
	var id string
	err := tx.QueryRow(ctx, consulta, args...).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}
