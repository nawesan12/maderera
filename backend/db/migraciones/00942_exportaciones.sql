-- +goose Up
-- Llevarse todos los datos (casos de la cuarta tanda, 75): la exportación
-- completa la pide un admin, la arma el worker y queda para bajar 7 días.
CREATE TABLE exportaciones (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  formato text NOT NULL CHECK (formato IN ('xlsx', 'csv')),
  estado text NOT NULL DEFAULT 'pendiente' CHECK (estado IN ('pendiente', 'lista', 'fallida', 'vencida')),
  archivo text,
  tamano bigint,
  error text,
  pedida_por text REFERENCES "user"(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  lista_at timestamptz,
  vence_at timestamptz
);
CREATE INDEX exportaciones_created_idx ON exportaciones (created_at DESC);

-- +goose Down
DROP TABLE exportaciones;
