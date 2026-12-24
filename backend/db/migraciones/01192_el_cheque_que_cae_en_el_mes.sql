-- +goose Up
-- El cheque del mostrador: se fija lo que cae en el mes que se cierra.
-- Ver docs/volumen.md, «Un mes cerrado no cambia». Una revisión de la 01180
-- encontró caminos en los que el mes cerrado quedaba quieto pero el abierto
-- contaba de más, o en los que el mes cerrado igual cambiaba. En producción
-- no hay meses cerrados todavía: esto corrige las funciones y suma columnas,
-- sin datos que mover.

-- ── El cheque del mostrador: se fija lo que cae en el mes que se cierra ───
--
-- La 01180 fijaba, al cerrar un mes, cada cambio de estado de ese mes con la
-- fecha que tenía, aunque esa fecha (la de la primera factura del pedido)
-- cayera en el mes abierto; y el ajuste iba en la fecha que tendría hoy. Con
-- la factura sin CAE emitida en el mes abierto y dada de baja después, la de
-- hoy volvía a la del cambio de estado, en el mes cerrado: el ajuste entraba
-- en él.
--
-- Ahora:
--   - la fecha de hoy de un cambio de estado del mostrador nunca cae en un
--     mes cerrado (fragmentos.FechaDelChequeSinFijar la corre al primer
--     instante abierto);
--   - al cerrar un mes se fija solo lo que hoy cae en ese mes (fecha y
--     circuito); lo que cae después sigue vivo;
--   - lo fijado cuyo circuito de hoy es otro se ajusta en la fecha de hoy
--     (un mes abierto): lo fijado al revés y lo de hoy. Al cerrar el mes de
--     ese ajuste, el ajuste queda fijado (ajustes_fijados: [{at, circuito}],
--     en orden) y el próximo, si hay, sale del último fijado;
--   - reabrir un mes suelta lo fijado en él.
ALTER TABLE cheque_estados ADD COLUMN ajustes_fijados jsonb;

-- La fecha de hoy (sin correr) y el circuito de hoy de un cambio de estado
-- de un cheque del mostrador: las de fragmentos.FechaDelChequeSinFijar y
-- CircuitoDelCheque, para los triggers.
-- +goose StatementBegin
CREATE FUNCTION fecha_viva_del_cheque(order_payment uuid, at timestamptz) RETURNS timestamptz LANGUAGE sql STABLE AS $$
	SELECT greatest(at, coalesce((SELECT least(cfi.created_at, cfi.fecha_emision) FROM order_payments cop JOIN invoices cfi ON cfi.order_id = cop.order_id
	               WHERE cop.id = order_payment AND cfi.tipo::text LIKE 'factura%' AND cfi.estado <> 'borrador'
	                 AND cfi.cae_ambiente IS DISTINCT FROM 'homologacion'
	               ORDER BY cfi.created_at, cfi.id LIMIT 1), at));
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION circuito_vivo_del_cheque(order_payment uuid) RETURNS text LANGUAGE sql STABLE AS $$
	SELECT CASE WHEN EXISTS (SELECT 1 FROM order_payments cop JOIN invoices cfi ON cfi.order_id = cop.order_id
	               WHERE cop.id = order_payment AND cfi.tipo::text LIKE 'factura%' AND cfi.estado <> 'borrador'
	                 AND cfi.cae_ambiente IS DISTINCT FROM 'homologacion')
	    OR EXISTS (SELECT 1 FROM site_settings crg WHERE crg.clave = 'cobro_antes_de_facturar' AND crg.valor = 'anticipos')
	  THEN 'blanco' ELSE 'negro' END;
$$;
-- +goose StatementEnd

-- Al cerrar un mes (BEFORE INSERT: el mes todavía no figura cerrado, y
-- primer_instante_abierto da la fecha que tiene hoy lo que cae en él).
-- +goose StatementBegin
CREATE FUNCTION fijar_al_cerrar_el_mes() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF EXISTS (SELECT 1 FROM meses_cerrados m WHERE m.mes = NEW.mes) THEN
		-- Ya estaba cerrado (CerrarElMes con ON CONFLICT DO NOTHING).
		RETURN NEW;
	END IF;
	-- Lo que hoy cae en este mes, sin fijar: se fija como está.
	UPDATE cheque_estados e SET asentado_at = x.fecha, asentado_circuito = x.circuito
	FROM (SELECT e2.id, primer_instante_abierto(fecha_viva_del_cheque(c.order_payment_id, e2.at)) AS fecha,
	             circuito_vivo_del_cheque(c.order_payment_id) AS circuito
	      FROM cheque_estados e2 JOIN cheques c ON c.id = e2.cheque_id
	      WHERE c.order_payment_id IS NOT NULL AND e2.asentado_at IS NULL AND mes_de_instante(e2.at) <= NEW.mes) x
	WHERE e.id = x.id AND mes_de_instante(x.fecha) = NEW.mes;
	-- Lo fijado cuyo ajuste cae en este mes: el ajuste queda fijado.
	UPDATE cheque_estados e SET ajustes_fijados = coalesce(e.ajustes_fijados, '[]'::jsonb)
	    || jsonb_build_array(jsonb_build_object('at', x.fecha, 'circuito', x.circuito))
	FROM (SELECT e2.id, primer_instante_abierto(fecha_viva_del_cheque(c.order_payment_id, e2.at)) AS fecha,
	             circuito_vivo_del_cheque(c.order_payment_id) AS circuito,
	             coalesce(e2.ajustes_fijados -> -1 ->> 'circuito', e2.asentado_circuito) AS vigente
	      FROM cheque_estados e2 JOIN cheques c ON c.id = e2.cheque_id
	      WHERE c.order_payment_id IS NOT NULL AND e2.asentado_at IS NOT NULL) x
	WHERE e.id = x.id AND x.circuito IS DISTINCT FROM x.vigente AND mes_de_instante(x.fecha) = NEW.mes;
	RETURN NEW;
END $$;
-- +goose StatementEnd

-- Reabrir un mes suelta lo fijado de los cheques en él: los ajustes fijados
-- en ese mes, y lo fijado en ese mes (salvo que tenga ajustes fijados en otro
-- mes cerrado después, que salen de él).
-- +goose StatementBegin
CREATE FUNCTION soltar_al_reabrir_el_mes() RETURNS trigger LANGUAGE plpgsql AS $$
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

DROP TRIGGER meses_cerrados_fijan_cheques ON meses_cerrados;
DROP FUNCTION fijar_cheques_del_mes();
CREATE TRIGGER meses_cerrados_al_cerrar BEFORE INSERT ON meses_cerrados
	FOR EACH ROW EXECUTE FUNCTION fijar_al_cerrar_el_mes();
CREATE TRIGGER meses_cerrados_al_reabrir AFTER DELETE ON meses_cerrados
	FOR EACH ROW EXECUTE FUNCTION soltar_al_reabrir_el_mes();

-- Lo fijado por la 01180 en un mes que no está cerrado (la fecha de una
-- factura del mes abierto) se suelta.
UPDATE cheque_estados SET asentado_at = NULL, asentado_circuito = NULL
WHERE asentado_at IS NOT NULL AND NOT mes_esta_cerrado(asentado_at);

-- +goose Down
DROP TRIGGER IF EXISTS meses_cerrados_al_reabrir ON meses_cerrados;
DROP TRIGGER IF EXISTS meses_cerrados_al_cerrar ON meses_cerrados;
DROP FUNCTION IF EXISTS soltar_al_reabrir_el_mes();
DROP FUNCTION IF EXISTS fijar_al_cerrar_el_mes();
DROP FUNCTION IF EXISTS circuito_vivo_del_cheque(uuid);
DROP FUNCTION IF EXISTS fecha_viva_del_cheque(uuid, timestamptz);
ALTER TABLE cheque_estados DROP COLUMN IF EXISTS ajustes_fijados;
-- +goose StatementBegin
CREATE FUNCTION fijar_cheques_del_mes() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'INSERT' THEN
		UPDATE cheque_estados e SET asentado_circuito = (CASE WHEN c.order_payment_id IS NULL THEN c.circuito::text
		  WHEN EXISTS (SELECT 1 FROM order_payments cop JOIN invoices cfi ON cfi.order_id = cop.order_id
		               WHERE cop.id = c.order_payment_id AND cfi.tipo::text LIKE 'factura%' AND cfi.estado <> 'borrador'
		                 AND cfi.cae_ambiente IS DISTINCT FROM 'homologacion')
		    OR EXISTS (SELECT 1 FROM site_settings crg WHERE crg.clave = 'cobro_antes_de_facturar' AND crg.valor = 'anticipos')
		  THEN 'blanco' ELSE 'negro' END), asentado_at = (CASE WHEN c.order_payment_id IS NULL THEN e.at
		  ELSE greatest(e.at, coalesce((SELECT least(cfi.created_at, cfi.fecha_emision) FROM order_payments cop JOIN invoices cfi ON cfi.order_id = cop.order_id
		               WHERE cop.id = c.order_payment_id AND cfi.tipo::text LIKE 'factura%' AND cfi.estado <> 'borrador'
		                 AND cfi.cae_ambiente IS DISTINCT FROM 'homologacion'
		               ORDER BY cfi.created_at, cfi.id LIMIT 1), e.at)) END)
		FROM cheques c
		WHERE c.id = e.cheque_id AND c.order_payment_id IS NOT NULL AND e.asentado_at IS NULL AND mes_de_instante(e.at) <= NEW.mes;
	ELSE
		UPDATE cheque_estados e SET asentado_at = NULL, asentado_circuito = NULL WHERE e.asentado_at IS NOT NULL AND mes_de_instante(e.at) = OLD.mes;
	END IF;
	RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE TRIGGER meses_cerrados_fijan_cheques AFTER INSERT OR DELETE ON meses_cerrados
	FOR EACH ROW EXECUTE FUNCTION fijar_cheques_del_mes();
