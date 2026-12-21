-- +goose Up
-- Casos de la tercera tanda (54): un empleado de temporada entra hasta una
-- fecha. El último día que trabaja (en la Argentina) es personal_hasta: al
-- día siguiente el worker le da la baja sola, como «Dar de baja». A la dueña
-- le avisa unos días antes, una sola vez (personal_hasta_avisado).
ALTER TABLE profiles ADD COLUMN personal_hasta date;
ALTER TABLE profiles ADD COLUMN personal_hasta_avisado date;
CREATE INDEX profiles_personal_hasta_idx ON profiles (personal_hasta) WHERE personal_hasta IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS profiles_personal_hasta_idx;
ALTER TABLE profiles DROP COLUMN IF EXISTS personal_hasta_avisado;
ALTER TABLE profiles DROP COLUMN IF EXISTS personal_hasta;
