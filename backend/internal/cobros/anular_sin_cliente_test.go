package cobros

import (
	"context"
	"testing"

	"mjbj/internal/auth"
	"mjbj/internal/sqlc"
)

// El recibo de un pedido sin cliente (recorrido del 29/12/2026): el diálogo de
// cancelar decía «primero anulalo» y no había ficha desde dónde. La ficha del
// pedido lo anula ahora con el mismo endpoint que la del cliente: el recibo
// queda anulado, el pedido vuelve a deberse (y se puede cancelar), y no se
// asienta nada en ninguna cuenta.
func TestAnularElReciboDeUnPedidoSinCliente(t *testing.T) {
	b := armarBase(t)
	ctx := context.Background()
	_, _ = b.pool.Exec(ctx, `insert into "user" (id, name, email, email_verified, created_at, updated_at) values ('admin', 'Admin', 'admin@prueba.test', true, now(), now())`)
	admin := sqlc.StaffRoleAdmin
	ses := &auth.Sesion{UserID: "admin", Rol: sqlc.UserRoleStaff, RolStaff: &admin}
	s := Nuevo(b.pool, silencio)

	var pedido string
	if err := b.pool.QueryRow(ctx, `insert into orders (numero, contacto_nombre, branch_id, origen, estado, medio_pago, total)
		values ('PED-SC1', 'Juan', $1, 'presupuesto', 'listo', 'transferencia', 80000) returning id`, b.sucursal).Scan(&pedido); err != nil {
		t.Fatal(err)
	}
	r, err := s.CobrarPedido(ctx, ses, pedido, `[{"medio":"transferencia","importe":"80000"}]`, "sin-cliente-1", "")
	if err != nil {
		t.Fatalf("cobrar el pedido sin cliente: %v", err)
	}
	estadoPago := func() string {
		var e string
		_ = b.pool.QueryRow(ctx, `select estado_pago::text from orders where id = $1`, pedido).Scan(&e)
		return e
	}
	if estadoPago() != "pagado" {
		t.Fatalf("cobrado, el pedido quedó %s", estadoPago())
	}
	var movimientos int
	_ = b.pool.QueryRow(ctx, `select count(*) from account_movements`).Scan(&movimientos)

	if _, err := s.AnularConPIN(ctx, ses, *r.ReceiptID, "Se cobró el pedido equivocado", ""); err != nil {
		t.Fatalf("anular el recibo de un pedido sin cliente: %v", err)
	}
	var estado string
	_ = b.pool.QueryRow(ctx, `select estado::text from receipts where id = $1`, *r.ReceiptID).Scan(&estado)
	if estado != "anulado" {
		t.Errorf("el recibo quedó %s", estado)
	}
	if estadoPago() != "pendiente" {
		t.Errorf("con el recibo anulado, el pedido quedó %s (quiere pendiente)", estadoPago())
	}
	var despues int
	_ = b.pool.QueryRow(ctx, `select count(*) from account_movements`).Scan(&despues)
	if despues != movimientos {
		t.Errorf("sin cliente, la anulación asentó %d movimientos de cuenta", despues-movimientos)
	}
	// Lo que mira la cancelación (Go: «primero anulá el recibo»): ya no hay
	// recibo vivo del pedido.
	var vivos int
	_ = b.pool.QueryRow(ctx, `select count(*) from receipts where order_id = $1 and estado <> 'anulado'`, pedido).Scan(&vivos)
	if vivos != 0 {
		t.Errorf("quedan %d recibos vivos del pedido", vivos)
	}
}
