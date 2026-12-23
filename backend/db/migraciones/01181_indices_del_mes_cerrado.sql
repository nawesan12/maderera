-- +goose NO TRANSACTION
-- +goose Up
-- Las fechas de asiento de la 01180 son las que leen ahora los asientos del
-- mes (las ventas con CAE por invoices.fecha_asiento, los cobros sin recibo
-- por payments.asentado_at y reintegrado_at en reportes.pagosConAlgoDesde):
-- cada una con su índice, como las de la 01170. CONCURRENTLY, sin frenar el
-- mostrador.
CREATE INDEX CONCURRENTLY IF NOT EXISTS invoices_fecha_asiento_idx ON invoices (fecha_asiento);
CREATE INDEX CONCURRENTLY IF NOT EXISTS payments_asentado_idx ON payments (asentado_at);
CREATE INDEX CONCURRENTLY IF NOT EXISTS payments_reintegrado_idx ON payments (reintegrado_at) WHERE reintegrado_at IS NOT NULL;

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS payments_reintegrado_idx;
DROP INDEX CONCURRENTLY IF EXISTS payments_asentado_idx;
DROP INDEX CONCURRENTLY IF EXISTS invoices_fecha_asiento_idx;
