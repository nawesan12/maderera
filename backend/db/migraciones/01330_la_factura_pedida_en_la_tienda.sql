-- +goose Up
-- La factura que pide quien compra en el sitio (pedido de Nahuel, 29/12):
-- «¿Qué factura necesitás?», consumidor final o a un CUIT, con la razón
-- social, la condición frente al IVA, el domicilio fiscal y el correo.
--
-- Va en el pedido y no solo en la ficha: la mayoría compra sin cuenta, y la
-- ficha de quien compra para otra empresa no tiene por qué cambiar. Al
-- facturar el pedido desde el panel, si esto está cargado manda sobre la
-- ficha (facturacion.PedidoParaFacturar).
--
-- factura_condicion_iva NULL es «no pidió nada»: sale como siempre. Con
-- 'consumidor_final' el cliente con ficha de inscripto eligió consumidor
-- final para esta compra. Con CUIT, la condición y la razón social van
-- juntas (el CHECK): una factura A sin razón social ARCA no la acepta.
ALTER TABLE orders
	ADD COLUMN factura_condicion_iva condicion_iva,
	ADD COLUMN factura_cuit text,
	ADD COLUMN factura_razon_social text,
	ADD COLUMN factura_calle text,
	ADD COLUMN factura_localidad text,
	ADD COLUMN factura_provincia text,
	ADD COLUMN factura_codigo_postal text,
	ADD COLUMN factura_email text,
	ADD CONSTRAINT orders_factura_con_cuit_completa CHECK (
		factura_cuit IS NULL
		OR (factura_condicion_iva IS NOT NULL AND factura_condicion_iva <> 'consumidor_final'
			AND factura_razon_social IS NOT NULL AND factura_cuit ~ '^[0-9]{11}$')
	);

-- +goose Down
ALTER TABLE orders
	DROP CONSTRAINT orders_factura_con_cuit_completa,
	DROP COLUMN factura_email,
	DROP COLUMN factura_codigo_postal,
	DROP COLUMN factura_provincia,
	DROP COLUMN factura_localidad,
	DROP COLUMN factura_calle,
	DROP COLUMN factura_razon_social,
	DROP COLUMN factura_cuit,
	DROP COLUMN factura_condicion_iva;
