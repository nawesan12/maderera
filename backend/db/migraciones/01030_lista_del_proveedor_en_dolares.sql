-- +goose Up
-- La lista del proveedor en dólares (casos de compras, proveedores y
-- precios, 2). Hay proveedores de herrajes y de placas importadas que pasan
-- la lista en US$: hasta ahora había que convertir el Excel a mano antes de
-- subirlo. El perfil recuerda en qué moneda viene la lista de cada
-- proveedor; la cotización se escribe cada vez (cambia todos los días) y
-- queda en la lista aplicada, para saber después con qué dólar se calculó.
ALTER TABLE supplier_price_profiles
  ADD COLUMN moneda text NOT NULL DEFAULT 'ARS' CHECK (moneda IN ('ARS', 'USD'));
ALTER TABLE listas_proveedor_aplicadas
  ADD COLUMN cotizacion numeric(12, 4) CHECK (cotizacion IS NULL OR cotizacion > 0);

-- +goose Down
ALTER TABLE listas_proveedor_aplicadas DROP COLUMN cotizacion;
ALTER TABLE supplier_price_profiles DROP COLUMN moneda;
