-- +goose Up
-- La lista del proveedor se puede deshacer (casos de la tercera tanda, 58).
-- Los precios ya quedaban en el historial con su lote; lo que se perdía era
-- el costo de reposición de antes (supplier_variant_codes se pisaba). Acá
-- queda, por cada lista aplicada, cómo estaba cada código antes.
CREATE TABLE listas_proveedor_aplicadas (
  lote_id uuid PRIMARY KEY,
  supplier_id uuid NOT NULL REFERENCES suppliers(id) ON DELETE CASCADE,
  -- [{codigo, variantId, costoNeto, costoAt, existia}] de antes de aplicar.
  antes jsonb NOT NULL DEFAULT '[]',
  precios integer NOT NULL DEFAULT 0,
  costos integer NOT NULL DEFAULT 0,
  created_by_user_id text REFERENCES "user"(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  deshecha_por text REFERENCES "user"(id) ON DELETE SET NULL,
  deshecha_at timestamptz
);
CREATE INDEX listas_proveedor_aplicadas_idx ON listas_proveedor_aplicadas (supplier_id, created_at DESC);

-- +goose Down
DROP TABLE listas_proveedor_aplicadas;
