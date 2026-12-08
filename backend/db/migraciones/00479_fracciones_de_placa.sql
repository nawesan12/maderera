-- +goose Up
-- En qué fracciones se vende cada placa, además de entera (la clienta,
-- 8/12/2026): fenólico y tableros de madera solo la mitad; el resto
-- mitad, tercio, dos tercios, cuarto y tres cuartos. Se edita desde la ficha
-- del producto. Vacío: solo entera.
ALTER TABLE products ADD COLUMN fracciones text[] NOT NULL DEFAULT '{}';

UPDATE products p SET fracciones = CASE
    WHEN unaccent(lower(p.name)) LIKE '%fenol%' OR unaccent(lower(p.name)) LIKE '%tablero%'
      OR EXISTS (SELECT 1 FROM subcategories s WHERE s.id = p.subcategory_id
                 AND (unaccent(lower(s.name)) LIKE '%fenol%' OR unaccent(lower(s.name)) LIKE '%tablero%'))
      THEN '{1/2}'::text[]
    ELSE '{1/2,1/3,2/3,1/4,3/4}'::text[]
  END
WHERE p.forma_de_venta = 'entera_o_media';

-- Cada fracción sale su parte con un 25 % encima, y la media también: del
-- 50 % de siempre al 62,5 %. Solo en los que nadie cambió desde el panel.
UPDATE products SET precio_media_pct = 62.5 WHERE precio_media_pct = 50;
ALTER TABLE products ALTER COLUMN precio_media_pct SET DEFAULT 62.5;

-- La calculadora de cortes del sitio muestra precios aunque la tienda esté
-- apagada (Nahuel, 8/12/2026: «dejalo prendido»). Es una regla del negocio.
INSERT INTO site_settings (clave, valor, descripcion) VALUES
  ('precios_de_corte_sin_tienda', 'si', 'La calculadora de cortes muestra precios con la tienda apagada: si o no (8/12/2026)')
ON CONFLICT (clave) DO NOTHING;

-- +goose Down
DELETE FROM site_settings WHERE clave = 'precios_de_corte_sin_tienda';
ALTER TABLE products ALTER COLUMN precio_media_pct SET DEFAULT 50;
UPDATE products SET precio_media_pct = 50 WHERE precio_media_pct = 62.5;
ALTER TABLE products DROP COLUMN fracciones;
