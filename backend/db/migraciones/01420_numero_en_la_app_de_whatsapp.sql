-- +goose Up
-- 1/1/2027: el número de la maderera pasa a la app WhatsApp Business, con el
-- agente de IA de Meta (Meta Business Agent) contestando. Con el número
-- fuera de la Cloud API, el bot propio no recibe nada y la bandeja del panel
-- queda sin uso: el bot se apaga (el código queda; se vuelve a prender en
-- WhatsApp › Configuración) y la bandeja sale del menú hasta que se
-- reconecte la API (Configuración › Agente de Meta).
UPDATE site_settings SET valor = 'no' WHERE clave = 'whatsapp_bot';
INSERT INTO site_settings (clave, valor, descripcion) VALUES
	('whatsapp_bandeja', 'no', 'La bandeja de WhatsApp en el menú del panel (con el número en la Cloud API)')
ON CONFLICT (clave) DO NOTHING;

-- +goose Down
DELETE FROM site_settings WHERE clave = 'whatsapp_bandeja';
