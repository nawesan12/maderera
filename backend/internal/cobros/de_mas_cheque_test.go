package cobros

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"mjbj/internal/auth"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// **El cheque por más de lo que falta de un pedido de contado** (el caso que
// la revisión del 28/12 dejó abierto). El cheque es uno solo: no se puede
// cobrar «por lo que falta», y el pedido rechazaba lo de más. Ahora el
// recibo es uno, por el cheque entero; el pedido queda cobrado y lo de más,
// a favor en la cuenta con un movimiento atado al recibo. Anular el recibo o
// rechazar el cheque deja la cuenta como si el cobro no hubiera existido.
func TestElChequeDeMasDeUnPedidoDeContado(t *testing.T) {
	b := armarBase(t)
	ctx := context.Background()
	_, _ = b.pool.Exec(ctx, `insert into "user" (id, name, email, email_verified, created_at, updated_at) values ('admin', 'Admin', 'admin@prueba.test', true, now(), now())`)
	admin := sqlc.StaffRoleAdmin
	ses := &auth.Sesion{UserID: "admin", Rol: sqlc.UserRoleStaff, RolStaff: &admin}
	s := Nuevo(b.pool, silencio)
	_, _ = b.pool.Exec(ctx, `insert into cash_sessions (branch_id, abierta_por, abierta_at) values ($1, 'admin', now())`, b.sucursal)
	pedido := func(numero string) string {
		var id string
		if err := b.pool.QueryRow(ctx, `insert into orders (numero, contacto_nombre, branch_id, origen, estado, medio_pago, total, customer_id)
			values ($1, 'Juan', $2, 'presupuesto', 'listo', 'cheque', 100000, $3) returning id`, numero, b.sucursal, b.cliente).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	estadoPago := func(id string) string {
		var e string
		_ = b.pool.QueryRow(ctx, `select estado_pago::text from orders where id = $1`, id).Scan(&e)
		return e
	}
	texto := func(err error) string {
		if err == nil {
			return "<sin error>"
		}
		var p *plataforma.Problema
		if errors.As(err, &p) {
			return fmt.Sprint(p.Titulo, p.Detalle, p.Errores)
		}
		return err.Error()
	}
	hoy := time.Now().In(argentina).Format("2006-01-02")
	cheque := func(numero, importe string) string {
		return `[{"medio":"cheque","importe":"` + importe + `","cheque":{"numero":"` + numero + `","banco":"Nación","fechaPago":"` + hoy + `"}}]`
	}

	// Con una seña de $ 30.000 en efectivo, el cheque de $ 80.000: faltan
	// $ 70.000 y quedan $ 10.000 a favor.
	p1 := pedido("PED-10")
	if _, err := s.CobrarPedido(ctx, ses, p1, `[{"medio":"efectivo","importe":"30000"}]`, "cheque-1a", ""); err != nil {
		t.Fatal(err)
	}
	r, err := s.CobrarPedido(ctx, ses, p1, cheque("00412101", "80000"), "cheque-1b", "")
	if err != nil {
		t.Fatalf("el cheque de más: %v", texto(err))
	}
	if !strings.Contains(r.Ok, "Los $\u00a010.000 de más quedan a favor en la cuenta corriente.") {
		t.Errorf("el aviso no dice lo que quedó a favor: %q", r.Ok)
	}
	var total float64
	var detalle string
	if err := b.pool.QueryRow(ctx, `select r.total::float8, m.detalle from receipts r join account_movements m on m.id = r.account_movement_id
		where r.id = $1 and m.receipt_id = r.id and m.monto = -10000`, *r.ReceiptID).Scan(&total, &detalle); err != nil {
		t.Fatalf("el movimiento a favor atado al recibo: %v", err)
	}
	if total != 80000 || !strings.Contains(detalle, "lo de más del cobro del pedido PED-10") {
		t.Errorf("recibo por %v, movimiento %q", total, detalle)
	}
	var enCartera float64
	_ = b.pool.QueryRow(ctx, `select importe::float8 from cheques where numero = '00412101' and estado = 'cartera' and receipt_id = $1`, *r.ReceiptID).Scan(&enCartera)
	if sd := saldo(t, b); sd != -10000 || estadoPago(p1) != "pagado" || enCartera != 80000 {
		t.Errorf("saldo %v (quiere -10000), pedido %s, cheque en cartera %v", sd, estadoPago(p1), enCartera)
	}
	// El recibo dice lo aplicado al pedido y lo que quedó a favor (el PDF y
	// el aviso lo leen de acá, revisión del 29/12).
	if rc, err := Recibo(ctx, b.pool, *r.ReceiptID); err != nil || rc.AFavor != 10000 || rc.Pedido == nil || *rc.Pedido != "PED-10" {
		t.Errorf("el recibo: %+v %v", rc, err)
	}
	// El reintento con la misma clave es el mismo recibo, sin otro a favor,
	// y sigue diciendo lo que quedó a favor (antes lo perdía).
	if re, err := s.CobrarPedido(ctx, ses, p1, cheque("00412101", "80000"), "cheque-1b", ""); err != nil {
		t.Fatalf("el reintento: %v", err)
	} else if !strings.Contains(re.Ok, "Los $\u00a010.000 de más quedan a favor en la cuenta corriente.") {
		t.Errorf("el reintento no dice lo que quedó a favor: %q", re.Ok)
	}
	if sd := saldo(t, b); sd != -10000 {
		t.Errorf("el reintento dejó otro a favor: saldo %v", sd)
	}
	// Anular el recibo del cheque devuelve solo lo de más: la cuenta queda
	// en cero y el pedido vuelve a deber los $ 70.000.
	if _, err := s.Anular(ctx, ses, *r.ReceiptID, "Cheque cargado mal"); err != nil {
		t.Fatal(err)
	}
	var cobrado float64
	_ = b.pool.QueryRow(ctx, `select coalesce(sum(total), 0)::float8 from receipts where order_id = $1 and estado = 'emitido'`, p1).Scan(&cobrado)
	if sd := saldo(t, b); sd != 0 || estadoPago(p1) != "pendiente" || cobrado != 30000 {
		t.Errorf("anulado: saldo %v (quiere 0), pedido %s, cobrado %v", sd, estadoPago(p1), cobrado)
	}

	// Rechazado por el banco: la nota de débito es por el cheque entero y,
	// con lo de más que había quedado a favor, la cuenta debe lo que faltaba
	// del pedido.
	p2 := pedido("PED-11")
	if _, err := s.CobrarPedido(ctx, ses, p2, cheque("00412102", "150000"), "cheque-2", ""); err != nil {
		t.Fatal(err)
	}
	if sd := saldo(t, b); sd != -50000 || estadoPago(p2) != "pagado" {
		t.Errorf("el cheque de $ 150.000: saldo %v (quiere -50000), pedido %s", sd, estadoPago(p2))
	}
	var ch string
	if err := b.pool.QueryRow(ctx, `select id from cheques where numero = '00412102'`).Scan(&ch); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CambiarEstado(ctx, ses, ch, "depositado", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CambiarEstado(ctx, ses, ch, "rechazado", "Sin fondos"); err != nil {
		t.Fatal(err)
	}
	if sd := saldo(t, b); sd != 100000 {
		t.Errorf("rechazado: saldo %v (quiere 100000, lo que faltaba del pedido)", sd)
	}

	// Desde la ficha del cliente, atado al pedido: lo mismo.
	p3 := pedido("PED-12")
	antes := saldo(t, b)
	if _, err := s.CobrarACliente(ctx, ses, b.cliente, p3, "", cheque("00412103", "125000"), "cheque-3"); err != nil {
		t.Fatalf("desde la cuenta: %v", err)
	}
	if sd := saldo(t, b); sd != antes-25000 || estadoPago(p3) != "pagado" {
		t.Errorf("desde la cuenta: saldo %v (quiere %v), pedido %s", sd, antes-25000, estadoPago(p3))
	}

	// El cheque con efectivo de más: el efectivo es vuelto, no queda a favor.
	p4 := pedido("PED-13")
	partes := `[{"medio":"cheque","importe":"90000","cheque":{"numero":"00412104","banco":"Nación","fechaPago":"` + hoy +
		`"}},{"medio":"efectivo","importe":"20000"}]`
	if _, err := s.CobrarPedido(ctx, ses, p4, partes, "cheque-4", ""); !strings.Contains(texto(err), "El efectivo de más es vuelto") {
		t.Errorf("cheque y efectivo de más: %v", texto(err))
	}
}
