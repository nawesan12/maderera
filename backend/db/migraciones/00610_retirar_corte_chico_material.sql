-- +goose Up
-- Se retira la regla corte_chico_material (H019, 00290). Desde la coherencia
-- del 17/12/2026 solo miraba la placa que trae el cliente, y con «Se cobra»
-- dejaba sus pasadas en cero: el corte salía gratis. La placa del cliente
-- cobra sus pasadas y su canto con la tarifa de siempre, sin excepción, y la
-- del catálogo se vende en la fracción que alcanza (cortes.ArmarCompra).
DELETE FROM site_settings WHERE clave = 'corte_chico_material';

-- +goose Down
-- Vuelve con el valor de arranque: el código que la leía ya no está.
INSERT INTO site_settings (clave, valor, descripcion) VALUES
  ('corte_chico_material', 'sin_cargo', 'El material de un corte por debajo de la media placa: sin_cargo o cobrar (H019)')
ON CONFLICT (clave) DO NOTHING;
