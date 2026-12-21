package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"mjbj/internal/api/sesionapi"
	"mjbj/internal/limites"
	"mjbj/internal/plataforma"
	"mjbj/internal/pruebas"
	"mjbj/internal/sqlc"
)

// Casos, 53: alguien prueba claves. Después de varios intentos la cuenta
// frena un rato, el mensaje es el mismo exista o no el correo, y si la cuenta
// es del personal a los admins les llega un aviso, una sola vez por ventana.
// Una cuenta de cliente frena igual, sin aviso.
func TestProbarClavesFrenaYAvisa(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	silencio := slog.New(slog.NewTextHandler(io.Discard, nil))
	s := Nuevo(Config{Secreto: "secreto-de-prueba-de-intentos-32-caracteres", URL: "http://localhost"}, pool)
	if _, err := s.AltaDeStaff(ctx, "caja@mjbj.test", "una clave larga", "Caja", sqlc.StaffRoleVendedor); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AltaDeCliente(ctx, "cliente@mjbj.test", "una clave larga", "Cliente"); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var avisos []string
	a := NuevaAPI(s, limites.Nuevo(sqlc.New(pool), silencio)).ConAvisoDeIntentos(func(_ context.Context, titulo, cuerpo string) {
		mu.Lock()
		avisos = append(avisos, titulo+" | "+cuerpo)
		mu.Unlock()
	})
	m := http.NewServeMux()
	sesionapi.HandlerWithOptions(sesionapi.NewStrictHandlerWithOptions(a,
		[]sesionapi.StrictMiddlewareFunc{plataforma.ConPedido[sesionapi.StrictHandlerFunc]},
		sesionapi.StrictHTTPServerOptions{RequestErrorHandlerFunc: plataforma.ErrorDePedido, ResponseErrorHandlerFunc: plataforma.ErrorDeRespuesta(silencio)}),
		sesionapi.StdHTTPServerOptions{BaseRouter: m})
	srv := httptest.NewServer(m)
	t.Cleanup(srv.Close)
	entrar := func(correo, clave string) (int, string) {
		b, _ := json.Marshal(map[string]string{"correo": correo, "clave": clave})
		r, err := http.Post(srv.URL+"/api/v1/sesion", "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		cuerpo, _ := io.ReadAll(r.Body)
		return r.StatusCode, string(cuerpo)
	}

	var frenoPersonal, frenoNadie string
	for i := 0; i < 13; i++ {
		st, b := entrar("caja@mjbj.test", "no es esta")
		if i < 10 && st != 422 {
			t.Fatalf("intento %d: %d %s", i, st, b)
		}
		if i >= 10 {
			if st != 429 {
				t.Fatalf("intento %d no frenó: %d %s", i, st, b)
			}
			frenoPersonal = b
		}
		_, frenoNadie = entrar("nadie@mjbj.test", "no es esta")
	}
	// El mensaje no dice si el correo existe.
	var p1, p2 map[string]any
	_ = json.Unmarshal([]byte(frenoPersonal), &p1)
	_ = json.Unmarshal([]byte(frenoNadie), &p2)
	if p1["detail"] == nil || p1["detail"] != p2["detail"] || !strings.Contains(p1["detail"].(string), "Esperá") {
		t.Fatalf("mensajes distintos: %s / %s", frenoPersonal, frenoNadie)
	}
	// La clave buena tampoco entra mientras está frenada.
	if st, _ := entrar("caja@mjbj.test", "una clave larga"); st != 429 {
		t.Fatalf("la buena entró frenada: %d", st)
	}
	for i := 0; i < 12; i++ {
		entrar("cliente@mjbj.test", "no es esta")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(avisos) != 1 || !strings.Contains(avisos[0], "Intentos de entrar a la cuenta de Caja") || !strings.Contains(avisos[0], "blanqueale la contraseña") {
		t.Fatalf("avisos: %v", avisos)
	}
}

// El segundo freno: por hora, aunque se espere entre tanda y tanda.
func TestFrenoPorHora(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	l := limites.Nuevo(sqlc.New(pool), slog.New(slog.NewTextHandler(io.Discard, nil)))
	var v limites.Veredicto
	for i := 0; i < 21; i++ {
		v = l.Permitido(ctx, limites.IngresarHora, "correo:x@mjbj.test")
	}
	if v.Permitido || !v.RecienFrenado || v.EsperaSegundos <= 0 {
		t.Fatalf("el 21 en la hora: %+v", v)
	}
	if v = l.Permitido(ctx, limites.IngresarHora, "correo:x@mjbj.test"); v.RecienFrenado {
		t.Fatal("el 22 volvió a avisar")
	}
}
