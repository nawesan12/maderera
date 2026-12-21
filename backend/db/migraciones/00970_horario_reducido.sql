-- +goose Up
-- El horario reducido de las fiestas (casos, quinta tanda, 83): el 24 y el
-- 31 se abre pero se cierra a las 13. Va en el mismo cierre del local: con
-- `cierra_a` no se cierra el día entero, se cierra a esa hora. Lo leen el
-- aviso del sitio, Sucursales y el bot.
ALTER TABLE cierres_del_local ADD COLUMN cierra_a time;

-- +goose Down
ALTER TABLE cierres_del_local DROP COLUMN cierra_a;
