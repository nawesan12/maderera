-- +goose Up
-- Reabrir un mes devuelve lo que se corrió.
-- Ver docs/volumen.md, «Un mes cerrado no cambia». Una revisión de la 01180
-- encontró caminos en los que el mes cerrado quedaba quieto pero el abierto
-- contaba de más, o en los que el mes cerrado igual cambiaba. En producción
-- no hay meses cerrados todavía: esto corrige las funciones y suma columnas,
-- sin datos que mover.

-- ── Recalcular una fecha de asiento a propósito ───────────────────────────
--
-- Reabrir un mes vuelve a calcular las fechas que se corrieron (abajo). Los
-- triggers que las fijan no dejan mover lo de un mes cerrado, que es justo
-- lo que se quiere al reabrir: con mjbj.recalcular_asiento en «si» (solo en
-- la transacción que reabre) dejan la fecha que se les da.

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION fecha_asiento_del_comprobante() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
	asentado_antes boolean := TG_OP = 'UPDATE' AND OLD.cae IS NOT NULL AND OLD.estado <> 'borrador'
		AND OLD.cae_ambiente IS DISTINCT FROM 'homologacion';
BEGIN
	IF current_setting('mjbj.recalcular_asiento', true) = 'si' THEN
		RETURN NEW;
	END IF;
	IF NEW.cae IS NULL OR NEW.estado = 'borrador' OR NEW.cae_ambiente IS NOT DISTINCT FROM 'homologacion' THEN
		-- Sin asiento todavía: sigue a su fecha.
		NEW.fecha_asiento := NEW.fecha_emision;
	ELSIF asentado_antes THEN
		NEW.fecha_asiento := asiento_sin_tocar_lo_cerrado(OLD.fecha_asiento,
			CASE WHEN NEW.fecha_emision IS DISTINCT FROM OLD.fecha_emision THEN NEW.fecha_emision ELSE OLD.fecha_asiento END);
	ELSE
		-- Recién asentado (el CAE, o el alta ya con CAE).
		NEW.fecha_asiento := primer_instante_abierto(NEW.fecha_emision);
	END IF;
	RETURN NEW;
END $$;
-- +goose StatementEnd

-- El cobro sin recibo, igual (la 01191 con el atajo).
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION fecha_asiento_del_cobro() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
	nueva timestamptz;
	asentado_antes boolean := TG_OP = 'UPDATE' AND OLD.estado IN ('aprobado', 'reintegrado');
	reintegro timestamptz;
BEGIN
	IF current_setting('mjbj.recalcular_asiento', true) = 'si' THEN
		RETURN NEW;
	END IF;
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

-- ── Reabrir un mes devuelve lo que se corrió ─────────────────────────────
--
-- Reabrir es lo que hace el contador para rectificar el mes (la pregunta
-- abierta: rectificar o asentar en el abierto, docs/volumen.md). Lo que se
-- corrió al mes siguiente por haber llegado tarde a este, y lo que se quedó
-- en este aunque su fecha ya era otra, vuelve a la fecha que tendría sin el
-- cierre: las facturas y notas (fecha_asiento), los cobros sin recibo
-- (asentado_at), los tramos de las devoluciones y los movimientos de caja.
-- Siempre que su mes de ahora siga abierto: lo que ya cayó en otro mes
-- cerrado se queda. Y lo fijado de los cheques en este mes se suelta.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION soltar_al_reabrir_el_mes() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
	inicio timestamptz := (OLD.mes || '-01')::timestamp AT TIME ZONE 'America/Argentina/Buenos_Aires';
	fin timestamptz := ((OLD.mes || '-01')::timestamp + interval '1 month') AT TIME ZONE 'America/Argentina/Buenos_Aires';
BEGIN
	PERFORM set_config('mjbj.recalcular_asiento', 'si', true);

	UPDATE invoices i SET fecha_asiento = primer_instante_abierto(i.fecha_emision)
	WHERE ((i.fecha_emision >= inicio AND i.fecha_emision < fin) OR (i.fecha_asiento >= inicio AND i.fecha_asiento < fin))
	  AND i.cae IS NOT NULL AND i.estado <> 'borrador' AND i.cae_ambiente IS DISTINCT FROM 'homologacion'
	  AND i.fecha_asiento IS DISTINCT FROM primer_instante_abierto(i.fecha_emision)
	  AND NOT mes_esta_cerrado(i.fecha_asiento);

	UPDATE payments p SET asentado_at = primer_instante_abierto(fecha_viva_del_cobro(p))
	WHERE p.asentado_at >= inicio AND p.estado IN ('aprobado', 'reintegrado')
	  AND (p.asentado_at < fin OR (fecha_viva_del_cobro(p) >= inicio AND fecha_viva_del_cobro(p) < fin))
	  AND p.asentado_at IS DISTINCT FROM primer_instante_abierto(fecha_viva_del_cobro(p))
	  AND NOT mes_esta_cerrado(p.asentado_at);

	UPDATE payment_refunds t SET asentado_at = CASE WHEN mes_esta_cerrado(x.viva) THEN primer_instante_abierto(x.viva) END
	FROM (SELECT t2.id, greatest(t2.created_at, coalesce((SELECT dn.fecha_emision FROM devoluciones dd JOIN invoices dn ON dn.id = dd.nota_id
	                                                      WHERE dd.id = t2.devolucion_id), t2.created_at)) AS viva
	      FROM payment_refunds t2 WHERE t2.asentado_at IS NOT NULL) x
	WHERE t.id = x.id AND NOT mes_esta_cerrado(t.asentado_at)
	  AND ((t.asentado_at >= inicio AND t.asentado_at < fin) OR (x.viva >= inicio AND x.viva < fin));

	UPDATE cash_movements m SET asentado_at = CASE WHEN mes_esta_cerrado(m.created_at) OR mes_esta_cerrado(m.declarado_at)
	    THEN primer_instante_abierto(least(m.created_at, coalesce(m.declarado_at, m.created_at))) END
	WHERE m.asentado_at IS NOT NULL AND NOT mes_esta_cerrado(m.asentado_at)
	  AND ((m.created_at >= inicio AND m.created_at < fin) OR (m.declarado_at >= inicio AND m.declarado_at < fin));

	PERFORM set_config('mjbj.recalcular_asiento', 'no', true);

	-- Los cheques: los ajustes fijados en este mes se sueltan, y lo fijado
	-- en este mes también (salvo que tenga ajustes fijados en otro mes
	-- cerrado después, que salen de él).
	UPDATE cheque_estados e SET ajustes_fijados = (SELECT jsonb_agg(a ORDER BY n) FROM jsonb_array_elements(e.ajustes_fijados) WITH ORDINALITY x(a, n)
	                                               WHERE mes_de_instante((a ->> 'at')::timestamptz) <> OLD.mes)
	WHERE e.ajustes_fijados IS NOT NULL AND EXISTS (SELECT 1 FROM jsonb_array_elements(e.ajustes_fijados) a
	                                                WHERE mes_de_instante((a ->> 'at')::timestamptz) = OLD.mes);
	UPDATE cheque_estados e SET asentado_at = NULL, asentado_circuito = NULL
	WHERE e.asentado_at >= inicio AND e.asentado_at < fin AND e.ajustes_fijados IS NULL;
	RETURN OLD;
END $$;
-- +goose StatementEnd

-- +goose Down
-- Reabrir un mes suelta lo fijado de los cheques en él: los ajustes fijados
-- en ese mes, y lo fijado en ese mes (salvo que tenga ajustes fijados en otro
-- mes cerrado después, que salen de él).
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION soltar_al_reabrir_el_mes() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
	inicio timestamptz := (OLD.mes || '-01')::timestamp AT TIME ZONE 'America/Argentina/Buenos_Aires';
	fin timestamptz := ((OLD.mes || '-01')::timestamp + interval '1 month') AT TIME ZONE 'America/Argentina/Buenos_Aires';
BEGIN
	UPDATE cheque_estados e SET ajustes_fijados = (SELECT jsonb_agg(a ORDER BY n) FROM jsonb_array_elements(e.ajustes_fijados) WITH ORDINALITY x(a, n)
	                                               WHERE mes_de_instante((a ->> 'at')::timestamptz) <> OLD.mes)
	WHERE e.ajustes_fijados IS NOT NULL AND EXISTS (SELECT 1 FROM jsonb_array_elements(e.ajustes_fijados) a
	                                                WHERE mes_de_instante((a ->> 'at')::timestamptz) = OLD.mes);
	UPDATE cheque_estados e SET asentado_at = NULL, asentado_circuito = NULL
	WHERE e.asentado_at >= inicio AND e.asentado_at < fin AND e.ajustes_fijados IS NULL;
	RETURN OLD;
END $$;
-- +goose StatementEnd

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

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION fecha_asiento_del_comprobante() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
	asentado_antes boolean := TG_OP = 'UPDATE' AND OLD.cae IS NOT NULL AND OLD.estado <> 'borrador'
		AND OLD.cae_ambiente IS DISTINCT FROM 'homologacion';
BEGIN
	IF NEW.cae IS NULL OR NEW.estado = 'borrador' OR NEW.cae_ambiente IS NOT DISTINCT FROM 'homologacion' THEN
		NEW.fecha_asiento := NEW.fecha_emision;
	ELSIF asentado_antes THEN
		NEW.fecha_asiento := asiento_sin_tocar_lo_cerrado(OLD.fecha_asiento,
			CASE WHEN NEW.fecha_emision IS DISTINCT FROM OLD.fecha_emision THEN NEW.fecha_emision ELSE OLD.fecha_asiento END);
	ELSE
		NEW.fecha_asiento := primer_instante_abierto(NEW.fecha_emision);
	END IF;
	RETURN NEW;
END $$;
-- +goose StatementEnd
