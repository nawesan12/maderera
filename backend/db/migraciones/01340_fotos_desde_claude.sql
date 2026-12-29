-- +goose Up
-- Las fotos de los productos desde Claude (30/12/2026, internal/fotoslote):
-- Nahuel, «no necesito que sea rápido, necesito que sea automático».
--
-- Un lote es lo que se bajó y se preparó (de links, de una carpeta de
-- Drive, de un ZIP) y espera el «confirmar»: nada toca el catálogo antes.
-- Los archivos preparados viven en la carpeta privada (lotes/<id>/); acá,
-- qué va a qué producto y qué falló. Lo usa el conector y lo va a usar la
-- pantalla de carga masiva del panel.
CREATE TABLE fotos_lotes (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
  -- La conexión de Claude que lo armó (solo ella lo confirma); null si
  -- vino del panel.
  conexion_id uuid REFERENCES conector_conexiones(id) ON DELETE CASCADE,
  origen text NOT NULL,
  items jsonb NOT NULL,
  creado_at timestamptz NOT NULL DEFAULT now(),
  vence_at timestamptz NOT NULL,
  aplicado_at timestamptz
);
CREATE INDEX fotos_lotes_vence_idx ON fotos_lotes (vence_at);

-- El link para subir fotos desde el celular: corto, de un solo uso, 30
-- minutos, atado a quien lo pidió y a los productos. Del token, solo el hash.
CREATE TABLE fotos_enlaces (
  hash text PRIMARY KEY,
  user_id text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
  conexion_id uuid REFERENCES conector_conexiones(id) ON DELETE CASCADE,
  productos uuid[] NOT NULL,
  creado_at timestamptz NOT NULL DEFAULT now(),
  vence_at timestamptz NOT NULL,
  usado_at timestamptz
);

-- +goose Down
DROP TABLE IF EXISTS fotos_enlaces;
DROP TABLE IF EXISTS fotos_lotes;
