-- +goose Up
-- Cada vez que el bot pasa una conversación a una persona (la tarde de la
-- dueña, tarea 10, 27/12/2026).
--
-- La conversación guarda solo su estado de ahora (bot_estado,
-- bot_derivada_at, bot_motivo), y resolverla o devolverla al bot lo borra:
-- «¿qué hizo el bot hoy?» no podía saber cuántas veces derivó ni por qué, y
-- una derivada que se resolvió sin escribirle contaba como «del bot».
--
-- Una fila por derivación: cuándo, el motivo (lo que queda en bot_motivo) y
-- la razón corta con la que se agrupa («pidió un descuento»), si siguió por
-- la bandeja o con el enlace al número humano (y si lo abrió), y qué pasó
-- después: cuándo la tomó una persona (escribió desde el panel o el
-- teléfono, «Atiendo yo» o se la asignaron) y cuándo terminó (resuelta o
-- devuelta al bot). Abierta mientras terminada_at es null.
-- +goose StatementBegin
CREATE TABLE whatsapp_derivaciones (
	id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	conversacion_id uuid NOT NULL REFERENCES whatsapp_conversaciones(id) ON DELETE CASCADE,
	at timestamptz NOT NULL,
	motivo text,
	razon text NOT NULL,
	via text NOT NULL CHECK (via IN ('panel', 'enlace')),
	-- El token del enlace corto (/api/whatsapp/hablar/<token>), con «enlace».
	token text,
	enlace_abierto_at timestamptz,
	tomada_at timestamptz,
	tomada_por_user_id text REFERENCES "user"(id) ON DELETE SET NULL,
	tomada_como text CHECK (tomada_como IN ('panel', 'telefono', 'atiendo', 'asignada')),
	terminada_at timestamptz,
	terminada_como text CHECK (terminada_como IN ('resuelta', 'bot')),
	created_at timestamptz NOT NULL DEFAULT now(),
	CHECK ((terminada_at IS NULL) = (terminada_como IS NULL))
);
-- +goose StatementEnd
-- +goose StatementBegin
CREATE INDEX whatsapp_derivaciones_conversacion_idx ON whatsapp_derivaciones (conversacion_id, at DESC);
-- +goose StatementEnd
-- El resumen del día: las derivaciones de un período.
-- +goose StatementBegin
CREATE INDEX whatsapp_derivaciones_at_idx ON whatsapp_derivaciones (at);
-- +goose StatementEnd
-- +goose StatementBegin
CREATE INDEX whatsapp_derivaciones_token_idx ON whatsapp_derivaciones (token) WHERE token IS NOT NULL;
-- +goose StatementEnd
-- Las que siguen derivadas de la última semana, con lo que se sabe: el
-- resumen de esta semana no arranca de cero. «Atiende Marta.» es «Atiendo
-- yo», no una derivación del bot. La razón, con las mismas palabras que
-- razonDelMotivo (internal/whatsapp/derivaciones.go), en lo principal.
-- +goose StatementBegin
INSERT INTO whatsapp_derivaciones (conversacion_id, at, motivo, razon, via, token, tomada_at, tomada_como, tomada_por_user_id)
SELECT c.id, c.bot_derivada_at, nullif(btrim(c.bot_motivo), ''),
       CASE
         WHEN c.bot_motivo ILIKE '%reclamo%' THEN 'hizo un reclamo'
         WHEN c.bot_motivo ILIKE '%tope de whatsapp%' THEN 'se llegó al tope de WhatsApp del mes'
         WHEN c.bot_motivo ILIKE '%demasiadas veces%' THEN 'el bot contestó demasiadas veces seguidas'
         WHEN c.bot_motivo ILIKE '%no pudo contestar%' THEN 'el bot no pudo contestar'
         WHEN c.bot_motivo ILIKE '%cupón%' OR c.bot_motivo ILIKE '%descuento%' THEN 'pidió un descuento'
         WHEN c.bot_motivo ILIKE '%cancelar%' THEN 'quiere cancelar un pedido'
         WHEN c.bot_motivo ILIKE 'factura%' THEN 'pidió factura con sus datos'
         WHEN c.bot_motivo ILIKE '%mandó un archivo%' THEN 'mandó un archivo'
         WHEN c.bot_motivo ILIKE '%su cuenta%' THEN 'preguntó por su cuenta'
         WHEN c.bot_motivo ILIKE '%su pedido%' THEN 'preguntó por su pedido'
         WHEN c.bot_motivo ILIKE '%presupuesto de%' OR c.bot_motivo ILIKE '%sin precio%' THEN 'pidió un presupuesto que el bot no cotizó'
         ELSE 'una consulta que el bot no resuelve'
       END,
       CASE WHEN c.bot_derivacion_token IS NOT NULL THEN 'enlace' ELSE 'panel' END,
       c.bot_derivacion_token,
       coalesce(t.primero, CASE WHEN c.asignado_a_user_id IS NOT NULL THEN c.bot_derivada_at END),
       coalesce(t.origen, CASE WHEN c.asignado_a_user_id IS NOT NULL THEN 'asignada' END),
       CASE WHEN t.primero IS NULL THEN c.asignado_a_user_id ELSE t.por END
  FROM whatsapp_conversaciones c
  LEFT JOIN LATERAL (
    SELECT m.ocurrido_at AS primero, m.origen, m.enviado_por_user_id AS por
      FROM whatsapp_mensajes m
     WHERE m.conversacion_id = c.id AND m.direccion = 'saliente' AND m.origen IN ('panel', 'telefono')
       AND m.ocurrido_at >= c.bot_derivada_at
     ORDER BY m.ocurrido_at LIMIT 1
  ) t ON true
 WHERE c.bot_estado = 'derivada' AND c.estado = 'abierta' AND c.bot_derivada_at > now() - interval '7 days'
   AND coalesce(c.bot_motivo, '') NOT LIKE 'Atiende %';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE whatsapp_derivaciones;
-- +goose StatementEnd
