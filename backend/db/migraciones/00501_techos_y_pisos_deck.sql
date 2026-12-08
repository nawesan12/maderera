-- +goose Up
-- La clienta (8/12/2026):
-- - «Sacar escaleras de Pisos deck»: la subcategoría Escaleras y sus
--   productos se apagan (no se borran: pueden tener ventas).
-- - Techos: subcategorías Clavos y Relacionados, y en Relacionados los
--   bulines, las clavaderas, el bandó y la cenefa. Entran sin precio y con
--   la medida a consultar: se completan desde el panel.
-- +goose StatementBegin
UPDATE products p SET active = false, updated_at = now()
FROM subcategories s, categories c
WHERE p.subcategory_id = s.id AND s.category_id = c.id
  AND c.slug = 'decks-y-escaleras' AND s.slug = 'escaleras';

UPDATE subcategories s SET active = false, updated_at = now()
FROM categories c
WHERE s.category_id = c.id AND c.slug = 'decks-y-escaleras' AND s.slug = 'escaleras';

INSERT INTO subcategories (category_id, slug, name, sort_order)
SELECT c.id, r.slug, r.name, r.orden
FROM categories c
CROSS JOIN (VALUES ('clavos', 'Clavos', 10), ('relacionados', 'Relacionados', 11)) AS r(slug, name, orden)
WHERE c.slug = 'techos'
ON CONFLICT (category_id, slug) DO UPDATE SET active = true, updated_at = now();

INSERT INTO products (name, slug, category_id, subcategory_id, subcategory, description, unit, active)
SELECT n.nombre, n.slug, c.id, s.id, 'Relacionados', n.descripcion, 'unidad', true
FROM categories c
JOIN subcategories s ON s.category_id = c.id AND s.slug = 'relacionados'
CROSS JOIN (VALUES
  ('Bulines', 'bulines', 'Bulines de madera para techos.'),
  ('Clavaderas', 'clavaderas', 'Clavaderas de madera para techos.'),
  ('Bandó', 'bando', 'Bandó de madera para el borde del techo.'),
  ('Cenefa', 'cenefa', 'Cenefa de madera para el borde del techo.')
) AS n(nombre, slug, descripcion)
WHERE c.slug = 'techos'
  AND NOT EXISTS (SELECT 1 FROM products p WHERE p.slug = n.slug);

INSERT INTO product_variants (product_id, label, sku)
SELECT p.id, 'Medida a consultar', 'TECHO-' || upper(p.slug)
FROM products p
WHERE p.slug IN ('bulines', 'clavaderas', 'bando', 'cenefa')
  AND NOT EXISTS (SELECT 1 FROM product_variants v WHERE v.product_id = p.id)
  AND NOT EXISTS (SELECT 1 FROM product_variants v WHERE v.sku = 'TECHO-' || upper(p.slug));
-- +goose StatementEnd

-- +goose Down
-- Nada que deshacer: son datos del catálogo, editables desde el panel.
SELECT 1;
