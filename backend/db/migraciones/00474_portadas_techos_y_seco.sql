-- +goose Up
-- Dos portadas nuevas que pidió la clienta (28/11/2026), hechas con IA porque
-- las fotos de obra que tiene son de estudios de arquitectura y no se pueden
-- publicar:
--
-- - Techos: tirantería de pino tratado y vigas multilaminadas a la vista.
-- - Construcción en seco: una obra de wood frame en estructura, en lugar del
--   OSB, que no decía qué es el rubro.
--
-- Solo se pisa la portada que estaba (la de banco de techos, la v1 de seco):
-- si la clienta subió otra desde el panel, queda la suya.
-- +goose StatementBegin
UPDATE categories c SET image = n.image, updated_at = now()
FROM (VALUES
  ('techos', '/sitio/techos-v1.webp', '/fotos/photo-1776624383828-e1bf5d141aa7.jpg'),
  ('construccion-en-seco', '/sitio/seco-v2.webp', '/sitio/seco-v1.webp')
) AS n(slug, image, antes)
WHERE c.slug = n.slug AND c.image = n.antes;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
UPDATE categories SET image = CASE slug
    WHEN 'techos' THEN '/fotos/photo-1776624383828-e1bf5d141aa7.jpg'
    WHEN 'construccion-en-seco' THEN '/sitio/seco-v1.webp' END
WHERE (slug = 'techos' AND image = '/sitio/techos-v1.webp')
   OR (slug = 'construccion-en-seco' AND image = '/sitio/seco-v2.webp');
-- +goose StatementEnd
