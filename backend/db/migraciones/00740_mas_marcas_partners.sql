-- +goose Up
-- Las otras seis de las notas de la reunión (8/12/2026) también son marcas
-- con las que trabaja la maderera (Nahuel, 20/12/2026). Van con el nombre:
-- el logo lo sube la clienta desde Nosotros y marcas. Si ya la cargó a mano,
-- no se duplica.
INSERT INTO marcas_partners (nombre, orden)
SELECT n.nombre, (SELECT coalesce(max(orden), 0) FROM marcas_partners) + n.i
FROM (VALUES
  ('Aserradero Jeske', 1),
  ('Maderas Alejandro Garcia', 2),
  ('Tulli Hnos', 3),
  ('Perez Rivera Maderas', 4),
  ('Grupo Hatori', 5),
  ('Torre Fuerte Constructora', 6)
) AS n(nombre, i)
WHERE NOT EXISTS (SELECT 1 FROM marcas_partners m WHERE lower(m.nombre) = lower(n.nombre));

-- +goose Down
SELECT 1;
