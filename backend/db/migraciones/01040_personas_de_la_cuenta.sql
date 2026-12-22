-- +goose Up
-- Personas con acceso a una cuenta de cliente (casos del portal y el
-- reparto, 6). El carpintero, la arquitecta o la constructora le dan acceso
-- a su empleado sin pasarle la clave: cada persona entra con su propio
-- usuario y ve solo lo que el titular le deja.
--
-- El titular sigue siendo `customers.user_id` y entra igual que antes: esta
-- tabla son solo los demás. Una persona puede estar en varias cuentas (el
-- empleado que además compra para su casa) y elige cuál ver; la elegida
-- queda en su sesión (`session.cuenta_id`). Sacarla borra la fila: la
-- sesión se resuelve contra esta tabla en cada pedido, así que pierde el
-- acceso al instante aunque la sesión siga viva.
CREATE TABLE customer_people (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  customer_id uuid NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
  user_id text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
  -- Lo que puede hacer. Hacer pedidos implica ver los precios y pagar
  -- implica ver la cuenta (lo exige Go al guardar).
  ver_precios boolean NOT NULL DEFAULT true,
  hacer_pedidos boolean NOT NULL DEFAULT true,
  ver_cuenta boolean NOT NULL DEFAULT false,
  pagar boolean NOT NULL DEFAULT false,
  telefono text,
  invitado_por_user_id text REFERENCES "user"(id) ON DELETE SET NULL,
  created_at timestamp with time zone NOT NULL DEFAULT now(),
  -- La primera vez que entró con la invitación.
  entro_at timestamp with time zone
);
CREATE UNIQUE INDEX customer_people_cuenta_usuario_idx ON customer_people (customer_id, user_id);
CREATE INDEX customer_people_user_idx ON customer_people (user_id);

-- La cuenta que eligió ver quien está en más de una. Nula: la suya.
ALTER TABLE session ADD COLUMN cuenta_id uuid REFERENCES customers(id) ON DELETE SET NULL;

-- Quién lo hizo, cuando no fue el titular: «Pedido por Juan». Se guarda el
-- usuario y no se deduce de created_by_user_id, porque una ficha que se
-- vincula a otra cuenta web cambia de titular y los pedidos viejos pasarían
-- a decir «por» alguien que era el dueño.
ALTER TABLE orders ADD COLUMN persona_user_id text REFERENCES "user"(id) ON DELETE SET NULL;
ALTER TABLE quotes ADD COLUMN persona_user_id text REFERENCES "user"(id) ON DELETE SET NULL;
ALTER TABLE payments ADD COLUMN persona_user_id text REFERENCES "user"(id) ON DELETE SET NULL;
ALTER TABLE quotes ADD COLUMN respondido_por_user_id text REFERENCES "user"(id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE quotes DROP COLUMN respondido_por_user_id;
ALTER TABLE payments DROP COLUMN persona_user_id;
ALTER TABLE quotes DROP COLUMN persona_user_id;
ALTER TABLE orders DROP COLUMN persona_user_id;
ALTER TABLE session DROP COLUMN cuenta_id;
DROP TABLE customer_people;
