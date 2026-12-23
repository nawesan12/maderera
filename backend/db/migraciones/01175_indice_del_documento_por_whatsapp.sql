-- +goose NO TRANSACTION
-- +goose Up
-- «WhatsApp con el PDF» en la historia de cada aviso manual
-- (whatsapp.historiaDelAviso): se buscaba el documento mandado recorriendo
-- todos los mensajes salientes. Con un año (60.000 mensajes) eran 12 ms por
-- tarjeta, y el tablero de Cortes arma una por cada corte terminado: 149
-- cortes, 2 s antes de dibujar la pantalla (docs/recorrido-con-volumen.md).
-- No cambia lo que devuelve la consulta. Tabla que crece todos los días:
-- CONCURRENTLY.
CREATE INDEX CONCURRENTLY IF NOT EXISTS whatsapp_mensajes_documento_idx
  ON whatsapp_mensajes ((datos -> 'documento' ->> 'id'), ocurrido_at)
  WHERE direccion = 'saliente';

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS whatsapp_mensajes_documento_idx;
