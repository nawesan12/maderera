-- +goose Up
-- Un cliente que cerró o falleció (casos, quinta tanda, 89): se da de baja
-- sin borrar nada. Sus compras, facturas y cuenta quedan; deja de ofrecerse
-- en Al día, en las campañas y en «Dejaron de comprar», y no se le vende a
-- cuenta. `baja_motivo` es lo que dice la ficha («Cerró», «Falleció»).
ALTER TABLE customers ADD COLUMN baja_at timestamp with time zone;
ALTER TABLE customers ADD COLUMN baja_motivo text;

-- +goose Down
ALTER TABLE customers DROP COLUMN baja_motivo;
ALTER TABLE customers DROP COLUMN baja_at;
