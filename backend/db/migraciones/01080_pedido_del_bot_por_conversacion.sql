-- +goose Up
-- El bot después de la venta (22/12/2026). El pedido que arma el bot de
-- WhatsApp queda atado a la conversación que lo pidió y al mensaje que lo
-- cerró:
--  · bot_conversacion_id: el bot contesta «¿les llegó el pago?», «perdí el
--    link» o «¿ya está listo?» con ese pedido, y no arma otro mientras ese
--    siga sin pagar (si no, se podía reservar todo el stock con pedidos
--    impagos).
--  · bot_entrante_id: el mensaje que lo creó. Único: si el turno se
--    reintenta, la base no deja crear el mismo pedido dos veces.
ALTER TABLE orders ADD COLUMN bot_conversacion_id uuid REFERENCES whatsapp_conversaciones(id) ON DELETE SET NULL;
ALTER TABLE orders ADD COLUMN bot_entrante_id text;
CREATE UNIQUE INDEX orders_bot_entrante_idx ON orders (bot_entrante_id) WHERE bot_entrante_id IS NOT NULL;
CREATE INDEX orders_bot_conversacion_idx ON orders (bot_conversacion_id) WHERE bot_conversacion_id IS NOT NULL;

-- +goose Down
DROP INDEX orders_bot_conversacion_idx;
DROP INDEX orders_bot_entrante_idx;
ALTER TABLE orders DROP COLUMN bot_entrante_id;
ALTER TABLE orders DROP COLUMN bot_conversacion_id;
