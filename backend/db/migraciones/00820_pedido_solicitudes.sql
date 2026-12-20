-- +goose Up
-- «Quiere cambiar la dirección o cancelar» (casos, 30): lo que el cliente
-- pide desde el seguimiento de un pedido que todavía no salió. No cambia el
-- pedido solo: al personal le llega el aviso y lo resuelve desde la ficha
-- (la cancelación de algo pagado sigue el camino del reintegro).
CREATE TABLE pedido_solicitudes (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  order_id uuid NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
  tipo text NOT NULL CHECK (tipo IN ('direccion', 'cancelar')),
  -- La dirección nueva (solo en «direccion»).
  direccion text,
  motivo text,
  estado text NOT NULL DEFAULT 'pendiente' CHECK (estado IN ('pendiente', 'hecha', 'descartada')),
  created_at timestamp with time zone NOT NULL DEFAULT now(),
  resuelta_at timestamp with time zone,
  resuelta_por text REFERENCES "user"(id) ON DELETE SET NULL
);

-- Una sola abierta de cada tipo por pedido: pedirlo dos veces la corrige.
CREATE UNIQUE INDEX pedido_solicitudes_abierta_idx ON pedido_solicitudes (order_id, tipo) WHERE estado = 'pendiente';
CREATE INDEX pedido_solicitudes_pendientes_idx ON pedido_solicitudes (created_at) WHERE estado = 'pendiente';

-- +goose Down
DROP TABLE pedido_solicitudes;
