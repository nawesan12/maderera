-- +goose Up
-- Lo que decía el sistema del galpón en el momento de contar (recorrido de
-- stock, 31/12/2026). El cierre comparaba lo contado contra el galpón del
-- momento de cerrar: lo que se vendía (o entraba) entre el conteo y el
-- cierre volvía a aparecer (o desaparecía), porque el estante contado ya no
-- era el de ahora. Con la foto del conteo, el cierre ajusta solo la
-- diferencia que se vio al contar. Null en los conteos de antes: esos se
-- comparan contra el galpón del cierre, como hasta ahora.
ALTER TABLE inventario_conteos ADD COLUMN galpon_al_contar numeric(14, 3);

-- +goose Down
ALTER TABLE inventario_conteos DROP COLUMN galpon_al_contar;
