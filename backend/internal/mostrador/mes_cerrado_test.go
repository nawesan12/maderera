package mostrador

import (
	"context"
	"strings"
	"testing"
)

// Casos, 43: la venta del mostrador de un mes cerrado no se anula (ni con la
// sesión del admin): el resultado dice por qué y lleva a la devolución.
func TestNoSeAnulaLaVentaDeUnMesCerrado(t *testing.T) {
	e := armar(t)
	ses := e.sesionDe(t, "cierre@prueba.test")
	ctx := context.Background()
	pedido := e.ventaEnAcopio(t, ses.UserID, 2)
	if _, err := e.pool.Exec(ctx, `UPDATE orders SET created_at = '2026-10-15 15:00:00+00' WHERE id = $1`, pedido); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO meses_cerrados (mes) VALUES ('2026-10')`); err != nil {
		t.Fatal(err)
	}
	r, err := e.svc.Anular(ctx, comoAdmin(ses.UserID), pedido, PedidoDeAnulacion{Motivo: "se arrepintió", VolvioLaMercaderia: true})
	if err != nil || r.Ok || !strings.Contains(r.Error, "octubre de 2026, que ya está cerrado") || !strings.Contains(r.Error, "devolución") {
		t.Fatalf("anular: %+v %v", r, err)
	}
	if estado := e.txt(t, `select estado::text from orders where id = $1`, pedido); estado == "cancelado" {
		t.Fatal("se anuló")
	}
}
