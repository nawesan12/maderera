-- +goose Up
-- Las reseñas de Google de las dos sucursales (notas de la clienta,
-- 17/12/2026: «sumar reseñas de google de ambas sucursales»).
--
-- Cada local tiene su Perfil de Empresa con sus reseñas, así que cada reseña
-- dice de cuál es. Las que ya estaban quedan en null: hablan de la maderera
-- en general y cuentan para el promedio de todo, no para el de un local.
--
-- Un CHECK y no un enum ni una referencia a branches: las sucursales del sitio
-- son una constante (lib/sucursales.ts), y sumar una es un cambio de código
-- igual que este.
ALTER TABLE business_reviews
  ADD COLUMN sucursal text,
  ADD CONSTRAINT business_reviews_sucursal_check
    CHECK (sucursal IS NULL OR sucursal IN ('casa-central', 'aserradero'));

-- +goose Down
ALTER TABLE business_reviews DROP COLUMN sucursal;
