-- +goose Up
-- Lo que llega tarde a un turno de caja arqueado no entra dos veces.
-- Ver docs/volumen.md, «Un mes cerrado no cambia». Una revisión de la 01180
-- encontró caminos en los que el mes cerrado quedaba quieto pero el abierto
-- contaba de más, o en los que el mes cerrado igual cambiaba. En producción
-- no hay meses cerrados todavía: esto corrige las funciones y suma columnas,
-- sin datos que mover.

-- ── La caja: la hora de verdad no se pisa ────────────────────────────────
--
-- La 01180 corría declarado_at (y created_at) del movimiento que llega
-- tarde al primer mes abierto. Pero el arqueo cuenta el ingreso tardío por
-- su hora de verdad (declarado_at <= cerrada_at: la plata estaba en el cajón
-- cuando se contó), así que con la hora corrida el turno del mes cerrado
-- quedaba con un sobrante que no era tal y el cobro volvía a entrar a Caja
-- en el mes abierto: la venta de la cola, el ingreso sin conexión
-- (MovimientoDiferido), la venta y el recibo asignados al turno después
-- (AsignarVentaAlTurno, AsignarReciboAlTurno) estaban dos veces en Caja.
--
-- Ahora created_at y declarado_at son las de verdad (la pantalla de la caja
-- y el arqueo las usan como siempre) y asentado_at es la fecha con la que el
-- movimiento entra a los asientos: nula, salvo que su hora caiga en un mes
-- cerrado, que es el primer instante abierto. El asiento del arqueo de ese
-- turno no lo cuenta (queda como se le mandó al estudio) y en asentado_at va
-- un «Ajuste del arqueo de un mes cerrado» por lo que el ingreso tardío
-- explica del sobrante o faltante (reportes.asientosDeCaja).
ALTER TABLE cash_movements ADD COLUMN asentado_at timestamptz;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION mes_cerrado_caja() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF mes_esta_cerrado(NEW.created_at) OR mes_esta_cerrado(NEW.declarado_at) THEN
		NEW.asentado_at := primer_instante_abierto(least(NEW.created_at, coalesce(NEW.declarado_at, NEW.created_at)));
	END IF;
	RETURN NEW;
END $$;
-- +goose StatementEnd

CREATE INDEX cash_movements_asentado_idx ON cash_movements (asentado_at) WHERE asentado_at IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS cash_movements_asentado_idx;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION mes_cerrado_caja() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF mes_esta_cerrado(NEW.created_at) THEN NEW.created_at := primer_instante_abierto(NEW.created_at); END IF;
	IF mes_esta_cerrado(NEW.declarado_at) THEN NEW.declarado_at := primer_instante_abierto(NEW.declarado_at); END IF;
	RETURN NEW;
END $$;
-- +goose StatementEnd
ALTER TABLE cash_movements DROP COLUMN IF EXISTS asentado_at;
