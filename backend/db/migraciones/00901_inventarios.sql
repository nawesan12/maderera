-- +goose Up
-- El inventario anual, entre varios (casos de la tercera tanda, 57): se abre
-- uno por sucursal con sus sectores, cada persona cuenta el suyo desde el
-- teléfono y al cerrar se ajusta el stock de una sola vez. Lo contado de una
-- medida es la suma de todos los sectores; lo que no se contó queda como
-- está.
CREATE TABLE inventarios (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  numero text NOT NULL UNIQUE,
  branch_id uuid NOT NULL REFERENCES branches(id),
  estado text NOT NULL DEFAULT 'abierto' CHECK (estado IN ('abierto', 'cerrado', 'anulado')),
  created_by_user_id text REFERENCES "user"(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  cerrado_por text REFERENCES "user"(id) ON DELETE SET NULL,
  cerrado_at timestamptz,
  ajustes integer
);
-- Uno abierto por sucursal: dos a la vez cuentan lo mismo dos veces.
CREATE UNIQUE INDEX inventarios_uno_abierto_idx ON inventarios (branch_id) WHERE estado = 'abierto';

CREATE TABLE inventario_sectores (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  inventario_id uuid NOT NULL REFERENCES inventarios(id) ON DELETE CASCADE,
  nombre text NOT NULL,
  orden integer NOT NULL DEFAULT 0,
  terminado_por text REFERENCES "user"(id) ON DELETE SET NULL,
  terminado_at timestamptz,
  UNIQUE (inventario_id, nombre)
);

CREATE TABLE inventario_conteos (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  inventario_id uuid NOT NULL REFERENCES inventarios(id) ON DELETE CASCADE,
  sector_id uuid NOT NULL REFERENCES inventario_sectores(id) ON DELETE CASCADE,
  variant_id uuid NOT NULL REFERENCES product_variants(id),
  cantidad numeric(14, 3) NOT NULL CHECK (cantidad >= 0),
  contado_por text REFERENCES "user"(id) ON DELETE SET NULL,
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (sector_id, variant_id)
);
CREATE INDEX inventario_conteos_inventario_idx ON inventario_conteos (inventario_id, variant_id);

-- +goose Down
DROP TABLE inventario_conteos;
DROP TABLE inventario_sectores;
DROP TABLE inventarios;
