package cobros

import (
	"context"
	"testing"

	"mjbj/internal/auth"
	"mjbj/internal/sqlc"
)

// Recorrido del mostrador (31/12): un recibo en efectivo anulado con el turno
// abierto dejaba la plata en «Debería haber». El cajero que la devolvía
// cerraba con un faltante del mismo importe, y el Z del mismo diálogo ya no
// listaba el recibo. Ahora sale del turno, como una venta anulada; con el
// turno ya cerrado no se toca (se contó en su arqueo).
func TestAnularUnReciboEnEfectivoLoSacaDelTurnoAbierto(t *testing.T) {
	b := armarBase(t)
	ctx := context.Background()
	_, _ = b.pool.Exec(ctx, `insert into "user" (id, name, email, email_verified, created_at, updated_at) values ('admin', 'Admin', 'admin@prueba.test', true, now(), now())`)
	admin := sqlc.StaffRoleAdmin
	ses := &auth.Sesion{UserID: "admin", Rol: sqlc.UserRoleStaff, RolStaff: &admin}
	s := Nuevo(b.pool, silencio)

	var turno string
	if err := b.pool.QueryRow(ctx, `insert into cash_sessions (branch_id, abierta_por, abierta_at) values ($1, 'admin', now()) returning id`, b.sucursal).Scan(&turno); err != nil {
		t.Fatal(err)
	}
	enCaja := func() float64 {
		var v float64
		_ = b.pool.QueryRow(ctx, `select coalesce(sum(monto), 0)::float8 from cash_movements where session_id = $1`, turno).Scan(&v)
		return v
	}

	// Mitad efectivo, mitad transferencia: solo el efectivo pasó por el cajón.
	r, err := s.CobrarAClienteEn(ctx, ses, b.cliente, "", "", `[{"medio":"efectivo","importe":"46800"},{"medio":"transferencia","importe":"1000"}]`, "anular-1", b.sucursal)
	if err != nil {
		t.Fatal(err)
	}
	if v := enCaja(); v != 46800 {
		t.Fatalf("el efectivo no entró al turno: %v", v)
	}
	if _, err := s.Anular(ctx, ses, *r.ReceiptID, "Se cobró de más"); err != nil {
		t.Fatal(err)
	}
	if v := enCaja(); v != 0 {
		t.Fatalf("anulado el recibo, el turno sigue esperando %v", v)
	}
	var motivo string
	_ = b.pool.QueryRow(ctx, `select motivo from cash_movements where session_id = $1 and tipo = 'devolucion'`, turno).Scan(&motivo)
	if motivo == "" {
		t.Fatal("la salida no quedó como devolución en el turno")
	}

	// Otro recibo, con el turno cerrado antes de anularlo: no se toca nada.
	r2, err := s.CobrarAClienteEn(ctx, ses, b.cliente, "", "", `[{"medio":"efectivo","importe":"5000"}]`, "anular-2", b.sucursal)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.pool.Exec(ctx, `update cash_sessions set estado = 'cerrada', cerrada_at = now(), cerrada_por = 'admin' where id = $1`, turno); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Anular(ctx, ses, *r2.ReceiptID, "Otro motivo"); err != nil {
		t.Fatal(err)
	}
	if v := enCaja(); v != 5000 {
		t.Fatalf("con el turno cerrado, la anulación cambió su arqueo: %v", v)
	}
}
