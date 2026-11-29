-- +goose Up
-- Quien baja el catálogo de Moldava deja su nombre y su WhatsApp (la clienta,
-- 28/11/2026: «que nos llegue una notificación así hacemos seguimiento»). Se
-- guardan acá y no solo en el correo: mientras el correo no esté conectado, el
-- aviso no sale, y el pedido no se puede perder. El panel los muestra en
-- Profesionales hasta que alguien los marca como atendidos.
-- +goose StatementBegin
CREATE TABLE pedidos_del_catalogo (
	id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	nombre text NOT NULL,
	telefono text NOT NULL,
	created_at timestamptz NOT NULL DEFAULT now(),
	atendido_at timestamptz,
	atendido_por text REFERENCES "user"(id) ON DELETE SET NULL
);
-- +goose StatementEnd
-- +goose StatementBegin
CREATE INDEX pedidos_del_catalogo_pendientes_idx ON pedidos_del_catalogo (created_at DESC) WHERE atendido_at IS NULL;
-- +goose StatementEnd

-- +goose Down
DROP TABLE pedidos_del_catalogo;
