-- +goose Up
-- La hoja de ruta del reparto (manual, 28/11/2026): un viaje es un día, un
-- chofer y un camión con sus paradas en orden. Un pedido va en un solo viaje
-- a la vez: si no se pudo entregar, se lo saca del viejo y se lo suma a otro.
-- +goose StatementBegin
CREATE TABLE viajes_de_reparto (
	id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	fecha date NOT NULL,
	chofer text NOT NULL DEFAULT '',
	vehiculo text NOT NULL DEFAULT '',
	creado_por text REFERENCES "user"(id),
	created_at timestamptz NOT NULL DEFAULT now(),
	updated_at timestamptz NOT NULL DEFAULT now()
);
-- +goose StatementEnd
-- +goose StatementBegin
CREATE INDEX viajes_de_reparto_fecha_idx ON viajes_de_reparto (fecha);
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TABLE paradas_de_reparto (
	viaje_id uuid NOT NULL REFERENCES viajes_de_reparto(id) ON DELETE CASCADE,
	order_id uuid NOT NULL UNIQUE REFERENCES orders(id) ON DELETE CASCADE,
	orden int NOT NULL,
	PRIMARY KEY (viaje_id, order_id)
);
-- +goose StatementEnd

-- +goose Down
DROP TABLE paradas_de_reparto;
DROP TABLE viajes_de_reparto;
