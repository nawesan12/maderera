-- +goose Up
-- Lo que pidió la clienta el 28/11/2026 para los rubros de la portada:
-- «Decks y Escaleras» pasa a «Pisos deck», y Cubiertas sale (chapa y tejas no
-- son de la maderera). Sus productos se apagan con el rubro: dados de baja,
-- no borrados, por si vuelven.
-- +goose StatementBegin
UPDATE categories SET name = 'Pisos deck', updated_at = now()
WHERE slug = 'decks-y-escaleras' AND name = 'Decks y Escaleras';
-- +goose StatementEnd
-- +goose StatementBegin
UPDATE products SET active = false, updated_at = now()
WHERE active AND category_id IN (SELECT id FROM categories WHERE slug = 'cubiertas');
-- +goose StatementEnd
-- +goose StatementBegin
UPDATE categories SET active = false, updated_at = now() WHERE slug = 'cubiertas' AND active;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
UPDATE categories SET name = 'Decks y Escaleras' WHERE slug = 'decks-y-escaleras' AND name = 'Pisos deck';
-- +goose StatementEnd
-- +goose StatementBegin
UPDATE categories SET active = true WHERE slug = 'cubiertas';
-- +goose StatementEnd
