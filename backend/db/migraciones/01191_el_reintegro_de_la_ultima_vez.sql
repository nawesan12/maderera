-- +goose Up
-- El reintegro es el de la última vez.
-- Ver docs/volumen.md, «Un mes cerrado no cambia». Una revisión de la 01180
-- encontró caminos en los que el mes cerrado quedaba quieto pero el abierto
-- contaba de más, o en los que el mes cerrado igual cambiaba. En producción
-- no hay meses cerrados todavía: esto corrige las funciones y suma columnas,
-- sin datos que mover.

-- La fecha del cobro sin recibo, viva: lo acreditado (Mercado Pago), la
-- venta del mostrador (cobrada_at de la que llegó sin conexión, o su alta),
-- lo conciliado o el alta del pago. La misma de la 01180.
-- +goose StatementBegin
CREATE FUNCTION fecha_viva_del_cobro(p payments) RETURNS timestamptz LANGUAGE sql STABLE AS $$
	SELECT coalesce(p.acreditado_at,
		CASE WHEN p.proveedor = 'mostrador' AND p.order_id IS NOT NULL
		  THEN (SELECT coalesce(o.cobrada_at, o.created_at) FROM orders o WHERE o.id = p.order_id) END,
		p.conciliado_at, p.created_at);
$$;
-- +goose StatementEnd

-- ── El reintegro: el de la última vez ────────────────────────────────────
--
-- reintegrado_at se fijaba la primera vez que el pago pasaba a reintegrado y
-- no se limpiaba al volver a aprobado: el pago reintegrado, reaplicado y
-- reintegrado de nuevo quedaba con la fecha del primero, que podía ser de un
-- mes ya cerrado (y el reintegro de hoy entraba en él). Ahora, al salir de
-- reintegrado se borra, y al entrar se fija de nuevo, en el primer mes
-- abierto. Los que la leen (TarjetasSinLiquidar, reparto.go, asientosDeCobroEn)
-- ya la miraban solo con el pago en reintegrado.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION fecha_asiento_del_cobro() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
	nueva timestamptz;
	asentado_antes boolean := TG_OP = 'UPDATE' AND OLD.estado IN ('aprobado', 'reintegrado');
	reintegro timestamptz;
BEGIN
	nueva := fecha_viva_del_cobro(NEW);
	IF asentado_antes THEN
		NEW.asentado_at := asiento_sin_tocar_lo_cerrado(OLD.asentado_at, nueva);
	ELSIF NEW.estado IN ('aprobado', 'reintegrado') THEN
		NEW.asentado_at := primer_instante_abierto(nueva);
	ELSE
		-- Sin asiento todavía (pendiente, rechazado): sigue a sus fechas.
		NEW.asentado_at := nueva;
	END IF;

	IF NEW.estado <> 'reintegrado' THEN
		NEW.reintegrado_at := NULL;
	ELSIF NEW.reintegrado_at IS NULL OR (TG_OP = 'UPDATE' AND OLD.estado <> 'reintegrado') THEN
		-- Cada vez que pasa a reintegrado: el updated_at que trae el UPDATE
		-- (o el alta), o ahora.
		reintegro := CASE WHEN TG_OP = 'INSERT' THEN coalesce(NEW.updated_at, now())
			WHEN NEW.updated_at IS DISTINCT FROM OLD.updated_at THEN NEW.updated_at ELSE now() END;
		NEW.reintegrado_at := primer_instante_abierto(reintegro);
	ELSIF TG_OP = 'UPDATE' AND NEW.reintegrado_at IS DISTINCT FROM OLD.reintegrado_at AND OLD.reintegrado_at IS NOT NULL THEN
		NEW.reintegrado_at := asiento_sin_tocar_lo_cerrado(OLD.reintegrado_at, NEW.reintegrado_at);
	END IF;
	RETURN NEW;
END $$;
-- +goose StatementEnd

-- Lo que quedó con la fecha de un reintegro anterior (sin el trigger: la
-- fecha de asiento de esos pagos no se toca).
ALTER TABLE payments DISABLE TRIGGER payments_fecha_asiento;
UPDATE payments SET reintegrado_at = NULL WHERE estado <> 'reintegrado' AND reintegrado_at IS NOT NULL;
ALTER TABLE payments ENABLE TRIGGER payments_fecha_asiento;

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION fecha_asiento_del_cobro() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
	nueva timestamptz := NEW.acreditado_at;
	asentado_antes boolean := TG_OP = 'UPDATE' AND OLD.estado IN ('aprobado', 'reintegrado');
	reintegro timestamptz;
BEGIN
	IF nueva IS NULL AND NEW.proveedor = 'mostrador' AND NEW.order_id IS NOT NULL THEN
		SELECT coalesce(o.cobrada_at, o.created_at) INTO nueva FROM orders o WHERE o.id = NEW.order_id;
	END IF;
	nueva := coalesce(nueva, NEW.conciliado_at, NEW.created_at);
	IF asentado_antes THEN
		NEW.asentado_at := asiento_sin_tocar_lo_cerrado(OLD.asentado_at, nueva);
	ELSIF NEW.estado IN ('aprobado', 'reintegrado') THEN
		NEW.asentado_at := primer_instante_abierto(nueva);
	ELSE
		NEW.asentado_at := nueva;
	END IF;
	IF NEW.estado = 'reintegrado' AND NEW.reintegrado_at IS NULL THEN
		reintegro := CASE WHEN TG_OP = 'INSERT' THEN coalesce(NEW.updated_at, now())
			WHEN NEW.updated_at IS DISTINCT FROM OLD.updated_at THEN NEW.updated_at ELSE now() END;
		NEW.reintegrado_at := primer_instante_abierto(reintegro);
	ELSIF TG_OP = 'UPDATE' AND NEW.reintegrado_at IS DISTINCT FROM OLD.reintegrado_at AND OLD.reintegrado_at IS NOT NULL THEN
		NEW.reintegrado_at := asiento_sin_tocar_lo_cerrado(OLD.reintegrado_at, NEW.reintegrado_at);
	END IF;
	RETURN NEW;
END $$;
-- +goose StatementEnd
DROP FUNCTION IF EXISTS fecha_viva_del_cobro(payments);
