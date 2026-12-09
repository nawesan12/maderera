-- +goose Up
-- Las fotos de un producto que todavía no se guardó (la clienta, 8/12/2026:
-- «la foto se tiene que poder cargar en el momento, también en el alta»).
--
-- La galería necesitaba el id del producto, así que en el alta había que
-- guardar primero y volver a entrar para subir la foto. Ahora la foto se
-- sube apenas se elige y queda acá, sin producto; al crear el producto pasa
-- a `product_images` en la misma transacción. Lo que nadie reclamó en un día
-- (un alta cancelada, una pestaña cerrada) lo borra la tarea
-- «fotos-pendientes» del worker, con su archivo.
CREATE TABLE fotos_pendientes (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  url text NOT NULL,
  subida_por text REFERENCES "user"(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX fotos_pendientes_created_idx ON fotos_pendientes (created_at);

-- +goose Down
DROP TABLE fotos_pendientes;
