-- +goose NO TRANSACTION
-- +goose Up
-- El cierre del mes con años de historia (docs/volumen.md, «El cierre del
-- contador»). Los asientos de un mes buscaban los cobros sin recibo entre
-- todos los de la historia y decidían en Go cuáles caían en el mes: ahora
-- buscan primero los que tienen alguna fecha desde el principio del mes
-- (reportes.pagosConAlgoDesde), una rama por fecha, y cada rama va por su
-- índice. Ninguno cambia lo que devuelve una consulta. Son tablas que
-- crecen todos los días: CONCURRENTLY, sin frenar el mostrador.
CREATE INDEX CONCURRENTLY IF NOT EXISTS payments_updated_idx ON payments (updated_at);
CREATE INDEX CONCURRENTLY IF NOT EXISTS payments_acreditado_idx ON payments (acreditado_at) WHERE acreditado_at IS NOT NULL;
CREATE INDEX CONCURRENTLY IF NOT EXISTS payments_conciliado_idx ON payments (conciliado_at) WHERE conciliado_at IS NOT NULL;
CREATE INDEX CONCURRENTLY IF NOT EXISTS orders_cobrada_idx ON orders (cobrada_at) WHERE cobrada_at IS NOT NULL;
CREATE INDEX CONCURRENTLY IF NOT EXISTS invoices_created_idx ON invoices (created_at);
-- Los recibos anulados en el mes (asientosDeCobro: emitidos o anulados en
-- el período).
CREATE INDEX CONCURRENTLY IF NOT EXISTS receipts_anulado_idx ON receipts (anulado_at) WHERE anulado_at IS NOT NULL;

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS receipts_anulado_idx;
DROP INDEX CONCURRENTLY IF EXISTS invoices_created_idx;
DROP INDEX CONCURRENTLY IF EXISTS orders_cobrada_idx;
DROP INDEX CONCURRENTLY IF EXISTS payments_conciliado_idx;
DROP INDEX CONCURRENTLY IF EXISTS payments_acreditado_idx;
DROP INDEX CONCURRENTLY IF EXISTS payments_updated_idx;
