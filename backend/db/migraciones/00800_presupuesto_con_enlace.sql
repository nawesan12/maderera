-- +goose Up
-- El enlace del presupuesto para el cliente (casos del equipo, 21): el
-- aviso gratis por WhatsApp lleva el PDF, y lo autoriza este token, como el
-- seguimiento del pedido. Con el id solo no alcanza: quien no tiene sesión
-- no baja nada.
ALTER TABLE quotes ADD COLUMN public_token uuid DEFAULT gen_random_uuid() NOT NULL;

-- +goose Down
ALTER TABLE quotes DROP COLUMN public_token;
