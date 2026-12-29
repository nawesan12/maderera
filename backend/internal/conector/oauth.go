package conector

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/limites"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// OAuth 2.1 como lo pide la especificación de MCP (2025-11-25) y lo usa
// claude.ai: https://modelcontextprotocol.io/specification/2025-11-25/basic/authorization
// y https://claude.com/docs/connectors/building/authentication.

// Las vueltas de Claude: la de claude.ai (web, escritorio, teléfono) y la
// de claude.com, por si cambia de dominio.
var vueltasDeClaude = []string{"https://claude.ai/api/mcp/auth_callback", "https://claude.com/api/mcp/auth_callback"}

// esLocal dice si la dirección es de la propia compu (RFC 8252): Claude Code
// abre un puerto que cambia en cada sesión.
func esLocal(u *url.URL) bool {
	h := u.Hostname()
	return u.Scheme == "http" && (h == "localhost" || h == "127.0.0.1" || h == "::1")
}

// vueltaPermitida es la lista blanca del registro: sin ella, cualquiera
// registraría una app que vuelve a su sitio y, con un link de phishing,
// se llevaría el código de alguien del personal.
func (s *Servicio) vueltaPermitida(v string) bool {
	u, err := url.Parse(v)
	if err != nil || u.Fragment != "" || u.User != nil {
		return false
	}
	return slices.Contains(vueltasDeClaude, v) || slices.Contains(s.cfg.Redirecciones, v) || esLocal(u)
}

// coincideVuelta compara la vuelta del pedido con las registradas: exacta,
// salvo el puerto de una local (RFC 8252, 7.3).
func coincideVuelta(registradas []string, pedida string) bool {
	if slices.Contains(registradas, pedida) {
		return true
	}
	p, err := url.Parse(pedida)
	if err != nil || !esLocal(p) {
		return false
	}
	for _, r := range registradas {
		u, err := url.Parse(r)
		if err == nil && esLocal(u) && u.Hostname() == p.Hostname() && u.Path == p.Path && u.RawQuery == p.RawQuery {
			return true
		}
	}
	return false
}

// recursoValido acepta el del servidor MCP (con o sin barra) y la raíz del
// sitio: un cliente puede mandar cualquiera de los dos (RFC 8707).
func (s *Servicio) recursoValido(r string) bool {
	r = strings.TrimSuffix(r, "/")
	if u, err := url.Parse(r); err == nil {
		u.Scheme, u.Host = strings.ToLower(u.Scheme), strings.ToLower(u.Host)
		r = u.String()
	}
	return r == s.Recurso() || r == s.base
}

func (s *Servicio) metadatosDelRecurso(w http.ResponseWriter, r *http.Request) {
	if cors(w, r, "GET") {
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	plataforma.EscribirJSON(w, http.StatusOK, map[string]any{
		"resource":                 s.Recurso(),
		"authorization_servers":    []string{s.base},
		"scopes_supported":         []string{Alcance},
		"bearer_methods_supported": []string{"header"},
		"resource_name":            "Maderera Juan B. Justo · ERP",
		"resource_documentation":   s.base + "/admin/ayuda",
	})
}

func (s *Servicio) metadatosDelServidor(w http.ResponseWriter, r *http.Request) {
	if cors(w, r, "GET") {
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	plataforma.EscribirJSON(w, http.StatusOK, map[string]any{
		"issuer":                                         s.base,
		"authorization_endpoint":                         s.base + "/oauth/authorize",
		"token_endpoint":                                 s.base + "/oauth/token",
		"registration_endpoint":                          s.base + "/oauth/register",
		"revocation_endpoint":                            s.base + "/oauth/revoke",
		"response_types_supported":                       []string{"code"},
		"response_modes_supported":                       []string{"query"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":               []string{"S256"},
		"token_endpoint_auth_methods_supported":          []string{"none"},
		"revocation_endpoint_auth_methods_supported":     []string{"none"},
		"scopes_supported":                               []string{Alcance, "offline_access"},
		"authorization_response_iss_parameter_supported": true,
		"service_documentation":                          s.base + "/admin/ayuda",
	})
}

// errorOAuth es la respuesta de error del registro, el token y la
// revocación (RFC 6749, 5.2).
func errorOAuth(w http.ResponseWriter, estado int, codigo, detalle string) {
	w.Header().Set("Cache-Control", "no-store")
	plataforma.EscribirJSON(w, estado, map[string]string{"error": codigo, "error_description": detalle})
}

func (s *Servicio) frenar(w http.ResponseWriter, r *http.Request, accion limites.Accion, sujeto string) bool {
	v := s.lim.Permitido(r.Context(), accion, sujeto)
	if v.Permitido {
		return false
	}
	w.Header().Set("Retry-After", itoa(v.EsperaSegundos))
	errorOAuth(w, http.StatusTooManyRequests, "slow_down", limites.AvisoDeEspera(v))
	return true
}

// registrar es el registro dinámico (RFC 7591): la app se presenta y recibe
// su client_id. Pública, sin secreto.
func (s *Servicio) registrar(w http.ResponseWriter, r *http.Request) {
	if cors(w, r, "POST") {
		return
	}
	if r.Method != http.MethodPost {
		errorOAuth(w, http.StatusMethodNotAllowed, "invalid_request", "Usá POST.")
		return
	}
	ip := plataforma.IPDelCliente(r)
	if s.frenar(w, r, limites.ConectorRegistro, "ip:"+ip) {
		return
	}
	var pedido struct {
		RedirectURIs            []string `json:"redirect_uris"`
		ClientName              string   `json:"client_name"`
		TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
		GrantTypes              []string `json:"grant_types"`
		ResponseTypes           []string `json:"response_types"`
		Scope                   string   `json:"scope"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&pedido); err != nil {
		errorOAuth(w, http.StatusBadRequest, "invalid_client_metadata", "El cuerpo tiene que ser JSON.")
		return
	}
	if len(pedido.RedirectURIs) == 0 || len(pedido.RedirectURIs) > 10 {
		errorOAuth(w, http.StatusBadRequest, "invalid_redirect_uri", "Falta redirect_uris.")
		return
	}
	for _, v := range pedido.RedirectURIs {
		if !s.vueltaPermitida(v) {
			errorOAuth(w, http.StatusBadRequest, "invalid_redirect_uri",
				"Esta dirección de vuelta no está permitida: "+v+". Solo Claude (claude.ai) o una app en la propia compu.")
			return
		}
	}
	if m := pedido.TokenEndpointAuthMethod; m != "" && m != "none" {
		errorOAuth(w, http.StatusBadRequest, "invalid_client_metadata", "Solo apps públicas (token_endpoint_auth_method=none), con PKCE.")
		return
	}
	nombre := strings.TrimSpace(pedido.ClientName)
	if nombre == "" {
		nombre = "App sin nombre"
	}
	if utf8.RuneCountInString(nombre) > 80 {
		nombre = recortar(nombre, 80)
	}
	// Cada registro barre lo que quedó de antes (las apps que nunca se
	// conectaron, como la «Prueba de humo» del 29/12): sin esperar al worker.
	if _, err := Limpiar(r.Context(), s.pool); err != nil {
		s.log.Warn("conector: limpiar al registrar", "error", err)
	}
	c, err := s.crearCliente(r.Context(), nombre, pedido.RedirectURIs, ip)
	if err != nil {
		s.log.Error("conector: registrar la app", "error", err)
		errorOAuth(w, http.StatusInternalServerError, "server_error", "No se pudo registrar.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	plataforma.EscribirJSON(w, http.StatusCreated, map[string]any{
		"client_id":                  c.ID,
		"client_id_issued_at":        s.ahora().Unix(),
		"client_name":                c.Nombre,
		"redirect_uris":              c.Redirecciones,
		"token_endpoint_auth_method": "none",
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"scope":                      Alcance,
	})
}

// pedidoDeAutorizacion son los parámetros de /oauth/authorize.
type pedidoDeAutorizacion struct {
	ClienteID, Vuelta, Estado, Desafio, Metodo, Recurso, Alcance, Tipo string
}

func leerPedido(v url.Values) pedidoDeAutorizacion {
	return pedidoDeAutorizacion{
		ClienteID: v.Get("client_id"), Vuelta: v.Get("redirect_uri"), Estado: v.Get("state"),
		Desafio: v.Get("code_challenge"), Metodo: v.Get("code_challenge_method"), Recurso: v.Get("resource"),
		Alcance: v.Get("scope"), Tipo: v.Get("response_type"),
	}
}

// volver manda a la app con el resultado (código o error) en la dirección
// de vuelta, con `iss` (RFC 9207).
func (s *Servicio) volver(w http.ResponseWriter, r *http.Request, p pedidoDeAutorizacion, valores url.Values) {
	u, _ := url.Parse(p.Vuelta)
	q := u.Query()
	for k, vs := range valores {
		for _, v := range vs {
			q.Add(k, v)
		}
	}
	if p.Estado != "" {
		q.Set("state", p.Estado)
	}
	q.Set("iss", s.base)
	u.RawQuery = q.Encode()
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, u.String(), http.StatusFound)
}

// autorizar es /oauth/authorize: GET muestra el ingreso y el permiso, POST
// verifica la clave del panel y vuelve a la app con el código.
func (s *Servicio) autorizar(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "Usá GET o POST.", http.StatusMethodNotAllowed)
		return
	}
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		if err := r.ParseForm(); err != nil {
			s.paginaDeError(w, "El pedido no se pudo leer.")
			return
		}
	}
	valores := r.URL.Query()
	if r.Method == http.MethodPost {
		valores = r.PostForm
	}
	p := leerPedido(valores)
	ctx := r.Context()
	c, err := s.cliente(ctx, p.ClienteID)
	if err != nil {
		s.log.Error("conector: leer la app", "error", err)
		s.paginaDeError(w, "No pudimos verificar la app. Probá de nuevo en un momento.")
		return
	}
	// Sin una app conocida y una vuelta registrada no se redirige a ningún
	// lado: el error se muestra acá (OAuth 2.1, 4.1.2.1).
	if c == nil {
		s.paginaDeError(w, "Esta app no está registrada. Volvé a agregar el conector desde Claude.")
		return
	}
	if p.Vuelta == "" && len(c.Redirecciones) == 1 {
		p.Vuelta = c.Redirecciones[0]
	}
	if !coincideVuelta(c.Redirecciones, p.Vuelta) {
		s.paginaDeError(w, "La dirección de vuelta no coincide con la que registró la app.")
		return
	}
	switch {
	case p.Tipo != "code":
		s.volver(w, r, p, url.Values{"error": {"unsupported_response_type"}})
		return
	case p.Desafio == "" || p.Metodo != "S256":
		s.volver(w, r, p, url.Values{"error": {"invalid_request"}, "error_description": {"Falta PKCE con S256."}})
		return
	case p.Recurso != "" && !s.recursoValido(p.Recurso):
		s.volver(w, r, p, url.Values{"error": {"invalid_target"}, "error_description": {"Ese recurso no es de este servidor."}})
		return
	}
	if r.Method == http.MethodGet {
		s.paginaDeIngreso(w, p, c, "", "")
		return
	}
	if valores.Get("accion") == "cancelar" {
		s.volver(w, r, p, url.Values{"error": {"access_denied"}, "error_description": {"La persona no dio el permiso."}})
		return
	}
	correo := strings.ToLower(strings.TrimSpace(valores.Get("correo")))
	clave := valores.Get("clave")
	if correo == "" || clave == "" {
		s.paginaDeIngreso(w, p, c, correo, "Escribí tu correo y tu contraseña del panel.")
		return
	}
	// Los mismos frenos que el ingreso al panel (auth.API.Entrar), con las
	// mismas claves: probar claves acá cuenta igual que en /ingresar.
	ip := plataforma.IPDelCliente(r)
	porIP := s.lim.Permitido(ctx, limites.Ingresar, "ip:"+ip)
	porCorreo := s.lim.Permitido(ctx, limites.Ingresar, "correo:"+correo)
	porHora := s.lim.Permitido(ctx, limites.IngresarHora, "correo:"+correo)
	for _, v := range []limites.Veredicto{porCorreo, porHora, porIP} {
		if !v.Permitido {
			s.paginaDeIngreso(w, p, c, correo, limites.AvisoDeEspera(v))
			return
		}
	}
	ses, err := s.sesiones.Credenciales(ctx, correo, clave)
	if errors.Is(err, auth.ErrCredenciales) {
		s.paginaDeIngreso(w, p, c, correo, "El correo o la contraseña no coinciden.")
		return
	}
	if err != nil {
		s.log.Error("conector: verificar la clave", "error", err)
		s.paginaDeIngreso(w, p, c, correo, "No pudimos verificar la clave. Probá de nuevo en un momento.")
		return
	}
	s.lim.Soltar(ctx, limites.Ingresar, "correo:"+correo)
	s.lim.Soltar(ctx, limites.IngresarHora, "correo:"+correo)
	s.lim.Devolver(ctx, limites.Ingresar, "ip:"+ip)
	// Solo el personal: los clientes del portal y los profesionales no
	// tienen panel, y el conector es el panel.
	if ses == nil || !ses.EsStaff() {
		s.paginaDeIngreso(w, p, c, correo, "Esta conexión es para el personal de la maderera. Tu cuenta no entra al panel.")
		return
	}
	recurso := p.Recurso
	if recurso == "" {
		recurso = s.Recurso()
	}
	codigo, err := s.crearCodigo(ctx, pedidoDeCodigo{ClienteID: c.ID, UserID: ses.UserID, Redireccion: p.Vuelta,
		Desafio: p.Desafio, Recurso: strings.TrimSuffix(recurso, "/"), Alcance: Alcance})
	if err != nil {
		s.log.Error("conector: crear el código", "error", err)
		s.paginaDeIngreso(w, p, c, correo, "No pudimos terminar. Probá de nuevo en un momento.")
		return
	}
	s.volver(w, r, p, url.Values{"code": {codigo}})
}

// pkce compara el verificador con el desafío S256 (RFC 7636, 4.6).
func pkce(verificador, desafio string) bool {
	if l := len(verificador); l < 43 || l > 128 {
		return false
	}
	h := sha256.Sum256([]byte(verificador))
	calculado := base64.RawURLEncoding.EncodeToString(h[:])
	return subtle.ConstantTimeCompare([]byte(calculado), []byte(desafio)) == 1
}

// token es /oauth/token: el código por el par de tokens, o la renovación.
func (s *Servicio) token(w http.ResponseWriter, r *http.Request) {
	if cors(w, r, "POST") {
		return
	}
	if r.Method != http.MethodPost {
		errorOAuth(w, http.StatusMethodNotAllowed, "invalid_request", "Usá POST.")
		return
	}
	ip := plataforma.IPDelCliente(r)
	if s.frenar(w, r, limites.ConectorToken, "ip:"+ip) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		errorOAuth(w, http.StatusBadRequest, "invalid_request", "El cuerpo tiene que ser application/x-www-form-urlencoded.")
		return
	}
	f := r.PostForm
	ctx := r.Context()
	switch f.Get("grant_type") {
	case "authorization_code":
		codigo := f.Get("code")
		p, err := s.usarCodigo(ctx, codigo)
		if errors.Is(err, errCodigoInvalido) || errors.Is(err, errCodigoUsado) {
			errorOAuth(w, http.StatusBadRequest, "invalid_grant", "El código venció o ya se usó.")
			return
		}
		if err != nil {
			s.log.Error("conector: usar el código", "error", err)
			errorOAuth(w, http.StatusInternalServerError, "server_error", "No se pudo.")
			return
		}
		if cid := f.Get("client_id"); cid != "" && cid != p.ClienteID {
			errorOAuth(w, http.StatusBadRequest, "invalid_grant", "El código es de otra app.")
			return
		}
		if f.Get("redirect_uri") != "" && f.Get("redirect_uri") != p.Redireccion {
			errorOAuth(w, http.StatusBadRequest, "invalid_grant", "La dirección de vuelta no coincide.")
			return
		}
		if !pkce(f.Get("code_verifier"), p.Desafio) {
			errorOAuth(w, http.StatusBadRequest, "invalid_grant", "El code_verifier no corresponde al desafío.")
			return
		}
		if rec := f.Get("resource"); rec != "" && strings.TrimSuffix(rec, "/") != p.Recurso && !s.recursoValido(rec) {
			errorOAuth(w, http.StatusBadRequest, "invalid_target", "Ese recurso no es de este servidor.")
			return
		}
		c, err := s.cliente(ctx, p.ClienteID)
		if err != nil || c == nil {
			errorOAuth(w, http.StatusBadRequest, "invalid_client", "La app ya no está registrada.")
			return
		}
		t, err := s.abrirConexion(ctx, codigo, p, c.Nombre, ip, r.UserAgent())
		if err != nil {
			s.log.Error("conector: abrir la conexión", "error", err)
			errorOAuth(w, http.StatusInternalServerError, "server_error", "No se pudo.")
			return
		}
		if ses, err := s.sesiones.SesionDelUsuario(ctx, p.UserID); err == nil && ses != nil {
			bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaCrear, "conector", t.ConexionID,
				"Conectó «"+c.Nombre+"» al ERP con su usuario (conector de Claude)", map[string]any{"ip": ip})
		}
		s.log.Info("conector: conexión nueva", "conexion", t.ConexionID, "usuario", p.UserID, "app", c.Nombre)
		entregar(w, t)
	case "refresh_token":
		t, _, err := s.renovar(ctx, f.Get("refresh_token"), f.Get("client_id"))
		if errors.Is(err, errRenovarInvalido) {
			errorOAuth(w, http.StatusBadRequest, "invalid_grant", "La conexión venció o se cerró. Volvé a conectar.")
			return
		}
		if err != nil {
			s.log.Error("conector: renovar", "error", err)
			errorOAuth(w, http.StatusInternalServerError, "server_error", "No se pudo.")
			return
		}
		entregar(w, t)
	default:
		errorOAuth(w, http.StatusBadRequest, "unsupported_grant_type", "Solo authorization_code y refresh_token.")
	}
}

func entregar(w http.ResponseWriter, t Tokens) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	plataforma.EscribirJSON(w, http.StatusOK, map[string]any{
		"access_token":  t.Acceso,
		"token_type":    "Bearer",
		"expires_in":    int(VenceAcceso / time.Second),
		"refresh_token": t.Renovar,
		"scope":         Alcance,
	})
}

// revocar es RFC 7009: contesta 200 siempre, exista o no el token.
func (s *Servicio) revocar(w http.ResponseWriter, r *http.Request) {
	if cors(w, r, "POST") {
		return
	}
	if r.Method != http.MethodPost {
		errorOAuth(w, http.StatusMethodNotAllowed, "invalid_request", "Usá POST.")
		return
	}
	if s.frenar(w, r, limites.ConectorToken, "ip:"+plataforma.IPDelCliente(r)) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		errorOAuth(w, http.StatusBadRequest, "invalid_request", "El cuerpo tiene que ser application/x-www-form-urlencoded.")
		return
	}
	if t := r.PostForm.Get("token"); t != "" {
		if err := s.revocarPorToken(r.Context(), t); err != nil {
			s.log.Error("conector: revocar", "error", err)
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
}

func itoa(n int64) string {
	if n <= 0 {
		return "1"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
