-- +goose Up
-- Lo que falla por fuera del código (casos de operación y fallas): el 22/12
-- el token de WhatsApp venció y el bot dejó de contestar sin que nadie se
-- enterara. Ahora el worker revisa cada servicio cada pocos minutos
-- (internal/vigia), guarda cómo está y avisa una sola vez cuando algo se
-- rompe, y otra cuando vuelve a andar.

-- Un renglón por servicio: el último resultado y lo ya avisado.
CREATE TABLE servicios_del_sistema (
  clave text PRIMARY KEY,
  nombre text NOT NULL,
  estado text NOT NULL CHECK (estado IN ('bien', 'atencion', 'falla', 'apagado')),
  titulo text NOT NULL DEFAULT '',
  detalle text NOT NULL DEFAULT '',
  que_hacer text NOT NULL DEFAULT '',
  href text NOT NULL DEFAULT '',
  -- La condición que se vio (el token vencido, el disco al 85 %): un aviso
  -- por condición, no uno por vuelta.
  llave text NOT NULL DEFAULT '',
  -- Cuántas vueltas seguidas lleva en este estado y desde cuándo.
  seguidas integer NOT NULL DEFAULT 1,
  desde timestamptz NOT NULL DEFAULT now(),
  ultimo_bien_at timestamptz,
  chequeado_at timestamptz NOT NULL DEFAULT now(),
  -- El último aviso mandado: la condición, el estado y cuándo. Vacío cuando
  -- no hay nada avisado sin resolver.
  avisado_llave text,
  avisado_estado text,
  avisado_at timestamptz
);

-- Cada respaldo de la base que hizo el servicio `respaldo`
-- (scripts/respaldo.sh lo anota al terminar, bien o mal). El worker mira el
-- último: más de 26 horas sin uno bueno es un aviso.
CREATE TABLE respaldos (
  id bigserial PRIMARY KEY,
  hecho_at timestamptz NOT NULL DEFAULT now(),
  ok boolean NOT NULL,
  archivo text NOT NULL DEFAULT '',
  bytes bigint,
  detalle text NOT NULL DEFAULT '',
  -- La copia fuera de la máquina (rclone): 'ok', 'fallo' o null si no hay
  -- destino configurado.
  copia_externa text CHECK (copia_externa IN ('ok', 'fallo')),
  -- La prueba de restaurar el volcado en una base aparte (una vez por
  -- semana): 'ok', 'fallo' o null si esta vez no tocaba.
  restauracion text CHECK (restauracion IN ('ok', 'fallo')),
  -- Lo que ocupa el disco donde quedan los respaldos, en por ciento.
  disco_pct integer
);
CREATE INDEX respaldos_hecho_idx ON respaldos (hecho_at DESC);

-- Cada despliegue (scripts/desplegar.sh): uno que empezó y no terminó es un
-- despliegue que se cortó a la mitad.
CREATE TABLE despliegues (
  id bigserial PRIMARY KEY,
  version text NOT NULL,
  empezado_at timestamptz NOT NULL DEFAULT now(),
  terminado_at timestamptz,
  ok boolean
);

-- +goose Down
DROP TABLE despliegues;
DROP TABLE respaldos;
DROP TABLE servicios_del_sistema;
