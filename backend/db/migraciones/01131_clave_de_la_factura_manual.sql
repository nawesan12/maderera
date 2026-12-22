-- +goose Up
-- La factura manual con clave (casos sin señal y a la vez, 18): la señal
-- se cortaba después de que Go numeraba la factura, la pantalla decía que
-- no había salido y el segundo «Emitir» sacaba otra con el número siguiente
-- (y otra deuda en la cuenta, u otro recibo de contado). Una factura emitida
-- no se borra: se anula con nota de crédito. La pantalla genera la clave al
-- abrir el formulario y la misma clave devuelve la factura ya emitida.
ALTER TABLE invoices ADD COLUMN clave text;
CREATE UNIQUE INDEX invoices_clave_idx ON invoices (clave) WHERE clave IS NOT NULL;

-- +goose Down
DROP INDEX invoices_clave_idx;
ALTER TABLE invoices DROP COLUMN clave;
