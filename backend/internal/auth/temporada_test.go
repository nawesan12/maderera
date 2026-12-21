package auth

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/pruebas"
	"mjbj/internal/sqlc"
)

// Casos, 54: el empleado de temporada entra hasta una fecha. Ese día
// trabaja; al siguiente se da de baja solo (sin sesiones, sin clave, como
// «Dar de baja»). Tres días antes, el aviso, una sola vez por fecha. El único
// admin no se da de baja nunca.
func TestEmpleadoDeTemporada(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	s := Nuevo(Config{Secreto: "secreto-de-prueba-de-temporada-32-caracteres", URL: "http://localhost"}, pool)
	alta := func(correo string, rol sqlc.StaffRole) string {
		t.Helper()
		if _, err := s.AltaDeStaff(ctx, correo, "una clave larga", "Persona "+correo, rol); err != nil {
			t.Fatal(err)
		}
		var id string
		if err := pool.QueryRow(ctx, `SELECT id FROM "user" WHERE email = $1`, correo).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	duena := alta("duena@mjbj.test", sqlc.StaffRoleAdmin)
	verano := alta("verano@mjbj.test", sqlc.StaffRoleVendedor)
	pronto := alta("pronto@mjbj.test", sqlc.StaffRoleDeposito)
	if _, err := s.Entrar(ctx, httptest.NewRecorder(), "verano@mjbj.test", "una clave larga", "", "", true); err != nil {
		t.Fatal(err)
	}
	// El 20/12 a la tarde, hora argentina.
	ahora := time.Date(2026, 12, 20, 18, 0, 0, 0, argentina)
	if _, err := LeerHasta("2026-12-19", ahora); err == nil {
		t.Fatal("aceptó una fecha pasada")
	}
	if d, err := LeerHasta("2026-12-20", ahora); err != nil || *d != "2026-12-20" {
		t.Fatalf("hoy: %v %v", d, err)
	}
	fijar := func(id, hasta string) error {
		return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			_, err := FijarHasta(ctx, tx, nil, id, &hasta)
			return err
		})
	}
	if err := fijar(verano, "2026-12-20"); err != nil {
		t.Fatal(err)
	}
	if err := fijar(pronto, "2026-12-23"); err != nil {
		t.Fatal(err)
	}
	// El único admin no se pone fecha (se quedaría el panel sin nadie).
	if err := fijar(duena, "2026-12-25"); err == nil {
		t.Fatal("le puso fecha al único admin")
	}

	// Hoy es su último día: trabaja, y llegan los dos avisos.
	if v, _ := VencerTemporadas(ctx, pool, ahora); len(v) != 0 {
		t.Fatalf("se venció el último día: %+v", v)
	}
	avisos, err := PorVencer(ctx, pool, ahora)
	if err != nil || len(avisos) != 2 {
		t.Fatalf("avisos: %+v %v", avisos, err)
	}
	if otra, _ := PorVencer(ctx, pool, ahora); len(otra) != 0 {
		t.Fatalf("avisó dos veces: %+v", otra)
	}

	// Al día siguiente, la baja.
	manana := ahora.AddDate(0, 0, 1)
	v, err := VencerTemporadas(ctx, pool, manana)
	if err != nil || len(v) != 1 || v[0].ID != verano || v[0].SinBaja {
		t.Fatalf("vencidos: %+v %v", v, err)
	}
	var rol string
	var sesiones, claves int
	_ = pool.QueryRow(ctx, `SELECT role::text FROM profiles WHERE user_id = $1`, verano).Scan(&rol)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM session WHERE user_id = $1`, verano).Scan(&sesiones)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM account WHERE user_id = $1 AND provider_id = 'credential'`, verano).Scan(&claves)
	if rol != "cliente" || sesiones != 0 || claves != 0 {
		t.Fatalf("la baja: rol %s, sesiones %d, claves %d", rol, sesiones, claves)
	}
	if _, err := s.Entrar(ctx, httptest.NewRecorder(), "verano@mjbj.test", "una clave larga", "", "", true); err == nil {
		t.Fatal("sigue entrando")
	}
	// Una fecha nueva se vuelve a avisar.
	if err := fijar(pronto, "2026-12-22"); err != nil {
		t.Fatal(err)
	}
	if a, _ := PorVencer(ctx, pool, manana); len(a) != 1 || a[0].Hasta != "2026-12-22" {
		t.Fatalf("la fecha nueva: %+v", a)
	}
}
