-- +goose Up
-- La clave contra los reintentos en las tres altas que no la tenían
-- (revisión del 23/12 sobre los casos sin señal y a la vez, 6): el
-- presupuesto, el corte y el producto nuevos. Sin señal, la pantalla decía
-- «no se guardó» aunque Go lo hubiera guardado, y el segundo toque cargaba
-- otro: un corte duplicado en la cola del taller, otro presupuesto con el
-- número siguiente, otra ficha del mismo producto. La pantalla genera la
-- clave; la misma clave con la misma huella devuelve lo que ya se cargó, y
-- con otra huella se rechaza. Como invoices.clave (01131) y huella (01160).
ALTER TABLE quotes ADD COLUMN clave text, ADD COLUMN huella text;
CREATE UNIQUE INDEX quotes_clave_idx ON quotes (clave) WHERE clave IS NOT NULL;
ALTER TABLE cutting_orders ADD COLUMN clave text, ADD COLUMN huella text;
CREATE UNIQUE INDEX cutting_orders_clave_idx ON cutting_orders (clave) WHERE clave IS NOT NULL;
ALTER TABLE products ADD COLUMN clave text, ADD COLUMN huella text;
CREATE UNIQUE INDEX products_clave_idx ON products (clave) WHERE clave IS NOT NULL;

-- +goose Down
DROP INDEX products_clave_idx;
ALTER TABLE products DROP COLUMN huella, DROP COLUMN clave;
DROP INDEX cutting_orders_clave_idx;
ALTER TABLE cutting_orders DROP COLUMN huella, DROP COLUMN clave;
DROP INDEX quotes_clave_idx;
ALTER TABLE quotes DROP COLUMN huella, DROP COLUMN clave;
