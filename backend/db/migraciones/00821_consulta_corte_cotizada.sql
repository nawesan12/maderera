-- +goose Up
-- «Pidió un corte en /corte y quiere saber por dónde va» (casos, 29): el
-- enlace del corte (/corte/c/<token>) dice en qué está. El local le pone el
-- precio (cotizado) y el cliente lo acepta desde el mismo enlace; después el
-- estado sale de la orden de corte (en el taller, listo, retirado).
ALTER TABLE consultas_corte
  ADD COLUMN cotizado_total numeric(12, 2),
  ADD COLUMN cotizado_at timestamp with time zone,
  ADD COLUMN cotizado_por text REFERENCES "user"(id) ON DELETE SET NULL,
  ADD COLUMN aceptado_at timestamp with time zone;

-- +goose Down
ALTER TABLE consultas_corte
  DROP COLUMN cotizado_total,
  DROP COLUMN cotizado_at,
  DROP COLUMN cotizado_por,
  DROP COLUMN aceptado_at;
