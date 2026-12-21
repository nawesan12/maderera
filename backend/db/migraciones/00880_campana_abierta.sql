-- +goose Up
-- «Oferta por correo a los profesionales» (casos de la dueña, 48): cuántos
-- abrieron la campaña. El correo lleva una imagen de un píxel servida por el
-- propio sitio (sin terceros); la primera vez que se pide queda la hora acá.
-- No se guarda la IP ni el navegador. Es aproximado: hay programas de correo
-- que no muestran imágenes y otros que las bajan solos.
ALTER TABLE campana_envios ADD COLUMN abierto_at timestamp with time zone;

-- +goose Down
ALTER TABLE campana_envios DROP COLUMN abierto_at;
