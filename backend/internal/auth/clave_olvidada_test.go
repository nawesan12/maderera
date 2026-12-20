package auth

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"mjbj/internal/pruebas"
	"mjbj/internal/sqlc"
)

// «¿Te la olvidaste?» del personal (casos de la dueña, 17): el empleado pide
// el link, elige una contraseña nueva y entra con ella. La vieja deja de
// servir y las sesiones abiertas se cierran. El link no abre sesión, sirve
// una vez y vence en una hora.
func TestClaveOlvidadaDelPersonal(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	s := Nuevo(Config{Secreto: "secreto-de-prueba-de-la-clave-olvidada", URL: "http://localhost"}, pool)
	if _, err := s.AltaDeStaff(ctx, "vende@prueba.test", "la clave vieja", "Vende", sqlc.StaffRoleVendedor); err != nil {
		t.Fatal(err)
	}
	// Una sesión abierta en otro teléfono.
	if _, err := s.Entrar(ctx, httptest.NewRecorder(), "vende@prueba.test", "la clave vieja", "", "", true); err != nil {
		t.Fatal(err)
	}

	_, token, tipo, err := s.EnlaceDeIngreso(ctx, "Vende@Prueba.test ")
	if err != nil || token == "" || tipo != EnlaceClavePersonal {
		t.Fatalf("link: %q %q %v", token, tipo, err)
	}
	// Pedirlo no cambia nada: la clave vieja sigue sirviendo hasta usarlo.
	if _, err := s.Entrar(ctx, httptest.NewRecorder(), "vende@prueba.test", "la clave vieja", "", "", true); err != nil {
		t.Fatalf("pedir el link cortó la clave: %v", err)
	}
	if _, _, err := s.UsarEnlace(ctx, httptest.NewRecorder(), token, "", ""); !errors.Is(err, ErrEnlaceInvalido) {
		t.Fatalf("el link abrió el panel sin clave: %v", err)
	}
	if correo, err := s.PonerClaveConEnlace(ctx, token, "la clave nueva"); err != nil || correo != "vende@prueba.test" {
		t.Fatalf("poner la clave: %q %v", correo, err)
	}
	var sesiones int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM session s JOIN "user" u ON u.id = s.user_id WHERE u.email = 'vende@prueba.test'`).Scan(&sesiones); err != nil {
		t.Fatal(err)
	}
	if sesiones != 0 {
		t.Errorf("quedaron %d sesiones abiertas con la clave vieja", sesiones)
	}
	if _, err := s.Entrar(ctx, httptest.NewRecorder(), "vende@prueba.test", "la clave vieja", "", "", true); !errors.Is(err, ErrCredenciales) {
		t.Errorf("la clave vieja sigue entrando: %v", err)
	}
	if _, err := s.Entrar(ctx, httptest.NewRecorder(), "vende@prueba.test", "la clave nueva", "", "", true); err != nil {
		t.Errorf("la clave nueva no entra: %v", err)
	}
	if _, err := s.PonerClaveConEnlace(ctx, token, "otra clave más"); !errors.Is(err, ErrEnlaceInvalido) {
		t.Errorf("el link sirvió dos veces: %v", err)
	}

	// Vence en una hora.
	s.ahora = func() time.Time { return time.Now().Add(-2 * time.Hour) }
	_, viejo, _, err := s.EnlaceDeIngreso(ctx, "vende@prueba.test")
	if err != nil {
		t.Fatal(err)
	}
	s.ahora = time.Now
	if _, err := s.PonerClaveConEnlace(ctx, viejo, "otra clave más"); !errors.Is(err, ErrEnlaceVencido) {
		t.Errorf("un link de hace dos horas sirvió: %v", err)
	}
}
