-- +goose Up
-- El aumento del 1.º cargado con tiempo (casos de la tercera tanda, 56): un
-- ajuste masivo de precios que entra solo el día y la hora elegidos. Guarda
-- el pedido tal como lo arma la pantalla (porcentaje, filtros, lista, base y
-- redondeo) y lo aplica el worker con el mismo código que el ajuste en el
-- acto. El estado pasa de «programado» a «aplicado» en la misma transacción
-- que cambia los precios: corre una sola vez aunque haya dos workers.
CREATE TABLE ajustes_programados (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  pedido jsonb NOT NULL,
  texto text NOT NULL,
  para timestamptz NOT NULL,
  estado text NOT NULL DEFAULT 'programado' CHECK (estado IN ('programado', 'aplicado', 'cancelado', 'fallido')),
  resultado text,
  lote_id uuid,
  tocados integer,
  created_by_user_id text REFERENCES "user"(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  aplicado_at timestamptz,
  cancelado_por text REFERENCES "user"(id) ON DELETE SET NULL,
  cancelado_at timestamptz
);
CREATE INDEX ajustes_programados_pendientes_idx ON ajustes_programados (para) WHERE estado = 'programado';

-- +goose Down
DROP TABLE ajustes_programados;
