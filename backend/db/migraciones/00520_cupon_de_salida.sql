-- +goose Up
-- El aviso «No te vayas» (pedido de la clienta, 8/12/2026): sale cuando la
-- persona está por irse del sitio y le deja un código de descuento para usar
-- por WhatsApp durante unas horas. El descuento lo aplica quien atiende: el
-- sitio no vende (la tienda está apagada), así que no hay cupón en el carrito.
--
-- Se edita en Tienda y contenido › «No te vayas» (no en Textos del sitio:
-- internal/contenido/cupon.go). El título, el texto y el mensaje aceptan
-- {codigo}, {porcentaje} y {horas}, que el sitio cambia por lo de abajo; así
-- cambiar el código no deja un mensaje de WhatsApp con el código viejo.
-- Arranca prendido, con los valores del pedido.
INSERT INTO site_settings (clave, valor, descripcion) VALUES
  ('cupon_salida_activo', 'si', 'Aviso «No te vayas»: encendido (si o no)'),
  ('cupon_salida_titulo', 'No te vayas', 'Aviso «No te vayas»: título'),
  ('cupon_salida_texto', '¿Dudas? ¿Consultas? Tenés un beneficio activo por {horas} horas: usá este código de descuento.', 'Aviso «No te vayas»: texto'),
  ('cupon_salida_codigo', 'MADERERA2026', 'Aviso «No te vayas»: código de descuento'),
  ('cupon_salida_porcentaje', '20', 'Aviso «No te vayas»: porcentaje de descuento'),
  ('cupon_salida_horas', '24', 'Aviso «No te vayas»: horas que dura el beneficio'),
  ('cupon_salida_mensaje', 'Hola! Tengo el código {codigo} ({porcentaje} % off) y quiero consultar por…', 'Aviso «No te vayas»: mensaje de WhatsApp')
ON CONFLICT (clave) DO NOTHING;

-- +goose Down
DELETE FROM site_settings WHERE clave LIKE 'cupon\_salida\_%';
