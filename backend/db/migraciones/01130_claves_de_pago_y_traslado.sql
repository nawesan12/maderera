-- +goose Up
-- La clave contra los reintentos en los dos botones que mueven plata o
-- mercadería y no la tenían (casos sin señal y a la vez, 7 y 8): el pago a
-- un proveedor y el traslado entre sucursales. Con la señal que se corta
-- después de que Go guardó, la pantalla decía que no había salido y el
-- segundo toque pagaba (y retenía) otra vez, o bajaba el origen dos veces.
-- La pantalla genera la clave al abrir el formulario; la misma clave
-- devuelve lo que ya se hizo. Como receipts.clave (00141).
ALTER TABLE supplier_payments ADD COLUMN clave text;
CREATE UNIQUE INDEX supplier_payments_clave_idx ON supplier_payments (clave) WHERE clave IS NOT NULL;
ALTER TABLE stock_traslados ADD COLUMN clave text;
CREATE UNIQUE INDEX stock_traslados_clave_idx ON stock_traslados (clave) WHERE clave IS NOT NULL;

-- +goose Down
DROP INDEX stock_traslados_clave_idx;
ALTER TABLE stock_traslados DROP COLUMN clave;
DROP INDEX supplier_payments_clave_idx;
ALTER TABLE supplier_payments DROP COLUMN clave;
