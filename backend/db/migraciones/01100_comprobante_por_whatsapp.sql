-- +goose Up
-- El comprobante que el cliente manda por WhatsApp (22/12/2026). Desde la
-- bandeja, «Es el comprobante del pedido PED-…» deja la foto o el PDF como
-- una transferencia en revisión de ese pedido, igual que si la hubiera
-- subido el cliente desde la página del pedido.
--  · whatsapp_mensaje_id: el mensaje de donde salió. Se ve en la
--    conciliación («Llegó por WhatsApp»), y es único: el mismo mensaje no
--    se carga dos veces como comprobante, aunque dos personas toquen el
--    botón a la vez.
-- Quién lo cargó va en created_by_user_id, que ya existía.
ALTER TABLE payments ADD COLUMN whatsapp_mensaje_id uuid REFERENCES whatsapp_mensajes(id) ON DELETE SET NULL;
CREATE UNIQUE INDEX payments_whatsapp_mensaje_idx ON payments (whatsapp_mensaje_id) WHERE whatsapp_mensaje_id IS NOT NULL;

-- +goose Down
DROP INDEX payments_whatsapp_mensaje_idx;
ALTER TABLE payments DROP COLUMN whatsapp_mensaje_id;
