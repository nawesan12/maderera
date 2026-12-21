-- +goose Up
-- El flete tercerizado (casos de la cuarta tanda, 80): el viaje del reparto
-- lo hace el camión propio o un fletero de afuera, con lo que se le paga.
-- Ese costo entra a Gastos por la carga de siempre (compras.CargarGasto),
-- que deja acá el gasto para no anotarlo dos veces. Lo que se le cobra al
-- cliente sigue siendo el envío de su pedido.
ALTER TABLE viajes_de_reparto
  ADD COLUMN flete text NOT NULL DEFAULT 'propio' CHECK (flete IN ('propio', 'tercerizado')),
  ADD COLUMN fletero text NOT NULL DEFAULT '',
  ADD COLUMN costo_flete numeric(12, 2) CHECK (costo_flete IS NULL OR costo_flete >= 0),
  ADD COLUMN gasto_id uuid REFERENCES expenses(id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE viajes_de_reparto DROP COLUMN gasto_id, DROP COLUMN costo_flete, DROP COLUMN fletero, DROP COLUMN flete;
