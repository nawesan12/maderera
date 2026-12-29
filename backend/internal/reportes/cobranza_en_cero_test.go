package reportes

import (
	"context"
	"testing"
	"time"
)

// La transferencia que llega con el pedido ya cobrado entero queda con el
// pago en cero y un recibo por el total (revisión del 29/12). Cobranzas
// listaba ese pago como un renglón de $ 0 y lo contaba como un cobro más.
func TestLaTransferenciaEnCeroNoEsUnCobro(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	pedido := e.id(t, `insert into orders (numero, contacto_nombre, branch_id, origen, estado, medio_pago, total)
		values ('PED-7001', 'Juan', $1, 'tienda', 'pendiente', 'transferencia', 1000) returning id`, e.central)
	e.exec(t, `insert into payments (order_id, tipo, proveedor, medio, monto, estado, acreditado_at)
		values ($1, 'pedido', 'transferencia', 'transferencia', 1000, 'aprobado', now())`, pedido)
	e.exec(t, `insert into payments (order_id, tipo, proveedor, medio, monto, estado, acreditado_at)
		values ($1, 'pedido', 'transferencia', 'transferencia', 0, 'aprobado', now())`, pedido)
	desde, hasta := time.Now().AddDate(0, 0, -1), time.Now().AddDate(0, 0, 1)
	c, err := e.s.Cobranzas(ctx, Periodo{Desde: &desde, Hasta: &hasta}, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	if c.Total != 1 || len(c.Filas) != 1 || c.Filas[0].Total != 1000 {
		t.Errorf("cobranzas: %d renglones (total %d): %+v", len(c.Filas), c.Total, c.Filas)
	}
	if c.Cobrado != 1000 {
		t.Errorf("cobrado: %v", c.Cobrado)
	}
	for _, m := range c.PorMedio {
		if m.Medio == "transferencia" && m.Cantidad != 1 {
			t.Errorf("por medio: %+v", m)
		}
	}
}
