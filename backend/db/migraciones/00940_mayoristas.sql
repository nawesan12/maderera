-- +goose Up
-- Moldava al por mayor (casos de la cuarta tanda, 66): una lista de precios
-- puede ser mayorista, con su pedido mínimo, y el revendedor que la tiene
-- pide desde su cuenta. El pedido nace marcado para que el panel lo vea.
ALTER TABLE price_lists ADD COLUMN mayorista boolean NOT NULL DEFAULT false;
ALTER TABLE price_lists ADD COLUMN pedido_minimo numeric(12, 2);
ALTER TABLE orders ADD COLUMN mayorista boolean NOT NULL DEFAULT false;
CREATE INDEX orders_mayorista_idx ON orders (created_at DESC) WHERE mayorista;

-- +goose Down
DROP INDEX orders_mayorista_idx;
ALTER TABLE orders DROP COLUMN mayorista;
ALTER TABLE price_lists DROP COLUMN pedido_minimo;
ALTER TABLE price_lists DROP COLUMN mayorista;
