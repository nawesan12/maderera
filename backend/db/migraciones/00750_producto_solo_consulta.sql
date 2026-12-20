-- +goose Up
-- «Este producto no lo tenemos más / no hay stock» (casos de la dueña, 2):
-- además de sacarlo del sitio (active), dejarlo a la vista pero sin precio
-- ni compra: «Consultar» por WhatsApp. El mostrador lo sigue vendiendo.
ALTER TABLE products ADD COLUMN solo_consulta boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE products DROP COLUMN solo_consulta;
