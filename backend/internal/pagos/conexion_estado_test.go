package pagos

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"mjbj/internal/pruebas"
)

// Se cortó Mercado Pago (casos de la cuarta tanda, 74): el permiso revocado
// queda anotado (lo ve el inicio), no se pisa la hora del primer rechazo, y
// volver a conectar lo borra.
func TestPermisoRevocadoDeMercadoPago(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	var revocado atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if revocado.Load() {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"invalid access token"}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":1,"nickname":"MJBJ"}`))
	}))
	defer srv.Close()
	cx, err := NuevaConexion(pool, base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef")))
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{API: srv.URL, ClienteID: "app", ClienteSecreto: "secreto"}.ConConexion(cx)
	if err := cx.guardarAlta(ctx, tokenOAuth{AccessToken: "APP_USR-1", RefreshToken: "TG-1", ExpiresIn: 15552000, UserID: 1.0}, "MJBJ", ""); err != nil {
		t.Fatal(err)
	}
	if r, err := cx.Verificar(ctx, cfg, srv.Client()); err != nil || r["rechazado"] != nil {
		t.Fatalf("anda: %v %v", r, err)
	}
	if r, _ := cx.UltimoRechazo(ctx); r != nil {
		t.Fatalf("sin rechazo: %+v", r)
	}
	revocado.Store(true)
	if r, err := cx.Verificar(ctx, cfg, srv.Client()); err != nil || r["rechazado"] != true {
		t.Fatalf("revocado: %v %v", r, err)
	}
	primero, _ := cx.UltimoRechazo(ctx)
	if primero == nil {
		t.Fatal("el rechazo no quedó anotado")
	}
	// Un cobro con la cuenta conectada que recibe 401 también lo anota (sin
	// mover la hora del primero).
	m := &mercadoPago{c: cfg, token: "APP_USR-1", cli: srv.Client()}
	if _, err := m.pedir(ctx, http.MethodGet, "/v1/payments/1", nil, ""); err == nil {
		t.Fatal("el 401 tiene que ser un error")
	}
	if otra, _ := cx.UltimoRechazo(ctx); otra == nil || !otra.Desde.Equal(primero.Desde) {
		t.Fatalf("la hora del primero: %+v %+v", primero, otra)
	}
	// Volver a conectar lo borra.
	if err := cx.guardarAlta(ctx, tokenOAuth{AccessToken: "APP_USR-2", RefreshToken: "TG-2", ExpiresIn: 15552000, UserID: 1.0}, "MJBJ", ""); err != nil {
		t.Fatal(err)
	}
	if r, _ := cx.UltimoRechazo(ctx); r != nil {
		t.Fatalf("reconectado: %+v", r)
	}
}
