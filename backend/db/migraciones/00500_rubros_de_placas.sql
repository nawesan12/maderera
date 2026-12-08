-- +goose Up
-- Las subcategorías de Placas que pidió la clienta (8/12/2026), en su orden:
-- Fenólicos, MDF, Melaminas, Tableros, Enchapados y Terciados. Se crean las
-- que falten y se ordenan. Las que sobraban en producción (Chapadur,
-- Ranurados y un «Placas» adentro de Placas) se apagan si no tienen
-- productos: no se borran, se prenden desde Productos › Categorías.
-- +goose StatementBegin
INSERT INTO subcategories (category_id, slug, name, sort_order)
SELECT c.id, r.slug, r.name, r.orden
FROM categories c
CROSS JOIN (VALUES ('fenolicos', 'Fenólicos', 0), ('mdf', 'MDF', 1), ('melaminas', 'Melaminas', 2),
                   ('tableros', 'Tableros', 3), ('enchapados', 'Enchapados', 4), ('terciados', 'Terciados', 5))
  AS r(slug, name, orden)
WHERE c.slug = 'placas'
ON CONFLICT (category_id, slug) DO UPDATE SET sort_order = EXCLUDED.sort_order, active = true, updated_at = now();

UPDATE subcategories s SET active = false, sort_order = 90, updated_at = now()
FROM categories c
WHERE s.category_id = c.id AND c.slug = 'placas'
  AND s.slug NOT IN ('fenolicos', 'mdf', 'melaminas', 'tableros', 'enchapados', 'terciados')
  AND NOT EXISTS (SELECT 1 FROM products p WHERE p.subcategory_id = s.id AND p.active);
-- +goose StatementEnd

-- +goose Down
-- Nada que deshacer: son rubros editables desde el panel.
SELECT 1;
