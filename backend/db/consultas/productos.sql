-- La gestión de productos del panel (internal/productos).

-- name: ProductoPorID :one
-- Con las formas de drizzle: alicuota_iva y recargo_elaboracion_pct como
-- texto («21.00»), precio_media_pct como número.
SELECT id, slug, name, category_id, subcategory, description, brand, unit::text AS unit, featured, active,
  created_at, updated_at, alicuota_iva::text AS alicuota_iva, a_pedido, subcategory_id,
  recargo_elaboracion_pct, imputacion, forma_de_venta::text AS forma_de_venta, precio_media_pct
FROM products WHERE id = $1;

-- name: ImagenesDelProducto :many
SELECT id, url, alt, sort_order, variant_id FROM product_images WHERE product_id = $1 ORDER BY sort_order;

-- name: VariantesDelProducto :many
SELECT * FROM product_variants WHERE product_id = $1 ORDER BY sort_order;

-- name: ListasDePrecios :many
SELECT id, slug, name, is_default FROM price_lists;

-- name: Sucursales :many
SELECT id, slug FROM branches ORDER BY sort_order;

-- name: SucursalesDeLaFicha :many
-- Todas, con su estado: la ficha muestra las activas y guarda en la que pidan
-- por id; el formato viejo (stockCentral…) las busca por slug.
SELECT id, slug, name, active FROM branches ORDER BY sort_order, name;

-- name: PreciosDeVariantes :many
SELECT price_list_id, variant_id, price::text AS price FROM price_list_items WHERE variant_id = ANY(sqlc.arg(ids)::uuid[]);

-- name: StockDeVariantes :many
SELECT variant_id, branch_id, qty, min_qty, reservado FROM inventory WHERE variant_id = ANY(sqlc.arg(ids)::uuid[]);

-- name: CategoriasAdmin :many
SELECT id, slug, name, image FROM categories ORDER BY sort_order;

-- name: RubrosAdmin :many
SELECT id, category_id, slug, name, active FROM subcategories ORDER BY sort_order, name;

-- name: ConteoPorRubro :many
-- Los apagados también: un rubro con un producto inactivo decía «sin
-- productos» (mes simulado, M3S2-065).
SELECT subcategory_id, (count(*) FILTER (WHERE active))::int AS cuantos,
  (count(*) FILTER (WHERE NOT active))::int AS inactivos
FROM products GROUP BY subcategory_id;

-- name: SueltosPorTexto :many
-- Los que nombran un rubro como texto y no lo tienen asignado.
SELECT category_id, lower(unaccent(subcategory))::text AS texto, count(*)::int AS cuantos
FROM products WHERE subcategory_id IS NULL AND subcategory IS NOT NULL
GROUP BY category_id, 2;

-- name: CategoriasOrdenadas :many
SELECT id, slug, name FROM categories ORDER BY sort_order;

-- name: SlugOcupado :one
SELECT id FROM products WHERE slug = $1 LIMIT 1;

-- name: CrearProducto :one
INSERT INTO products (name, slug, category_id, subcategory, subcategory_id, description, brand, unit, forma_de_venta,
  precio_media_pct, alicuota_iva, imputacion, recargo_elaboracion_pct, featured, a_pedido, active)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
RETURNING id;

-- name: EditarProducto :exec
UPDATE products SET name = $2, slug = $3, category_id = $4, subcategory = $5, subcategory_id = $6, description = $7,
  brand = $8, unit = $9, forma_de_venta = $10, precio_media_pct = $11, alicuota_iva = $12, imputacion = $13,
  recargo_elaboracion_pct = $14, featured = $15, a_pedido = $16, active = $17, updated_at = now()
WHERE id = $1;

-- name: AgregarImagenInicial :exec
INSERT INTO product_images (product_id, url, alt) VALUES ($1, $2, $3);

-- name: IDsDeVariantes :many
SELECT id FROM product_variants WHERE product_id = $1;

-- name: DesactivarVariantes :exec
UPDATE product_variants SET active = false, updated_at = now() WHERE id = ANY(sqlc.arg(ids)::uuid[]);

-- name: CrearVariante :one
INSERT INTO product_variants (product_id, sku, label, largo_mm, ancho_mm, espesor_mm, material, color, terminacion,
  calidad, sort_order, active)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, true)
RETURNING id;

-- name: EditarVariante :exec
UPDATE product_variants SET product_id = $2, sku = $3, label = $4, largo_mm = $5, ancho_mm = $6, espesor_mm = $7,
  material = $8, color = $9, terminacion = $10, calidad = $11, sort_order = $12, active = true, updated_at = now()
WHERE id = $1;

-- name: GuardarPrecio :exec
INSERT INTO price_list_items (price_list_id, variant_id, price, updated_at)
VALUES ($1, $2, sqlc.arg(price)::text::numeric, now())
ON CONFLICT (price_list_id, variant_id) DO UPDATE SET price = excluded.price, updated_at = now()
-- Guardar la ficha sin tocar el precio no lo da por revisado: sin esto, cada
-- guardado sacaba todas las medidas de «Para revisar».
WHERE price_list_items.price IS DISTINCT FROM excluded.price;

-- name: QuitarPrecio :exec
DELETE FROM price_list_items WHERE price_list_id = $1 AND variant_id = $2;

-- name: BloquearStock :exec
-- La misma clave que lib/inventario/locks.ts: hashtext(variantId || branchId).
SELECT pg_advisory_xact_lock(hashtext(sqlc.arg(variante)::text || sqlc.arg(sucursal)::text));

-- name: StockDe :one
SELECT qty FROM inventory WHERE variant_id = $1 AND branch_id = $2;

-- name: FijarStock :exec
INSERT INTO inventory (variant_id, branch_id, qty, min_qty, updated_at)
VALUES ($1, $2, $3, $4, now())
ON CONFLICT (variant_id, branch_id) DO UPDATE SET qty = excluded.qty, min_qty = excluded.min_qty, updated_at = now();

-- name: RegistrarMovimiento :exec
INSERT INTO inventory_movements (variant_id, branch_id, type, qty, note, created_by_user_id, transfer_group)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: CambiarActivo :one
UPDATE products SET active = $2, updated_at = now() WHERE id = $1 RETURNING name;

-- name: SiguienteOrdenDeImagen :one
SELECT (coalesce(max(sort_order), -1) + 1)::int FROM product_images WHERE product_id = $1;

-- name: CrearImagen :one
INSERT INTO product_images (product_id, url, sort_order) VALUES ($1, $2, $3) RETURNING id;

-- name: ImagenPorID :one
SELECT id, product_id, url FROM product_images WHERE id = $1;

-- name: BorrarImagenDeProducto :exec
-- Si era de la biblioteca de fotos, queda anotada como descartada: no vuelve
-- al crear la medida otra vez ni con `mjbj fotos adjuntar` (migración 00186).
WITH borrada AS (
  DELETE FROM product_images WHERE id = $1 RETURNING product_id, origen_biblioteca
)
INSERT INTO fotos_biblioteca_descartadas (product_id, origen)
SELECT product_id, origen_biblioteca FROM borrada WHERE origen_biblioteca IS NOT NULL
ON CONFLICT DO NOTHING;

-- name: OrdenarImagen :exec
UPDATE product_images SET sort_order = $3 WHERE id = $1 AND product_id = $2;

-- name: NombreDeProducto :one
SELECT name FROM products WHERE id = $1;

-- name: UltimoOrdenSugerido :one
SELECT coalesce(max(orden), -1)::int FROM related_products WHERE product_id = $1 AND tipo = $2;

-- name: AgregarSugerido :one
INSERT INTO related_products (product_id, related_product_id, tipo, orden) VALUES ($1, $2, $3, $4)
ON CONFLICT DO NOTHING RETURNING id;

-- name: QuitarSugerido :execrows
DELETE FROM related_products WHERE id = $1 AND product_id = $2;

-- name: SugeridosDelProducto :many
SELECT r.id, r.related_product_id, s.name AS nombre, c.name AS categoria, s.active AS activo, r.tipo, r.orden,
  coalesce((SELECT i.url FROM product_images i WHERE i.product_id = s.id ORDER BY i.sort_order LIMIT 1), '')::text AS imagen
FROM related_products r
JOIN products s ON s.id = r.related_product_id
LEFT JOIN categories c ON c.id = s.category_id
WHERE r.product_id = $1
ORDER BY r.tipo, r.orden;

-- name: CandidatosParaSugerir :many
SELECT p.id, p.name AS nombre, c.name AS categoria
FROM products p LEFT JOIN categories c ON c.id = p.category_id
WHERE p.active AND p.id <> $1
ORDER BY p.name;

-- name: RubroExiste :one
SELECT id FROM subcategories WHERE category_id = $1 AND slug = $2 LIMIT 1;

-- name: SiguienteOrdenDeRubro :one
SELECT (coalesce(max(sort_order), -1) + 1)::int FROM subcategories WHERE category_id = $1;

-- name: CrearRubro :one
INSERT INTO subcategories (category_id, slug, name, sort_order) VALUES ($1, $2, $3, $4) RETURNING id;

-- name: CambiarRubroActivo :one
UPDATE subcategories SET active = $2, updated_at = now() WHERE id = $1 RETURNING name;

-- name: RubroPorID :one
SELECT id, name, category_id FROM subcategories WHERE id = $1;

-- name: RubroParaCambiar :one
-- El rubro con su categoría, bloqueado hasta el final de la transacción: dos
-- personas moviendo o borrando el mismo a la vez no se pisan.
SELECT s.id, s.name, s.slug, s.category_id, c.name AS categoria
FROM subcategories s JOIN categories c ON c.id = s.category_id
WHERE s.id = $1 FOR UPDATE OF s;

-- name: NombreDeRubroRepetido :one
-- Otro rubro de la misma categoría que se llama igual, sin tildes ni
-- mayúsculas: «Fenolicos» y «Fenólicos» son el mismo para quien busca.
SELECT id FROM subcategories
WHERE category_id = sqlc.arg(categoria) AND id <> sqlc.arg(id)
  AND lower(f_unaccent(name)) = lower(f_unaccent(sqlc.arg(nombre)::text))
LIMIT 1;

-- name: RenombrarRubro :exec
UPDATE subcategories SET name = $2, updated_at = now() WHERE id = $1;

-- name: TextoDelRubroEnProductos :exec
-- El rubro como texto en cada producto (`products.subcategory`) es lo que
-- muestra la ficha pública debajo del nombre: si no se lo actualiza, el
-- producto sigue diciendo el nombre viejo.
UPDATE products SET subcategory = sqlc.arg(nombre)::text WHERE subcategory_id = sqlc.arg(rubro);

-- name: RubrosDeCategoriaParaOrdenar :many
SELECT id FROM subcategories WHERE category_id = $1 ORDER BY sort_order, name FOR UPDATE;

-- name: OrdenarRubro :exec
UPDATE subcategories SET sort_order = $2, updated_at = now() WHERE id = $1;

-- name: NombreDeCategoria :one
SELECT name FROM categories WHERE id = $1;

-- name: CambiarCategoriaDeRubro :exec
UPDATE subcategories SET category_id = $2, sort_order = $3, updated_at = now() WHERE id = $1;

-- name: CambiarCategoriaDeProductosDelRubro :execrows
UPDATE products SET category_id = sqlc.arg(categoria), updated_at = now() WHERE subcategory_id = sqlc.arg(rubro);

-- name: ProductosDelRubro :one
SELECT count(*)::int FROM products WHERE subcategory_id = $1;

-- name: PasarProductosDeRubro :execrows
UPDATE products SET subcategory_id = sqlc.arg(destino), category_id = sqlc.arg(categoria),
  subcategory = sqlc.arg(nombre)::text, updated_at = now()
WHERE subcategory_id = sqlc.arg(rubro);

-- name: BorrarRubro :exec
DELETE FROM subcategories WHERE id = $1;

-- name: EngancharPorTexto :execrows
UPDATE products SET subcategory_id = sqlc.arg(rubro), updated_at = now()
WHERE category_id = sqlc.arg(categoria) AND subcategory_id IS NULL
  AND lower(unaccent(subcategory)) = lower(unaccent(sqlc.arg(nombre)::text));

-- name: CandidatosDeBaja :many
-- La última venta de cada producto sale de una sola pasada por los
-- renglones: buscarla producto por producto iba a orders una vez por cada
-- renglón vendido del año (docs/volumen.md: medio segundo con 100.000).
WITH ventas AS MATERIALIZED (
  SELECT pv.product_id, max(o.created_at) AS ultima
  FROM order_items oi JOIN orders o ON o.id = oi.order_id JOIN product_variants pv ON pv.id = oi.variant_id
  GROUP BY pv.product_id
)
SELECT p.id, p.name AS nombre, p.slug, c.name AS categoria, p.created_at AS creado, p.a_pedido,
  (SELECT count(*) FROM product_variants v WHERE v.product_id = p.id AND v.active)::int AS variantes,
  coalesce((SELECT sum(greatest(i.qty - i.reservado, 0)) FROM inventory i
            JOIN product_variants pv ON pv.id = i.variant_id
            WHERE pv.product_id = p.id AND pv.active), 0)::float8 AS stock,
  (SELECT count(*) FROM product_variants pv WHERE pv.product_id = p.id AND pv.active
     AND NOT EXISTS (SELECT 1 FROM price_list_items pli WHERE pli.variant_id = pv.id AND pli.price > 0))::int AS variantes_sin_precio,
  (SELECT ve.ultima FROM ventas ve WHERE ve.product_id = p.id)::timestamptz AS ultima_venta,
  (SELECT max(gr.confirmada_at) FROM goods_receipt_items gi JOIN goods_receipts gr ON gr.id = gi.receipt_id
     JOIN product_variants pv ON pv.id = gi.variant_id
     WHERE pv.product_id = p.id AND gr.estado = 'confirmada')::timestamptz AS ultima_compra
FROM products p JOIN categories c ON c.id = p.category_id
WHERE p.active
ORDER BY p.name;

-- name: MesesSinVender :one
SELECT valor FROM site_settings WHERE clave = 'catalogo.meses_sin_vender_baja';

-- name: GuardarMesesSinVender :exec
INSERT INTO site_settings (clave, valor, descripcion)
VALUES ('catalogo.meses_sin_vender_baja', $1, 'Meses sin una sola venta para que un producto aparezca como candidato a dar de baja.')
ON CONFLICT (clave) DO UPDATE SET valor = excluded.valor, updated_at = now();

-- name: ImputacionesUsadas :many
SELECT DISTINCT imputacion::text FROM products WHERE imputacion IS NOT NULL ORDER BY 1;

-- name: UnidadDeVariante :one
SELECT p.unit::text FROM product_variants v JOIN products p ON p.id = v.product_id WHERE v.id = $1;

-- name: SucursalPorSlug :one
-- Solo las activas: en una dada de baja el stock quedaba escrito donde
-- ninguna pantalla lo muestra ni lo suma.
SELECT id, name FROM branches WHERE slug = $1 AND active;

-- name: StockYReservado :one
SELECT qty, reservado FROM inventory WHERE variant_id = $1 AND branch_id = $2;

-- name: FijarCantidad :exec
INSERT INTO inventory (variant_id, branch_id, qty, min_qty, updated_at)
VALUES ($1, $2, $3, 0, now())
ON CONFLICT (variant_id, branch_id) DO UPDATE SET qty = excluded.qty, updated_at = now();

-- name: SumarCantidad :exec
INSERT INTO inventory (variant_id, branch_id, qty, min_qty, updated_at)
VALUES ($1, $2, $3, 0, now())
ON CONFLICT (variant_id, branch_id) DO UPDATE SET qty = inventory.qty + excluded.qty, updated_at = now();

-- name: AlertasDeStock :many
SELECT v.id AS variant_id, p.name AS product_name, v.label, b.name AS branch_name, i.qty, i.reservado, i.min_qty
FROM inventory i
JOIN product_variants v ON v.id = i.variant_id
JOIN products p ON p.id = v.product_id
JOIN branches b ON b.id = i.branch_id
WHERE p.active AND v.active AND i.min_qty > 0 AND i.qty - i.reservado <= i.min_qty
ORDER BY i.qty - i.reservado
LIMIT $1;

-- name: UltimosMovimientos :many
SELECT m.id, p.id AS product_id, p.name AS product_name, v.label, b.name AS branch_name, m.type, m.qty, m.note, m.created_at
FROM inventory_movements m
JOIN product_variants v ON v.id = m.variant_id
JOIN products p ON p.id = v.product_id
JOIN branches b ON b.id = m.branch_id
ORDER BY m.created_at DESC
LIMIT $1;

-- name: SucursalesTodas :many
SELECT * FROM branches ORDER BY sort_order;
