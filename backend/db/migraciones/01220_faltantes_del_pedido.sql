-- +goose Up
-- El faltante desde el pedido (la jornada del depósito, 27/12/2026).
--
-- El depósito, preparando un pedido, descubre que falta algo: la placa está
-- rota, no está o se había contado mal. Lo que falta estaba reservado para
-- ese mismo pedido, así que el ajuste con motivo «Faltante» no podía bajarlo
-- (no deja el físico por debajo de lo reservado). Un faltante baja juntos el
-- físico y la reserva del renglón, y queda acá esperando mercadería: el
-- pedido no se marca listo ni entrega ese renglón hasta que se resuelve.
--
-- Se resuelve solo cuando entra mercadería de esa medida en esa sucursal
-- (recepción, traslado, ajuste, otra reserva que se libera): la reserva
-- vuelve al renglón, primero el faltante más viejo. O a mano desde el
-- pedido: se cambia por otro producto o se saca el renglón (la corrección o
-- la devolución, que ya existen, consumen el faltante antes que la reserva).
--
-- cantidad es en la unidad del renglón (lo que dice «Qué lleva»: 2 placas, 3
-- medias); repuesto es cuánto de eso ya volvió a reservarse o se resolvió a
-- mano. Abierto mientras repuesto < cantidad.
-- +goose StatementBegin
CREATE TABLE pedido_faltantes (
	id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	order_id uuid NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
	-- El renglón; si una corrección lo quita, el faltante queda cerrado con
	-- su historia.
	order_item_id uuid REFERENCES order_items(id) ON DELETE SET NULL,
	variant_id uuid NOT NULL REFERENCES product_variants(id) ON DELETE RESTRICT,
	branch_id uuid NOT NULL REFERENCES branches(id) ON DELETE RESTRICT,
	descripcion text NOT NULL,
	unidad text NOT NULL,
	cantidad numeric(12, 3) NOT NULL CHECK (cantidad > 0),
	repuesto numeric(12, 3) NOT NULL DEFAULT 0 CHECK (repuesto >= 0),
	-- Cuánto stock (en la unidad de stock) bajó del físico al anotarlo: lo
	-- vendido sin stock no baja nada.
	bajo_del_fisico numeric(12, 3) NOT NULL DEFAULT 0,
	motivo text NOT NULL CHECK (motivo IN ('rota', 'no_esta', 'mal_contado', 'sin_stock')),
	nota text,
	estado text NOT NULL DEFAULT 'abierto' CHECK (estado IN ('abierto', 'repuesto', 'cambiado', 'sacado', 'anulado')),
	-- Cómo se cerró, dicho para el historial («Llegó con el remito 0001-…»).
	resolucion text,
	created_by_user_id text,
	created_at timestamptz NOT NULL DEFAULT now(),
	resuelto_at timestamptz,
	CHECK (repuesto <= cantidad)
);
-- +goose StatementEnd
-- +goose StatementBegin
CREATE INDEX pedido_faltantes_pedido_idx ON pedido_faltantes (order_id);
-- +goose StatementEnd
-- +goose StatementBegin
CREATE INDEX pedido_faltantes_renglon_idx ON pedido_faltantes (order_item_id);
-- +goose StatementEnd
-- Los que esperan una medida en una sucursal, el más viejo primero: es lo
-- que mira cada entrada de mercadería.
-- +goose StatementBegin
CREATE INDEX pedido_faltantes_abiertos_idx ON pedido_faltantes (variant_id, branch_id, created_at) WHERE estado = 'abierto';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE pedido_faltantes;
-- +goose StatementEnd
