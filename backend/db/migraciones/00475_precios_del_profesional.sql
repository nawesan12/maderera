-- +goose Up
-- La clienta pidió el 28/11/2026 que la cuenta mayorista prometa «listas de
-- precios mayoristas vigentes». Con la tienda apagada eso es verdad recién con
-- la regla prendida: el profesional aprobado con lista propia ve sus precios
-- (comprar sigue siendo de la tienda). Solo si nadie la cambió desde el panel.
-- +goose StatementBegin
UPDATE site_settings SET valor = 'si'
WHERE clave = 'precios_profesional_sin_tienda' AND valor = 'no';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
UPDATE site_settings SET valor = 'no'
WHERE clave = 'precios_profesional_sin_tienda' AND valor = 'si';
-- +goose StatementEnd
