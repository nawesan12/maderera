-- +goose Up
-- El conector de Claude (29/12/2026, internal/conector): el ERP como
-- servidor MCP remoto en /mcp, con OAuth 2.1 para que el personal lo agregue
-- en claude.ai o en Claude Code con su usuario del panel.
--
-- Ningún token se guarda en claro: solo su SHA-256. Quien lea la base (o un
-- respaldo) no puede usar una conexión ajena.

-- Las apps que se registraron solas (RFC 7591). Públicas: no tienen secreto,
-- las protege PKCE. Las direcciones de vuelta son una lista blanca
-- (conector/oauth.go): claude.ai, claude.com y la de Claude Code en la
-- propia compu.
CREATE TABLE conector_clientes (
  id text PRIMARY KEY,
  nombre text NOT NULL,
  redirecciones text[] NOT NULL,
  ip text,
  creado_at timestamptz NOT NULL DEFAULT now()
);

-- El código de un solo uso que vuelve a la app después de entrar (10
-- minutos). Con el desafío de PKCE (S256) y el recurso pedido (RFC 8707).
CREATE TABLE conector_codigos (
  hash text PRIMARY KEY,
  cliente_id text NOT NULL REFERENCES conector_clientes(id) ON DELETE CASCADE,
  user_id text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
  redireccion text NOT NULL,
  desafio text NOT NULL,
  recurso text NOT NULL,
  alcance text NOT NULL DEFAULT '',
  vence_at timestamptz NOT NULL,
  usado_at timestamptz,
  conexion_id uuid
);

-- Una conexión es lo que la persona autorizó: una app, con su usuario. Se
-- revoca desde el panel (/admin/claude) y con eso mueren todos sus tokens.
CREATE TABLE conector_conexiones (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  cliente_id text NOT NULL REFERENCES conector_clientes(id) ON DELETE CASCADE,
  user_id text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
  app text NOT NULL,
  recurso text NOT NULL,
  ip text,
  agente text,
  creada_at timestamptz NOT NULL DEFAULT now(),
  usada_at timestamptz,
  llamadas integer NOT NULL DEFAULT 0,
  revocada_at timestamptz,
  revocada_por text
);
CREATE INDEX conector_conexiones_usuario_idx ON conector_conexiones (user_id, creada_at DESC);

-- Los tokens de cada conexión: el de acceso (una hora) y el de renovar (30
-- días, se cambia por uno nuevo en cada uso: OAuth 2.1 para apps públicas).
CREATE TABLE conector_tokens (
  hash text PRIMARY KEY,
  conexion_id uuid NOT NULL REFERENCES conector_conexiones(id) ON DELETE CASCADE,
  tipo text NOT NULL CHECK (tipo IN ('acceso', 'renovar')),
  vence_at timestamptz NOT NULL,
  usado_at timestamptz,
  creado_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX conector_tokens_conexion_idx ON conector_tokens (conexion_id);

-- Lo que Claude propuso cargar (una lista de precios, la de un proveedor)
-- y espera el «confirmar»: nada se aplica sin ese segundo paso.
CREATE TABLE conector_vistas_previas (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  conexion_id uuid NOT NULL REFERENCES conector_conexiones(id) ON DELETE CASCADE,
  user_id text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
  tipo text NOT NULL,
  datos jsonb NOT NULL,
  creada_at timestamptz NOT NULL DEFAULT now(),
  vence_at timestamptz NOT NULL,
  confirmada_at timestamptz
);

-- +goose Down
DROP TABLE IF EXISTS conector_vistas_previas;
DROP TABLE IF EXISTS conector_tokens;
DROP TABLE IF EXISTS conector_conexiones;
DROP TABLE IF EXISTS conector_codigos;
DROP TABLE IF EXISTS conector_clientes;
