-- +goose Up
-- «Cerramos por vacaciones / feriado» (casos de la dueña, 5): el período en
-- que un local (o los dos) no abre. Se carga en un solo lugar y de ahí lo
-- toman el aviso de arriba del sitio, Sucursales y el bot de WhatsApp; pasado
-- `hasta` deja de verse solo. Fechas de calendario de acá, sin hora: el
-- local cierra el día entero.
CREATE TABLE cierres_del_local (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  desde date NOT NULL,
  hasta date NOT NULL,
  -- El slug de la sucursal (lib/sucursales.ts); nulo es «las dos».
  sucursal text,
  -- «por vacaciones», «por el feriado»: se lee después de «Cerramos».
  motivo text NOT NULL DEFAULT '',
  creado_por text REFERENCES "user"(id) ON DELETE SET NULL,
  created_at timestamp with time zone NOT NULL DEFAULT now(),
  CHECK (hasta >= desde)
);

CREATE INDEX cierres_del_local_hasta_idx ON cierres_del_local (hasta);

-- +goose Down
DROP TABLE cierres_del_local;
