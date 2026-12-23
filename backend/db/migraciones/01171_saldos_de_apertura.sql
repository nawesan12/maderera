-- +goose Up
-- Lo que el cierre necesita de la historia, acumulado hasta el fin de un mes
-- cerrado (reportes/saldos.go, docs/volumen.md). Los avisos del cierre (el
-- mayor de Deudores contra el listado, la Caja, el Banco o los Valores en
-- negativo) y la regla «deposito_de_efectivo» en «lo_que_hay» sumaban los
-- asientos desde el principio de los tiempos en cada vista: con un año,
-- 3,5 s, y crecía con cada año. Ahora suman desde el último mes cerrado.
--
-- No es la verdad de nada: es un atajo de cálculo, la suma tal como la haría
-- el código que la guardó, y se descarta sola (huella) si cambió algo que la
-- mueve: el binario, una regla, un mes reabierto y vuelto a cerrar, o algo
-- cargado después con fecha de antes. Reabrir el mes la borra (cascade).
CREATE TABLE saldos_de_apertura (
	mes text PRIMARY KEY REFERENCES meses_cerrados(mes) ON DELETE CASCADE,
	huella text NOT NULL,
	-- Las sumas en JSON de texto (no jsonb): el float64 vuelve con los
	-- mismos bits que se guardaron.
	saldos json NOT NULL,
	created_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS saldos_de_apertura;
