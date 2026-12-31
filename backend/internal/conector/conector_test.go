package conector

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"mjbj/internal/api/comprasapi"
	"mjbj/internal/api/preciosapi"
	"mjbj/internal/api/productosapi"
	"mjbj/internal/api/reportesapi"
	"mjbj/internal/api/ventasapi"
	"mjbj/internal/auth"
	"mjbj/internal/compras"
	"mjbj/internal/fotoslote"
	"mjbj/internal/limites"
	"mjbj/internal/migracion"
	"mjbj/internal/pedidos"
	"mjbj/internal/plataforma"
	"mjbj/internal/precios"
	"mjbj/internal/productos"
	"mjbj/internal/pruebas"
	"mjbj/internal/reportes"
	"mjbj/internal/sqlc"
	"mjbj/internal/subidas"
)

var silencio = slog.New(slog.NewTextHandler(io.Discard, nil))

type entorno struct {
	srv          *httptest.Server
	s            *Servicio
	ses          *auth.Servicio
	pool         interface{}
	fen18        string
	fotos        string
	general, pro string
}

const clave = "una clave larga"

// armar monta lo mismo que correrAPI, con tres dominios (precios, pedidos y
// reportes): la API validada contra sus contratos, el conector adelante.
func armar(t *testing.T) *entorno {
	t.Helper()
	pool := pruebas.Base(t)
	ses := auth.Nuevo(auth.Config{Secreto: "secreto-de-prueba-del-conector-32-caracteres", URL: "http://localhost"}, pool)
	lim := limites.Nuevo(sqlc.New(pool), silencio)
	m := http.NewServeMux()
	preciosapi.HandlerWithOptions(
		preciosapi.NewStrictHandlerWithOptions(precios.NuevaAPI(precios.Nuevo(pool, silencio), precios.LeerPlanilla),
			[]preciosapi.StrictMiddlewareFunc{plataforma.ConPedido[preciosapi.StrictHandlerFunc]},
			preciosapi.StrictHTTPServerOptions{RequestErrorHandlerFunc: plataforma.ErrorDePedido, ResponseErrorHandlerFunc: plataforma.ErrorDeRespuesta(silencio)}),
		preciosapi.StdHTTPServerOptions{BaseRouter: m, ErrorHandlerFunc: plataforma.ErrorDePedido})
	ventasapi.HandlerWithOptions(
		ventasapi.NewStrictHandlerWithOptions(pedidos.NuevaAPI(pedidos.Nuevo(pool, silencio), plataforma.ConfigInterna{}),
			[]ventasapi.StrictMiddlewareFunc{plataforma.ConPedido[ventasapi.StrictHandlerFunc]},
			ventasapi.StrictHTTPServerOptions{RequestErrorHandlerFunc: plataforma.ErrorDePedido, ResponseErrorHandlerFunc: plataforma.ErrorDeRespuesta(silencio)}),
		ventasapi.StdHTTPServerOptions{BaseRouter: m, ErrorHandlerFunc: plataforma.ErrorDePedido})
	rep := reportes.Nuevo(pool, silencio)
	reportesapi.HandlerWithOptions(
		reportesapi.NewStrictHandlerWithOptions(reportes.NuevaAPI(rep, plataforma.ConfigInterna{}),
			[]reportesapi.StrictMiddlewareFunc{plataforma.ConPedido[reportesapi.StrictHandlerFunc]},
			reportesapi.StrictHTTPServerOptions{RequestErrorHandlerFunc: plataforma.ErrorDePedido, ResponseErrorHandlerFunc: plataforma.ErrorDeRespuesta(silencio)}),
		reportesapi.StdHTTPServerOptions{BaseRouter: m, ErrorHandlerFunc: plataforma.ErrorDePedido})
	comprasapi.HandlerWithOptions(
		comprasapi.NewStrictHandlerWithOptions(compras.NuevaAPI(compras.Nuevo(pool, silencio)),
			[]comprasapi.StrictMiddlewareFunc{plataforma.ConPedido[comprasapi.StrictHandlerFunc]},
			comprasapi.StrictHTTPServerOptions{RequestErrorHandlerFunc: plataforma.ErrorDePedido, ResponseErrorHandlerFunc: plataforma.ErrorDeRespuesta(silencio)}),
		comprasapi.StdHTTPServerOptions{BaseRouter: m, ErrorHandlerFunc: plataforma.ErrorDePedido})
	disco := subidas.Nuevo(subidas.Config{Carpeta: t.TempDir(), CarpetaPrivada: t.TempDir()})
	productosapi.HandlerWithOptions(
		productosapi.NewStrictHandlerWithOptions(productos.NuevaAPI(productos.Nuevo(pool, disco, silencio)),
			[]productosapi.StrictMiddlewareFunc{plataforma.ConPedido[productosapi.StrictHandlerFunc]},
			productosapi.StrictHTTPServerOptions{RequestErrorHandlerFunc: plataforma.ErrorDePedido, ResponseErrorHandlerFunc: plataforma.ErrorDeRespuesta(silencio)}),
		productosapi.StdHTTPServerOptions{BaseRouter: m, ErrorHandlerFunc: plataforma.ErrorDePedido})
	var h http.Handler = m
	var specs []*openapi3.T
	for _, f := range []func() (*openapi3.T, error){preciosapi.GetSwagger, ventasapi.GetSwagger, reportesapi.GetSwagger, comprasapi.GetSwagger, productosapi.GetSwagger} {
		spec, _ := f()
		specs = append(specs, spec)
		validar, err := plataforma.ValidarContra(spec)
		if err != nil {
			t.Fatal(err)
		}
		h = validar(h)
	}
	h = auth.Panel(plataforma.ConfigInterna{})(h)
	var afuera http.Handler
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { afuera.ServeHTTP(w, r) }))
	t.Cleanup(srv.Close)
	// Las fotos se bajan de un servidor https propio en 127.0.0.1: el bajador
	// deja entrar solo a esa dirección (todo lo demás privado, rechazado).
	fotosSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".png") {
			_, _ = w.Write(unaFoto(t))
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(fotosSrv.Close)
	raices := x509.NewCertPool()
	raices.AddCert(fotosSrv.Certificate())
	bajador := fotoslote.NuevoBajador(raices).ConPermitida(func(ip netip.Addr) bool { return ip == netip.MustParseAddr("127.0.0.1") })
	s := Nuevo(pool, ses, lim, silencio, Config{}, srv.URL, h, rep).ConContratos(specs).
		ConFotos(fotoslote.Nuevo(pool, disco, t.TempDir(), silencio).ConBajador(bajador)).
		ConProductos(migracion.Nuevo(pool, silencio))
	conPanel := ses.Middleware(h)
	afuera = plataforma.Cadena(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if Es(r.URL.Path) {
			s.ServeHTTP(w, r)
			return
		}
		conPanel.ServeHTTP(w, r)
	}), silencio)
	e := &entorno{srv: srv, s: s, ses: ses, pool: pool, fotos: fotosSrv.URL}
	ctx := context.Background()
	q := func(sql string, args ...any) string {
		var id string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return id
	}
	cat := q(`insert into categories (slug, name, description) values ('placas', 'Placas', '') returning id`)
	fen := q(`insert into products (slug, name, category_id, description) values ('fenolico', 'Fenólico', $1, '') returning id`, cat)
	e.fen18 = q(`insert into product_variants (product_id, sku, label, sort_order) values ($1, 'FEN18', '18 mm', 0) returning id`, fen)
	e.general = q(`insert into price_lists (slug, name, is_default) values ('general', 'General', true) returning id`)
	e.pro = q(`insert into price_lists (slug, name) values ('profesional', 'Profesional') returning id`)
	if _, err := pool.Exec(ctx, `insert into price_list_items (price_list_id, variant_id, price) values ($1, $3, 84500), ($2, $3, 70000)`,
		e.general, e.pro, e.fen18); err != nil {
		t.Fatal(err)
	}
	for correo, rol := range map[string]sqlc.StaffRole{"admin@prueba.local": sqlc.StaffRoleAdmin, "vendedor@prueba.local": sqlc.StaffRoleVendedor,
		"contador@prueba.local": sqlc.StaffRoleContador, "deposito@prueba.local": sqlc.StaffRoleDeposito} {
		if _, err := ses.AltaDeStaff(ctx, correo, clave, "Persona "+string(rol), rol); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ses.AltaDeCliente(ctx, "cliente@prueba.local", clave, "Cliente"); err != nil {
		t.Fatal(err)
	}
	return e
}

var sinSeguir = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (e *entorno) pedir(t *testing.T, metodo, ruta, tipo, cuerpo string, cab ...string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest(metodo, e.srv.URL+ruta, strings.NewReader(cuerpo))
	if tipo != "" {
		req.Header.Set("Content-Type", tipo)
	}
	for i := 0; i+1 < len(cab); i += 2 {
		req.Header.Set(cab[i], cab[i+1])
	}
	r, err := sinSeguir.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r, string(b)
}

const vuelta = "https://claude.ai/api/mcp/auth_callback"

func (e *entorno) registrar(t *testing.T) string {
	t.Helper()
	r, b := e.pedir(t, "POST", "/oauth/register", "application/json",
		`{"client_name":"claudeai","redirect_uris":["`+vuelta+`"],"token_endpoint_auth_method":"none","grant_types":["authorization_code","refresh_token"]}`)
	if r.StatusCode != 201 {
		t.Fatalf("registro: %d %s", r.StatusCode, b)
	}
	var c struct {
		ClientID string `json:"client_id"`
	}
	_ = json.Unmarshal([]byte(b), &c)
	return c.ClientID
}

func desafio(v string) string {
	h := sha256.Sum256([]byte(v))
	return base64.RawURLEncoding.EncodeToString(h[:])
}

const verificador = "un-verificador-de-pkce-bastante-largo-para-la-prueba-0123456789"

// codigo hace el ingreso de /oauth/authorize y devuelve el código.
func (e *entorno) codigo(t *testing.T, cliente, correo string) string {
	t.Helper()
	f := url.Values{"client_id": {cliente}, "redirect_uri": {vuelta}, "response_type": {"code"}, "state": {"xyz"},
		"code_challenge": {desafio(verificador)}, "code_challenge_method": {"S256"}, "resource": {e.srv.URL + "/mcp"},
		"correo": {correo}, "clave": {clave}, "accion": {"permitir"}}
	r, b := e.pedir(t, "POST", "/oauth/authorize", "application/x-www-form-urlencoded", f.Encode(), "Origin", e.srv.URL)
	if r.StatusCode != http.StatusFound {
		t.Fatalf("authorize: %d %s", r.StatusCode, b)
	}
	u, _ := url.Parse(r.Header.Get("Location"))
	if !strings.HasPrefix(u.String(), vuelta) || u.Query().Get("state") != "xyz" || u.Query().Get("iss") != e.srv.URL {
		t.Fatalf("la vuelta: %s", u)
	}
	return u.Query().Get("code")
}

type tokens struct {
	Acceso  string `json:"access_token"`
	Renovar string `json:"refresh_token"`
	Error   string `json:"error"`
}

func (e *entorno) token(t *testing.T, f url.Values) (int, tokens) {
	t.Helper()
	r, b := e.pedir(t, "POST", "/oauth/token", "application/x-www-form-urlencoded", f.Encode())
	var tk tokens
	_ = json.Unmarshal([]byte(b), &tk)
	return r.StatusCode, tk
}

func (e *entorno) conectar(t *testing.T, correo string) tokens {
	t.Helper()
	cliente := e.registrar(t)
	c := e.codigo(t, cliente, correo)
	st, tk := e.token(t, url.Values{"grant_type": {"authorization_code"}, "code": {c}, "client_id": {cliente},
		"redirect_uri": {vuelta}, "code_verifier": {verificador}, "resource": {e.srv.URL + "/mcp"}})
	if st != 200 || tk.Acceso == "" || tk.Renovar == "" {
		t.Fatalf("token: %d %+v", st, tk)
	}
	return tk
}

// rpc llama al servidor MCP y devuelve el resultado (o el estado HTTP).
func (e *entorno) rpc(t *testing.T, acceso, metodo string, params any) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": metodo, "params": params})
	req, _ := http.NewRequest("POST", e.srv.URL+"/mcp", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Mcp-Protocol-Version", "2025-06-18")
	if acceso != "" {
		req.Header.Set("Authorization", "Bearer "+acceso)
	}
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	crudo, _ := io.ReadAll(r.Body)
	if r.StatusCode != 200 {
		return r.StatusCode, map[string]any{"cuerpo": string(crudo), "www": r.Header.Get("WWW-Authenticate")}
	}
	var out struct {
		Result map[string]any `json:"result"`
		Error  map[string]any `json:"error"`
	}
	if err := json.Unmarshal(crudo, &out); err != nil {
		t.Fatalf("respuesta: %s", crudo)
	}
	if out.Error != nil {
		return 200, map[string]any{"errorRPC": out.Error}
	}
	return 200, out.Result
}

func (e *entorno) usuario(t *testing.T, correo string) string {
	var id string
	if err := e.s.pool.QueryRow(context.Background(), `SELECT id FROM "user" WHERE email = $1`, correo).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func nombres(r map[string]any) map[string]bool {
	out := map[string]bool{}
	ts, _ := r["tools"].([]any)
	for _, x := range ts {
		m, _ := x.(map[string]any)
		out[m["name"].(string)] = true
	}
	return out
}

func (e *entorno) herramienta(t *testing.T, acceso, nombre string, args map[string]any) (string, bool) {
	t.Helper()
	st, r := e.rpc(t, acceso, "tools/call", map[string]any{"name": nombre, "arguments": args})
	if st != 200 || r["errorRPC"] != nil {
		t.Fatalf("%s: %d %v", nombre, st, r)
	}
	cs, _ := r["content"].([]any)
	var txt string
	if len(cs) > 0 {
		txt, _ = cs[0].(map[string]any)["text"].(string)
	}
	esError, _ := r["isError"].(bool)
	return txt, esError
}

func TestElFlujoDeOAuth(t *testing.T) {
	e := armar(t)

	// Los metadatos.
	_, b := e.pedir(t, "GET", "/.well-known/oauth-protected-resource", "", "")
	if !strings.Contains(b, `"resource":"`+e.srv.URL+`/mcp"`) || !strings.Contains(b, `"authorization_servers":["`+e.srv.URL+`"]`) {
		t.Fatalf("recurso: %s", b)
	}
	_, b = e.pedir(t, "GET", "/.well-known/oauth-authorization-server", "", "")
	for _, x := range []string{`"code_challenge_methods_supported":["S256"]`, `"registration_endpoint":"` + e.srv.URL + `/oauth/register"`, `"token_endpoint_auth_methods_supported":["none"]`} {
		if !strings.Contains(b, x) {
			t.Fatalf("servidor: falta %s en %s", x, b)
		}
	}

	// Sin token, 401 con el puntero a los metadatos.
	st, r := e.rpc(t, "", "tools/list", map[string]any{})
	if st != 401 || !strings.Contains(r["www"].(string), `resource_metadata="`+e.srv.URL+`/.well-known/oauth-protected-resource"`) {
		t.Fatalf("sin token: %d %v", st, r)
	}

	// Una vuelta que no es de Claude ni de la compu no se registra.
	rr, b := e.pedir(t, "POST", "/oauth/register", "application/json", `{"client_name":"x","redirect_uris":["https://malo.example/cb"]}`)
	if rr.StatusCode != 400 || !strings.Contains(b, "invalid_redirect_uri") {
		t.Fatalf("vuelta ajena: %d %s", rr.StatusCode, b)
	}
	cliente := e.registrar(t)

	// La pantalla de ingreso nombra la app y a dónde vuelve.
	q := url.Values{"client_id": {cliente}, "redirect_uri": {vuelta}, "response_type": {"code"}, "code_challenge": {desafio(verificador)}, "code_challenge_method": {"S256"}}
	rr, b = e.pedir(t, "GET", "/oauth/authorize?"+q.Encode(), "", "")
	if rr.StatusCode != 200 || !strings.Contains(b, "Conectar <span class=\"app\">Claude</span>") || !strings.Contains(b, "claude.ai") {
		t.Fatalf("pantalla: %d %s", rr.StatusCode, b)
	}
	// Sin PKCE, vuelve con el error.
	q.Del("code_challenge")
	rr, _ = e.pedir(t, "GET", "/oauth/authorize?"+q.Encode(), "", "")
	if loc := rr.Header.Get("Location"); !strings.Contains(loc, "error=invalid_request") {
		t.Fatalf("sin pkce: %s", loc)
	}

	// Un cliente del portal no entra.
	f := url.Values{"client_id": {cliente}, "redirect_uri": {vuelta}, "response_type": {"code"}, "code_challenge": {desafio(verificador)},
		"code_challenge_method": {"S256"}, "correo": {"cliente@prueba.local"}, "clave": {clave}}
	rr, b = e.pedir(t, "POST", "/oauth/authorize", "application/x-www-form-urlencoded", f.Encode())
	if rr.StatusCode != 200 || !strings.Contains(b, "para el personal") {
		t.Fatalf("cliente: %d %s", rr.StatusCode, b)
	}
	// La clave equivocada, tampoco.
	f.Set("correo", "admin@prueba.local")
	f.Set("clave", "otra")
	_, b = e.pedir(t, "POST", "/oauth/authorize", "application/x-www-form-urlencoded", f.Encode())
	if !strings.Contains(b, "no coinciden") {
		t.Fatalf("clave mala: %s", b)
	}

	// PKCE: un verificador que no corresponde no saca token, y el código
	// queda gastado.
	c := e.codigo(t, cliente, "admin@prueba.local")
	if st, tk := e.token(t, url.Values{"grant_type": {"authorization_code"}, "code": {c}, "client_id": {cliente}, "code_verifier": {strings.Repeat("x", 50)}}); st != 400 || tk.Error != "invalid_grant" {
		t.Fatalf("pkce malo: %d %+v", st, tk)
	}
	if st, _ := e.token(t, url.Values{"grant_type": {"authorization_code"}, "code": {c}, "client_id": {cliente}, "code_verifier": {verificador}}); st != 400 {
		t.Fatalf("código reusado: %d", st)
	}

	tk := e.conectar(t, "admin@prueba.local")
	st, r = e.rpc(t, tk.Acceso, "initialize", map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "prueba", "version": "1"}})
	if st != 200 || r["instructions"] == nil {
		t.Fatalf("initialize: %d %v", st, r)
	}
	st, r = e.rpc(t, tk.Acceso, "tools/list", map[string]any{})
	if st != 200 || !nombres(r)["buscar_pedidos"] || !nombres(r)["precios_vista_previa"] {
		t.Fatalf("tools/list del admin: %d %v", st, nombres(r))
	}

	// Renovar: el par nuevo anda, el acceso viejo no.
	st, nuevo := e.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {tk.Renovar}, "client_id": {cliente}})
	if st != 400 {
		// El de renovar es de otra app (la de conectar): se rechaza.
		t.Fatalf("renovar con otra app: %d", st)
	}
	st, nuevo = e.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {tk.Renovar}})
	if st != 200 || nuevo.Acceso == "" || nuevo.Renovar == tk.Renovar {
		t.Fatalf("renovar: %d %+v", st, nuevo)
	}
	if st, _ := e.rpc(t, tk.Acceso, "tools/list", map[string]any{}); st != 401 {
		t.Fatalf("el acceso viejo sigue andando: %d", st)
	}
	if st, _ := e.rpc(t, nuevo.Acceso, "tools/list", map[string]any{}); st != 200 {
		t.Fatalf("el acceso nuevo no anda: %d", st)
	}
	// El de renovar viejo no sirve más.
	if st, tk2 := e.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {tk.Renovar}}); st != 400 || tk2.Error != "invalid_grant" {
		t.Fatalf("renovar dos veces: %d %+v", st, tk2)
	}

	// Vencido: 401.
	ctx := context.Background()
	if _, err := e.s.pool.Exec(ctx, `UPDATE conector_tokens SET vence_at = now() - interval '1 minute' WHERE tipo = 'acceso'`); err != nil {
		t.Fatal(err)
	}
	if st, _ := e.rpc(t, nuevo.Acceso, "tools/list", map[string]any{}); st != 401 {
		t.Fatalf("vencido: %d", st)
	}

	// Revocar desde la app (RFC 7009): el de renovar ya no sirve.
	rr, _ = e.pedir(t, "POST", "/oauth/revoke", "application/x-www-form-urlencoded", url.Values{"token": {nuevo.Renovar}}.Encode())
	if rr.StatusCode != 200 {
		t.Fatalf("revocar: %d", rr.StatusCode)
	}
	if st, _ := e.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {nuevo.Renovar}}); st != 400 {
		t.Fatalf("renovar revocada: %d", st)
	}
	var revocadas int
	_ = e.s.pool.QueryRow(ctx, `SELECT count(*) FROM conector_conexiones WHERE revocada_at IS NOT NULL`).Scan(&revocadas)
	if revocadas == 0 {
		t.Fatal("la conexión no quedó revocada")
	}
	// Y la bitácora anotó la conexión.
	var n int
	_ = e.s.pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE entidad = 'conector'`).Scan(&n)
	if n == 0 {
		t.Fatal("la bitácora no anotó la conexión")
	}
}

func TestLasHerramientasConElPermisoDelPanel(t *testing.T) {
	e := armar(t)
	admin := e.conectar(t, "admin@prueba.local")
	vendedor := e.conectar(t, "vendedor@prueba.local")
	contador := e.conectar(t, "contador@prueba.local")

	// El vendedor ve los pedidos pero no los precios ni los reportes, y no
	// puede cargar una lista.
	_, r := e.rpc(t, vendedor.Acceso, "tools/list", map[string]any{})
	ns := nombres(r)
	if !ns["buscar_pedidos"] || ns["precios"] || ns["precios_vista_previa"] || ns["serie_de_ventas"] || ns["reporte_de_ventas"] {
		t.Fatalf("lo que ve el vendedor: %v", ns)
	}
	// Ni llamándola a mano: para su servidor no existe.
	_, r = e.rpc(t, vendedor.Acceso, "tools/call", map[string]any{"name": "precios_vista_previa", "arguments": map[string]any{"csv": "sku,precio lista\nFEN18,90000\n"}})
	if r["errorRPC"] == nil {
		t.Fatalf("el vendedor llamó a la carga de precios: %v", r)
	}
	// Y el handler del panel tampoco lo deja (la segunda línea): la misma
	// herramienta, llamada con su sesión.
	ses, _ := e.ses.SesionDelUsuario(context.Background(), e.usuario(t, "vendedor@prueba.local"))
	if _, err := preciosVistaPrevia(context.Background(), e.s, &Acceso{Sesion: ses}, map[string]any{"csv": "sku,precio lista\nFEN18,90000\n"}); err == nil {
		t.Fatal("el handler dejó al vendedor")
	}
	if txt, esError := e.herramienta(t, vendedor.Acceso, "buscar_pedidos", map[string]any{"vista": "historial"}); esError {
		t.Fatalf("el vendedor no ve los pedidos: %s", txt)
	}
	// El contador ve los reportes, no los pedidos ni cargar precios.
	_, r = e.rpc(t, contador.Acceso, "tools/list", map[string]any{})
	ns = nombres(r)
	if ns["buscar_pedidos"] || ns["precios_vista_previa"] || !ns["reporte_de_ventas"] || !ns["serie_de_ventas"] {
		t.Fatalf("lo que ve el contador: %v", ns)
	}
	if txt, esError := e.herramienta(t, contador.Acceso, "serie_de_ventas", map[string]any{"periodo": "mes", "paso": "dia"}); esError || !strings.Contains(txt, `"soloFacturadas":true`) {
		t.Fatalf("serie del contador: %s", txt)
	}
	// Los asientos del B: el contador no ve el parámetro y, si lo manda, se
	// le dice (la API le contestaba lo blanco y Claude lo daba por el B).
	for _, h := range r["tools"].([]any) {
		if h := h.(map[string]any); h["name"] == "asientos_del_mes" {
			if props := h["inputSchema"].(map[string]any)["properties"].(map[string]any); props["circuito"] != nil {
				t.Errorf("el contador ve el parámetro del B: %v", props)
			}
		}
	}
	if txt, esError := e.herramienta(t, contador.Acceso, "asientos_del_mes", map[string]any{"circuito": "negro"}); !esError || !strings.Contains(txt, "circuito B") {
		t.Errorf("asientos del B al contador: %v %s", esError, txt)
	}
	if txt, esError := e.herramienta(t, admin.Acceso, "asientos_del_mes", map[string]any{"circuito": "negro"}); esError {
		t.Errorf("asientos del B al admin: %s", txt)
	}
	// El admin, la serie y el reporte con datos (vacíos) en forma.
	if txt, esError := e.herramienta(t, admin.Acceso, "reporte_de_ventas", map[string]any{"corte": "sucursal", "periodo": "mes"}); esError || !strings.Contains(txt, `"totales"`) {
		t.Fatalf("reporte del admin: %s", txt)
	}
	if txt, esError := e.herramienta(t, admin.Acceso, "stock_valorizado", map[string]any{"por": "categoria"}); esError || !strings.Contains(txt, `"filas"`) {
		t.Fatalf("stock valorizado: %s", txt)
	}
}

func TestCargarUnaListaDePreciosEnDosPasos(t *testing.T) {
	e := armar(t)
	admin := e.conectar(t, "admin@prueba.local")
	precio := func(lista string) string {
		var p string
		_ = e.s.pool.QueryRow(context.Background(), `select price::text from price_list_items where variant_id = $1 and price_list_id = $2`, e.fen18, lista).Scan(&p)
		return p
	}
	txt, esError := e.herramienta(t, admin.Acceso, "precios_vista_previa", map[string]any{"filas": []any{
		map[string]any{"codigo": "FEN18", "precio_lista": 92950, "precio_profesional": 77000},
		map[string]any{"codigo": "NOEXISTE", "precio_lista": 100},
	}})
	if esError {
		t.Fatalf("vista previa: %s", txt)
	}
	var v struct {
		ID      string `json:"vistaPreviaId"`
		Cambios []struct {
			Codigo string `json:"codigo"`
			Lista  struct {
				Antes     float64 `json:"antes"`
				Despues   float64 `json:"despues"`
				Variacion float64 `json:"variacionPorcentaje"`
			} `json:"lista"`
		} `json:"cambios"`
		NoEncontrados []string `json:"noEncontrados"`
	}
	if err := json.Unmarshal([]byte(txt), &v); err != nil || v.ID == "" || len(v.Cambios) != 1 || v.Cambios[0].Lista.Antes != 84500 ||
		v.Cambios[0].Lista.Despues != 92950 || v.Cambios[0].Lista.Variacion != 10 || len(v.NoEncontrados) != 1 {
		t.Fatalf("vista previa: %v %s", err, txt)
	}
	// La vista previa no cambió nada.
	if p := precio(e.general); p != "84500.00" && p != "84500" {
		t.Fatalf("la vista previa cambió el precio: %s", p)
	}
	// Otra persona no puede confirmar la vista previa de esta conexión.
	otro := e.conectar(t, "admin@prueba.local")
	if txt, esError := e.herramienta(t, otro.Acceso, "precios_confirmar", map[string]any{"vistaPreviaId": v.ID}); !esError {
		t.Fatalf("confirmó otra conexión: %s", txt)
	}
	txt, esError = e.herramienta(t, admin.Acceso, "precios_confirmar", map[string]any{"vistaPreviaId": v.ID})
	if esError || !strings.Contains(txt, "Se aplicó 1") {
		t.Fatalf("confirmar: %s", txt)
	}
	if p := precio(e.general); !strings.HasPrefix(p, "92950") {
		t.Fatalf("el precio de lista quedó en %s", p)
	}
	if p := precio(e.pro); !strings.HasPrefix(p, "77000") {
		t.Fatalf("el profesional quedó en %s", p)
	}
	// Una vez sola.
	if txt, esError := e.herramienta(t, admin.Acceso, "precios_confirmar", map[string]any{"vistaPreviaId": v.ID}); !esError {
		t.Fatalf("confirmó dos veces: %s", txt)
	}
	var n int
	_ = e.s.pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_log WHERE entidad = 'conector' AND accion = 'importar'`).Scan(&n)
	if n != 1 {
		t.Fatalf("bitácora del conector: %d", n)
	}
}
