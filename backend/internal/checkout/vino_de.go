package checkout

import (
	"context"

	"mjbj/internal/vinode"
)

// AnotarDeDondeVino deja en el pedido o el presupuesto recién creado el
// link con origen de quien lo hizo (casos, 63), si llegó con uno. Va
// después de crearlo y fuera de su transacción: si falla, el pedido ya está
// y solo se pierde el dato de dónde vino.
func (s *Servicio) AnotarDeDondeVino(ctx context.Context, tabla, id string) {
	origen := vinode.DelPedido(ctx)
	if origen == nil || id == "" {
		return
	}
	consulta := `UPDATE orders SET vino_de = $2 WHERE id = $1::uuid AND vino_de IS NULL`
	if tabla == "quotes" {
		consulta = `UPDATE quotes SET vino_de = $2 WHERE id = $1::uuid AND vino_de IS NULL`
	}
	if _, err := s.pool.Exec(ctx, consulta, id, *origen); err != nil {
		s.log.Warn("no se pudo anotar de dónde vino", "tabla", tabla, "error", err)
	}
}
