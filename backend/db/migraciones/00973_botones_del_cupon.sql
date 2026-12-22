-- +goose Up
-- Los botones del aviso «No te vayas» pasan a su tarjeta (Nahuel,
-- 22/12/2026). El texto del botón principal y el de cerrar se editaban en
-- Textos y fotos del sitio (avisos.cupon.usar y avisos.cupon.ahora-no), lejos
-- de la tarjeta del aviso, y la dueña no los encontraba. Y el botón solo
-- podía abrir WhatsApp: ahora puede llevar a una página del sitio.
--
-- Se siembran con lo que se ve hoy: si la clienta ya había cambiado alguno de
-- los dos textos, sigue diciendo eso; si no, el de siempre. Las filas viejas
-- de textos_del_sitio se borran para que no quede un segundo lugar que no
-- hace nada (las claves ya no están en lib/sitio/editables/avisos.ts).
INSERT INTO site_settings (clave, valor, descripcion) VALUES
  ('cupon_salida_boton',
   COALESCE((SELECT NULLIF(btrim(valor), '') FROM textos_del_sitio WHERE clave = 'avisos.cupon.usar'), 'Usar el código en WhatsApp'),
   'Aviso «No te vayas»: texto del botón principal'),
  ('cupon_salida_destino', 'whatsapp', 'Aviso «No te vayas»: adónde lleva el botón (whatsapp o pagina)'),
  ('cupon_salida_enlace', '', 'Aviso «No te vayas»: la página adonde lleva el botón'),
  ('cupon_salida_cerrar',
   COALESCE((SELECT NULLIF(btrim(valor), '') FROM textos_del_sitio WHERE clave = 'avisos.cupon.ahora-no'), 'Ahora no'),
   'Aviso «No te vayas»: texto del botón para cerrar')
ON CONFLICT (clave) DO NOTHING;

DELETE FROM textos_del_sitio WHERE clave IN ('avisos.cupon.usar', 'avisos.cupon.ahora-no');

-- +goose Down
-- Lo que se haya cambiado vuelve a Textos del sitio; lo de siempre no deja
-- fila, como cuando nadie lo tocó.
INSERT INTO textos_del_sitio (clave, valor)
SELECT 'avisos.cupon.usar', valor FROM site_settings
 WHERE clave = 'cupon_salida_boton' AND valor <> 'Usar el código en WhatsApp'
ON CONFLICT (clave) DO NOTHING;
INSERT INTO textos_del_sitio (clave, valor)
SELECT 'avisos.cupon.ahora-no', valor FROM site_settings
 WHERE clave = 'cupon_salida_cerrar' AND valor <> 'Ahora no'
ON CONFLICT (clave) DO NOTHING;
DELETE FROM site_settings
 WHERE clave IN ('cupon_salida_boton', 'cupon_salida_destino', 'cupon_salida_enlace', 'cupon_salida_cerrar');
