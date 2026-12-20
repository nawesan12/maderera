-- +goose Up
-- Cuándo se borraron los datos personales de un cliente que lo pidió (Ley
-- 25.326; casos de la dueña, 20). La ficha queda con «Cliente anonimizado»
-- y sus comprobantes, que se conservan por ley; esta fecha dice que ya no
-- hay nada que borrar y que no se vuelve a cargar.
ALTER TABLE customers ADD COLUMN anonimizado_at timestamptz;

-- +goose Down
ALTER TABLE customers DROP COLUMN anonimizado_at;
