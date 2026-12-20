-- +goose Up
-- «La reseña después de comprar» (casos, 34): una vez entregado el pedido, se
-- le pide la opinión al cliente una sola vez (resena_pedida_at). Quien compró
-- sin cuenta opina desde el enlace del pedido, así que la reseña puede no
-- tener ficha de cliente.
ALTER TABLE orders ADD COLUMN resena_pedida_at timestamp with time zone;
ALTER TABLE product_reviews ALTER COLUMN customer_id DROP NOT NULL;

-- +goose Down
DELETE FROM product_reviews WHERE customer_id IS NULL;
ALTER TABLE product_reviews ALTER COLUMN customer_id SET NOT NULL;
ALTER TABLE orders DROP COLUMN resena_pedida_at;
