package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"mjbj/internal/pruebas"
	"mjbj/internal/sqlc"
)

func TestDispositivo(t *testing.T) {
	casos := map[string]string{
		"Mozilla/5.0 (Linux; Android 14; SM-A546E) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36":                  "Chrome en un Android",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1": "Safari en un iPhone",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.0.0":           "Edge en Windows",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 14.6; rv:133.0) Gecko/20100101 Firefox/133.0":                                                     "Firefox en una Mac",
		"": "Dispositivo sin identificar",
	}
	for ua, quiere := range casos {
		if d := Dispositivo(ua); d != quiere {
			t.Errorf("%q: %q", ua, d)
		}
	}
}

// Casos, 51: «perdí el celular». La cuenta ve sus sesiones con el aparato y
// la IP, la actual marcada; cierra una (la del teléfono) o todas las demás, y
// la cookie cerrada deja de abrir el panel al instante. El id de otra cuenta
// no cierra nada.
func TestSesionesAbiertasYCerrarlas(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	s := Nuevo(Config{Secreto: "secreto-de-prueba-de-sesiones-32-caracteres", URL: "http://localhost"}, pool)
	if _, err := s.AltaDeStaff(ctx, "duena@mjbj.test", "una clave larga", "Dueña", sqlc.StaffRoleAdmin); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AltaDeStaff(ctx, "otra@mjbj.test", "una clave larga", "Otra", sqlc.StaffRoleVendedor); err != nil {
		t.Fatal(err)
	}
	entrar := func(correo, ip, ua string) (*Sesion, []*http.Cookie) {
		t.Helper()
		w := httptest.NewRecorder()
		ses, err := s.Entrar(ctx, w, correo, "una clave larga", ip, ua, true)
		if err != nil {
			t.Fatal(err)
		}
		return ses, w.Result().Cookies()
	}
	compu, _ := entrar("duena@mjbj.test", "190.1.1.1", "Mozilla/5.0 (Windows NT 10.0) Chrome/131.0.0.0 Safari/537.36")
	_, celu := entrar("duena@mjbj.test", "181.2.2.2", "Mozilla/5.0 (Linux; Android 14) Chrome/131.0.0.0 Mobile Safari/537.36")
	_, tablet := entrar("duena@mjbj.test", "181.3.3.3", "Mozilla/5.0 (iPad; CPU OS 18_1 like Mac OS X) Safari/604.1")
	otra, _ := entrar("otra@mjbj.test", "190.1.1.1", "")

	v, err := s.Sesiones(ctx, compu.UserID, compu.Token())
	if err != nil || len(v) != 3 || !v[0].Actual || v[0].Dispositivo != "Chrome en Windows" || v[0].IP == nil || *v[0].IP != "190.1.1.1" {
		t.Fatalf("las sesiones: %+v %v", v, err)
	}
	var delCelu string
	for _, x := range v {
		if x.Dispositivo == "Chrome en un Android" {
			delCelu = x.ID
		}
	}
	// El id de otra cuenta no cierra nada.
	if cerro, _ := s.CerrarSesion(ctx, otra.UserID, delCelu); cerro {
		t.Fatal("cerró la sesión de otra cuenta")
	}
	if cerro, err := s.CerrarSesion(ctx, compu.UserID, delCelu); !cerro || err != nil {
		t.Fatalf("cerrar el celu: %v %v", cerro, err)
	}
	r := httptest.NewRequest("GET", "/", nil)
	for _, c := range celu {
		r.AddCookie(c)
	}
	if ses, _ := s.Leer(httptest.NewRecorder(), r); ses != nil {
		t.Fatal("el celular cerrado sigue abriendo el panel")
	}
	if n, err := s.CerrarSesiones(ctx, compu.UserID, compu.Token()); n != 1 || err != nil {
		t.Fatalf("cerrar las otras: %d %v", n, err)
	}
	r = httptest.NewRequest("GET", "/", nil)
	for _, c := range tablet {
		r.AddCookie(c)
	}
	if ses, _ := s.Leer(httptest.NewRecorder(), r); ses != nil {
		t.Fatal("la tablet sigue abierta")
	}
	if v, _ := s.Sesiones(ctx, compu.UserID, compu.Token()); len(v) != 1 || !v[0].Actual {
		t.Fatalf("queda la actual: %+v", v)
	}
	if v, _ := s.Sesiones(ctx, otra.UserID, ""); len(v) != 1 || v[0].Dispositivo != "Dispositivo sin identificar" {
		t.Fatalf("la otra cuenta no se tocó: %+v", v)
	}
}
