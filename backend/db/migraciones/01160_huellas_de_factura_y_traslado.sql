-- +goose Up
-- La huella de lo que se mandó con la clave (revisión del 23/12 sobre los
-- casos sin señal y a la vez). La clave sola devolvía la factura manual o el
-- traslado que ya había salido aunque el reintento trajera otro receptor,
-- otros renglones u otra sucursal: quien corrigió un dato después de un
-- corte de señal creía que había salido lo nuevo. Con la huella, la misma
-- clave con otros datos se rechaza; con los mismos, devuelve lo que ya se
-- hizo. Como orders.huella_mostrador. Lo de antes de esta migración no tiene
-- huella y se devuelve como siempre.
ALTER TABLE invoices ADD COLUMN huella text;
ALTER TABLE stock_traslados ADD COLUMN huella text;

-- +goose Down
ALTER TABLE stock_traslados DROP COLUMN huella;
ALTER TABLE invoices DROP COLUMN huella;
