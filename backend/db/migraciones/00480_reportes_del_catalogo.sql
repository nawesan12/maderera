-- +goose Up
-- El reporte de los lunes con quienes bajaron el catálogo de Moldava (la
-- clienta, 8/12/2026: «cada semana, por mail y en el panel»). Una fila por
-- semana reportada, con el lunes que la abre: la tarea toma la semana
-- insertando acá antes de mandar nada, así que si corre dos veces (otro
-- worker, un reintento, una corrida que quedó colgada) la segunda no
-- encuentra qué tomar y no manda un segundo correo ni deja otro aviso.
-- +goose StatementBegin
CREATE TABLE reportes_del_catalogo (
	semana date PRIMARY KEY,
	personas integer NOT NULL,
	created_at timestamptz NOT NULL DEFAULT now()
);
-- +goose StatementEnd
-- El listado del panel filtra por fecha, atendidos o no: el índice de la
-- 00472 es solo de los pendientes.
-- +goose StatementBegin
CREATE INDEX pedidos_del_catalogo_fecha_idx ON pedidos_del_catalogo (created_at);
-- +goose StatementEnd

-- +goose Down
DROP INDEX pedidos_del_catalogo_fecha_idx;
DROP TABLE reportes_del_catalogo;
