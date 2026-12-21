-- +goose Up
-- Cambiar la sierra a tiempo (casos de la cuarta tanda, 78): cada corte que
-- sale de la máquina deja anotados los metros que cortó (la suma de las
-- líneas de su plano) y cada tarea de mantenimiento cuenta los metros de los
-- cortes terminados desde la última vez que se hizo. Al hacerla, el
-- contador vuelve a cero y queda el registro.
ALTER TABLE cutting_orders ADD COLUMN metros_corte numeric(10, 2);
CREATE INDEX cutting_orders_metros_idx ON cutting_orders (terminado_at) WHERE metros_corte IS NOT NULL;

CREATE TABLE mantenimientos (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  -- «Seccionadora», y qué se le hace: «Afilar la sierra».
  maquina text NOT NULL,
  tarea text NOT NULL,
  -- La sucursal de la máquina: cuentan los cortes de esa sucursal. Nula, todos.
  branch_id uuid REFERENCES branches(id) ON DELETE SET NULL,
  cada_metros integer NOT NULL CHECK (cada_metros > 0),
  -- Desde cuándo se cuenta: el alta o la última vez que se hizo.
  desde timestamptz NOT NULL DEFAULT now(),
  activo boolean NOT NULL DEFAULT true,
  creado_por text REFERENCES "user"(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE mantenimientos_hechos (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  mantenimiento_id uuid NOT NULL REFERENCES mantenimientos(id) ON DELETE CASCADE,
  -- Los metros que llevaba cuando se hizo.
  metros numeric(12, 2) NOT NULL,
  nota text,
  hecho_por text REFERENCES "user"(id) ON DELETE SET NULL,
  hecho_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX mantenimientos_hechos_idx ON mantenimientos_hechos (mantenimiento_id, hecho_at DESC);

-- +goose Down
DROP TABLE mantenimientos_hechos;
DROP TABLE mantenimientos;
DROP INDEX cutting_orders_metros_idx;
ALTER TABLE cutting_orders DROP COLUMN metros_corte;
