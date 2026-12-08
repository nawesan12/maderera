-- +goose Up
-- La portada deja de tener un hero fijo (8/12/2026): es un carrusel hecho de
-- banners. Para que el día del cambio se vea lo mismo que antes —y que la
-- clienta lo pueda editar o borrar desde el panel—, el hero de siempre entra
-- como el primer banner, si no hay ninguno de portada al aire.
INSERT INTO banners (ubicacion, etiqueta, titulo, bajada, enlace, texto_enlace, orden, activo, imagen_url)
SELECT 'portada', 'Desde 1981', 'Construí con propósito y respaldo.',
  'Placas, maderas y ferretería para obra y carpintería. Cortes a medida y entrega en toda la ciudad.',
  '/catalogo', 'Ver el catálogo', 0, true, '/sitio/portada-galpon.webp'
WHERE NOT EXISTS (
  SELECT 1 FROM banners
  WHERE ubicacion = 'portada' AND activo
    AND (desde IS NULL OR desde <= now()) AND (hasta IS NULL OR hasta >= now())
);

-- +goose Down
DELETE FROM banners WHERE ubicacion = 'portada' AND imagen_url = '/sitio/portada-galpon.webp';
