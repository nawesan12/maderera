-- +goose Up
-- La autorización a distancia (casos del mostrador, 9 y 10): la dueña no
-- está y el vendedor necesita su firma para un descuento o para pasar el
-- límite de una cuenta. Antes la única salida era que le dictara el PIN por
-- teléfono, y un PIN dictado delante del cliente deja de ser de ella. Ahora
-- el vendedor la pide desde el mostrador, a ella le llega al teléfono con
-- la cifra, y la autoriza (o no) con su sesión. La venta recibe la misma
-- ficha que da un PIN correcto: atada a la operación y a los montos.
CREATE TABLE autorizaciones_a_distancia (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  -- Lo que se autoriza, como lo pidió Go al vendedor (autorizacion.Motivo).
  -- Anular también: se cobró en efectivo lo que se pagó con débito, y la
  -- dueña no está (casos del mostrador, 5).
  motivo text NOT NULL CHECK (motivo IN ('precio', 'credito', 'costo', 'anular')),
  monto numeric(14, 2) NOT NULL CHECK (monto >= 0),
  credito numeric(14, 2) NOT NULL DEFAULT 0 CHECK (credito >= 0),
  -- La clave de la venta: la ficha vale solo para ella.
  clave text NOT NULL,
  branch_id uuid REFERENCES branches(id) ON DELETE SET NULL,
  -- Lo que lee la dueña para decidir: el cliente, cuántos renglones, el total.
  detalle text NOT NULL DEFAULT '',
  pedida_por text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
  estado text NOT NULL DEFAULT 'pedida' CHECK (estado IN ('pedida', 'autorizada', 'rechazada')),
  resuelta_por text REFERENCES "user"(id) ON DELETE SET NULL,
  resuelta_at timestamptz,
  ficha text,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX autorizaciones_a_distancia_pedidas_idx ON autorizaciones_a_distancia (created_at) WHERE estado = 'pedida';

-- +goose Down
DROP TABLE autorizaciones_a_distancia;
