-- +goose Up
-- Los avisos del cierre que salen del reparto, congelados con el paquete
-- (revisión del 29/12/2026, reportes/lo_cerrado.go, avisosDelReparto).
--
-- En un mes cerrado, «Lo que deben los clientes no coincide con la
-- contabilidad», «Caja o banco en negativo» y los de anticipos y saldos a
-- favor se recalculaban con la versión de hoy: contradecían el paquete
-- guardado y se pisaban con «cerró distinto de cómo lo calcula esta
-- versión». Ahora se guardan al cerrar, en la misma transacción que los
-- asientos y el paquete, y en un mes cerrado salen de acá.
--
-- NULL: el mes se cerró antes de esta migración. Si esta versión lo calcula
-- distinto, esos avisos se callan; si no, salen recalculados (son los
-- mismos).
ALTER TABLE paquetes_congelados ADD COLUMN avisos json;

-- +goose Down
ALTER TABLE paquetes_congelados DROP COLUMN IF EXISTS avisos;
