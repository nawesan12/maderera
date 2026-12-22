-- +goose Up
-- El cliente pide desde Mi cuenta que borren sus datos (Ley 25.326, art.
-- 16; casos del portal y el reparto, 9). Hasta acá tenía que escribir y
-- esperar que alguien se acordara. El pedido queda en la ficha, con la
-- fecha, hasta que un administrador lo hace con «Borrar datos personales»
-- (que necesita la cuenta en cero y nada en curso).
ALTER TABLE customers ADD COLUMN borrar_datos_pedido_at timestamp with time zone;

-- +goose Down
ALTER TABLE customers DROP COLUMN borrar_datos_pedido_at;
