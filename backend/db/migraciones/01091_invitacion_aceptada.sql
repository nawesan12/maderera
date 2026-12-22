-- +goose Up
-- La invitación a una cuenta da acceso recién cuando la persona la acepta
-- (revisión de seguridad, 22/12): la fila de customer_people valía desde que
-- se creaba, así que cualquiera con cuenta podía sumar a otro usuario a la
-- suya sin que se enterara, y lo que ese usuario comprara sin ficha propia
-- quedaba a nombre de la cuenta ajena. Ahora queda pendiente hasta que la
-- persona entra con el link de esa invitación (auth.UsarEnlace), y
-- auth.CuentaDe cuenta solo las aceptadas.
ALTER TABLE customer_people ADD COLUMN aceptada_at timestamp with time zone;

-- Las que ya existían: aceptada quien ya entró con su link. Las otras
-- quedan pendientes: el titular le reenvía la invitación desde Personas.
UPDATE customer_people SET aceptada_at = entro_at WHERE entro_at IS NOT NULL;

-- +goose Down
ALTER TABLE customer_people DROP COLUMN aceptada_at;
