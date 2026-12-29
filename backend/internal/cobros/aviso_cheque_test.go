package cobros

import (
	"context"
	"testing"

	"mjbj/internal/auth"
)

// El aviso de lo que se hizo con un cheque lleva su número con «N°», como el
// título del diálogo y el glosario. El de anularlo decía «El cheque 00999001
// quedó como anulado.» (el texto de un estado cualquiera).
func TestElAvisoDelChequeDiceSuNumero(t *testing.T) {
	b := armarBase(t)
	ctx := context.Background()
	_, _ = b.pool.Exec(ctx, `insert into "user" (id, name, email, email_verified, created_at, updated_at) values ('admin', 'Admin', 'admin@prueba.test', true, now(), now())`)
	s := Nuevo(b.pool, silencio)
	ses := &auth.Sesion{UserID: "admin"}
	nuevo := func(numero string) string {
		t.Helper()
		var id string
		if err := b.pool.QueryRow(ctx, `insert into cheques (sentido, tipo, numero, banco, fecha_pago, importe, estado)
			values ('recibido', 'fisico', $1, 'Provincia', now(), 50000, 'cartera') returning id`, numero).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	r, err := s.CambiarEstado(ctx, ses, nuevo("00999001"), "anulado", "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Ok != "El cheque N° 00999001 quedó anulado." {
		t.Errorf("anulado: %q", r.Ok)
	}
	r, err = s.CambiarEstado(ctx, ses, nuevo("00999002"), "depositado", "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Ok != "El cheque N° 00999002 quedó depositado. Falta que el banco lo acredite." {
		t.Errorf("depositado: %q", r.Ok)
	}
}
