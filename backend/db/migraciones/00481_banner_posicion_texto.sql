-- +goose Up
-- Dónde va el texto de un banner del carrusel (pedido de la clienta,
-- 8/12/2026): la foto manda, y el texto tiene que poder correrse al lado que
-- no tapa lo importante. Horizontal y vertical en una sola columna, como la
-- grilla de nueve que se toca en el panel. Por omisión, donde estuvo siempre:
-- a la izquierda y al medio, así los banners que ya existen no se mueven.
ALTER TABLE banners ADD COLUMN posicion_texto text NOT NULL DEFAULT 'izquierda-medio'
  CONSTRAINT banners_posicion_texto_valida CHECK (posicion_texto IN (
    'izquierda-arriba', 'centro-arriba', 'derecha-arriba',
    'izquierda-medio', 'centro-medio', 'derecha-medio',
    'izquierda-abajo', 'centro-abajo', 'derecha-abajo'
  ));

-- +goose Down
ALTER TABLE banners DROP COLUMN posicion_texto;
