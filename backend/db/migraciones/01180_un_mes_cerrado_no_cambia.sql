-- +goose Up
-- Un mes cerrado no cambia (docs/volumen.md, «Un mes cerrado no cambia»).
--
-- Los triggers de la 00221 frenan lo que se carga con fecha de un mes
-- cerrado desde una pantalla (gastos, compras, pagos, la anulación de un
-- recibo). Pero había escrituras que llegan tarde y no se pueden frenar
-- porque ya pasaron —la venta sin conexión que sincroniza días después, el
-- CAE que ARCA otorgó y no llegó a guardarse, el aviso de Mercado Pago— y
-- fechas de asiento que salían de columnas que cambian después (el
-- reintegro con payments.updated_at, que toca cualquier UPDATE; el tramo de
-- una devolución con la fecha de su nota, que se mueve al llegar el CAE).
-- Cada una cambiaba los asientos de un mes que el estudio ya tenía, sin que
-- nadie lo viera: lo congelado (asientos_congelados) y lo recalculado
-- dejaban de coincidir, y lo que llegaba tarde no estaba en ningún archivo.
--
-- La regla es la de la 00320 con la venta: **lo que llega tarde va al
-- primer mes abierto** (primer_instante_abierto), y **lo que ya cayó en un
-- mes cerrado se queda ahí**. Cada hecho que se asienta guarda su fecha de
-- asiento, fijada cuando pasa: no se recalcula de columnas que cambian.

-- El mes argentino de t está cerrado.
-- +goose StatementBegin
CREATE FUNCTION mes_esta_cerrado(t timestamptz) RETURNS boolean LANGUAGE sql STABLE AS $$
	SELECT t IS NOT NULL AND EXISTS (SELECT 1 FROM meses_cerrados m WHERE m.mes = mes_de_instante(t));
$$;
-- +goose StatementEnd

-- La fecha de asiento de un hecho que antes tenía `vieja` y ahora tiene
-- `nueva`: si la vieja ya estaba en un mes cerrado (y se asentaba), se queda;
-- si no, la nueva, corrida al primer mes abierto si cae en uno cerrado.
-- +goose StatementBegin
CREATE FUNCTION asiento_sin_tocar_lo_cerrado(vieja timestamptz, nueva timestamptz) RETURNS timestamptz LANGUAGE sql STABLE AS $$
	SELECT CASE
		WHEN vieja IS NOT DISTINCT FROM nueva THEN nueva
		WHEN mes_esta_cerrado(vieja) THEN vieja
		ELSE primer_instante_abierto(nueva) END;
$$;
-- +goose StatementEnd

-- ── Las facturas y notas: la fecha de ARCA y la del asiento ──────────────
--
-- fecha_emision es la de ARCA (libro IVA, QR, PDF): no se toca. El asiento
-- va con fecha_asiento: la misma, salvo que el comprobante reciba el CAE
-- cuando su mes ya está cerrado (el CAE recuperado de ARCA con la fecha
-- original, facturacion.recuperar). Entonces el asiento va al primer mes
-- abierto y el cierre lo avisa («CAE después del cierre»): el estudio decide
-- si rectifica el mes (pregunta abierta, docs/CONTADOR-SIN-CAE.md).
ALTER TABLE invoices ADD COLUMN fecha_asiento timestamptz;
-- Lo que ya está: la misma fecha, salvo el CAE que llegó (arca_log) después
-- de cerrado su mes, que no estaba en el archivo de ese mes ni en ningún
-- otro.
UPDATE invoices i SET fecha_asiento = CASE
	WHEN i.cae IS NOT NULL AND i.estado <> 'borrador' AND i.cae_ambiente IS DISTINCT FROM 'homologacion'
	  AND EXISTS (SELECT 1 FROM meses_cerrados m WHERE m.mes = mes_de_instante(i.fecha_emision)
	    AND m.cerrado_at < (SELECT max(l.created_at) FROM arca_log l WHERE l.invoice_id = i.id AND l.exito
	                         AND l.operacion IN ('FECAESolicitar', 'FECompConsultar')))
	THEN primer_instante_abierto(i.fecha_emision) ELSE i.fecha_emision END;
ALTER TABLE invoices ALTER COLUMN fecha_asiento SET NOT NULL;

-- +goose StatementBegin
CREATE FUNCTION fecha_asiento_del_comprobante() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
	asentado_antes boolean := TG_OP = 'UPDATE' AND OLD.cae IS NOT NULL AND OLD.estado <> 'borrador'
		AND OLD.cae_ambiente IS DISTINCT FROM 'homologacion';
BEGIN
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
CREATE TRIGGER invoices_fecha_asiento BEFORE INSERT OR UPDATE OF fecha_emision, fecha_asiento, cae, estado, cae_ambiente ON invoices
	FOR EACH ROW EXECUTE FUNCTION fecha_asiento_del_comprobante();

-- ── Los cobros sin recibo: su fecha de asiento ───────────────────────────
--
-- Se calculaba en cada lectura: lo acreditado (Mercado Pago), o la venta
-- del mostrador (cobrada_at de la que llegó sin conexión, o su alta), o lo
-- conciliado, o el alta del pago. La venta sin conexión que sincroniza
-- después del cierre traía cobrada_at del mes cerrado, y el aviso tardío de
-- Mercado Pago, un acreditado_at de antes: el cobro caía en el mes cerrado.
-- Ahora queda guardada (asentado_at) y se fija con la misma regla.
--
-- reintegrado_at es cuándo se reintegró entero: se leía de updated_at, que
-- cambia con cualquier UPDATE (unir dos clientes lo tocaba en pagos viejos y
-- el reintegro saltaba de mes).
ALTER TABLE payments ADD COLUMN asentado_at timestamptz, ADD COLUMN reintegrado_at timestamptz;
UPDATE payments p SET
	asentado_at = coalesce(p.acreditado_at,
		CASE WHEN p.proveedor = 'mostrador' THEN (SELECT coalesce(o.cobrada_at, o.created_at) FROM orders o WHERE o.id = p.order_id) END,
		p.conciliado_at, p.created_at),
	reintegrado_at = CASE WHEN p.estado = 'reintegrado' THEN p.updated_at END;
ALTER TABLE payments ALTER COLUMN asentado_at SET NOT NULL;

-- +goose StatementBegin
CREATE FUNCTION fecha_asiento_del_cobro() RETURNS trigger LANGUAGE plpgsql AS $$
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
		-- Sin asiento todavía (pendiente, rechazado): sigue a sus fechas.
		NEW.asentado_at := nueva;
	END IF;

	IF NEW.estado = 'reintegrado' AND NEW.reintegrado_at IS NULL THEN
		-- La primera vez que pasa a reintegrado: el updated_at que trae el
		-- UPDATE (o el alta), o ahora.
		reintegro := CASE WHEN TG_OP = 'INSERT' THEN coalesce(NEW.updated_at, now())
			WHEN NEW.updated_at IS DISTINCT FROM OLD.updated_at THEN NEW.updated_at ELSE now() END;
		NEW.reintegrado_at := primer_instante_abierto(reintegro);
	ELSIF TG_OP = 'UPDATE' AND NEW.reintegrado_at IS DISTINCT FROM OLD.reintegrado_at AND OLD.reintegrado_at IS NOT NULL THEN
		NEW.reintegrado_at := asiento_sin_tocar_lo_cerrado(OLD.reintegrado_at, NEW.reintegrado_at);
	END IF;
	RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER payments_fecha_asiento BEFORE INSERT OR UPDATE ON payments
	FOR EACH ROW EXECUTE FUNCTION fecha_asiento_del_cobro();

-- La venta del mostrador cuya fecha cambia: sus cobros sin recibo la
-- vuelven a mirar (el trigger de arriba decide).
-- +goose StatementBegin
CREATE FUNCTION fecha_asiento_de_la_venta() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	UPDATE payments SET asentado_at = asentado_at WHERE order_id = NEW.id AND proveedor = 'mostrador' AND acreditado_at IS NULL;
	RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE TRIGGER orders_fecha_asiento_del_cobro AFTER UPDATE OF created_at, cobrada_at ON orders
	FOR EACH ROW WHEN (OLD.created_at IS DISTINCT FROM NEW.created_at OR OLD.cobrada_at IS DISTINCT FROM NEW.cobrada_at)
	EXECUTE FUNCTION fecha_asiento_de_la_venta();

-- ── El tramo de una devolución: la fecha de su nota, fijada ───────────────
--
-- Un tramo devuelto por una devolución se asienta con la fecha de la nota
-- de crédito si es posterior (cobros.FechaDelTramo). La nota sin CAE pasa a
-- la fecha del día en que ARCA la autoriza (facturacion.alDia): el tramo de
-- un mes cerrado se mudaba con ella. Cuando la nota cambia de fecha, el
-- tramo que estaba en un mes cerrado se queda (asentado_at), y el que
-- caería en uno cerrado va al primer mes abierto.
ALTER TABLE payment_refunds ADD COLUMN asentado_at timestamptz;

-- +goose StatementBegin
CREATE FUNCTION fecha_asiento_de_los_tramos() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
	vieja timestamptz := CASE WHEN TG_OP <> 'INSERT' THEN OLD.fecha_emision END;
	nueva timestamptz := CASE WHEN TG_OP <> 'DELETE' THEN NEW.fecha_emision END;
	nota uuid := coalesce(NEW.id, OLD.id);
BEGIN
	UPDATE payment_refunds t SET asentado_at = asiento_sin_tocar_lo_cerrado(
		greatest(t.created_at, coalesce(vieja, t.created_at)), greatest(t.created_at, coalesce(nueva, t.created_at)))
	FROM devoluciones dd
	WHERE dd.nota_id = nota AND t.devolucion_id = dd.id AND t.asentado_at IS NULL
	  AND greatest(t.created_at, coalesce(vieja, t.created_at)) IS DISTINCT FROM greatest(t.created_at, coalesce(nueva, t.created_at))
	  AND (mes_esta_cerrado(greatest(t.created_at, coalesce(vieja, t.created_at)))
	       OR mes_esta_cerrado(greatest(t.created_at, coalesce(nueva, t.created_at))));
	RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE TRIGGER invoices_fecha_de_los_tramos AFTER UPDATE OF fecha_emision OR DELETE ON invoices
	FOR EACH ROW EXECUTE FUNCTION fecha_asiento_de_los_tramos();

-- Lo que ya se asentó en un mes cerrado no se des-asienta: el pago aprobado
-- de ese mes no pasa a rechazado ni a revisión, y el reintegrado no vuelve
-- atrás (el aviso de Mercado Pago que reaplica un pago viejo). Es un hecho
-- de hoy que el sistema no sabe asentar como tal: frena con el candado del
-- mes, y alguien lo mira.
-- +goose StatementBegin
CREATE FUNCTION mes_cerrado_cobros() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF OLD.estado = 'aprobado' AND NEW.estado NOT IN ('aprobado', 'reintegrado') AND mes_esta_cerrado(OLD.asentado_at)
		AND NOT EXISTS (SELECT 1 FROM receipt_parts x WHERE x.payment_id = OLD.id) THEN
		PERFORM mes_cerrado_si(mes_de_instante(OLD.asentado_at));
	END IF;
	IF OLD.estado = 'reintegrado' AND NEW.estado <> 'reintegrado' AND mes_esta_cerrado(OLD.reintegrado_at)
		AND NOT EXISTS (SELECT 1 FROM receipt_parts x WHERE x.payment_id = OLD.id) THEN
		PERFORM mes_cerrado_si(mes_de_instante(OLD.reintegrado_at));
	END IF;
	RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER mes_cerrado_cobros BEFORE UPDATE OF estado ON payments
	FOR EACH ROW WHEN (OLD.estado IS DISTINCT FROM NEW.estado) EXECUTE FUNCTION mes_cerrado_cobros();

-- ── Los movimientos de la caja que llegan tarde ──────────────────────────
--
-- La venta o el movimiento sin conexión que llega con el turno ya cerrado,
-- el recibo o la venta asignados a un turno después (AsignarReciboAlTurno,
-- AsignarVentaAlTurno): entraban con la hora de entonces (created_at o
-- declarado_at) y cambiaban el sobrante o faltante del arqueo de un turno
-- de un mes cerrado. Si esa hora cae en un mes cerrado, entran en el primer
-- mes abierto: el arqueo de ese turno queda como se le mandó al estudio.
-- +goose StatementBegin
CREATE FUNCTION mes_cerrado_caja() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF mes_esta_cerrado(NEW.created_at) THEN NEW.created_at := primer_instante_abierto(NEW.created_at); END IF;
	IF mes_esta_cerrado(NEW.declarado_at) THEN NEW.declarado_at := primer_instante_abierto(NEW.declarado_at); END IF;
	RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER mes_cerrado_caja BEFORE INSERT ON cash_movements
	FOR EACH ROW EXECUTE FUNCTION mes_cerrado_caja();

-- ── Lo que se carga a mano con fecha: el candado, como los gastos ────────
--
-- La liquidación de la tarjeta (su fecha la elige quien la carga) y el
-- movimiento manual de la cuenta de un cliente (un ajuste o una nota de
-- débito con fecha, hasta un año atrás): con fecha de un mes cerrado no
-- entran (MJ001, el 422 con el mes). El comentario de
-- clientes.MovimientoManual ya lo prometía y no había trigger.
-- +goose StatementBegin
CREATE FUNCTION mes_cerrado_liquidaciones() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP IN ('UPDATE', 'DELETE') THEN
		PERFORM mes_cerrado_si(mes_de_instante(OLD.fecha));
		IF OLD.anulada_at IS NOT NULL THEN PERFORM mes_cerrado_si(mes_de_instante(OLD.anulada_at)); END IF;
	END IF;
	IF TG_OP IN ('INSERT', 'UPDATE') THEN
		PERFORM mes_cerrado_si(mes_de_instante(NEW.fecha));
		IF NEW.anulada_at IS NOT NULL THEN PERFORM mes_cerrado_si(mes_de_instante(NEW.anulada_at)); END IF;
	END IF;
	RETURN COALESCE(NEW, OLD);
END $$;
-- +goose StatementEnd
CREATE TRIGGER mes_cerrado_liquidaciones BEFORE INSERT OR UPDATE OR DELETE ON liquidaciones_tarjeta
	FOR EACH ROW EXECUTE FUNCTION mes_cerrado_liquidaciones();

-- +goose StatementBegin
CREATE FUNCTION mes_cerrado_cuentas() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'INSERT' THEN
		PERFORM mes_cerrado_si(mes_de_instante(NEW.created_at));
	ELSIF NEW.created_at IS DISTINCT FROM OLD.created_at OR NEW.monto IS DISTINCT FROM OLD.monto THEN
		PERFORM mes_cerrado_si(mes_de_instante(OLD.created_at));
		PERFORM mes_cerrado_si(mes_de_instante(NEW.created_at));
	END IF;
	RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER mes_cerrado_cuentas BEFORE INSERT OR UPDATE ON account_movements
	FOR EACH ROW EXECUTE FUNCTION mes_cerrado_cuentas();

-- ── El cambio de estado de un cheque del mostrador: fijado al cerrar ──────
--
-- El cheque cobrado en el mostrador se asienta con la fecha de la primera
-- factura de su pedido si es posterior (fragmentos.FechaDelCheque): el
-- rechazo de un cheque de un mes cerrado se mudaba al día en que se
-- facturaba el pedido. Al cerrar un mes, la fecha de cada cambio de estado
-- hasta ese mes queda fijada, y también su circuito (fragmentos.
-- CircuitoDelCheque: el del B pasa al blanco cuando el pedido se factura).
-- Lo que cambió después se ajusta en el primer mes abierto
-- (reportes.asientosDeCheques: lo fijado al revés y lo de hoy). Reabrir el
-- mes lo suelta.
ALTER TABLE cheque_estados ADD COLUMN asentado_at timestamptz, ADD COLUMN asentado_circuito text;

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
-- Los meses que ya están cerrados.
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
WHERE c.id = e.cheque_id AND c.order_payment_id IS NOT NULL AND mes_de_instante(e.at) IN (SELECT mes FROM meses_cerrados);

-- +goose Down
DROP TRIGGER IF EXISTS meses_cerrados_fijan_cheques ON meses_cerrados;
DROP FUNCTION IF EXISTS fijar_cheques_del_mes();
ALTER TABLE cheque_estados DROP COLUMN IF EXISTS asentado_at, DROP COLUMN IF EXISTS asentado_circuito;
DROP TRIGGER IF EXISTS mes_cerrado_cuentas ON account_movements;
DROP FUNCTION IF EXISTS mes_cerrado_cuentas();
DROP TRIGGER IF EXISTS mes_cerrado_liquidaciones ON liquidaciones_tarjeta;
DROP FUNCTION IF EXISTS mes_cerrado_liquidaciones();
DROP TRIGGER IF EXISTS mes_cerrado_caja ON cash_movements;
DROP FUNCTION IF EXISTS mes_cerrado_caja();
DROP TRIGGER IF EXISTS mes_cerrado_cobros ON payments;
DROP FUNCTION IF EXISTS mes_cerrado_cobros();
DROP TRIGGER IF EXISTS invoices_fecha_de_los_tramos ON invoices;
DROP FUNCTION IF EXISTS fecha_asiento_de_los_tramos();
ALTER TABLE payment_refunds DROP COLUMN IF EXISTS asentado_at;
DROP TRIGGER IF EXISTS orders_fecha_asiento_del_cobro ON orders;
DROP FUNCTION IF EXISTS fecha_asiento_de_la_venta();
DROP TRIGGER IF EXISTS payments_fecha_asiento ON payments;
DROP FUNCTION IF EXISTS fecha_asiento_del_cobro();
ALTER TABLE payments DROP COLUMN IF EXISTS asentado_at, DROP COLUMN IF EXISTS reintegrado_at;
DROP TRIGGER IF EXISTS invoices_fecha_asiento ON invoices;
DROP FUNCTION IF EXISTS fecha_asiento_del_comprobante();
ALTER TABLE invoices DROP COLUMN IF EXISTS fecha_asiento;
DROP FUNCTION IF EXISTS asiento_sin_tocar_lo_cerrado(timestamptz, timestamptz);
DROP FUNCTION IF EXISTS mes_esta_cerrado(timestamptz);
