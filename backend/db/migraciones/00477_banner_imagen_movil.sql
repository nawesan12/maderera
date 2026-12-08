-- +goose Up
-- La portada es un carrusel a todo el ancho hecho solo de banners (pedido de
-- la clienta, 8/12/2026): sin el hero fijo con texto a la izquierda. Un banner
-- pensado para la computadora es apaisado y en el teléfono se recorta; este es
-- el diseño para el celular, opcional. Sin él, el teléfono usa imagen_url.
ALTER TABLE banners ADD COLUMN imagen_movil_url text;

-- +goose Down
ALTER TABLE banners DROP COLUMN imagen_movil_url;
