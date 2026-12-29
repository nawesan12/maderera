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

// **El cliente que paga de más** (revisión del 28/12). El diálogo del cobro
// ofrece «Dejar $ X a favor» cuando los medios pasan lo que se debe, y el
// pedido lo rechazaba siempre con «no se puede cobrar más que eso»; desde el
// 27/12 también el cobro de la cuenta atado a un pedido.
//
//   - El pedido a cuenta corriente: el recibo va a la cuenta, y lo de más
//     queda a favor o paga una deuda vieja, como el pago a cuenta de la
//     ficha. Pasa, desde el pedido y desde la cuenta.
//   - El de contado: su recibo no toca la cuenta, y lo de más no quedaría
//     en ningún lado. Se frena, y el mensaje dice cómo cobrarlo.
//   - Lo ya cobrado sigue sin cobrarse otra vez.
func TestElClienteQuePagaDeMas(t *testing.T) {
	b := armarBase(t)
	ctx := context.Background()
	_, _ = b.pool.Exec(ctx, `insert into "user" (id, name, email, email_verified, created_at, updated_at) values ('admin', 'Admin', 'admin@prueba.test', true, now(), now())`)
	admin := sqlc.StaffRoleAdmin
	ses := &auth.Sesion{UserID: "admin", Rol: sqlc.UserRoleStaff, RolStaff: &admin}
	s := Nuevo(b.pool, silencio)
	pedido := func(numero, medio string, cliente *string) string {
		var id string
		if err := b.pool.QueryRow(ctx, `insert into orders (numero, contacto_nombre, branch_id, origen, estado, medio_pago, total, customer_id)
			values ($1, 'Juan', $2, 'presupuesto', 'listo', $3, 100000, $4) returning id`, numero, b.sucursal, medio, cliente).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if medio == "cuenta_corriente" {
			if _, err := b.pool.Exec(ctx, `insert into account_movements (customer_id, tipo, monto, referencia) values ($1, 'compra', 100000, $2)`,
				*cliente, numero); err != nil {
				t.Fatal(err)
			}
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
	transferencia := func(importe string) string { return `[{"medio":"transferencia","importe":"` + importe + `"}]` }

	// A cuenta corriente, con una deuda vieja de $ 50.000: paga el pedido y
	// la deuda juntos, más $ 20.000 que deja a favor.
	if _, err := b.pool.Exec(ctx, `insert into account_movements (customer_id, tipo, monto, referencia) values ($1, 'compra', 50000, 'deuda vieja')`, b.cliente); err != nil {
		t.Fatal(err)
	}
	cc := pedido("PED-1", "cuenta_corriente", &b.cliente)
	if _, err := s.CobrarPedido(ctx, ses, cc, transferencia("170000"), "de-mas-1", ""); err != nil {
		t.Fatalf("el pedido a cuenta y la deuda vieja juntos: %v", err)
	}
	if sd := saldo(t, b); sd != -20000 || estadoPago(cc) != "pagado" {
		t.Errorf("pagó $ 170.000 de $ 150.000: saldo %v (quiere -20000), pedido %s", sd, estadoPago(cc))
	}
	// Con la cuenta a favor, el mismo pedido ya está cobrado.
	if _, err := s.CobrarPedido(ctx, ses, cc, transferencia("100000"), "de-mas-1b", ""); !strings.Contains(texto(err), "PED-1 ya está cobrado") ||
		!strings.Contains(texto(err), "desde su ficha") {
		t.Errorf("cobrado otra vez: %v", texto(err))
	}

	// Desde la cuenta, atado a otro pedido a cuenta corriente: lo mismo.
	cc2 := pedido("PED-2", "cuenta_corriente", &b.cliente)
	if _, err := s.CobrarACliente(ctx, ses, b.cliente, cc2, "", transferencia("100000"), "de-mas-2"); err != nil {
		t.Fatalf("a cuenta con el pedido, por lo que debe: %v", err)
	}
	// Ahora la cuenta debe 100.000 - 20.000 - 100.000: queda a favor y el
	// pedido 2 ya no tiene nada que cobrarle.
	if sd := saldo(t, b); sd != -20000 || estadoPago(cc2) != "pagado" {
		t.Errorf("después del pedido 2: saldo %v, pedido %s", sd, estadoPago(cc2))
	}
	cc3 := pedido("PED-3", "cuenta_corriente", &b.cliente)
	if _, err := s.CobrarACliente(ctx, ses, b.cliente, cc3, "", transferencia("130000"), "de-mas-3"); err != nil {
		t.Fatalf("a cuenta con el pedido, de más: %v", err)
	}
	if sd := saldo(t, b); sd != -50000 || estadoPago(cc3) != "pagado" {
		t.Errorf("pagó $ 130.000 de $ 80.000: saldo %v (quiere -50000), pedido %s", sd, estadoPago(cc3))
	}

	// De contado, con lo que no se parte (una transferencia que ya se hizo):
	// el pedido queda cobrado y lo de más, a favor (revisión del 28/12, el
	// caso que quedó abierto).
	contado := pedido("PED-4", "transferencia", &b.cliente)
	if _, err := s.CobrarPedido(ctx, ses, contado, transferencia("120000"), "de-mas-4", ""); err != nil {
		t.Fatalf("de contado, una transferencia de más: %v", err)
	}
	if sd := saldo(t, b); sd != -70000 || estadoPago(contado) != "pagado" {
		t.Errorf("de contado, $ 20.000 de más: saldo %v (quiere -70000), pedido %s", sd, estadoPago(contado))
	}
	// Y desde la cuenta, atado a otro de contado: lo mismo.
	contadoB := pedido("PED-4B", "transferencia", &b.cliente)
	if _, err := s.CobrarACliente(ctx, ses, b.cliente, contadoB, "", transferencia("110000"), "de-mas-4b"); err != nil {
		t.Fatalf("desde la cuenta, de contado y de más: %v", err)
	}
	if sd := saldo(t, b); sd != -80000 || estadoPago(contadoB) != "pagado" {
		t.Errorf("desde la cuenta, $ 10.000 de más: saldo %v (quiere -80000), pedido %s", sd, estadoPago(contadoB))
	}
	// El efectivo de más es vuelto: no queda a favor.
	_, _ = b.pool.Exec(ctx, `insert into cash_sessions (branch_id, abierta_por, abierta_at) values ($1, 'admin', now())`, b.sucursal)
	contadoC := pedido("PED-4C", "efectivo", &b.cliente)
	if _, err := s.CobrarPedido(ctx, ses, contadoC, `[{"medio":"efectivo","importe":"100500"}]`, "de-mas-4c", ""); !strings.Contains(texto(err), "A PED-4C le faltan") ||
		!strings.Contains(texto(err), "El efectivo de más es vuelto") {
		t.Errorf("de contado, efectivo de más: %v", texto(err))
	}
	if sd := saldo(t, b); sd != -80000 || estadoPago(contadoC) != "pendiente" {
		t.Errorf("el rechazo tocó algo: saldo %v, pedido %s", sd, estadoPago(contadoC))
	}

	// Sin cliente, no hay a quién dejarle lo de más: el efectivo es vuelto,
	// y lo que no se parte se frena con qué hacer, sin dejar el cheque
	// cargado.
	suelto := pedido("PED-5", "efectivo", nil)
	if _, err := s.CobrarPedido(ctx, ses, suelto, `[{"medio":"efectivo","importe":"100500"}]`, "de-mas-5", ""); !strings.Contains(texto(err), "devolvé la diferencia") {
		t.Errorf("sin cliente, de más: %v", texto(err))
	}
	suelto2 := pedido("PED-6", "cheque", nil)
	cheque := `[{"medio":"cheque","importe":"150000","cheque":{"numero":"77","banco":"Nación","fechaPago":"` +
		time.Now().In(argentina).Format("2006-01-02") + `"}}]`
	if _, err := s.CobrarPedido(ctx, ses, suelto2, cheque, "de-mas-6", ""); !strings.Contains(texto(err),
		"El cheque es por $\u00a050.000 más que lo que falta y el pedido no tiene cliente: lo de más no quedaría en ningún lado. Cobrá lo que falta con otro medio.") {
		t.Errorf("sin cliente, el cheque de más: %v", texto(err))
	}
	var cheques float64
	_ = b.pool.QueryRow(ctx, `select count(*)::float8 from cheques where numero = '77'`).Scan(&cheques)
	if cheques != 0 {
		t.Errorf("el cheque rechazado quedó cargado: %v", cheques)
	}
}
