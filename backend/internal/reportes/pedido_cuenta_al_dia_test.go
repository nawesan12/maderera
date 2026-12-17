package reportes

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"mjbj/internal/auth"
	"mjbj/internal/cobros"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// El pedido a cuenta corriente que el cliente ya pagó por la cuenta (un
// recibo desde su ficha, sin atarlo al pedido) no se cobra otra vez desde la
// ficha del pedido: el recorrido de ventas del 17/12 cobró dos veces los
// $ 804.000 de una constructora y le dejó un saldo a favor que nadie pagó.
// Con la cuenta en parte saldada, el tope es lo que todavía debe.
func TestPedidoACuentaYaPagadoPorLaCuenta(t *testing.T) {
	e := armar(t)
	e.staff(t, "admin@prueba.test", "admin")
	usuario := e.id(t, `select id from "user" limit 1`)
	admin := sqlc.StaffRoleAdmin
	ses := &auth.Sesion{UserID: usuario, Rol: sqlc.UserRoleStaff, RolStaff: &admin}
	s := cobros.Nuevo(e.pool, silencio)
	ctx := context.Background()
	// El motivo del rechazo, como lo lee la pantalla.
	motivo := func(err error) string {
		var p *plataforma.Problema
		if errors.As(err, &p) {
			return fmt.Sprint(p.Detalle, p.Errores)
		}
		return fmt.Sprint(err)
	}

	cliente := e.id(t, `insert into customers (nombre, razon_social) values ('Gustavo', 'Constructora SRL') returning id`)
	pedido := e.id(t, `insert into orders (numero, contacto_nombre, customer_id, branch_id, origen, estado, medio_pago, total)
		values ('PED-9001', 'Gustavo', $1, $2, 'mostrador', 'entregado', 'cuenta_corriente', 1000) returning id`, cliente, e.central)
	e.exec(t, `insert into account_movements (customer_id, tipo, monto, referencia) values ($1, 'compra', 1000, 'PED-9001')`, cliente)

	// Pagó 600 por la cuenta: del pedido se pueden cobrar 400, no 1000.
	e.exec(t, `insert into account_movements (customer_id, tipo, monto, referencia) values ($1, 'pago', -600, 'REC-9001')`, cliente)
	_, err := s.CobrarPedido(ctx, ses, pedido, `[{"medio":"transferencia","importe":"1000"}]`, "", "")
	if err == nil || !strings.Contains(motivo(err), "400") {
		t.Fatalf("con 400 de deuda cobró 1000: %v", motivo(err))
	}

	// Saldó la cuenta: el pedido ya está cobrado.
	e.exec(t, `insert into account_movements (customer_id, tipo, monto, referencia) values ($1, 'pago', -400, 'REC-9002')`, cliente)
	_, err = s.CobrarPedido(ctx, ses, pedido, `[{"medio":"transferencia","importe":"1000"}]`, "", "")
	if err == nil || !strings.Contains(motivo(err), "ya está cobrado") {
		t.Fatalf("con la cuenta en cero lo volvió a cobrar: %v", motivo(err))
	}
	var recibos int
	if err := e.pool.QueryRow(ctx, `select count(*) from receipts`).Scan(&recibos); err != nil {
		t.Fatal(err)
	}
	if recibos != 0 {
		t.Fatalf("salieron %d recibos", recibos)
	}
}

// Anular el recibo con que se cobró un pedido lo vuelve a dejar por cobrar:
// seguía «Pagado» en la ficha y en Pedidos, sin que nadie lo hubiera pagado.
func TestAnularElReciboReabreElPedido(t *testing.T) {
	e := armar(t)
	e.staff(t, "admin@prueba.test", "admin")
	usuario := e.id(t, `select id from "user" limit 1`)
	admin := sqlc.StaffRoleAdmin
	ses := &auth.Sesion{UserID: usuario, Rol: sqlc.UserRoleStaff, RolStaff: &admin}
	s := cobros.Nuevo(e.pool, silencio)
	ctx := context.Background()

	pedido := e.id(t, `insert into orders (numero, contacto_nombre, branch_id, origen, estado, medio_pago, total)
		values ('PED-9002', 'Juan', $1, 'presupuesto', 'entregado', 'transferencia', 1210) returning id`, e.central)
	r, err := s.CobrarPedido(ctx, ses, pedido, `[{"medio":"transferencia","importe":"1210"}]`, "", "")
	if err != nil || r.ReceiptID == nil {
		t.Fatalf("cobrando: %v", err)
	}
	estado := func() string {
		var v string
		if err := e.pool.QueryRow(ctx, `select estado_pago::text from orders where id = $1`, pedido).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	if v := estado(); v != "pagado" {
		t.Fatalf("cobrado quedó %s", v)
	}
	if _, err := s.Anular(ctx, ses, *r.ReceiptID, "Se cargó dos veces"); err != nil {
		t.Fatal(err)
	}
	if v := estado(); v != "pendiente" {
		t.Fatalf("con el recibo anulado quedó %s", v)
	}
}
