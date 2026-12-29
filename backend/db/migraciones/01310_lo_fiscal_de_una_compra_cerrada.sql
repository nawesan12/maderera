-- +goose Up
-- Un mes cerrado no cambia, también en lo fiscal de las compras (revisión
-- del 29/12).
--
-- El candado de las facturas de compra (00221) miraba la fecha, la
-- anulación, el total y el neto. «Corregir la factura» cambia además el
-- tipo, el IVA de cada alícuota, lo exento, las percepciones, el CAE, el
-- punto de venta y el número: una factura de octubre ya cerrado se podía
-- pasar de A a C (el crédito fiscal desaparecía) o cambiarle el IVA 21 por
-- 10,5 con el mismo total, y el libro IVA de octubre que tiene el estudio
-- dejaba de coincidir con el que arma el sistema. Ahora cualquier columna
-- que lee el libro IVA (o el CITI) frena con MJ001 si la factura es, o
-- pasa a ser, de un mes cerrado.
--
-- Lo que no es fiscal sigue libre: el vencimiento, las observaciones, la
-- recepción vinculada y la aplicación de una nota de crédito (aplicar hoy
-- una nota de octubre a una factura de noviembre es un hecho de hoy).
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION mes_cerrado_compras() RETURNS trigger AS $$
BEGIN
	IF TG_OP = 'INSERT' THEN
		PERFORM mes_cerrado_si(mes_de_dia(NEW.fecha_emision));
	ELSIF TG_OP = 'DELETE' THEN
		PERFORM mes_cerrado_si(mes_de_dia(OLD.fecha_emision));
	ELSIF (NEW.fecha_emision, NEW.anulada_at, NEW.supplier_id, NEW.tipo, NEW.punto_venta, NEW.numero, NEW.cae,
	       NEW.neto, NEW.iva21, NEW.iva105, NEW.iva27, NEW.exento, NEW.percepciones, NEW.percepcion_iva,
	       NEW.percepcion_iibb, NEW.total)
	  IS DISTINCT FROM
	      (OLD.fecha_emision, OLD.anulada_at, OLD.supplier_id, OLD.tipo, OLD.punto_venta, OLD.numero, OLD.cae,
	       OLD.neto, OLD.iva21, OLD.iva105, OLD.iva27, OLD.exento, OLD.percepciones, OLD.percepcion_iva,
	       OLD.percepcion_iibb, OLD.total) THEN
		PERFORM mes_cerrado_si(mes_de_dia(OLD.fecha_emision));
		PERFORM mes_cerrado_si(mes_de_dia(NEW.fecha_emision));
	END IF;
	RETURN COALESCE(NEW, OLD);
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- Los pagos: además de la fecha y la anulación, lo que cambia el importe o
-- a quién se le pagó (hoy nadie lo cambia después del alta; si mañana una
-- pantalla lo hace, el mes cerrado no se mueve).
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION mes_cerrado_pagos() RETURNS trigger AS $$
BEGIN
	IF TG_OP = 'INSERT' THEN
		PERFORM mes_cerrado_si(mes_de_instante(NEW.fecha));
	ELSIF (NEW.anulado_at, NEW.fecha, NEW.total, NEW.neto, NEW.supplier_id, NEW.circuito)
	  IS DISTINCT FROM (OLD.anulado_at, OLD.fecha, OLD.total, OLD.neto, OLD.supplier_id, OLD.circuito) THEN
		PERFORM mes_cerrado_si(mes_de_instante(OLD.fecha));
		PERFORM mes_cerrado_si(mes_de_instante(NEW.fecha));
	END IF;
	RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- Las retenciones practicadas no tenían candado propio: se cuidaban por el
-- de su pago. El certificado es lo que va al SICORE del mes; un cambio en
-- su número, sus importes o su anulación con el mes cerrado frena igual,
-- venga de donde venga.
-- +goose StatementBegin
CREATE FUNCTION mes_cerrado_retenciones() RETURNS trigger AS $$
BEGIN
	IF TG_OP = 'INSERT' THEN
		PERFORM mes_cerrado_si(mes_de_instante(NEW.fecha));
	ELSIF TG_OP = 'DELETE' THEN
		PERFORM mes_cerrado_si(mes_de_instante(OLD.fecha));
	ELSIF (NEW.fecha, NEW.anulada_at, NEW.numero, NEW.supplier_id, NEW.regimen_id, NEW.codigo_regimen, NEW.impuesto,
	       NEW.base, NEW.alicuota, NEW.importe, NEW.acumulado, NEW.imponible, NEW.retenido_antes, NEW.payment_id)
	  IS DISTINCT FROM
	      (OLD.fecha, OLD.anulada_at, OLD.numero, OLD.supplier_id, OLD.regimen_id, OLD.codigo_regimen, OLD.impuesto,
	       OLD.base, OLD.alicuota, OLD.importe, OLD.acumulado, OLD.imponible, OLD.retenido_antes, OLD.payment_id) THEN
		PERFORM mes_cerrado_si(mes_de_instante(OLD.fecha));
		PERFORM mes_cerrado_si(mes_de_instante(NEW.fecha));
	END IF;
	RETURN COALESCE(NEW, OLD);
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd
CREATE TRIGGER mes_cerrado_retenciones BEFORE INSERT OR UPDATE OR DELETE ON retenciones_practicadas
	FOR EACH ROW EXECUTE FUNCTION mes_cerrado_retenciones();

-- +goose Down
DROP TRIGGER IF EXISTS mes_cerrado_retenciones ON retenciones_practicadas;
DROP FUNCTION IF EXISTS mes_cerrado_retenciones();
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION mes_cerrado_pagos() RETURNS trigger AS $$
BEGIN
	IF TG_OP = 'INSERT' THEN
		PERFORM mes_cerrado_si(mes_de_instante(NEW.fecha));
	ELSIF NEW.anulado_at IS DISTINCT FROM OLD.anulado_at OR NEW.fecha IS DISTINCT FROM OLD.fecha THEN
		PERFORM mes_cerrado_si(mes_de_instante(OLD.fecha));
	END IF;
	RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION mes_cerrado_compras() RETURNS trigger AS $$
BEGIN
	IF TG_OP = 'INSERT' THEN
		PERFORM mes_cerrado_si(mes_de_dia(NEW.fecha_emision));
	ELSIF TG_OP = 'DELETE' THEN
		PERFORM mes_cerrado_si(mes_de_dia(OLD.fecha_emision));
	ELSIF NEW.fecha_emision IS DISTINCT FROM OLD.fecha_emision OR NEW.anulada_at IS DISTINCT FROM OLD.anulada_at
		OR NEW.total IS DISTINCT FROM OLD.total OR NEW.neto IS DISTINCT FROM OLD.neto THEN
		PERFORM mes_cerrado_si(mes_de_dia(OLD.fecha_emision));
		PERFORM mes_cerrado_si(mes_de_dia(NEW.fecha_emision));
	END IF;
	RETURN COALESCE(NEW, OLD);
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd
