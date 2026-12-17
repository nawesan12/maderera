-- +goose Up
-- Las tres zonas de envío del brief nacen con la base (17/12/2026).
--
-- Hasta acá ninguna migración las creaba: salían solo de `npm run
-- db:seed-negocio`. Una base nueva arrancaba sin zonas y el carrito no
-- ofrecía envío; y en la de desarrollo, `db:seed-ventas` vaciaba la tabla
-- y cargaba cinco con tarifa inventada que `db:seed-demo` después apaga, así
-- que Mar del Plata quedaba inactiva. En producción ya están (sembradas el
-- 13/9 y activas): por eso va por nombre y no pisa nada. Una zona que
-- alguien apagó o cambió desde el panel se queda como está, y si se borra
-- no vuelve: goose corre esto una sola vez.
--
-- Van «a cotizar», como en el brief: el flete se arregla al confirmar.
INSERT INTO shipping_zones (nombre, cobertura, demora_estimada, orden, a_cotizar, costo, envio_gratis_desde, activa)
SELECT z.nombre, z.cobertura, z.demora, z.orden, true, 0, 0, true
FROM (VALUES
  ('Mar del Plata', '7600, 7601', 'Coordinamos al confirmar', 0),
  ('Tandil', '7000', 'Según volumen y transporte', 1),
  ('Necochea', '7630', 'Según volumen y transporte', 2)
) AS z (nombre, cobertura, demora, orden)
WHERE NOT EXISTS (SELECT 1 FROM shipping_zones s WHERE s.nombre = z.nombre);

-- +goose Down
-- Nada: son datos, y a esta altura pueden tener pedidos que las nombran.
SELECT 1;
