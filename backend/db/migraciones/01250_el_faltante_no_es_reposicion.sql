-- +goose Up
-- El movimiento de stock de un faltante del pedido (01220: rotura, faltante
-- o conteo que el depósito anota preparando) se grababa con documento_tipo
-- «pedido», el mismo de la reposición sin cargo a un cliente, y el cierre lo
-- asentaba en Costo de ventas con el texto «Ajuste de stock». Es una
-- pérdida: pasa a «faltante», que va a Diferencias de inventario.
-- +goose StatementBegin
UPDATE inventory_movements SET documento_tipo = 'faltante'
WHERE documento_tipo = 'pedido' AND type = 'egreso'
  AND (note LIKE 'Rotura en el pedido %' OR note LIKE 'Faltante en el pedido %' OR note LIKE 'Conteo en el pedido %');
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
UPDATE inventory_movements SET documento_tipo = 'pedido' WHERE documento_tipo = 'faltante';
-- +goose StatementEnd
