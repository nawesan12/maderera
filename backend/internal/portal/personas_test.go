package portal

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"mjbj/internal/api/portalapi"
	"mjbj/internal/auth"
	"mjbj/internal/plataforma"
	"mjbj/internal/pruebas"
	"mjbj/internal/sqlc"
)

// Personas con acceso a la cuenta (casos del portal y el reparto, 6): el
// titular invita a su empleado, el empleado entra con el link y ve solo lo
// que le dejaron; sin permiso de ver la cuenta, la deuda no le llega por la
// API; si le sacan el acceso, la sesión deja de ver la cuenta al instante; y
// nunca ve otra cuenta.

type conInvitaciones struct {
	*entorno
	mu     sync.Mutex
	ultima Invitacion
}

func armarConInvitaciones(t *testing.T) *conInvitaciones {
	t.Helper()
	pool := pruebas.Base(t)
	silencio := slog.New(slog.NewTextHandler(io.Discard, nil))
	ses := auth.Nuevo(auth.Config{Secreto: "secreto-de-prueba-del-portal-de-32-caracteres", URL: "http://localhost"}, pool)
	e := &conInvitaciones{}
	servicio := Nuevo(pool).ConInvitaciones(func(_ context.Context, inv Invitacion) {
		e.mu.Lock()
		defer e.mu.Unlock()
		e.ultima = inv
	})
	m := http.NewServeMux()
	portalapi.HandlerWithOptions(
		portalapi.NewStrictHandlerWithOptions(NuevaAPI(servicio), []portalapi.StrictMiddlewareFunc{plataforma.ConPedido[portalapi.StrictHandlerFunc]},
			portalapi.StrictHTTPServerOptions{RequestErrorHandlerFunc: plataforma.ErrorDePedido, ResponseErrorHandlerFunc: plataforma.ErrorDeRespuesta(silencio)}),
		portalapi.StdHTTPServerOptions{BaseRouter: m},
	)
	spec, _ := portalapi.GetSwagger()
	validar, _ := plataforma.ValidarContra(spec)
	spec2, _ := portalapi.GetSwagger()
	srv := httptest.NewServer(pruebas.ConContrato(t, spec2, ses.Middleware(validar(m))))
	t.Cleanup(srv.Close)
	e.entorno = &entorno{srv, pool, ses}
	return e
}

// entrarConElLink usa el link de la última invitación, como el botón
// «Entrar» de /entrar/<token>.
func (e *conInvitaciones) entrarConElLink(t *testing.T) (*http.Client, *auth.Sesion) {
	t.Helper()
	e.mu.Lock()
	token := e.ultima.Token
	e.mu.Unlock()
	if token == "" {
		t.Fatal("no salió la invitación")
	}
	w := httptest.NewRecorder()
	ses, proposito, err := e.ses.UsarEnlace(context.Background(), w, token, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if proposito != auth.EnlaceInvitacion {
		t.Fatalf("propósito %q", proposito)
	}
	jar, _ := cookiejar.New(nil)
	u, _ := http.NewRequest("GET", e.srv.URL, nil)
	jar.SetCookies(u.URL, w.Result().Cookies())
	return &http.Client{Jar: jar}, ses
}

func TestElEmpleadoEntraYVeSoloLoQueLeDejan(t *testing.T) {
	e := armarConInvitaciones(t)
	ctx := context.Background()
	u := e.srv.URL + "/api/v1/cuenta/"
	titular, cuenta := e.web(t, "lopez@carpinteria.test")
	_, ajena := e.web(t, "ajeno@ejemplo.test")
	if _, err := e.pool.Exec(ctx, `update customers set nombre = 'Carpintería López', cuit = '20123456786', limite_credito = 100000 where id = $1`, cuenta); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `insert into account_movements (customer_id, tipo, monto, referencia) values ($1, 'compra', 5000, 'PED-7001')`, cuenta); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `insert into orders (numero, customer_id, contacto_nombre, total, subtotal, estado, estado_pago, tipo_entrega, medio_pago) values
		('PED-7001', $1, 'López', 5000, 5000, 'pendiente', 'pendiente', 'retiro', 'cuenta_corriente'),
		('PED-7002', $2, 'Ajeno', 10, 10, 'pendiente', 'pendiente', 'retiro', null)`, cuenta, ajena); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `insert into quotes (numero, customer_id, contacto_nombre, estado, subtotal, total, valido_hasta) values
		('P-2026-7001', $1, 'López', 'enviado', 1000, 1000, now() + interval '5 days')`, cuenta); err != nil {
		t.Fatal(err)
	}

	// El titular invita con los permisos por defecto: precios y pedidos.
	c, b := pedir(t, titular, "POST", u+"personas", map[string]any{"nombre": "Juan Pérez", "correo": "Juan@Ejemplo.test", "telefono": "11 5555 0000"})
	if c != 200 || !strings.Contains(b, `"correo":"juan@ejemplo.test"`) || !strings.Contains(b, `"pedidos":true`) || !strings.Contains(b, `"cuenta":false`) {
		t.Fatalf("invitar: %d %s", c, b)
	}
	if e.ultima.Correo != "juan@ejemplo.test" || e.ultima.Cuenta != "Carpintería López" {
		t.Fatalf("invitación: %+v", e.ultima)
	}
	// Invitarlo dos veces antes de que acepte le reenvía la invitación (y
	// no le borra el celular); invitarse a sí mismo, no.
	if c, b := pedir(t, titular, "POST", u+"personas", map[string]any{"nombre": "Juan", "correo": "juan@ejemplo.test"}); c != 200 || !strings.Contains(b, "11 5555 0000") {
		t.Errorf("dos veces sin aceptar: %d %s", c, b)
	}
	if c, _ := pedir(t, titular, "POST", u+"personas", map[string]any{"nombre": "Yo", "correo": "lopez@carpinteria.test"}); c != 422 {
		t.Errorf("a sí mismo: %d", c)
	}

	empleado, sesEmpleado := e.entrarConElLink(t)
	// Ya aceptó: otra invitación, no.
	if c, b := pedir(t, titular, "POST", u+"personas", map[string]any{"nombre": "Juan", "correo": "juan@ejemplo.test"}); c != 422 || !strings.Contains(b, "ya tiene acceso") {
		t.Errorf("después de aceptar: %d %s", c, b)
	}

	// Ve la cuenta del titular, no es titular, y no ve los datos fiscales ni
	// el límite.
	_, b = pedir(t, empleado, "GET", u+"ficha", nil)
	var ficha struct{ Cliente *Cliente }
	_ = json.Unmarshal([]byte(b), &ficha)
	if ficha.Cliente == nil || ficha.Cliente.ID != cuenta || ficha.Cliente.Titular || ficha.Cliente.Cuit != nil || ficha.Cliente.LimiteCredito != 0 {
		t.Fatalf("ficha del empleado: %s", b)
	}
	// Ve los pedidos de la cuenta, y solo los de esa cuenta.
	_, b = pedir(t, empleado, "GET", u+"pedidos", nil)
	if !strings.Contains(b, "PED-7001") || strings.Contains(b, "PED-7002") {
		t.Errorf("pedidos: %s", b)
	}
	if c, _ := pedir(t, empleado, "GET", u+"pedidos/PED-7002", nil); c != 404 {
		t.Errorf("pedido ajeno: %d", c)
	}
	// Sin permiso de ver la cuenta, la deuda no le llega por la API: ni el
	// saldo, ni lo que debe el pedido a cuenta.
	_, b = pedir(t, empleado, "GET", u+"resumen", nil)
	if !strings.Contains(b, `"saldo":0`) || !strings.Contains(b, `"limiteCredito":0`) {
		t.Errorf("resumen sin permiso: %s", b)
	}
	_, b = pedir(t, empleado, "GET", u+"pedidos", nil)
	if strings.Contains(b, `"debeEnCuenta":5000`) {
		t.Errorf("la deuda del pedido le llegó: %s", b)
	}
	if id, err := auth.ClienteDeLaSesion(ctx, e.pool, sesEmpleado, auth.VerCuenta); err != nil || id != nil {
		t.Errorf("la cuenta corriente le queda abierta: %v %v", id, err)
	}
	// El titular sí la ve.
	_, b = pedir(t, titular, "GET", u+"resumen", nil)
	if !strings.Contains(b, `"saldo":5000`) {
		t.Errorf("resumen del titular: %s", b)
	}
	// No cambia los datos de la cuenta ni ve ni invita personas.
	if c, _ := pedir(t, empleado, "PUT", u+"datos", map[string]string{"nombre": "Otro nombre"}); c != 403 {
		t.Errorf("mis datos: %d", c)
	}
	if c, _ := pedir(t, empleado, "GET", u+"personas", nil); c != 403 {
		t.Errorf("personas: %d", c)
	}
	if c, _ := pedir(t, empleado, "POST", u+"personas", map[string]any{"nombre": "Pedro", "correo": "pedro@ejemplo.test"}); c != 403 {
		t.Errorf("invitar: %d", c)
	}
	// Con permiso de pedidos acepta el presupuesto, y queda quién fue.
	if c, b := pedir(t, empleado, "POST", u+"presupuestos/P-2026-7001/respuesta", map[string]string{"respuesta": "aceptado"}); c != 200 {
		t.Fatalf("aceptar: %d %s", c, b)
	}
	_, b = pedir(t, titular, "GET", u+"presupuestos", nil)
	if !strings.Contains(b, `"respondidoPor":"Juan Pérez"`) {
		t.Errorf("no dice quién lo aceptó: %s", b)
	}

	// El titular le saca el permiso de pedidos: ya no acepta.
	var persona string
	_ = e.pool.QueryRow(ctx, `select id from customer_people where customer_id = $1`, cuenta).Scan(&persona)
	if c, b := pedir(t, titular, "PUT", u+"personas/"+persona, map[string]bool{"precios": true, "pedidos": false, "cuenta": false, "pagar": true}); c != 200 ||
		!strings.Contains(b, `"cuenta":true`) {
		t.Fatalf("permisos (pagar implica ver la cuenta): %d %s", c, b)
	}
	if c, b := pedir(t, titular, "PUT", u+"personas/"+persona, map[string]bool{"precios": true, "pedidos": false, "cuenta": false, "pagar": false}); c != 200 {
		t.Fatalf("permisos: %d %s", c, b)
	}
	if _, err := e.pool.Exec(ctx, `update quotes set estado = 'enviado' where numero = 'P-2026-7001'`); err != nil {
		t.Fatal(err)
	}
	if c, _ := pedir(t, empleado, "POST", u+"presupuestos/P-2026-7001/respuesta", map[string]string{"respuesta": "aceptado"}); c != 403 {
		t.Errorf("aceptar sin permiso: %d", c)
	}
	// Otro titular no le toca las personas al primero.
	otro, _ := e.web(t, "tercero@ejemplo.test")
	if c, _ := pedir(t, otro, "DELETE", u+"personas/"+persona, nil); c != 404 {
		t.Errorf("sacar desde otra cuenta: %d", c)
	}
	// Elegir una cuenta ajena: 404.
	if c, _ := pedir(t, empleado, "POST", u+"cuentas/"+ajena, nil); c != 404 {
		t.Errorf("elegir cuenta ajena: %d", c)
	}

	// Le sacan el acceso: la sesión deja de ver la cuenta al instante.
	if c, b := pedir(t, titular, "DELETE", u+"personas/"+persona, nil); c != 200 {
		t.Fatalf("sacar: %d %s", c, b)
	}
	_, b = pedir(t, empleado, "GET", u+"pedidos", nil)
	if strings.Contains(b, "PED-7001") {
		t.Errorf("sigue viendo los pedidos: %s", b)
	}
	if c, _ := pedir(t, empleado, "GET", u+"pedidos/PED-7001", nil); c != 404 {
		t.Errorf("sigue abriendo el pedido: %d", c)
	}
	var sesiones int
	_ = e.pool.QueryRow(ctx, `select count(*) from session where user_id = $1`, sesEmpleado.UserID).Scan(&sesiones)
	if sesiones != 0 {
		t.Errorf("le quedaron %d sesiones", sesiones)
	}
	var bitacora int
	_ = e.pool.QueryRow(ctx, `select count(*) from audit_log where entidad = 'cliente' and entidad_id = $1
		and (descripcion like 'Invitó a %' or descripcion like 'Le sacó el acceso%' or descripcion like 'Cambió lo que puede hacer%')`, cuenta).Scan(&bitacora)
	if bitacora != 5 {
		t.Errorf("bitácora: %d entradas", bitacora)
	}
}

// Una persona que ya es cliente con su propia cuenta: la invitación la suma
// sin mezclar. Sigue viendo la suya, elige la otra, y lo que pide ahí queda
// a nombre de la cuenta que eligió, con su nombre.
func TestQuienYaEsClienteEligeLaCuenta(t *testing.T) {
	e := armarConInvitaciones(t)
	ctx := context.Background()
	u := e.srv.URL + "/api/v1/cuenta/"
	titular, cuenta := e.web(t, "estudio@arquitectas.test")
	arquitecta, propia := e.web(t, "ana@ejemplo.test")
	if _, err := e.pool.Exec(ctx, `insert into orders (numero, customer_id, contacto_nombre, total, subtotal, estado, estado_pago, tipo_entrega) values
		('PED-7101', $1, 'Estudio', 10, 10, 'pendiente', 'pendiente', 'retiro'),
		('PED-7102', $2, 'Ana', 10, 10, 'pendiente', 'pendiente', 'retiro')`, cuenta, propia); err != nil {
		t.Fatal(err)
	}
	if c, b := pedir(t, titular, "POST", u+"personas", map[string]any{"nombre": "Ana", "correo": "ana@ejemplo.test",
		"permisos": map[string]bool{"precios": true, "pedidos": true, "cuenta": true, "pagar": false}}); c != 200 {
		t.Fatalf("invitar: %d %s", c, b)
	}
	// Hasta que no acepta, la del estudio no le aparece.
	if _, b := pedir(t, arquitecta, "GET", u+"cuentas", nil); strings.Contains(b, cuenta) {
		t.Fatalf("sin aceptar: %s", b)
	}
	if _, err := e.usar(t, e.token()); err != nil {
		t.Fatal(err)
	}
	// Con su sesión de siempre sigue viendo la suya.
	_, b := pedir(t, arquitecta, "GET", u+"pedidos", nil)
	if !strings.Contains(b, "PED-7102") || strings.Contains(b, "PED-7101") {
		t.Fatalf("su cuenta: %s", b)
	}
	_, b = pedir(t, arquitecta, "GET", u+"cuentas", nil)
	var cuentas []auth.Cuenta
	_ = json.Unmarshal([]byte(b), &cuentas)
	if len(cuentas) != 2 || cuentas[0].ClienteID != propia || !cuentas[0].Titular || cuentas[1].ClienteID != cuenta || cuentas[1].Titular {
		t.Fatalf("cuentas: %s", b)
	}
	// Elige la del estudio: ve sus pedidos y no los suyos.
	if c, b := pedir(t, arquitecta, "POST", u+"cuentas/"+cuenta, nil); c != 200 {
		t.Fatalf("elegir: %d %s", c, b)
	}
	_, b = pedir(t, arquitecta, "GET", u+"pedidos", nil)
	if !strings.Contains(b, "PED-7101") || strings.Contains(b, "PED-7102") {
		t.Errorf("la del estudio: %s", b)
	}
	// Con permiso de ver la cuenta, ve el saldo, pero sigue sin ser titular.
	_, b = pedir(t, arquitecta, "GET", u+"ficha", nil)
	if !strings.Contains(b, `"titular":false`) || !strings.Contains(b, `"cuenta":true`) {
		t.Errorf("ficha: %s", b)
	}
	// Vuelve a la suya.
	if c, _ := pedir(t, arquitecta, "POST", u+"cuentas/"+propia, nil); c != 200 {
		t.Fatal("volver")
	}
	_, b = pedir(t, arquitecta, "GET", u+"pedidos", nil)
	if !strings.Contains(b, "PED-7102") {
		t.Errorf("de vuelta en la suya: %s", b)
	}
	// Elige otra vez la del estudio y el titular le saca el acceso: la
	// sesión vuelve sola a la suya (no la pierde: es su cuenta).
	_, _ = pedir(t, arquitecta, "POST", u+"cuentas/"+cuenta, nil)
	var persona string
	_ = e.pool.QueryRow(ctx, `select id from customer_people where customer_id = $1`, cuenta).Scan(&persona)
	if c, _ := pedir(t, titular, "DELETE", u+"personas/"+persona, nil); c != 200 {
		t.Fatal("sacar")
	}
	// La sesión que miraba la del estudio se cerró: entra de nuevo.
	_, b = pedir(t, arquitecta, "GET", u+"pedidos", nil)
	if strings.Contains(b, "PED-7101") {
		t.Errorf("sigue viendo la del estudio: %s", b)
	}
	sesAna, err := e.ses.Entrar(ctx, httptest.NewRecorder(), "ana@ejemplo.test", "una clave larga", "", "", true)
	if err != nil {
		t.Fatal(err)
	}
	c, err := auth.CuentaDe(ctx, e.pool, sesAna)
	if err != nil || c == nil || c.ClienteID != propia {
		t.Errorf("su cuenta después: %+v %v", c, err)
	}
}

// El panel ve las personas de un cliente y le saca el acceso a una.
func TestElPanelLeSacaElAcceso(t *testing.T) {
	e := armarConInvitaciones(t)
	ctx := context.Background()
	titular, cuenta := e.web(t, "constructora@ejemplo.test")
	if c, b := pedir(t, titular, "POST", e.srv.URL+"/api/v1/cuenta/personas", map[string]any{"nombre": "Capataz", "correo": "capataz@ejemplo.test"}); c != 200 {
		t.Fatalf("invitar: %d %s", c, b)
	}
	empleado, _ := e.entrarConElLink(t)
	if _, b := pedir(t, empleado, "GET", e.srv.URL+"/api/v1/cuenta/ficha", nil); !strings.Contains(b, cuenta) {
		t.Fatalf("no entró a la cuenta: %s", b)
	}
	// Un cliente no entra a la ruta del panel.
	adm := e.srv.URL + "/api/v1/admin/clientes/" + cuenta + "/personas"
	if c, _ := pedir(t, titular, "GET", adm, nil); c != 403 {
		t.Errorf("cliente en el panel: %d", c)
	}
	// La dueña.
	if _, err := e.ses.AltaDeStaff(ctx, "duena@mjbj.test", "una clave larga", "Dueña", sqlc.StaffRoleAdmin); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	if _, err := e.ses.Entrar(ctx, w, "duena@mjbj.test", "una clave larga", "", "", true); err != nil {
		t.Fatal(err)
	}
	jar, _ := cookiejar.New(nil)
	r, _ := http.NewRequest("GET", e.srv.URL, nil)
	jar.SetCookies(r.URL, w.Result().Cookies())
	duena := &http.Client{Jar: jar}
	c, b := pedir(t, duena, "GET", adm, nil)
	var personas []Persona
	_ = json.Unmarshal([]byte(b), &personas)
	if c != 200 || len(personas) != 1 || personas[0].Nombre != "Capataz" || personas[0].EntroAt == nil {
		t.Fatalf("personas: %d %s", c, b)
	}
	if c, b := pedir(t, duena, "DELETE", adm+"/"+personas[0].ID, nil); c != 200 {
		t.Fatalf("sacar: %d %s", c, b)
	}
	if _, b := pedir(t, empleado, "GET", e.srv.URL+"/api/v1/cuenta/ficha", nil); strings.Contains(b, cuenta) {
		t.Errorf("sigue entrando: %s", b)
	}
	var desc string
	_ = e.pool.QueryRow(ctx, `select descripcion from audit_log where entidad_id = $1 and descripcion like 'Desde el panel:%'`, cuenta).Scan(&desc)
	if !strings.Contains(desc, "Capataz") {
		t.Errorf("bitácora: %q", desc)
	}
}
