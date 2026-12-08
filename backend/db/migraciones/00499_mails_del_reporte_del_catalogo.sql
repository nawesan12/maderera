-- +goose Up
-- A quién le llega el reporte semanal del catálogo de Moldava (8/12/2026,
-- Nahuel: «configurable»). Vacío: la casilla de la maderera (EMAIL_CONTACTO).
-- Se edita en Tienda y contenido › Textos del sitio.
INSERT INTO site_settings (clave, valor, descripcion) VALUES
  ('mails_reporte_catalogo', '', 'Mails que reciben el reporte semanal del catálogo de Moldava (separados por coma)')
ON CONFLICT (clave) DO NOTHING;

-- +goose Down
DELETE FROM site_settings WHERE clave = 'mails_reporte_catalogo';
