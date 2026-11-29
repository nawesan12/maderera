-- +goose NO TRANSACTION
-- +goose Up
-- El rol del contador (repasada contable, entrega A): entra solo a lo que
-- se le declara en roles.Acceso, y de eso ve el circuito blanco. ADD VALUE
-- no corre dentro de una transacción.
ALTER TYPE staff_role ADD VALUE IF NOT EXISTS 'contador';

-- +goose Down
-- Un valor de enum no se saca: queda sin usar.
SELECT 1;
