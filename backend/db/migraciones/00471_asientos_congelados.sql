-- +goose Up
-- Los asientos de un mes cerrado, tal como estaban al cerrarlo (repasada
-- contable, entrega A: «el pasado no cambia»). Se calculaban al vuelo cada
-- vez: una regla o un dato de configuración cambiado después movía los
-- asientos de un mes que el estudio ya tenía. Reabrir el mes los borra (el
-- cascade): el mes vuelve a calcularse y al cerrarlo de nuevo se congela otra
-- vez.
CREATE TABLE asientos_congelados (
	mes text PRIMARY KEY REFERENCES meses_cerrados(mes) ON DELETE CASCADE,
	asientos jsonb NOT NULL,
	created_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE asientos_congelados;
