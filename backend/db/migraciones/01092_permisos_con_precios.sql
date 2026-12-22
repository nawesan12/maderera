-- +goose Up
-- Ver la cuenta implica ver los precios (auth.Permisos.Normalizar, revisión
-- de seguridad del 22/12): sin «ver precios» la persona sigue los pedidos sin
-- importes, y la cuenta corriente los muestra todos. Las filas guardadas
-- antes de la regla se ponen al día; hacer pedidos ya la implicaba.
UPDATE customer_people SET ver_precios = true WHERE NOT ver_precios AND (ver_cuenta OR hacer_pedidos OR pagar);

-- +goose Down
SELECT 1;
