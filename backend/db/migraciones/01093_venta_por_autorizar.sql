-- +goose Up
-- La autorización a distancia ve la venta que arma Go, no lo que escribe el
-- vendedor (revisión de seguridad, 22/12): el motivo, la cifra y el detalle
-- llegaban como texto libre del mostrador, y la ficha cubría cualquier venta
-- con la misma clave y montos «hasta». Ahora, cuando Go le pide una firma a
-- una venta, anota acá lo que vio —los renglones, el cliente, el total, la
-- huella de la venta (mostrador.huellaDeVenta) y la cifra—; el pedido a
-- distancia sale de esta fila, y la ficha queda atada a la huella: lo
-- autorizado es exactamente lo que se cobra.
CREATE TABLE ventas_por_autorizar (
  clave text NOT NULL,
  pedida_por text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
  huella text NOT NULL,
  motivo text NOT NULL,
  monto numeric(14, 2) NOT NULL,
  credito numeric(14, 2) NOT NULL DEFAULT 0,
  detalle text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (clave, pedida_por)
);
CREATE INDEX ventas_por_autorizar_fecha_idx ON ventas_por_autorizar (created_at);

-- La huella de la venta que se autorizó (la ficha la lleva adentro).
ALTER TABLE autorizaciones_a_distancia ADD COLUMN huella text;

-- +goose Down
ALTER TABLE autorizaciones_a_distancia DROP COLUMN huella;
DROP TABLE ventas_por_autorizar;
