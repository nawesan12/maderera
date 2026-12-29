-- +goose Up
-- Lo de más de un cobro que queda a favor en la cuenta del cliente (revisión
-- del 29/12/2026).
--
-- a_favor es lo que el recibo dejó a favor en la cuenta por encima de lo
-- que pagó: el cheque o la transferencia por más de lo que le faltaba a un
-- pedido (de contado o a cuenta corriente), y el recibo aparte de la
-- transferencia de más que llega a un pedido ya cobrado (todo). Se fija al
-- emitir. El recibo, su PDF y el aviso lo dicen en dos renglones (aplicado
-- al pedido y a favor), también en el reintento con la misma clave, que
-- antes lo perdía. Y el reparto lo lee: lo de más de un recibo con pedido no
-- es venta sin factura del circuito B ni seña de un pedido ya cobrado, es un
-- saldo a favor que espera la próxima factura del cliente.
--
-- reparto_libre es, del reparto fijado, la parte de reparto_anticipo que es
-- ese saldo a favor (sin destino) y no la seña del pedido. Como el resto del
-- reparto, se fija al emitir y no se recalcula. Nulo en los de antes: todo
-- su anticipo sigue como estaba.
ALTER TABLE receipts ADD COLUMN a_favor numeric(12, 2) NOT NULL DEFAULT 0,
  ADD COLUMN reparto_libre numeric(12, 2);

-- +goose Down
ALTER TABLE receipts DROP COLUMN reparto_libre, DROP COLUMN a_favor;
