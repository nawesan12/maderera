-- +goose Up
-- «Traer de otra sucursal» (el faltante del pedido, 01220) arma un traslado
-- para un pedido que espera esa medida, y el aviso promete «queda para
-- PED-…». Al recibirlo, lo que llegaba iba al faltante más viejo de esa
-- medida, que podía ser de otro pedido. El traslado guarda para qué pedido
-- se pidió, y lo que llega va primero a ese (faltantes.ReponerPrimero).
-- +goose StatementBegin
ALTER TABLE stock_traslados ADD COLUMN para_order_id uuid REFERENCES orders(id) ON DELETE SET NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE stock_traslados DROP COLUMN para_order_id;
-- +goose StatementEnd
