package facturacion

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/cobros"
	"mjbj/internal/cola"
	"mjbj/internal/jsmath"
	"mjbj/internal/sqlc"
)

// «Le sobró material de la obra» (casos de la tercera tanda, 60): el cliente
// devuelve y en vez de llevarse la plata la deja a favor. No es un destino
// nuevo de la devolución: lo cobrado en efectivo sale de la caja como en
// cualquier devolución (con su tope, su nota y su tramo) y en el mismo turno
// entra como pago a cuenta con un recibo (cobros.EmitirRecibo, la única forma
// de registrar un pago). La caja queda igual, el cliente con saldo a favor en
// su cuenta, y cada reporte y asiento lee dos operaciones que ya conoce.

// DevolverAFavor es el destino que pide la pantalla.
const DevolverAFavor = "favor"

// DejarAFavor emite, en `tx`, el recibo a cuenta en efectivo por `importe`
// en el turno abierto de la sucursal. La clave hace repetible el cobro: el
// reintento de la misma devolución devuelve el mismo recibo.
func DejarAFavor(ctx context.Context, tx pgx.Tx, cliente, sucursal, numeroPedido, clave, usuario string, importe float64) (cobros.ReciboEmitido, error) {
	var turno string
	err := tx.QueryRow(ctx, `SELECT id FROM cash_sessions WHERE branch_id = $1 AND estado = 'abierta' LIMIT 1 FOR SHARE`, sucursal).Scan(&turno)
	if errors.Is(err, pgx.ErrNoRows) {
		return cobros.ReciboEmitido{}, errEmision("No hay caja abierta en la sucursal del pedido.")
	}
	if err != nil {
		return cobros.ReciboEmitido{}, err
	}
	concepto := "Saldo a favor por la devolución de " + numeroPedido
	r, err := cobros.EmitirRecibo(ctx, tx, cobros.Cobro{
		CustomerID: &cliente, BranchID: &sucursal, Origen: "panel", Concepto: &concepto,
		Partes: []cobros.Parte{{Medio: "efectivo", Importe: jsmath.Redondear2(importe)}},
		Caja:   &cobros.Caja{TurnoID: turno}, UsuarioID: &usuario, Clave: clave + ":a-favor",
	})
	var ec *cobros.ErrorDeCobro
	if errors.As(err, &ec) {
		return cobros.ReciboEmitido{}, errEmision(ec.Mensaje)
	}
	if err != nil || r.Repetido {
		return r, err
	}
	_, err = cola.Encolar(ctx, sqlc.New(tx), cobros.TrabajoAvisoDeRecibo, map[string]string{"receiptId": r.ReceiptID}, time.Time{})
	return r, err
}
