-- +goose Up
-- Casos de la tercera tanda (41): «me hiciste B y necesitaba A». La B se
-- anula con su nota de crédito (comprobante_origen_id) y sale una A nueva por
-- lo mismo. La B apunta a la A que la reemplaza: desde cualquiera de las tres
-- se llega a las otras dos.
ALTER TABLE invoices ADD COLUMN reemplazada_por_id uuid REFERENCES invoices(id) ON DELETE SET NULL;
CREATE INDEX invoices_reemplazada_por_idx ON invoices (reemplazada_por_id) WHERE reemplazada_por_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS invoices_reemplazada_por_idx;
ALTER TABLE invoices DROP COLUMN IF EXISTS reemplazada_por_id;
