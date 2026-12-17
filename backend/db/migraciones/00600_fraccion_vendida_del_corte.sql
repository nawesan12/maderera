-- +goose Up
-- Qué fracción de cada placa se vendió con el corte (coherencia del
-- 17/12/2026): el taller recibía el plano sobre la placa entera y no sabía
-- si el cliente compró la placa, la media al largo o un cuarto en cruz.
--
-- Una clave por placa del plano, en su orden, como las de cortes.ArmarCompra
-- («entera», «1/2-largo», «1/4-cruz»…). Nulo en la placa que trae el
-- cliente, en el corte suelto del panel y en todo lo de antes: ahí no se
-- sabe y el taller sigue con lo de siempre. No se completa hacia atrás.
ALTER TABLE cutting_orders ADD COLUMN fracciones text[];

-- +goose Down
ALTER TABLE cutting_orders DROP COLUMN fracciones;
