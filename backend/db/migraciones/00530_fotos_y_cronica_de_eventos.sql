-- +goose Up
-- Los eventos que ya pasaron se muestran en el sitio con sus fotos y una
-- crónica (pedido de la clienta, 8/12/2026: «para que la gente vea la
-- experiencia que hubo»).
--
-- La galería es una tabla aparte, como product_images: muchas fotos por
-- evento, con orden y una descripción opcional. La primera es la portada
-- (la de la tarjeta en /eventos y la de Open Graph), igual que la foto
-- principal de un producto: no hay una columna «principal» que se pueda
-- desincronizar del orden.
CREATE TABLE event_photos (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid() NOT NULL,
  event_id uuid NOT NULL REFERENCES events(id) ON DELETE CASCADE,
  url text NOT NULL,
  alt text,
  orden integer DEFAULT 0 NOT NULL,
  created_at timestamp with time zone DEFAULT now() NOT NULL
);
CREATE INDEX event_photos_evento_idx ON event_photos USING btree (event_id, orden);

-- La crónica es un arreglo de bloques (internal/bloques), validado en Go
-- antes de guardarse: nunca HTML. El borrador se guarda solo mientras se
-- escribe; la publicada es la que ve el sitio. Así una crónica a medio
-- escribir no sale publicada por el guardado automático.
ALTER TABLE events
  ADD COLUMN cronica jsonb,
  ADD COLUMN cronica_borrador jsonb,
  ADD COLUMN cronica_actualizada timestamp with time zone;

-- +goose Down
ALTER TABLE events DROP COLUMN cronica, DROP COLUMN cronica_borrador, DROP COLUMN cronica_actualizada;
DROP TABLE event_photos;
