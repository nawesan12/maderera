-- +goose Up
-- La clienta (8/12/2026): la ficha técnica fuera del sitio, o que se pueda
-- prender y apagar. Es una regla del negocio (/admin/reglas) que gobierna
-- junta la tabla de medidas de cada producto, sus documentos, la biblioteca
-- /documentacion y su enlace en el menú. Arranca apagada, como lo pidió.
INSERT INTO site_settings (clave, valor, descripcion) VALUES
  ('ficha_tecnica', 'no', 'La ficha técnica y la documentación en el sitio: no o si')
ON CONFLICT (clave) DO NOTHING;

-- +goose Down
DELETE FROM site_settings WHERE clave = 'ficha_tecnica';
