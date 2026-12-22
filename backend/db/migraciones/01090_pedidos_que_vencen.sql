-- +goose Up
-- Los pedidos de la tienda y del bot que nadie paga (revisión de seguridad,
-- 22/12): quedaban «pendiente» con la mercadería reservada para siempre, y
-- con pedir mucho y no pagar se bloqueaba el stock del sitio. El worker los
-- cancela pasado el plazo (pedidos.VencerSinPagar) y libera la reserva.
--
-- vencido_at dice que la cancelación fue por vencimiento y no de una
-- persona: el seguimiento le explica al cliente que venció y cómo volver a
-- pedirlo, y el correo no le dice «puede haber sido un error nuestro».
ALTER TABLE orders ADD COLUMN vencido_at timestamptz;

-- Lo que recorre la tarea cada hora: los pendientes sin pagar de la tienda.
CREATE INDEX orders_por_vencer_idx ON orders (created_at)
  WHERE estado = 'pendiente' AND estado_pago = 'pendiente' AND origen = 'tienda';

-- +goose Down
DROP INDEX orders_por_vencer_idx;
ALTER TABLE orders DROP COLUMN vencido_at;
