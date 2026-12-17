-- +goose Up
-- Quién fue del personal y con qué puesto (panel sin objeciones, 17/12/2026).
-- La baja deja la cuenta como de cliente y le borra el puesto, así que la
-- dueña no tenía cómo ver a quién había dado de baja ni volver a habilitarlo
-- sin escribir el correo de memoria. Las dos columnas guardan eso.
ALTER TABLE profiles
  ADD COLUMN personal_baja_at timestamptz,
  ADD COLUMN personal_rol_anterior staff_role;

-- +goose Down
ALTER TABLE profiles
  DROP COLUMN personal_baja_at,
  DROP COLUMN personal_rol_anterior;
