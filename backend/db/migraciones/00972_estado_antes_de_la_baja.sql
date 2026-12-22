-- +goose Up
-- Al volver a activar a un cliente dado de baja, vuelve al estado que tenía
-- (moroso, por ejemplo), no siempre a «activo» (revisión del 21/12/2026).
ALTER TABLE customers ADD COLUMN estado_antes_de_la_baja estado_cliente;

-- +goose Down
ALTER TABLE customers DROP COLUMN estado_antes_de_la_baja;
