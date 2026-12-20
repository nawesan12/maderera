package portal

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"

	"mjbj/internal/sqlc"
)

func (e *entorno) staff(t *testing.T, correo string, rol sqlc.StaffRole) *http.Client {
	t.Helper()
	ctx := context.Background()
	if _, err := e.ses.AltaDeStaff(ctx, correo, "una clave larga", "Staff", rol); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	if _, err := e.ses.Entrar(ctx, w, correo, "una clave larga", "", "", true); err != nil {
		t.Fatal(err)
	}
	jar, _ := cookiejar.New(nil)
	u, _ := http.NewRequest("GET", e.srv.URL, nil)
	jar.SetCookies(u.URL, w.Result().Cookies())
	return &http.Client{Jar: jar}
}

// Casos, 30: el cliente pide desde el seguimiento cambiar la dirección o
// cancelar; el personal lo ve en la ficha y lo resuelve. Sin el token no
// se puede pedir nada, y un pedido que salió ya no se cambia.
func TestCambiarOCancelarDesdeElSeguimiento(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	var id, token string
	if err := e.pool.QueryRow(ctx, `insert into orders (numero, contacto_nombre, total, subtotal, medio_pago, estado, estado_pago, tipo_entrega,
		direccion_entrega, public_token) values ('PED-2001', 'Ana', 1000, 1000, 'transferencia', 'pendiente', 'pendiente', 'envio', 'Colón 100', gen_random_uuid())
		returning id, public_token::text`).Scan(&id, &token); err != nil {
		t.Fatal(err)
	}
	anon := http.DefaultClient
	url := e.srv.URL + "/api/v1/pedidos/PED-2001/solicitud"

	if c, b := pedir(t, anon, "POST", url, map[string]any{"tipo": "cancelar"}); c != 404 {
		t.Fatalf("sin token: %d %s", c, b)
	}
	if c, b := pedir(t, anon, "POST", url, map[string]any{"t": token, "tipo": "direccion", "direccion": "x"}); c != 422 {
		t.Fatalf("dirección corta: %d %s", c, b)
	}
	if c, b := pedir(t, anon, "POST", url, map[string]any{"t": token, "tipo": "direccion", "direccion": "Alem 2500, Mar del Plata"}); c != 200 {
		t.Fatalf("%d %s", c, b)
	}
	// Pedirla de nuevo corrige la abierta, no suma otra.
	if c, b := pedir(t, anon, "POST", url, map[string]any{"t": token, "tipo": "direccion", "direccion": "Alem 2600, Mar del Plata"}); c != 200 {
		t.Fatalf("%d %s", c, b)
	}
	_, cuerpo := pedir(t, anon, "GET", e.srv.URL+"/api/v1/pedidos/PED-2001/seguimiento?t="+token, nil)
	var s Seguimiento
	if err := json.Unmarshal([]byte(cuerpo), &s); err != nil {
		t.Fatal(err)
	}
	if len(s.Solicitudes) != 1 || *s.Solicitudes[0].Direccion != "Alem 2600, Mar del Plata" || !s.SePuedeCambiar {
		t.Fatalf("%+v", s)
	}

	// El cliente no ve la lista del panel; el depósito sí (entra a Pedidos).
	if c, _ := pedir(t, anon, "GET", e.srv.URL+"/api/v1/admin/pedidos/"+id+"/solicitudes", nil); c != 401 {
		t.Fatalf("anónimo: %d", c)
	}
	dep := e.staff(t, "deposito@prueba.test", sqlc.StaffRoleDeposito)
	if c, b := pedir(t, dep, "POST", e.srv.URL+"/api/v1/admin/pedidos/"+id+"/solicitudes/"+s.Solicitudes[0].ID,
		map[string]any{"accion": "aplicar"}); c != 200 || !strings.Contains(b, "Alem 2600") {
		t.Fatalf("%d %s", c, b)
	}
	var dir string
	_ = e.pool.QueryRow(ctx, `select direccion_entrega from orders where id = $1`, id).Scan(&dir)
	if dir != "Alem 2600, Mar del Plata" {
		t.Fatalf("dirección: %q", dir)
	}
	if c, _ := pedir(t, dep, "POST", e.srv.URL+"/api/v1/admin/pedidos/"+id+"/solicitudes/"+s.Solicitudes[0].ID,
		map[string]any{"accion": "descartar"}); c != 422 {
		t.Fatalf("dos veces: %d", c)
	}

	// Salió: ya no se pide.
	if _, err := e.pool.Exec(ctx, `update orders set estado = 'en-camino' where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if c, b := pedir(t, anon, "POST", url, map[string]any{"t": token, "tipo": "cancelar"}); c != 422 || !strings.Contains(b, "ya salió") {
		t.Fatalf("en camino: %d %s", c, b)
	}
}
