package autorizacion

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/sqlc"
)

// Se fue un empleado (casos de la dueña, 15): con la baja no entra más al
// panel ni al mostrador (la sesión que tenía abierta se cierra y la clave no
// sirve) y su PIN no autoriza nada. Lo que hizo queda a su nombre.
func TestDadoDeBajaNoEntraNiFirma(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	// Un segundo admin, con PIN y una sesión abierta en el mostrador.
	otroID := alta(t, e, "encargado@prueba.test", "Encargado", sqlc.StaffRoleAdmin)
	rol := sqlc.StaffRoleAdmin
	otro := &auth.Sesion{UserID: otroID, Nombre: "Encargado", Correo: "encargado@prueba.test", Rol: sqlc.UserRoleStaff, RolStaff: &rol}
	if err := e.ses.CargarPIN(ctx, otro, "una clave larga", "482916"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ses.Entrar(ctx, httptest.NewRecorder(), "encargado@prueba.test", "una clave larga", "", "", true); err != nil {
		t.Fatal(err)
	}
	// Antes de la baja, su PIN autoriza al vendedor.
	if f, err := e.svc.Exigir(ctx, e.vendedor, e.pedido("482916")); err != nil || f.UserID != otroID {
		t.Fatalf("el PIN no firmaba antes de la baja: %v", err)
	}
	if _, err := e.pool.Exec(ctx, `insert into audit_log (usuario_id, usuario_nombre, accion, entidad, descripcion)
		values ($1, 'Encargado', 'editar', 'producto', 'Cambió un precio')`, otroID); err != nil {
		t.Fatal(err)
	}

	if err := pgx.BeginFunc(ctx, e.pool, func(tx pgx.Tx) error {
		_, err := auth.BajaDePersonal(ctx, tx, e.admin, otroID)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	var sesiones int
	if err := e.pool.QueryRow(ctx, `select count(*) from session where user_id = $1`, otroID).Scan(&sesiones); err != nil {
		t.Fatal(err)
	}
	if sesiones != 0 {
		t.Errorf("le quedaron %d sesiones abiertas", sesiones)
	}
	if _, err := e.ses.Entrar(ctx, httptest.NewRecorder(), "encargado@prueba.test", "una clave larga", "", "", true); !errors.Is(err, auth.ErrCredenciales) {
		t.Errorf("entra con la clave después de la baja: %v", err)
	}
	if _, _, tipo, err := e.ses.EnlaceDeIngreso(ctx, "encargado@prueba.test"); err != nil || tipo == auth.EnlaceClavePersonal {
		t.Errorf("le ofrece elegir una clave del panel después de la baja: %q %v", tipo, err)
	}
	e.ahora = e.ahora.Add(ventanaSucursal)
	if f, err := e.svc.Exigir(ctx, e.vendedor, e.pedido("482916")); err == nil {
		t.Errorf("su PIN sigue firmando: %+v", f)
	}
	var loQueHizo int
	if err := e.pool.QueryRow(ctx, `select count(*) from audit_log where usuario_id = $1`, otroID).Scan(&loQueHizo); err != nil {
		t.Fatal(err)
	}
	if loQueHizo != 1 {
		t.Errorf("la bitácora de lo que hizo quedó con %d renglones", loQueHizo)
	}
}
