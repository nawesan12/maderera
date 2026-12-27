-- El año de datos de `mjbj volumen` (docs/volumen.md). Cada etapa corre en
-- su propia transacción, en orden; `{{PARTE}}` y `{{PARTES}}` las reparte el
-- Go en tandas para no cargar la máquina de una sola vez.
--
-- Todo sale de random() con semilla fija (setseed al principio de cada
-- etapa): dos corridas dan los mismos datos, salvo las fechas, que cuelgan
-- de now() para que «hoy», «el mes» y «Para hoy» siempre tengan qué mostrar.
-- Los saldos los lleva el disparador de account_movements, como en
-- producción: no se escriben a mano.

-- etapa: preparar
DROP SCHEMA IF EXISTS vol CASCADE;
CREATE SCHEMA vol;
-- Un instante del año: f en [0,1) dice el día (los últimos 360, sin
-- domingos) y h en [0,1) la hora, de 8 a 18 en Buenos Aires. Nunca después
-- de ahora: lo de hoy a la tarde sería futuro.
CREATE FUNCTION vol.momento(f double precision, h double precision) RETURNS timestamptz LANGUAGE sql STABLE AS $$
	WITH d AS (SELECT (now() AT TIME ZONE 'America/Argentina/Buenos_Aires')::date - (359 - floor(f * 360))::int AS dia)
	SELECT least(((CASE WHEN extract(dow FROM dia) = 0 THEN dia - 1 ELSE dia END) + make_interval(secs => (8 + h * 10) * 3600))
		AT TIME ZONE 'America/Argentina/Buenos_Aires', now() - interval '2 minutes')
	FROM d
$$;
CREATE FUNCTION vol.elegir(a text[], r double precision) RETURNS text LANGUAGE sql IMMUTABLE AS $$
	SELECT a[1 + floor(r * array_length(a, 1))::int]
$$;
-- Un CUIT con su dígito verificador (la regla de internal/cuit): con el
-- dígito inventado, las 260 facturas A del mes salían «CUIT del cliente que
-- no es válido» y el Libro IVA Digital no se podía bajar (la jornada del
-- contador, 27/12).
CREATE FUNCTION vol.cuit(diez text) RETURNS text LANGUAGE sql IMMUTABLE AS $$
	SELECT diez || CASE r WHEN 0 THEN 0 WHEN 1 THEN CASE WHEN diez LIKE '2%' THEN 9 ELSE 4 END ELSE 11 - r END
	FROM (SELECT (substr(diez, 1, 1)::int * 5 + substr(diez, 2, 1)::int * 4 + substr(diez, 3, 1)::int * 3
		+ substr(diez, 4, 1)::int * 2 + substr(diez, 5, 1)::int * 7 + substr(diez, 6, 1)::int * 6
		+ substr(diez, 7, 1)::int * 5 + substr(diez, 8, 1)::int * 4 + substr(diez, 9, 1)::int * 3
		+ substr(diez, 10, 1)::int * 2) % 11 AS r) d
$$;
-- Los disparadores en vivo avisan a las pantallas abiertas: con cien mil
-- filas de una no le sirven a nadie.
ALTER TABLE orders DISABLE TRIGGER mjbj_vivo_pedidos;
ALTER TABLE invoices DISABLE TRIGGER mjbj_vivo_facturas;
ALTER TABLE receipts DISABLE TRIGGER mjbj_vivo_recibos;
ALTER TABLE payments DISABLE TRIGGER mjbj_vivo_cobros;
ALTER TABLE whatsapp_mensajes DISABLE TRIGGER mjbj_vivo_mensajes;
ALTER TABLE cutting_orders DISABLE TRIGGER mjbj_vivo_cortes;
ALTER TABLE price_list_items DISABLE TRIGGER mjbj_vivo_precios;

-- etapa: catalogo
SELECT setseed(0.11);
INSERT INTO puntos_venta (numero, nombre, branch_id, modalidad, numero_inicial)
SELECT 3, 'Mostrador Casa Central', id, 'webservice', 1 FROM branches WHERE slug = 'casa-central'
ON CONFLICT DO NOTHING;
-- El emisor con su CUIT: sin él, una devolución o una factura del mostrador
-- en la base de prueba decía «Falta cargar el CUIT de la empresa».
INSERT INTO configuracion_fiscal (cuit, domicilio, inicio_actividades)
SELECT vol.cuit('3071234567'), 'Av. Juan B. Justo 1234', '2010-01-01'
WHERE NOT EXISTS (SELECT 1 FROM configuracion_fiscal);
UPDATE configuracion_fiscal SET cuit = vol.cuit('3071234567') WHERE coalesce(cuit, '') = '';
INSERT INTO sellers (nombre, tipo)
SELECT n, CASE WHEN n LIKE 'Calle%' THEN 'calle' ELSE 'salon' END::tipo_vendedor
FROM unnest(ARRAY['Marcela', 'Julián', 'Rocío', 'Diego', 'Calle Norte', 'Calle Sur']) n;

CREATE TABLE vol.rubros AS
SELECT ord AS n, nombre, unidad::unit_of_sale, base
FROM (VALUES
	(1, 'Placas de melamina', 'placa', 68000), (2, 'Placas de MDF', 'placa', 42000),
	(3, 'Fenólicos', 'placa', 55000), (4, 'Maderas de pino', 'metro_lineal', 3800),
	(5, 'Maderas duras', 'metro_lineal', 14000), (6, 'Machimbres', 'metro_cuadrado', 16000),
	(7, 'Herrajes', 'unidad', 2400), (8, 'Moldava', 'tira', 9000),
	(9, 'Pisos y decks', 'metro_cuadrado', 31000), (10, 'Pinturas y barnices', 'litro', 12500),
	(11, 'Adhesivos', 'unidad', 6800), (12, 'Fijaciones', 'unidad', 900)
) AS r(ord, nombre, unidad, base);
INSERT INTO categories (slug, name, sort_order)
SELECT 'vol-' || n, nombre, n FROM vol.rubros;
INSERT INTO subcategories (category_id, slug, name, sort_order)
SELECT c.id, c.slug || '-' || s, c.name || ' ' || vol.elegir(ARRAY['estándar', 'premium', 'económica', 'especial'], (s - 1) / 4.0), s
FROM categories c CROSS JOIN generate_series(1, 4) s WHERE c.slug LIKE 'vol-%';

CREATE TABLE vol.productos AS
SELECT n, 1 + (n % 12) AS rubro, random() AS r1, random() AS r2
FROM generate_series(1, 1000) n;
INSERT INTO products (slug, name, category_id, subcategory_id, description, brand, unit, alicuota_iva, featured, created_at)
SELECT 'vol-p-' || p.n,
	vol.elegir(ARRAY['Placa', 'Tabla', 'Listón', 'Perfil', 'Kit', 'Panel', 'Tirante', 'Varilla'], p.r1) || ' '
		|| r.nombre || ' ' || vol.elegir(ARRAY['blanco', 'roble', 'nogal', 'gris', 'natural', 'cedro', 'wengue', 'teca', 'paraíso', 'eucalipto'], p.r2)
		|| ' ' || p.n,
	c.id,
	(SELECT s.id FROM subcategories s WHERE s.category_id = c.id ORDER BY s.sort_order OFFSET (p.n % 4) LIMIT 1),
	'Producto de volumen ' || p.n || ' para medir las pantallas con un año de datos.',
	vol.elegir(ARRAY['Faplac', 'Egger', 'Masisa', 'Häfele', 'Cetol', 'Fischer', 'Sin marca'], p.r1),
	r.unidad, 21, p.n % 50 = 0,
	now() - interval '400 days' + p.n * interval '1 hour'
FROM vol.productos p JOIN vol.rubros r ON r.n = p.rubro JOIN categories c ON c.slug = 'vol-' || p.rubro;

CREATE TABLE vol.variantes (n serial PRIMARY KEY, id uuid, product_id uuid, rubro int, descripcion text, unidad text, precio numeric, costo numeric);
INSERT INTO product_variants (product_id, sku, label, largo_mm, ancho_mm, espesor_mm, sort_order, codigo_barras, created_at)
SELECT p.id, 'VOL-' || lpad(((vp.n - 1) * 4 + k)::text, 5, '0'),
	vol.elegir(ARRAY['9', '12', '15', '18', '25'], k / 5.0) || ' mm ' || vol.elegir(ARRAY['1830 x 2600', '1830 x 2750', '2440 x 1220', '3000 x 100', '2750 x 70'], ((vp.n + k) % 5) / 5.0),
	vol.elegir(ARRAY['2600', '2750', '2440', '3000', '2750'], ((vp.n + k) % 5) / 5.0)::int,
	vol.elegir(ARRAY['1830', '1830', '1220', '100', '70'], ((vp.n + k) % 5) / 5.0)::int,
	vol.elegir(ARRAY['9', '12', '15', '18', '25'], k / 5.0)::int,
	k,
	CASE WHEN ((vp.n - 1) * 4 + k) % 2 = 0 THEN '779' || lpad(((vp.n - 1) * 4 + k)::text, 10, '0') END,
	p.created_at
FROM vol.productos vp JOIN products p ON p.slug = 'vol-p-' || vp.n CROSS JOIN generate_series(1, 4) k;
INSERT INTO vol.variantes (id, product_id, rubro, descripcion, unidad, precio, costo)
SELECT v.id, v.product_id, vp.rubro, p.name || ' ' || v.label, r.unidad::text,
	round((r.base * (0.6 + random() * 1.4) * (1 + (v.sort_order - 1) * 0.15))::numeric, -1),
	0
FROM product_variants v JOIN products p ON p.id = v.product_id
JOIN vol.productos vp ON p.slug = 'vol-p-' || vp.n JOIN vol.rubros r ON r.n = vp.rubro
ORDER BY v.sku;
UPDATE vol.variantes SET costo = round(precio * (0.55 + random() * 0.15)::numeric, 2);
CREATE INDEX ON vol.variantes (id);

INSERT INTO price_lists (slug, name, is_default) VALUES ('general', 'Lista general', true) ON CONFLICT DO NOTHING;
INSERT INTO price_lists (slug, name, porcentaje_sobre_general) VALUES ('profesional', 'Profesionales', -8) ON CONFLICT DO NOTHING;
INSERT INTO price_lists (slug, name, mayorista, pedido_minimo) VALUES ('mayorista', 'Mayorista', true, 500000) ON CONFLICT DO NOTHING;
INSERT INTO price_list_items (price_list_id, variant_id, price, precio_anterior, updated_at)
SELECT l.id, v.id, CASE WHEN l.slug = 'general' THEN v.precio ELSE round(v.precio * 0.85, 2) END,
	round(v.precio / 1.08, 2), now() - (random() * 60) * interval '1 day'
FROM vol.variantes v CROSS JOIN price_lists l WHERE l.slug IN ('general', 'mayorista');
-- Tres aumentos por variante en el año (lista general).
INSERT INTO price_history (variant_id, price_list_id, precio_anterior, precio_nuevo, origen, motivo, created_at)
SELECT v.id, l.id, round(v.precio / power(1.08, 4 - k), 2), round(v.precio / power(1.08, 3 - k), 2),
	CASE WHEN k = 3 THEN 'manual' ELSE 'ajuste_masivo' END::price_change_source,
	'Aumento ' || k, now() - (360 - k * 110 + random() * 5) * interval '1 day'
FROM vol.variantes v CROSS JOIN generate_series(1, 3) k JOIN price_lists l ON l.slug = 'general';
INSERT INTO variant_costs (variant_id, cantidad_base, costo_promedio)
SELECT id, 1, costo FROM vol.variantes;
INSERT INTO inventory (variant_id, branch_id, qty, min_qty, updated_at)
SELECT v.id, b.id,
	CASE WHEN random() < 0.08 THEN floor(random() * 4) ELSE 5 + floor(random() * 200) END,
	5 + floor(random() * 15), now() - random() * interval '30 days'
FROM vol.variantes v CROSS JOIN branches b;

-- etapa: personas
SELECT setseed(0.22);
CREATE TABLE vol.clientes (n int PRIMARY KEY, id uuid, cc bool, ri bool, pagador text, nombre text, telefono text);
WITH nuevos AS (
	SELECT n, random() AS r1, random() AS r2, random() AS r3, random() AS r4 FROM generate_series(1, 1500) n
)
INSERT INTO vol.clientes (n, cc, ri, pagador, nombre, telefono)
SELECT n, n <= 300, n <= 120 OR (n > 300 AND r3 < 0.15),
	CASE WHEN n > 300 THEN NULL WHEN r4 < 0.7 THEN 'bueno' WHEN r4 < 0.9 THEN 'regular' ELSE 'moroso' END,
	CASE WHEN n <= 120 OR (n > 300 AND r3 < 0.15)
		THEN vol.elegir(ARRAY['Carpintería', 'Muebles', 'Constructora', 'Amoblamientos', 'Estudio', 'Obras'], r1) || ' '
			|| vol.elegir(ARRAY['del Sur', 'Norte', 'Lomas', 'Banfield', 'Temperley', 'Adrogué', 'Quilmes', 'Lanús', 'Wilde', 'Bernal'], r2) || ' ' || n
		ELSE vol.elegir(ARRAY['María', 'Juan', 'Carlos', 'Lucía', 'Pablo', 'Sofía', 'Martín', 'Valeria', 'Jorge', 'Ana', 'Raúl', 'Paula'], r1) || ' '
			|| vol.elegir(ARRAY['González', 'Rodríguez', 'Gómez', 'Fernández', 'López', 'Díaz', 'Martínez', 'Pérez', 'Romero', 'Sosa', 'Álvarez', 'Torres'], r2) || ' ' || n
	END,
	'11' || lpad((40000000 + n * 7919 % 9999999)::text, 8, '0')
FROM nuevos;
WITH alta AS (
	INSERT INTO customers (nombre, razon_social, cuit, condicion_iva, email, telefono, direccion, rubro, tipo,
		limite_credito, dias_credito, price_list_id, codigo_legacy, created_at, updated_at, estado)
	SELECT c.nombre, CASE WHEN c.ri THEN c.nombre || ' S.R.L.' END,
		CASE WHEN c.ri THEN vol.cuit('30' || lpad((50000000 + c.n)::text, 8, '0')) END,
		CASE WHEN c.ri THEN 'responsable_inscripto' WHEN c.n % 7 = 0 THEN 'monotributista' ELSE 'consumidor_final' END::condicion_iva,
		CASE WHEN c.n % 3 <> 0 THEN 'cliente' || c.n || '@ejemplo.com' END,
		c.telefono, 'Calle ' || (c.n % 300) || ' ' || (100 + c.n % 4000) || ', Lomas de Zamora',
		CASE WHEN c.ri THEN vol.elegir(ARRAY['carpintero', 'constructora', 'arquitecto'], (c.n % 3) / 3.0) END,
		CASE WHEN c.ri THEN 'profesional' ELSE 'particular' END::tipo_cliente,
		CASE WHEN c.cc THEN (5 + c.n % 20) * 100000 ELSE 0 END,
		CASE WHEN c.cc THEN 30 ELSE 0 END,
		CASE WHEN c.ri AND c.n % 2 = 0 THEN (SELECT id FROM price_lists WHERE slug = 'profesional') END,
		'VOL' || c.n,
		now() - (420 - c.n * 0.02) * interval '1 day', now() - (c.n % 90) * interval '1 day',
		CASE WHEN c.pagador = 'moroso' THEN 'moroso' WHEN c.n > 1400 THEN 'inactivo' ELSE 'activo' END::estado_cliente
	FROM vol.clientes c ORDER BY c.n
	RETURNING id, codigo_legacy
)
UPDATE vol.clientes c SET id = a.id FROM alta a WHERE a.codigo_legacy = 'VOL' || c.n;
CREATE INDEX ON vol.clientes (id);

INSERT INTO suppliers (nombre, razon_social, cuit, condicion_iva, email, telefono, rubro, dias_pago, codigo_legacy, condicion_ganancias)
SELECT 'Proveedor ' || vol.elegir(ARRAY['Maderas', 'Placas', 'Herrajes', 'Química', 'Fletes', 'Aserradero'], (n % 6) / 6.0) || ' ' || n,
	'Proveedor ' || n || ' S.A.', vol.cuit('30' || lpad((70000000 + n)::text, 8, '0')),
	'responsable_inscripto', 'proveedor' || n || '@ejemplo.com', '11' || lpad((30000000 + n)::text, 8, '0'),
	vol.elegir(ARRAY['maderas', 'placas', 'herrajes', 'química', 'fletes', 'aserradero'], (n % 6) / 6.0),
	30 + (n % 3) * 15, 'VOLP' || n, 'inscripto'
FROM generate_series(1, 60) n;

-- etapa: ventas
-- Las 28.000 ventas del año: 25.000 del mostrador y 3.000 pedidos
-- (teléfono, tienda y presupuesto), con sus renglones.
SELECT setseed(0.33);
CREATE TABLE vol.ventas AS
SELECT n, n <= 25000 AS mostrador, random() AS r1, random() AS r2, random() AS r3, random() AS r4,
	random() AS r5, random() AS r6, vol.momento(random(), random()) AS at
FROM generate_series(1, 28000) n;
ALTER TABLE vol.ventas ADD COLUMN numero text, ADD COLUMN id uuid DEFAULT gen_random_uuid(),
	ADD COLUMN cliente int, ADD COLUMN medio text, ADD COLUMN estado text, ADD COLUMN fiscal bool,
	ADD COLUMN sucursal uuid, ADD COLUMN envio bool, ADD COLUMN entregado_at timestamptz, ADD COLUMN total numeric DEFAULT 0;
UPDATE vol.ventas v SET numero = 'PED-' || (1000 + o.rn) FROM (SELECT n, row_number() OVER (ORDER BY at, n) rn FROM vol.ventas) o WHERE o.n = v.n;
UPDATE vol.ventas SET cliente = CASE
	WHEN mostrador AND r1 < 0.22 THEN 1 + floor(r2 * 300)::int
	WHEN mostrador AND r1 < 0.42 THEN 301 + floor(r2 * 1200)::int
	WHEN mostrador THEN NULL
	WHEN r1 < 0.35 THEN 1 + floor(r2 * 300)::int
	WHEN r1 < 0.85 THEN 301 + floor(r2 * 1200)::int
	END;
UPDATE vol.ventas SET medio = CASE
	WHEN cliente <= 300 AND r3 < 0.65 THEN 'cuenta_corriente'
	ELSE vol.elegir(ARRAY['efectivo', 'efectivo', 'efectivo', 'efectivo', 'debito', 'debito', 'credito', 'transferencia', 'transferencia', 'mercado_pago'], r4)
	END;
UPDATE vol.ventas SET medio = 'cheque' WHERE mostrador AND r5 < 0.02 AND medio <> 'cuenta_corriente';
UPDATE vol.ventas SET fiscal = r6 < 0.72 OR coalesce(cliente IN (SELECT n FROM vol.clientes WHERE ri), false),
	sucursal = (SELECT id FROM branches WHERE slug = CASE WHEN r5 > 0.9 THEN 'aserradero' ELSE 'casa-central' END),
	envio = NOT mostrador AND r5 < 0.5;
-- Los pedidos: lo viejo se entregó (o se canceló); lo de las últimas dos
-- semanas está en curso, con su fecha de entrega.
UPDATE vol.ventas SET estado = CASE
	WHEN mostrador THEN 'entregado'
	WHEN at < now() - interval '15 days' THEN CASE WHEN r6 < 0.12 THEN 'cancelado' ELSE 'entregado' END
	ELSE vol.elegir(ARRAY['pendiente', 'preparando', 'listo', 'en-camino', 'entregado', 'entregado'], r6)
	END;
UPDATE vol.ventas SET estado = 'listo' WHERE estado = 'en-camino' AND NOT envio;
UPDATE vol.ventas SET entregado_at = CASE WHEN mostrador THEN at
	WHEN estado = 'entregado' THEN least(at + (1 + floor(r4 * 6)) * interval '1 day', now() - interval '1 minute') END;

CREATE TABLE vol.renglones AS
SELECT v.n AS venta, k AS orden, 1 + floor(4000 * power(random(), 2.2))::int AS variante, (1 + floor(random() * 8))::numeric AS cantidad
FROM vol.ventas v CROSS JOIN LATERAL generate_series(1, 3 + (v.r2 < 0.5)::int) k;
ALTER TABLE vol.renglones ADD COLUMN id uuid DEFAULT gen_random_uuid(), ADD COLUMN precio numeric, ADD COLUMN subtotal numeric;
UPDATE vol.renglones r SET precio = v.precio, subtotal = round(r.cantidad * v.precio, 2) FROM vol.variantes v WHERE v.n = r.variante;
CREATE INDEX ON vol.renglones (venta);
UPDATE vol.ventas v SET total = s.total FROM (SELECT venta, sum(subtotal) total FROM vol.renglones GROUP BY venta) s WHERE s.venta = v.n;
CREATE INDEX ON vol.ventas (n);
CREATE INDEX ON vol.ventas (cliente);

INSERT INTO orders (id, numero, clave_mostrador, customer_id, contacto_nombre, contacto_telefono, branch_id, estado, origen, tipo_entrega,
	direccion_entrega, zona_envio, subtotal, total, medio_pago, estado_pago, created_at, updated_at, cobrada_at,
	seller_id, comprobante, entregado_at, entregar_el, created_by_user_id, efectivo_recibido, caja_branch_id)
SELECT v.id, v.numero, CASE WHEN v.mostrador THEN 'vol-' || v.n END, c.id, coalesce(c.nombre, 'Consumidor final'), c.telefono, v.sucursal, v.estado::estado_pedido,
	CASE WHEN v.mostrador THEN 'mostrador' ELSE vol.elegir(ARRAY['telefono', 'telefono', 'tienda', 'presupuesto'], v.r3) END::origen_pedido,
	CASE WHEN v.envio THEN 'envio' ELSE 'retiro' END::tipo_entrega,
	CASE WHEN v.envio THEN 'Calle ' || (v.n % 500) || ' ' || (v.n % 3000) END,
	CASE WHEN v.envio THEN vol.elegir(ARRAY['Zona 1', 'Zona 2', 'Zona 3'], v.r4) END,
	v.total, v.total, v.medio::medio_pago,
	CASE WHEN v.estado = 'cancelado' THEN 'pendiente'
		WHEN v.medio = 'cuenta_corriente' THEN 'pendiente'
		WHEN v.mostrador OR v.estado = 'entregado' THEN 'pagado'
		ELSE 'pendiente' END::estado_pago,
	v.at, coalesce(v.entregado_at, v.at),
	CASE WHEN v.mostrador AND v.medio <> 'cuenta_corriente' THEN v.at END,
	(SELECT id FROM sellers ORDER BY nombre OFFSET (v.n % 6) LIMIT 1),
	CASE WHEN v.fiscal THEN 'fiscal' ELSE 'interno' END,
	v.entregado_at,
	CASE WHEN NOT v.mostrador AND v.estado NOT IN ('entregado', 'cancelado')
		THEN (now() AT TIME ZONE 'America/Argentina/Buenos_Aires')::date + (floor(v.r1 * 10)::int - 3) END,
	(SELECT id FROM "user" WHERE email LIKE 'volumen-vendedor%' ORDER BY email OFFSET (v.n % 3) LIMIT 1),
	CASE WHEN v.mostrador AND v.medio = 'efectivo' THEN ceil(v.total / 1000) * 1000 END,
	CASE WHEN v.mostrador THEN v.sucursal END
FROM vol.ventas v LEFT JOIN vol.clientes c ON c.n = v.cliente;

INSERT INTO order_items (id, order_id, variant_id, descripcion, unidad, cantidad, precio_unitario, subtotal, orden,
	costo_unitario, alicuota_iva, precio_lista)
SELECT r.id, v.id, x.id, x.descripcion, x.unidad, r.cantidad, r.precio, r.subtotal, r.orden - 1, x.costo, 21, r.precio
FROM vol.renglones r JOIN vol.ventas v ON v.n = r.venta JOIN vol.variantes x ON x.n = r.variante;

INSERT INTO order_status_history (order_id, estado, nota, created_by_user_id, created_at)
SELECT o.id, 'pendiente', 'Pedido tomado', o.created_by_user_id, o.created_at FROM orders o JOIN vol.ventas v ON v.id = o.id WHERE NOT v.mostrador
UNION ALL
SELECT o.id, o.estado, CASE WHEN v.mostrador THEN 'Venta de mostrador' ELSE 'Cambio de estado' END, o.created_by_user_id, coalesce(o.entregado_at, o.created_at + interval '1 day')
FROM orders o JOIN vol.ventas v ON v.id = o.id WHERE v.mostrador OR o.estado <> 'pendiente';

-- etapa: pagos_de_ventas
SELECT setseed(0.44);
INSERT INTO order_payments (order_id, medio, importe, created_at, cuotas)
SELECT v.id, v.medio::medio_pago, v.total, v.at, CASE WHEN v.medio = 'credito' THEN 1 + floor(v.r2 * 3)::int * 3 ELSE 1 END
FROM vol.ventas v WHERE v.estado <> 'cancelado' AND (v.mostrador OR v.estado = 'entregado');
INSERT INTO payments (order_id, customer_id, tipo, proveedor, medio, monto, estado, conciliado_at, created_at, updated_at, acreditado_at)
SELECT v.id, c.id, 'pedido', CASE WHEN v.medio = 'mercado_pago' AND NOT v.mostrador THEN 'mercado_pago' ELSE 'mostrador' END::proveedor_pago,
	v.medio, v.total, 'aprobado', v.at, v.at, v.at, v.at
FROM vol.ventas v LEFT JOIN vol.clientes c ON c.n = v.cliente
WHERE v.medio <> 'cuenta_corriente' AND v.estado <> 'cancelado' AND (v.mostrador OR v.estado = 'entregado');
-- Lo fiado va a la cuenta corriente del cliente, con el número del pedido.
INSERT INTO account_movements (customer_id, tipo, monto, detalle, referencia, created_at)
SELECT c.id, 'compra', v.total, CASE WHEN v.mostrador THEN 'Venta de mostrador ' ELSE 'Pedido ' END || v.numero, v.numero, coalesce(v.entregado_at, v.at)
FROM vol.ventas v JOIN vol.clientes c ON c.n = v.cliente
WHERE v.medio = 'cuenta_corriente' AND v.estado <> 'cancelado' AND (v.mostrador OR v.estado = 'entregado')
ORDER BY coalesce(v.entregado_at, v.at);

-- etapa: caja
-- Un turno por día y sucursal: el fondo, las ventas en efectivo, el retiro
-- al banco y lo contado al cerrar. El de hoy queda abierto.
SELECT setseed(0.55);
CREATE TABLE vol.turnos AS
SELECT dia, sucursal, gen_random_uuid() AS id
FROM (SELECT DISTINCT (v.at AT TIME ZONE 'America/Argentina/Buenos_Aires')::date AS dia, v.sucursal FROM vol.ventas v WHERE v.mostrador) d;
CREATE UNIQUE INDEX ON vol.turnos (dia, sucursal);
CREATE TABLE vol.efectivo AS
SELECT t.id AS turno, sum(v.total) AS ventas
FROM vol.ventas v JOIN vol.turnos t ON t.dia = (v.at AT TIME ZONE 'America/Argentina/Buenos_Aires')::date AND t.sucursal = v.sucursal
WHERE v.mostrador AND v.medio = 'efectivo' GROUP BY t.id;
INSERT INTO cash_sessions (id, branch_id, abierta_por, abierta_at, cerrada_por, cerrada_at, contado, estado)
SELECT t.id, t.sucursal, (SELECT id FROM "user" WHERE email LIKE 'volumen-vendedor%' ORDER BY email LIMIT 1),
	-- Corrida antes de las 8, el de hoy abría en el futuro: el mostrador lo
	-- mostraba abierto y Go rechazaba cada venta en efectivo («No hay caja
	-- abierta»: TurnoQueContiene no lo contiene). Las ventas de hoy quedan
	-- a dos minutos de ahora (vol.momento): diez antes alcanza.
	least((t.dia + time '07:55') AT TIME ZONE 'America/Argentina/Buenos_Aires', now() - interval '10 minutes'),
	CASE WHEN t.dia < hoy THEN (SELECT id FROM "user" WHERE email LIKE 'volumen-vendedor%' ORDER BY email LIMIT 1) END,
	CASE WHEN t.dia < hoy THEN (t.dia + time '18:40') AT TIME ZONE 'America/Argentina/Buenos_Aires' END,
	CASE WHEN t.dia < hoy THEN 50000 + coalesce(e.ventas, 0) - floor(coalesce(e.ventas, 0) / 10000) * 10000 END,
	CASE WHEN t.dia < hoy THEN 'cerrada' ELSE 'abierta' END::estado_caja
FROM vol.turnos t LEFT JOIN vol.efectivo e ON e.turno = t.id,
	LATERAL (SELECT (now() AT TIME ZONE 'America/Argentina/Buenos_Aires')::date AS hoy) h;
INSERT INTO cash_movements (session_id, tipo, monto, motivo, creado_por, created_at)
SELECT s.id, 'apertura', 50000, 'Fondo inicial', s.abierta_por, s.abierta_at FROM cash_sessions s JOIN vol.turnos t ON t.id = s.id;
INSERT INTO cash_movements (session_id, tipo, monto, motivo, order_id, creado_por, created_at)
SELECT t.id, 'venta', v.total, v.numero, v.id, o.created_by_user_id, v.at
FROM vol.ventas v JOIN orders o ON o.id = v.id
JOIN vol.turnos t ON t.dia = (v.at AT TIME ZONE 'America/Argentina/Buenos_Aires')::date AND t.sucursal = v.sucursal
WHERE v.mostrador AND v.medio = 'efectivo';
INSERT INTO cash_movements (session_id, tipo, monto, motivo, creado_por, created_at, destino)
SELECT s.id, 'retiro', floor(e.ventas / 10000) * 10000, 'Depósito en el banco', s.cerrada_por, s.cerrada_at - interval '20 minutes', 'banco'
FROM cash_sessions s JOIN vol.efectivo e ON e.turno = s.id WHERE s.estado = 'cerrada' AND e.ventas >= 10000;

-- etapa: facturas
-- Las facturas de lo vendido con comprobante fiscal (A a los inscriptos, B
-- al resto), sus renglones con el IVA discriminado, y unas notas de crédito.
SELECT setseed(0.66);
CREATE TABLE vol.facturas AS
SELECT v.n AS venta, v.id AS order_id, gen_random_uuid() AS id, coalesce(v.entregado_at, v.at) AS fecha, v.total,
	CASE WHEN c.ri THEN 'factura_a' ELSE 'factura_b' END AS tipo, c.id AS customer_id, c.nombre, c.ri
FROM vol.ventas v LEFT JOIN vol.clientes c ON c.n = v.cliente
WHERE v.fiscal AND v.estado <> 'cancelado' AND (v.mostrador OR v.estado = 'entregado');
ALTER TABLE vol.facturas ADD COLUMN numero int;
UPDATE vol.facturas f SET numero = o.rn FROM (SELECT id, row_number() OVER (PARTITION BY tipo ORDER BY fecha, id) rn FROM vol.facturas) o WHERE o.id = f.id;
CREATE TABLE vol.renglones_factura AS
SELECT f.id AS factura, r.id AS order_item_id, r.orden, x.descripcion, x.unidad, r.cantidad, r.precio, r.subtotal,
	round(r.subtotal / 1.21, 2) AS neto, r.subtotal - round(r.subtotal / 1.21, 2) AS iva
FROM vol.facturas f JOIN vol.renglones r ON r.venta = f.venta JOIN vol.variantes x ON x.n = r.variante;
CREATE INDEX ON vol.renglones_factura (factura);
INSERT INTO invoices (id, tipo, punto_venta_id, punto_venta, numero, estado, customer_id, order_id, receptor_nombre, receptor_cuit,
	receptor_condicion_iva, neto, iva21, total, cae, cae_vencimiento, fecha_emision, created_at, updated_at, cae_ambiente)
SELECT f.id, f.tipo::tipo_comprobante, pv.id, 3, f.numero, 'autorizada', f.customer_id, f.order_id,
	coalesce(cu.razon_social, cu.nombre, 'Consumidor final'), cu.cuit, coalesce(cu.condicion_iva, 'consumidor_final'),
	s.neto, s.iva, f.total, lpad((76000000000000 + f.numero + CASE WHEN f.tipo = 'factura_a' THEN 500000 ELSE 0 END)::text, 14, '0'),
	f.fecha + interval '10 days', f.fecha, f.fecha, f.fecha, 'produccion'
FROM vol.facturas f JOIN (SELECT factura, sum(neto) neto, sum(iva) iva FROM vol.renglones_factura GROUP BY factura) s ON s.factura = f.id
LEFT JOIN customers cu ON cu.id = f.customer_id
CROSS JOIN (SELECT id FROM puntos_venta WHERE numero = 3) pv;
INSERT INTO invoice_items (invoice_id, descripcion, unidad, cantidad, precio_unitario, alicuota_iva, neto, iva, subtotal, orden, order_item_id)
SELECT factura, descripcion, unidad, cantidad, precio, 21, neto, iva, subtotal, orden - 1, order_item_id FROM vol.renglones_factura;
-- Unas 400 devoluciones con su nota de crédito.
CREATE TABLE vol.notas AS
SELECT f.*, gen_random_uuid() AS nota_id, f.fecha + (1 + floor(random() * 10)) * interval '1 day' AS fecha_nota
FROM vol.facturas f WHERE random() < 0.0205;
UPDATE vol.notas SET fecha_nota = least(fecha_nota, now() - interval '1 minute');
ALTER TABLE vol.notas ADD COLUMN numero_nota int;
UPDATE vol.notas n SET numero_nota = o.rn FROM (SELECT nota_id, row_number() OVER (PARTITION BY tipo ORDER BY fecha_nota, nota_id) rn FROM vol.notas) o WHERE o.nota_id = n.nota_id;
INSERT INTO invoices (id, tipo, punto_venta_id, punto_venta, numero, estado, customer_id, order_id, receptor_nombre, receptor_cuit,
	receptor_condicion_iva, neto, iva21, total, cae, cae_vencimiento, fecha_emision, created_at, updated_at, cae_ambiente, comprobante_origen_id, observaciones)
SELECT n.nota_id, replace(n.tipo, 'factura', 'nota_credito')::tipo_comprobante, i.punto_venta_id, 3, n.numero_nota, 'autorizada',
	i.customer_id, i.order_id, i.receptor_nombre, i.receptor_cuit, i.receptor_condicion_iva, i.neto, i.iva21, i.total,
	lpad((77000000000000 + n.numero_nota + CASE WHEN n.tipo = 'factura_a' THEN 500000 ELSE 0 END)::text, 14, '0'),
	n.fecha_nota + interval '10 days', n.fecha_nota, n.fecha_nota, n.fecha_nota, 'produccion', n.id, 'Devolución de mercadería'
FROM vol.notas n JOIN invoices i ON i.id = n.id;
INSERT INTO invoice_items (invoice_id, descripcion, unidad, cantidad, precio_unitario, alicuota_iva, neto, iva, subtotal, orden, invoice_item_origen_id)
SELECT n.nota_id, it.descripcion, it.unidad, it.cantidad, it.precio_unitario, it.alicuota_iva, it.neto, it.iva, it.subtotal, it.orden, it.id
FROM vol.notas n JOIN invoice_items it ON it.invoice_id = n.id;

-- etapa: recibos
-- Los cobros de la cuenta corriente: cada quincena, lo comprado en la
-- anterior (los morosos dejan de pagar a mitad de año, los regulares pagan
-- el 80 %), a veces en dos recibos. Más las señas de los pedidos.
SELECT setseed(0.77);
CREATE TABLE vol.cobros (id uuid DEFAULT gen_random_uuid(), cliente int, order_id uuid, at timestamptz, total numeric, sena bool, referencia text);
WITH compras AS (
	SELECT v.cliente, floor(extract(epoch FROM coalesce(v.entregado_at, v.at) - (now() - interval '362 days')) / (15 * 86400))::int AS q, sum(v.total) AS total
	FROM vol.ventas v
	WHERE v.medio = 'cuenta_corriente' AND v.estado <> 'cancelado' AND (v.mostrador OR v.estado = 'entregado')
	GROUP BY 1, 2
), a_pagar AS (
	SELECT x.cliente, x.q, round(x.total * CASE c.pagador WHEN 'regular' THEN 0.8 ELSE 1 END, 2) AS total,
		random() AS r1, random() AS r2, random() AS r3
	FROM compras x JOIN vol.clientes c ON c.n = x.cliente
	WHERE NOT (c.pagador = 'moroso' AND x.q >= 13)
), partes AS (
	SELECT cliente, q, total, r1, r2, 1 AS k, CASE WHEN r3 < 0.85 THEN 0.55 ELSE 1 END AS proporcion FROM a_pagar
	UNION ALL
	SELECT cliente, q, total, r1, r2, 2, 0.45 FROM a_pagar WHERE r3 < 0.85
)
INSERT INTO vol.cobros (cliente, at, total, sena)
SELECT cliente,
	now() - interval '362 days' + ((q + 1) * 15 + 2 + floor(r1 * 9) + (k - 1) * 4) * interval '1 day' + (11 + r2 * 6) * interval '1 hour',
	CASE WHEN k = 1 AND proporcion = 1 THEN total WHEN k = 1 THEN round(total * 0.55, 2) ELSE total - round(total * 0.55, 2) END,
	false
FROM partes;
DELETE FROM vol.cobros WHERE at > now() - interval '5 minutes' OR total <= 0;
INSERT INTO vol.cobros (cliente, order_id, at, total, sena, referencia)
SELECT v.cliente, v.id, v.at + interval '3 minutes', round(v.total * 0.3, -2), true, v.numero
FROM vol.ventas v WHERE NOT v.mostrador AND v.r4 < 0.8 AND round(v.total * 0.3, -2) > 0;
ALTER TABLE vol.cobros ADD COLUMN numero text, ADD COLUMN mov uuid DEFAULT gen_random_uuid(), ADD COLUMN medio text, ADD COLUMN r1 double precision DEFAULT random();
UPDATE vol.cobros SET medio = CASE WHEN sena THEN vol.elegir(ARRAY['efectivo', 'transferencia', 'transferencia', 'tarjeta_debito'], r1)
	ELSE vol.elegir(ARRAY['transferencia', 'transferencia', 'transferencia', 'efectivo', 'efectivo', 'cheque', 'cheque', 'echeq', 'transferencia', 'retencion'], r1) END;
UPDATE vol.cobros c SET numero = 'REC-' || lpad(o.rn::text, greatest(4, length(o.rn::text)), '0') FROM (SELECT id, row_number() OVER (ORDER BY at, id) rn FROM vol.cobros) o WHERE o.id = c.id;
CREATE INDEX ON vol.cobros (id);
INSERT INTO receipts (id, numero, customer_id, recibido_de, branch_id, total, estado, origen, concepto, account_movement_id,
	created_at, reparto_deudores, reparto_anticipo, reparto_b, order_id, created_by_user_id)
SELECT r.id, r.numero, c.id, coalesce(c.nombre, 'Consumidor final'), (SELECT id FROM branches WHERE slug = 'casa-central'), r.total, 'emitido',
	CASE WHEN r.sena THEN 'panel' ELSE vol.elegir(ARRAY['panel', 'mostrador', 'mostrador', 'portal'], r.r1) END::origen_recibo,
	CASE WHEN r.sena THEN 'Seña del pedido ' || r.referencia ELSE 'Pago a cuenta' END,
	CASE WHEN NOT r.sena THEN r.mov END, r.at,
	CASE WHEN r.sena THEN 0 ELSE round(r.total * 0.7, 2) END,
	CASE WHEN r.sena THEN r.total ELSE 0 END,
	CASE WHEN r.sena THEN 0 ELSE r.total - round(r.total * 0.7, 2) END,
	r.order_id,
	(SELECT id FROM "user" WHERE email LIKE 'volumen-admin%' LIMIT 1)
FROM vol.cobros r LEFT JOIN vol.clientes c ON c.n = r.cliente;
INSERT INTO account_movements (id, customer_id, tipo, monto, detalle, referencia, receipt_id, created_at)
SELECT r.mov, c.id, 'pago', -r.total, 'Recibo ' || r.numero, r.numero, r.id, r.at
FROM vol.cobros r JOIN vol.clientes c ON c.n = r.cliente WHERE NOT r.sena ORDER BY r.at;
-- Lo cobrado en efectivo en el mostrador entra al turno del día, con el
-- motivo con que lo anota cobros.efectivoALaCaja.
INSERT INTO cash_movements (session_id, tipo, monto, motivo, creado_por, created_at)
SELECT t.id, 'ingreso', r.total, 'Recibo ' || r.numero || ' — ' || x.recibido_de, x.created_by_user_id, r.at
FROM vol.cobros r JOIN receipts x ON x.id = r.id
JOIN vol.turnos t ON t.dia = (r.at AT TIME ZONE 'America/Argentina/Buenos_Aires')::date AND t.sucursal = x.branch_id
WHERE x.origen = 'mostrador' AND r.medio = 'efectivo';
UPDATE cash_sessions s SET contado = s.contado + i.monto
FROM (SELECT session_id, sum(monto) AS monto FROM cash_movements WHERE tipo = 'ingreso' GROUP BY 1) i
WHERE i.session_id = s.id AND s.estado = 'cerrada';

-- etapa: cheques
-- Los cheques: los de los recibos y los que entraron por el mostrador.
-- Lo vencido se depositó (y casi todo se acreditó), lo que no venció está
-- en la cartera, y unos pocos se endosaron a proveedores o rebotaron.
SELECT setseed(0.88);
CREATE TABLE vol.cheques AS
SELECT gen_random_uuid() AS id, r.id AS receipt_id, NULL::uuid AS order_payment_id, c.id AS customer_id, c.nombre AS librador,
	r.total AS importe, r.at, CASE WHEN r.medio = 'echeq' THEN 'echeq' ELSE 'fisico' END AS tipo, random() AS r1, random() AS r2
FROM vol.cobros r JOIN vol.clientes c ON c.n = r.cliente WHERE r.medio IN ('cheque', 'echeq')
UNION ALL
SELECT gen_random_uuid(), NULL, p.id, o.customer_id, o.contacto_nombre, p.importe, p.created_at, 'fisico', random(), random()
FROM order_payments p JOIN orders o ON o.id = p.order_id WHERE p.medio = 'cheque';
ALTER TABLE vol.cheques ADD COLUMN n int, ADD COLUMN fecha_pago timestamptz, ADD COLUMN estado text;
UPDATE vol.cheques c SET n = o.rn FROM (SELECT id, row_number() OVER (ORDER BY at, id) rn FROM vol.cheques) o WHERE o.id = c.id;
UPDATE vol.cheques SET fecha_pago = date_trunc('day', at) + (floor(r1 * 60) + 1) * interval '1 day' + interval '15 hours';
UPDATE vol.cheques SET estado = CASE
	WHEN fecha_pago > now() THEN CASE WHEN r2 < 0.15 THEN 'entregado' ELSE 'cartera' END
	WHEN r2 < 0.70 THEN 'acreditado' WHEN r2 < 0.80 THEN 'depositado' WHEN r2 < 0.95 THEN 'entregado'
	WHEN r2 < 0.98 THEN 'rechazado' ELSE 'cartera' END;
INSERT INTO cheques (id, sentido, tipo, numero, banco, librador, emision, fecha_pago, importe, estado, customer_id,
	order_payment_id, receipt_id, circuito, created_at, updated_at, motivo_rechazo)
SELECT id, 'recibido', tipo::tipo_cheque, lpad((10000000 + n)::text, 8, '0'),
	vol.elegir(ARRAY['Banco Nación', 'Banco Provincia', 'Galicia', 'Santander', 'BBVA', 'Macro', 'ICBC', 'Credicoop'], r1),
	librador, at - interval '2 days', fecha_pago, importe, estado::estado_cheque, customer_id, order_payment_id, receipt_id,
	'blanco', at, CASE WHEN estado = 'cartera' THEN at ELSE least(fecha_pago + interval '2 days', now()) END,
	CASE WHEN estado = 'rechazado' THEN 'Sin fondos' END
FROM vol.cheques;
INSERT INTO cheque_estados (cheque_id, desde, hacia, at)
SELECT id, 'cartera'::estado_cheque, CASE WHEN estado = 'entregado' THEN 'entregado' ELSE 'depositado' END::estado_cheque, least(fecha_pago, now())
FROM vol.cheques WHERE estado <> 'cartera'
UNION ALL
SELECT id, 'depositado'::estado_cheque, estado::estado_cheque, least(fecha_pago + interval '2 days', now())
FROM vol.cheques WHERE estado IN ('acreditado', 'rechazado');
INSERT INTO receipt_parts (receipt_id, medio, importe, cheque_id, referencia, orden)
SELECT r.id, r.medio::medio_de_cobro, r.total, ch.id, CASE WHEN r.medio = 'transferencia' THEN 'Transf. ' || r.numero END, 0
FROM vol.cobros r LEFT JOIN vol.cheques ch ON ch.receipt_id = r.id;

-- etapa: cortes
SELECT setseed(0.99);
CREATE TABLE vol.cortes AS
SELECT v.n, v.id AS order_id, v.at, v.sucursal, (SELECT r.variante FROM vol.renglones r WHERE r.venta = v.n ORDER BY r.orden LIMIT 1) AS variante,
	v.cliente, random() AS r1, random() AS r2
FROM vol.ventas v WHERE v.estado <> 'cancelado' AND v.r3 < 0.054;
ALTER TABLE vol.cortes ADD COLUMN id uuid DEFAULT gen_random_uuid(), ADD COLUMN numero text, ADD COLUMN estado text;
UPDATE vol.cortes c SET numero = 'CRT-' || o.rn FROM (SELECT n, row_number() OVER (ORDER BY at, n) rn FROM vol.cortes) o WHERE o.n = c.n;
UPDATE vol.cortes SET estado = CASE
	WHEN at < now() - interval '4 days' THEN CASE WHEN r1 < 0.85 THEN 'retirado' WHEN r1 < 0.95 THEN 'terminado' ELSE 'cancelado' END
	ELSE vol.elegir(ARRAY['en-cola', 'en-cola', 'en-proceso', 'terminado'], r1) END;
INSERT INTO cutting_orders (id, numero, customer_id, order_id, contacto_nombre, contacto_telefono, branch_id, variant_id, material_descripcion,
	placas, estado, urgente, created_at, updated_at, pasadas, placa_largo_mm, placa_ancho_mm, terminado_at, metros_corte, retira_el)
SELECT k.id, k.numero, c.id, k.order_id, coalesce(c.nombre, 'Consumidor final'), c.telefono, k.sucursal, x.id, x.descripcion,
	1 + floor(k.r2 * 3)::int, k.estado::estado_corte, (k.r2 < 0.1)::int, k.at, k.at + interval '1 day', 4 + floor(k.r1 * 12)::int,
	2750, 1830,
	CASE WHEN k.estado IN ('terminado', 'retirado') THEN least(k.at + interval '20 hours', now() - interval '1 minute') END,
	CASE WHEN k.estado IN ('terminado', 'retirado') THEN round((5 + k.r1 * 30)::numeric, 2) END,
	CASE WHEN k.estado IN ('en-cola', 'en-proceso') THEN (now() AT TIME ZONE 'America/Argentina/Buenos_Aires')::date + floor(k.r2 * 3)::int END
FROM vol.cortes k JOIN vol.variantes x ON x.n = k.variante LEFT JOIN vol.clientes c ON c.n = k.cliente;
INSERT INTO cutting_items (cutting_order_id, largo_mm, ancho_mm, cantidad, respeta_veta, canto_largo, canto_ancho, etiqueta, orden)
SELECT k.id, 300 + floor(random() * 2000)::int, 200 + floor(random() * 1000)::int, 1 + floor(random() * 6)::int, 1, floor(random() * 3)::int, floor(random() * 3)::int,
	'Pieza ' || j, j - 1
FROM vol.cortes k CROSS JOIN generate_series(1, 4) j;

-- etapa: compras
-- 600 facturas de proveedores con su deuda, y lo pagado de lo que venció.
SELECT setseed(0.12);
CREATE TABLE vol.compras AS
SELECT n, (SELECT id FROM suppliers WHERE codigo_legacy LIKE 'VOLP%' ORDER BY codigo_legacy OFFSET (n % 60) LIMIT 1) AS supplier_id,
	vol.momento(random(), random()) AS fecha, round((150000 + random() * 4000000)::numeric, 2) AS neto, gen_random_uuid() AS id, random() AS r1
FROM generate_series(1, 600) n;
ALTER TABLE vol.compras ADD COLUMN numero int;
UPDATE vol.compras c SET numero = o.rn FROM (SELECT id, row_number() OVER (PARTITION BY supplier_id ORDER BY fecha) + 1000 rn FROM vol.compras) o WHERE o.id = c.id;
INSERT INTO purchase_invoices (id, supplier_id, tipo, punto_venta, numero, fecha_emision, fecha_vencimiento, cae, neto, iva21, total, created_at, updated_at)
SELECT id, supplier_id, 'factura_a', 1 + (n % 4), numero, fecha, fecha + interval '30 days', lpad((86000000000000 + n)::text, 14, '0'),
	neto, round(neto * 0.21, 2), neto + round(neto * 0.21, 2), fecha, fecha
FROM vol.compras;
INSERT INTO supplier_movements (supplier_id, tipo, monto, referencia, detalle, purchase_invoice_id, created_at)
SELECT supplier_id, 'factura', neto + round(neto * 0.21, 2), lpad((1 + n % 4)::text, 5, '0') || '-' || lpad(numero::text, 8, '0'), 'Factura de compra', id, fecha
FROM vol.compras;
CREATE TABLE vol.pagos_prov AS
SELECT gen_random_uuid() AS id, supplier_id, least(fecha + interval '30 days', now() - interval '1 hour') AS fecha, neto + round(neto * 0.21, 2) AS total, n
FROM vol.compras WHERE fecha < now() - interval '30 days' AND r1 < 0.95;
INSERT INTO supplier_payments (id, supplier_id, fecha, total, neto, medio, referencia, created_at, circuito)
SELECT id, supplier_id, fecha, total, total, 'transferencia', 'Pago ' || n, fecha, 'blanco' FROM vol.pagos_prov;
INSERT INTO supplier_movements (supplier_id, tipo, monto, referencia, detalle, supplier_payment_id, created_at)
SELECT supplier_id, 'pago', -total, 'Pago ' || n, 'Pago a proveedor', id, fecha FROM vol.pagos_prov;

-- etapa: stock
-- 150.000 movimientos: las salidas de cada renglón vendido, las entradas
-- de las compras, los traslados entre sucursales y los ajustes de conteo.
SELECT setseed(0.13);
INSERT INTO inventory_movements (variant_id, branch_id, type, qty, note, created_at)
SELECT x.id, v.sucursal, 'venta', -r.cantidad, CASE WHEN v.mostrador THEN 'Mostrador ' ELSE 'Pedido ' END || v.numero, coalesce(v.entregado_at, v.at)
FROM vol.renglones r JOIN vol.ventas v ON v.n = r.venta JOIN vol.variantes x ON x.n = r.variante
WHERE v.estado = 'entregado' AND v.n % {{PARTES}} = {{PARTE}};

-- etapa: stock_entradas
SELECT setseed(0.14);
INSERT INTO inventory_movements (variant_id, branch_id, type, qty, note, created_at, costo_unitario)
SELECT x.id, (SELECT id FROM branches WHERE slug = 'casa-central'), 'ingreso', 10 + floor(random() * 90), 'Compra ' || c.numero, c.fecha, x.costo
FROM vol.compras c CROSS JOIN generate_series(1, 20) k
JOIN vol.variantes x ON x.n = 1 + ((c.n * 37 + k * 211) % 4000);
WITH t AS (
	SELECT gen_random_uuid() AS grupo, 1 + floor(4000 * power(random(), 1.5))::int AS variante, 1 + floor(random() * 20) AS qty,
		vol.momento(random(), random()) AS at
	FROM generate_series(1, 9000)
)
INSERT INTO inventory_movements (variant_id, branch_id, type, qty, note, transfer_group, created_at)
SELECT x.id, b.id, CASE WHEN b.slug = 'casa-central' THEN 'transferencia_salida' ELSE 'transferencia_entrada' END::movement_type,
	CASE WHEN b.slug = 'casa-central' THEN -t.qty ELSE t.qty END, 'Traslado al aserradero', t.grupo, t.at
FROM t JOIN vol.variantes x ON x.n = t.variante CROSS JOIN branches b;
INSERT INTO inventory_movements (variant_id, branch_id, type, qty, note, created_at)
SELECT x.id, (SELECT id FROM branches WHERE slug = 'casa-central'), 'ajuste', (floor(random() * 11) - 5), 'Ajuste por conteo', vol.momento(random(), random())
FROM generate_series(1, 28000) g JOIN vol.variantes x ON x.n = 1 + (g * 7 % 4000);

-- etapa: whatsapp
SELECT setseed(0.15);
CREATE TABLE vol.charlas AS
SELECT n, gen_random_uuid() AS id, CASE WHEN n <= 1500 AND n % 2 = 0 THEN n END AS cliente, random() AS r1
FROM generate_series(1, 3000) n;
INSERT INTO whatsapp_conversaciones (id, wa_jid, display_name, customer_id, estado, created_at, updated_at, no_leidos)
SELECT h.id, '549' || lpad((1150000000 + h.n)::text, 10, '0'), coalesce(c.nombre, 'Contacto ' || h.n), c.id, 'cerrada',
	now() - interval '365 days', now() - interval '365 days', 0
FROM vol.charlas h LEFT JOIN vol.clientes c ON c.n = h.cliente;

-- etapa: whatsapp_mensajes
SELECT setseed(0.16 + {{PARTE}} / 100.0);
INSERT INTO whatsapp_mensajes (conversacion_id, direccion, wa_message_id, cuerpo, estado, ocurrido_at, created_at, tipo, origen, cobrable, importado)
SELECT h.id, d::direccion_mensaje, 'wamid.VOL' || {{PARTE}} || '.' || g,
	CASE WHEN d = 'entrante' THEN vol.elegir(ARRAY['Hola, ¿tienen placas de 18 mm?', '¿Cuánto sale el corte?', 'Gracias!', '¿Hasta qué hora abren?', 'Paso a retirar mañana', 'Mando el despiece'], random())
		ELSE vol.elegir(ARRAY['¡Hola! Sí, tenemos.', 'Te paso el presupuesto.', 'Abrimos de 8 a 18.', 'Listo, te esperamos.', 'Ya está el corte.'], random()) END,
	CASE WHEN d = 'entrante' THEN 'leido' ELSE 'leido' END::estado_mensaje, at, at, 'text',
	CASE WHEN d = 'saliente' THEN vol.elegir(ARRAY['bot', 'panel', 'panel'], random()) END,
	false, false
FROM (
	SELECT g, 1 + floor(3000 * power(random(), 1.6))::int AS charla, CASE WHEN random() < 0.5 THEN 'entrante' ELSE 'saliente' END AS d,
		vol.momento(random(), random()) AS at
	FROM generate_series(1, 60000 / {{PARTES}}) g
) m JOIN vol.charlas h ON h.n = m.charla;

-- etapa: whatsapp_cierre
UPDATE whatsapp_conversaciones c SET ultimo_mensaje_at = u.at, ultimo_mensaje_preview = left(u.cuerpo, 80), ultimo_entrante_at = u.entrante, updated_at = u.at
FROM (SELECT conversacion_id, max(ocurrido_at) at, max(ocurrido_at) FILTER (WHERE direccion = 'entrante') entrante,
	(array_agg(cuerpo ORDER BY ocurrido_at DESC))[1] cuerpo FROM whatsapp_mensajes GROUP BY 1) u
WHERE u.conversacion_id = c.id;
UPDATE whatsapp_conversaciones SET estado = 'abierta', no_leidos = 1 + (extract(epoch FROM ultimo_mensaje_at)::bigint % 4)
WHERE ultimo_mensaje_at > now() - interval '2 days';

-- etapa: bitacora
SELECT setseed(0.17 + {{PARTE}} / 100.0);
INSERT INTO audit_log (usuario_id, usuario_nombre, usuario_email, usuario_rol, accion, entidad, entidad_id, descripcion, created_at)
SELECT u.id, u.name, u.email, 'vendedor', a.accion::accion_auditoria, a.entidad, gen_random_uuid()::text,
	initcap(a.entidad) || ' ' || vol.elegir(ARRAY['creado', 'modificado', 'cobrado', 'actualizado'], random()) || ' #' || g, vol.momento(random(), random())
FROM (
	SELECT g, vol.elegir(ARRAY['crear', 'editar', 'editar', 'cambiar_estado', 'cobrar', 'anular', 'exportar'], random()) AS accion,
		vol.elegir(ARRAY['pedido', 'pedido', 'pedido', 'cliente', 'producto', 'factura', 'recibo', 'caja', 'precio', 'stock', 'corte'], random()) AS entidad,
		floor(random() * 6)::int AS quien
	FROM generate_series(1, 300000 / {{PARTES}}) g
) a JOIN (SELECT id, name, email, row_number() OVER (ORDER BY email) - 1 AS k FROM "user" WHERE email LIKE 'volumen-%') u ON u.k = a.quien;

-- etapa: otros
-- Presupuestos, remitos de lo que se envió y el seguimiento de deudores.
SELECT setseed(0.18);
CREATE TABLE vol.presupuestos AS
SELECT n, gen_random_uuid() AS id, vol.momento(random(), random()) AS at, 301 + floor(random() * 1200)::int AS cliente, random() AS r1
FROM generate_series(1, 2000) n;
ALTER TABLE vol.presupuestos ADD COLUMN numero text;
UPDATE vol.presupuestos p SET numero = 'P-' || extract(year FROM p.at AT TIME ZONE 'America/Argentina/Buenos_Aires') || '-' || lpad(o.rn::text, 4, '0')
FROM (SELECT n, row_number() OVER (PARTITION BY extract(year FROM at AT TIME ZONE 'America/Argentina/Buenos_Aires') ORDER BY at, n) rn FROM vol.presupuestos) o WHERE o.n = p.n;
INSERT INTO quotes (id, numero, customer_id, contacto_nombre, contacto_telefono, branch_id, estado, origen, subtotal, total, valido_hasta, created_at, updated_at)
SELECT p.id, p.numero, c.id, c.nombre, c.telefono, (SELECT id FROM branches WHERE slug = 'casa-central'),
	CASE WHEN p.at > now() - interval '7 days' THEN vol.elegir(ARRAY['pendiente', 'enviado'], p.r1)
		ELSE vol.elegir(ARRAY['aceptado', 'rechazado', 'vencido', 'vencido'], p.r1) END::estado_presupuesto,
	vol.elegir(ARRAY['mostrador', 'telefono', 'whatsapp', 'sitio'], p.r1)::origen_presupuesto, 0, 0, p.at + interval '15 days', p.at, p.at
FROM vol.presupuestos p JOIN vol.clientes c ON c.n = p.cliente;
INSERT INTO quote_items (quote_id, variant_id, descripcion, unidad, cantidad, precio_unitario, subtotal, orden)
SELECT p.id, x.id, x.descripcion, x.unidad, q, x.precio, q * x.precio, k - 1
FROM vol.presupuestos p CROSS JOIN generate_series(1, 3) k
JOIN vol.variantes x ON x.n = 1 + ((p.n * 13 + k * 101) % 4000), LATERAL (SELECT 1 + (p.n + k) % 5 AS q) qq;
UPDATE quotes q SET subtotal = s.t, total = s.t FROM (SELECT quote_id, sum(subtotal) t FROM quote_items GROUP BY 1) s WHERE s.quote_id = q.id;
INSERT INTO deliveries (numero, order_id, branch_id, tipo, estado, receptor_nombre, entregado_at, created_at, updated_at)
SELECT 'REM-' || lpad((row_number() OVER (ORDER BY v.entregado_at))::text, 4, '0'), v.id, v.sucursal, 'envio', 'entregada', 'Quien recibe', v.entregado_at, v.entregado_at, v.entregado_at
FROM vol.ventas v WHERE v.envio AND v.estado = 'entregado';
INSERT INTO customer_follow_ups (customer_id, etapa, asunto, proxima_accion_at, created_at, updated_at)
SELECT c.id, 'pendiente', 'Llamar por la deuda', now() + (floor(random() * 7) - 3) * interval '1 day', now() - interval '20 days', now() - interval '20 days'
FROM vol.clientes c WHERE c.pagador IN ('moroso', 'regular');

-- etapa: cerrar
ALTER TABLE orders ENABLE TRIGGER mjbj_vivo_pedidos;
ALTER TABLE invoices ENABLE TRIGGER mjbj_vivo_facturas;
ALTER TABLE receipts ENABLE TRIGGER mjbj_vivo_recibos;
ALTER TABLE payments ENABLE TRIGGER mjbj_vivo_cobros;
ALTER TABLE whatsapp_mensajes ENABLE TRIGGER mjbj_vivo_mensajes;
ALTER TABLE cutting_orders ENABLE TRIGGER mjbj_vivo_cortes;
ALTER TABLE price_list_items ENABLE TRIGGER mjbj_vivo_precios;
DROP SCHEMA vol CASCADE;
