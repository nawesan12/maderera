-- +goose Up
-- Lo que pidió la base con un año de datos (docs/volumen.md: 28.000 ventas,
-- 21.000 comprobantes, 300.000 filas de bitácora). Ninguno cambia lo que
-- devuelve una consulta: solo cómo la encuentra Postgres.

-- El ingreso de un recibo en la caja se reconoce por el motivo («Recibo
-- REC-0007 — …», caja.MovimientoDelRecibo). Con el LIKE solo, cada recibo
-- recorría todos los movimientos de caja del año: «Efectivo fuera de caja»
-- y el historial de turnos.
CREATE INDEX cash_movements_recibo_idx ON cash_movements ((split_part(substr(motivo, 8), ' —', 1)))
	WHERE motivo LIKE 'Recibo %';

-- Los turnos cerrados cuentan, por turno, las ventas bajo lista y las
-- fiadas sin autorizar: cuatro recorridas de orders enteras por cada turno
-- de la página (30 × 28.000 filas). Son pocas: índices parciales.
CREATE INDEX orders_bajo_lista_caja_idx ON orders ((coalesce(caja_branch_id, branch_id)), (coalesce(cobrada_at, created_at)))
	WHERE bajo_lista_sin_autorizar;
CREATE INDEX orders_credito_sin_autorizar_caja_idx ON orders ((coalesce(caja_branch_id, branch_id)), (coalesce(cobrada_at, created_at)))
	WHERE credito_sin_autorizar > 0;

-- Las ventas del puesto en cada turno (caja.CierresDeTurnos): por la caja
-- adonde entró la plata y la hora; y aparte las anuladas, que se buscan sin
-- fecha de inicio (se anulan en un turno posterior).
CREATE INDEX orders_venta_del_puesto_idx ON orders ((coalesce(caja_branch_id, branch_id)), created_at)
	WHERE origen = 'mostrador' AND clave_mostrador IS NOT NULL;
CREATE INDEX orders_venta_anulada_del_puesto_idx ON orders ((coalesce(caja_branch_id, branch_id)), created_at)
	WHERE origen = 'mostrador' AND clave_mostrador IS NOT NULL AND estado = 'cancelado';

-- Los pedidos que pueden haber quedado sin cobrar
-- (fragmentos.PuedeQuedarSinCobrar): el tablero de Pedidos, «Me deben» y la
-- deuda del contador los buscan entre todos los del año.
CREATE INDEX orders_puede_quedar_sin_cobrar_idx ON orders (created_at)
	WHERE estado_pago IN ('pendiente', 'rechazado') AND estado <> 'cancelado';

-- Los renglones de la cancelación de una venta (el hecho que la resta en el
-- mes en que se canceló) se buscan por el id del hecho, que se calcula
-- (fragmentos.HechoDeLaCancelacion): reportes.renglonesDelHecho.
CREATE INDEX orders_hecho_de_la_cancelacion_idx ON orders ((md5('cancelacion:' || id::text)::uuid))
	WHERE estado = 'cancelado' AND vendido_at IS NOT NULL AND cancelado_at > vendido_at;

-- +goose Down
DROP INDEX orders_hecho_de_la_cancelacion_idx;
DROP INDEX orders_puede_quedar_sin_cobrar_idx;
DROP INDEX orders_venta_anulada_del_puesto_idx;
DROP INDEX orders_venta_del_puesto_idx;
DROP INDEX orders_credito_sin_autorizar_caja_idx;
DROP INDEX orders_bajo_lista_caja_idx;
DROP INDEX cash_movements_recibo_idx;
