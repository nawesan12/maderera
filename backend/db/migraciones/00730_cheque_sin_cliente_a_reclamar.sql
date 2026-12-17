-- +goose Up
-- El cheque sin cliente que rebota queda a reclamar (17/12/2026).
--
-- Uno recibido sin ficha (de un tercero, de una venta de mostrador a
-- consumidor final) que rechazaba el banco pasaba derecho a «Terminados»:
-- no hay cuenta corriente a la que devolverle la deuda, así que la plata se
-- perdía sin que nadie lo viera. Ahora queda «pendiente» de reclamar, a la
-- vista en Cheques y en «Para hoy», hasta que alguien lo resuelve: lo
-- cobramos por otra vía o se perdió, con el motivo y quién.
ALTER TABLE cheques
  ADD COLUMN reclamo text CHECK (reclamo IN ('pendiente', 'cobrado', 'perdido')),
  ADD COLUMN reclamo_motivo text,
  ADD COLUMN reclamo_resuelto_at timestamptz,
  ADD COLUMN reclamo_resuelto_por text REFERENCES "user"(id) ON DELETE SET NULL;

CREATE INDEX cheques_reclamo_pendiente_idx ON cheques (updated_at) WHERE reclamo = 'pendiente';

-- Los que ya rebotaron así quedan pendientes: nadie los reclamó porque
-- nadie los vio. Los que no se aceptaron (informados) no eran plata nuestra.
UPDATE cheques c SET reclamo = 'pendiente'
WHERE c.estado = 'rechazado' AND c.sentido = 'recibido' AND c.customer_id IS NULL
  AND NOT EXISTS (SELECT 1 FROM cheque_estados e WHERE e.cheque_id = c.id AND e.desde = 'informado' AND e.hacia = 'rechazado');

-- +goose Down
DROP INDEX cheques_reclamo_pendiente_idx;
ALTER TABLE cheques
  DROP COLUMN reclamo_resuelto_por,
  DROP COLUMN reclamo_resuelto_at,
  DROP COLUMN reclamo_motivo,
  DROP COLUMN reclamo;
