-- +goose Up
-- La cuenta de Mercado Pago de la maderera, conectada por OAuth desde
-- /admin/pagos con la aplicación «MJBJ Plataforma» (pagos.Conexion). Una sola
-- fila: cobra una sola cuenta. Los tokens van cifrados con MP_CLAVE_CIFRADO
-- (AES-256-GCM): una copia de la base no alcanza para cobrar ni devolver.
-- +goose StatementBegin
CREATE TABLE mercadopago_conexion (
  id smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1),
  mp_user_id text NOT NULL,
  cuenta text NOT NULL DEFAULT '',
  access_token_cifrado text NOT NULL,
  refresh_token_cifrado text NOT NULL,
  public_key text NOT NULL DEFAULT '',
  de_prueba boolean NOT NULL DEFAULT false,
  vence_at timestamptz NOT NULL,
  renovado_at timestamptz,
  conectado_por text REFERENCES "user"(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE mercadopago_conexion;
-- +goose StatementEnd
