-- +goose Up
-- Los retazos (casos del equipo, 25): el pedazo útil que sobra de una placa
-- cortada y queda en la maderera. La ficha del corte decía «al stock» y no
-- iba a ningún lado. No es stock por medida (cada retazo es único, con su
-- largo y su ancho): es una lista que se busca por la medida que se
-- necesita. Venderlo o tirarlo lo saca de la lista; no mueve plata.
CREATE SEQUENCE retazos_numero_seq;

CREATE TABLE retazos (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  numero integer NOT NULL DEFAULT nextval('retazos_numero_seq') UNIQUE,
  -- La placa de la que salió, si es del catálogo; el material, siempre.
  variant_id uuid REFERENCES product_variants(id) ON DELETE SET NULL,
  material text NOT NULL,
  largo_mm integer NOT NULL CHECK (largo_mm > 0),
  ancho_mm integer NOT NULL CHECK (ancho_mm > 0 AND ancho_mm <= largo_mm),
  branch_id uuid NOT NULL REFERENCES branches(id),
  cutting_order_id uuid REFERENCES cutting_orders(id) ON DELETE SET NULL,
  estado text NOT NULL DEFAULT 'disponible' CHECK (estado IN ('disponible', 'vendido', 'descartado')),
  notas text,
  creado_por text REFERENCES "user"(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  cerrado_por text REFERENCES "user"(id) ON DELETE SET NULL,
  cerrado_at timestamptz
);
ALTER SEQUENCE retazos_numero_seq OWNED BY retazos.numero;

CREATE INDEX retazos_disponibles_idx ON retazos (largo_mm, ancho_mm) WHERE estado = 'disponible';
CREATE INDEX retazos_corte_idx ON retazos (cutting_order_id) WHERE cutting_order_id IS NOT NULL;

-- +goose Down
DROP TABLE retazos;
