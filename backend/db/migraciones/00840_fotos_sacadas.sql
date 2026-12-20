-- +goose Up
-- Las fotos que se sacan de un producto (casos de la segunda tanda, 40:
-- alguien borró algo sin querer). Antes se borraban de la galería y del
-- disco en el acto, y para volver a tenerla había que subirla de nuevo, si
-- alguien la tenía. Ahora la fila pasa acá con todo lo que hace falta para
-- volver a ponerla, el archivo queda en el disco, y la limpieza de cada hora
-- borra las de más de treinta días con su archivo.
CREATE TABLE fotos_sacadas (
  id uuid PRIMARY KEY,
  product_id uuid NOT NULL REFERENCES products(id) ON DELETE CASCADE,
  url text NOT NULL,
  alt text,
  sort_order integer NOT NULL DEFAULT 0,
  origen_biblioteca text,
  variant_id uuid REFERENCES product_variants(id) ON DELETE SET NULL,
  sacada_por text REFERENCES "user"(id) ON DELETE SET NULL,
  sacada_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX fotos_sacadas_producto_idx ON fotos_sacadas (product_id, sacada_at DESC);

-- +goose Down
DROP TABLE fotos_sacadas;
