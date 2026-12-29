-- +goose Up
-- Lo de un mes cerrado sale de lo que se congeló al cerrarlo, no de
-- recalcularlo (revisión del 29/12/2026, reportes/congelados.go).
--
-- Cambiar cómo se reparte un cobro (el 29/12, el cobro sin recibo antes de
-- la factura del mismo instante) armaba distinto un mes ya cerrado, en
-- silencio: los asientos del paquete seguían congelados, pero lo acumulado
-- de los meses cerrados (saldos_de_apertura llevaba el sha del binario) y
-- los deudores del paquete se recalculaban con el motor nuevo. El estudio
-- recibía la misma aplicación de anticipo dos veces.
--
-- paquetes_congelados son las planillas del paquete del mes tal como
-- estaban al cerrarlo (los deudores con sus anticipos sin aplicar, las
-- cuentas a pagar, todo): armado de nuevo, el paquete de un mes cerrado es
-- el que se le mandó al estudio.
CREATE TABLE paquetes_congelados (
	mes text PRIMARY KEY REFERENCES meses_cerrados(mes) ON DELETE CASCADE,
	-- [{nombre, hoja, csv}] en JSON de texto: vuelve tal cual.
	archivos json NOT NULL,
	created_at timestamptz NOT NULL DEFAULT now()
);

-- revision_de_cerrados es, de cada mes cerrado, lo que daría recalcularlo
-- con esta versión, cuenta por cuenta, al lado de lo congelado: el aviso
-- «El mes X cerró distinto de cómo lo calcula esta versión» y el ajuste que
-- lleva esa diferencia al primer mes abierto. Es un atajo de cálculo como
-- saldos_de_apertura: la huella (el binario, las reglas, los cierres, lo
-- cargado después con fecha de antes) lo descarta solo.
CREATE TABLE revision_de_cerrados (
	mes text PRIMARY KEY REFERENCES meses_cerrados(mes) ON DELETE CASCADE,
	huella text NOT NULL,
	-- {"blanco|1.1.03": 123.45, ...}: el movimiento del mes de cada cuenta.
	recalculado json NOT NULL,
	-- Lo congelado sin el ajuste de los meses de antes, y el ajuste solo.
	congelado json NOT NULL,
	ajustado json NOT NULL,
	created_at timestamptz NOT NULL DEFAULT now()
);

-- Lo guardado hasta ahora se armaba recalculando: se arma de nuevo, desde
-- lo congelado.
DELETE FROM saldos_de_apertura;

-- +goose Down
DROP TABLE IF EXISTS revision_de_cerrados;
DROP TABLE IF EXISTS paquetes_congelados;
