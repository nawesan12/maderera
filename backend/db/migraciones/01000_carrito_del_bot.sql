-- +goose Up
-- El carrito del bot de WhatsApp (Nahuel, 22/12/2026: «que el mismo bot
-- también pueda armar carritos y que la persona solo tenga que entrar al
-- link y pagar»). Lo que el cliente pide con cantidad y medida claras se
-- suma acá, renglón por renglón, con el precio de la lista general; con
-- «listo» el bot pregunta cómo lo recibe, crea el pedido y manda el enlace
-- con el token para pagarlo. Va aparte de bot_pendiente: el pendiente es lo
-- que el bot espera de la próxima respuesta y se borra a cada rato; el
-- carrito dura hasta que se pide o se vacía.
ALTER TABLE whatsapp_conversaciones ADD COLUMN bot_carrito jsonb;

-- +goose Down
ALTER TABLE whatsapp_conversaciones DROP COLUMN bot_carrito;
