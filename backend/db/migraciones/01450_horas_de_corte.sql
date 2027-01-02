-- +goose Up
-- 2/1/2027: la fecha estimada del corte cuenta placas y pasadas contra lo
-- que corta el aserradero en un día completo (cortes/estimacion.go). Es una
-- regla del negocio: arranca en 5 horas de máquina de las 8 que abre.
INSERT INTO site_settings (clave, valor, descripcion) VALUES
  ('horas_de_corte', '5', 'Horas de máquina del aserradero en un día completo, para estimar qué día sale cada corte: 3 a 7 (2/1/2027)')
ON CONFLICT (clave) DO NOTHING;

-- +goose Down
DELETE FROM site_settings WHERE clave = 'horas_de_corte';
