-- +goose Up
-- La tira, la unidad de Moldava (la clienta, 8/12/2026): las molduras y los
-- listones se venden por tira entera, nunca por metro ni sueltos. El largo
-- (3,05 m, y 2,15 m en los contramarcos) va en la medida.
--
-- Sin Down: Postgres no saca un valor de un enum, y uno que nadie usa no
-- molesta.
-- +goose StatementBegin
ALTER TYPE "public"."unit_of_sale" ADD VALUE IF NOT EXISTS 'tira';
-- +goose StatementEnd

-- +goose Down
SELECT 1;
