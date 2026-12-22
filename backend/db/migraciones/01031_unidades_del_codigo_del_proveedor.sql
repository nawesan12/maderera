-- +goose Up
-- Cuántas de las nuestras trae lo que el proveedor lista con un código
-- (casos de compras, proveedores y precios, 6): la caja de 100 tornillos que
-- se vende por unidad, el paquete de 10 listones. La lista trae el precio
-- de la caja; el costo de nuestra unidad es ese precio dividido.
ALTER TABLE supplier_variant_codes
  ADD COLUMN unidades numeric(12, 4) NOT NULL DEFAULT 1 CHECK (unidades > 0);

-- +goose Down
ALTER TABLE supplier_variant_codes DROP COLUMN unidades;
