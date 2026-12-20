-- +goose Up
-- «Este fin de semana, 20 % con Banco Provincia» (casos de la dueña, 3): la
-- promo tenía solo fin. Con `vigencia_desde` se carga el jueves y sale sola
-- el sábado. `porcentaje` es lo que descuenta la que pone la maderera: el
-- mostrador la aplica de un toque; la que paga el banco no se descuenta.
ALTER TABLE bank_promotions
  ADD COLUMN vigencia_desde timestamp with time zone,
  ADD COLUMN porcentaje numeric(5, 2) CHECK (porcentaje IS NULL OR (porcentaje > 0 AND porcentaje <= 100));

-- +goose Down
ALTER TABLE bank_promotions
  DROP COLUMN porcentaje,
  DROP COLUMN vigencia_desde;
