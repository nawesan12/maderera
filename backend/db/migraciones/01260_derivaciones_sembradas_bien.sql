-- +goose Up
-- Lo que la 01240 sembró, corregido (revisión del 27/12/2026).
--
-- La 01240 cargó las derivaciones abiertas de la última semana desde la
-- conversación, y decidió mal dos cosas:
--
--   · «por el enlace» si la conversación tenía bot_derivacion_token, que no
--     se borra nunca: una charla que alguna vez recibió el enlace quedaba
--     «por el enlace» aunque esta derivación fuera por la bandeja, y no
--     aparecía en «Para contestar». Ahora es «por el enlace» solo si el
--     bot mandó un mensaje con ese enlace cerca de la derivación; si no,
--     por la bandeja y sin token.
--   · la razón, con un CASE al que le faltaban ramas de razonDelMotivo
--     (internal/whatsapp/derivaciones.go): «mejor precio», el cambio o la
--     repetición de un pedido, la factura que salió mal, el CBU, el carrito,
--     el tope del bot, el envío y parte de los presupuestos caían en «una
--     consulta que el bot no resuelve». Ahora son las mismas ramas, en el
--     mismo orden (TestMigracion01260 las compara con razonDelMotivo).
--
-- Solo las filas que sembró la 01240: su created_at es el de la migración y
-- su at el bot_derivada_at de antes. Las que anota el bot llevan at = ahora.
-- +goose StatementBegin
WITH sembradas AS (
	SELECT d.id,
	       lower(btrim(coalesce(d.motivo, ''), E' \t\r\n')) AS t,
	       (d.token IS NOT NULL AND EXISTS (
	          SELECT 1 FROM whatsapp_mensajes m
	           WHERE m.conversacion_id = d.conversacion_id AND m.direccion = 'saliente'
	             AND m.ocurrido_at BETWEEN d.at - interval '10 minutes' AND d.at + interval '10 minutes'
	             AND strpos(coalesce(m.cuerpo, ''), '/api/whatsapp/hablar/' || d.token) > 0)) AS con_enlace
	  FROM whatsapp_derivaciones d
	 WHERE d.created_at > d.at + interval '1 minute'
)
UPDATE whatsapp_derivaciones d
   SET via = CASE WHEN s.con_enlace THEN 'enlace' ELSE 'panel' END,
       token = CASE WHEN s.con_enlace THEN d.token END,
       enlace_abierto_at = CASE WHEN s.con_enlace THEN d.enlace_abierto_at END,
       razon = CASE
         WHEN s.t = '' THEN d.razon
         WHEN strpos(s.t, 'reclamo') > 0 THEN 'hizo un reclamo'
         WHEN strpos(s.t, 'tope de whatsapp') > 0 THEN 'se llegó al tope de WhatsApp del mes'
         WHEN strpos(s.t, 'demasiadas veces') > 0 THEN 'el bot contestó demasiadas veces seguidas'
         WHEN strpos(s.t, 'no pudo contestar') > 0 THEN 'el bot no pudo contestar'
         WHEN strpos(s.t, 'cupón') > 0 OR strpos(s.t, 'cupon') > 0 OR strpos(s.t, 'descuento') > 0
           OR strpos(s.t, 'mejor precio') > 0 THEN 'pidió un descuento'
         WHEN strpos(s.t, 'cancelar') > 0 THEN 'quiere cancelar un pedido'
         WHEN strpos(s.t, 'cambio en su pedido') > 0 THEN 'pidió un cambio en su pedido'
         WHEN strpos(s.t, 'repetir un pedido') > 0 THEN 'quiere repetir un pedido'
         WHEN strpos(s.t, 'factura salió mal') > 0 THEN 'dice que la factura salió mal'
         WHEN s.t LIKE 'factura%' THEN 'pidió factura con sus datos'
         WHEN strpos(s.t, 'mandó un archivo') > 0 THEN 'mandó un archivo'
         WHEN strpos(s.t, 'su cuenta') > 0 THEN 'preguntó por su cuenta'
         WHEN strpos(s.t, 'su pedido') > 0 OR strpos(s.t, 'pedido de otra persona') > 0 THEN 'preguntó por su pedido'
         WHEN strpos(s.t, 'cbu') > 0 THEN 'pidió los datos para transferir'
         WHEN strpos(s.t, 'carrito') > 0 THEN 'quería comprar y el bot no pudo armar el pedido'
         WHEN strpos(s.t, 'tope del bot') > 0 OR strpos(s.t, 'tope del carrito') > 0 THEN 'pidió más de lo que arma el bot'
         WHEN strpos(s.t, 'llegan a') > 0 THEN 'preguntó si llegamos con el envío'
         WHEN strpos(s.t, 'presupuesto de') > 0 OR strpos(s.t, 'sin precio') > 0 OR strpos(s.t, 'no se cotizó') > 0
           OR strpos(s.t, 'no quedó clara') > 0 OR strpos(s.t, 'se vende') > 0 OR strpos(s.t, 'también pidió') > 0
           THEN 'pidió un presupuesto que el bot no cotizó'
         ELSE 'una consulta que el bot no resuelve'
       END
  FROM sembradas s
 WHERE s.id = d.id;
-- +goose StatementEnd

-- +goose Down
-- Lo de antes estaba mal: no se vuelve a eso.
SELECT 1;
