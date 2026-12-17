-- +goose Up
-- Cada descarga del catálogo de Moldava y el informe semanal van al Gmail de
-- la maderera (notas de la reunión con la clienta, 8/12/2026). Solo si nadie
-- cargó otros mails todavía: la lista se cambia en Tienda y contenido.
UPDATE site_settings
SET valor = 'madererajuanbjusto@gmail.com',
    descripcion = 'Mails que reciben el aviso de cada descarga del catálogo de Moldava y el reporte semanal (separados por coma)'
WHERE clave = 'mails_reporte_catalogo' AND valor = '';

-- +goose Down
SELECT 1;
