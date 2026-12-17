-- +goose Up
-- Todo lo público se edita desde el panel (la clienta, 17/12/2026: «tiene que
-- poder editar absolutamente toda la plataforma: avisos, CTAs, fotos, links,
-- nombres, TODO»).
--
-- Una fila por texto, foto o enlace que la clienta cambió. Lo que no está acá
-- sale con su valor de siempre, que vive en el código junto a la lista de lo
-- editable (lib/sitio/editables): así la página nunca queda vacía, y «Volver
-- al original» es borrar la fila. El tipo sale del final de la clave:
-- «.imagen» es una foto subida (o una del sitio), «.enlace» una dirección, y
-- el resto, texto.
CREATE TABLE textos_del_sitio (
  clave text PRIMARY KEY CHECK (clave ~ '^[a-z0-9]+([._-][a-z0-9]+)*$' AND char_length(clave) <= 120),
  valor text NOT NULL CHECK (char_length(valor) <= 6000),
  updated_at timestamp with time zone DEFAULT now() NOT NULL
);

-- +goose Down
DROP TABLE textos_del_sitio;
