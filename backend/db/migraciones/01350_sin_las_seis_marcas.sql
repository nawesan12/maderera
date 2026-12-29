-- +goose Up
-- Nahuel, 29/12/2026: estas seis no van en Nosotros. Las había sumado la
-- 00740 con el nombre solo (sin logo). Si la clienta las vuelve a cargar a
-- mano desde Nosotros y marcas, esta migración no corre de nuevo.
DELETE FROM marcas_partners
WHERE lower(nombre) IN (
  'aserradero jeske',
  'maderas alejandro garcia',
  'tulli hnos',
  'perez rivera maderas',
  'grupo hatori',
  'torre fuerte constructora'
);

-- +goose Down
SELECT 1;
