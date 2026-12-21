-- +goose Up
-- «No me llegó el mail» (casos de la cuarta tanda, 72): lo necesario para
-- reenviar el mismo correo (asunto, cuerpo y adjuntos; nunca los que llevan
-- un link de acceso) y para marcar el que rebotó. El cuerpo se borra a los
-- 30 días.
ALTER TABLE notifications_log ADD COLUMN reenvio jsonb;
ALTER TABLE notifications_log ADD COLUMN rebotado_at timestamptz;
ALTER TABLE notifications_log ADD COLUMN rebote_motivo text;
CREATE INDEX notifications_log_destinatario_idx ON notifications_log (lower(destinatario), created_at DESC);

-- Las direcciones que rebotaron de forma definitiva: la ficha lo muestra y
-- las campañas no les escriben. Se borra al reenviar con éxito.
CREATE TABLE correos_rebotados (
  email text PRIMARY KEY,
  motivo text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now()
);

-- Avisos que salen una sola vez por umbral (73: el certificado de ARCA a 30,
-- 7 y 1 días): la clave dice de qué (el vencimiento) y el umbral cuál.
CREATE TABLE avisos_de_vencimiento (
  clave text NOT NULL,
  umbral integer NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (clave, umbral)
);

-- Mercado Pago rechazó el permiso (74): se anota al primer 401 y se borra al
-- volver a conectar o al renovar bien.
ALTER TABLE mercadopago_conexion ADD COLUMN error text;
ALTER TABLE mercadopago_conexion ADD COLUMN error_at timestamptz;

-- +goose Down
ALTER TABLE mercadopago_conexion DROP COLUMN error_at;
ALTER TABLE mercadopago_conexion DROP COLUMN error;
DROP TABLE avisos_de_vencimiento;
DROP TABLE correos_rebotados;
DROP INDEX notifications_log_destinatario_idx;
ALTER TABLE notifications_log DROP COLUMN rebote_motivo;
ALTER TABLE notifications_log DROP COLUMN rebotado_at;
ALTER TABLE notifications_log DROP COLUMN reenvio;
