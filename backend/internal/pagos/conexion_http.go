package pagos

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/sqlc"
)

// Conectar la cuenta de Mercado Pago (conexion.go). Son rutas del navegador
// y no de la API tipada: «Conectar» es un enlace que termina en la pantalla
// de Mercado Pago, y la vuelta la llama Mercado Pago con un redirect. Las
// tres son solo del rol admin: quien conecta decide a qué cuenta va la plata.

const (
	cookieOAuth   = "mp_oauth"
	rutaOAuth     = "/api/v1/admin/mercadopago"
	plazoDelOAuth = 10 * time.Minute
)

// estadoOAuth viaja sellado en la cookie entre «Conectar» y la vuelta: el
// state contra el que se compara (CSRF), el verificador PKCE y quién empezó.
type estadoOAuth struct {
	Estado      string `json:"s"`
	Verificador string `json:"v"`
	Usuario     string `json:"u"`
	Vence       int64  `json:"e"`
}

func (a *API) rutasDeConexion(m *http.ServeMux) {
	m.HandleFunc("GET "+rutaOAuth+"/conectar", a.conectarMP)
	m.HandleFunc("GET "+rutaOAuth+"/vuelta", a.vueltaMP)
	m.HandleFunc("POST "+rutaOAuth+"/desconectar", a.desconectarMP)
}

// alPanel vuelve a /admin/pagos con el resultado para el aviso de la
// pantalla.
func alPanel(w http.ResponseWriter, r *http.Request, resultado string) {
	http.Redirect(w, r, "/admin/pagos?mp="+resultado, http.StatusSeeOther)
}

func (a *API) soloAdmin(r *http.Request) *auth.Sesion {
	ses, err := auth.Exigir(r.Context(), sqlc.StaffRoleAdmin)
	if err != nil {
		return nil
	}
	return ses
}

func (a *API) conectarMP(w http.ResponseWriter, r *http.Request) {
	ses := a.soloAdmin(r)
	if ses == nil {
		alPanel(w, r, "sin-permiso")
		return
	}
	cfg := a.s.cfg
	if !cfg.OAuthConfigurado() {
		alPanel(w, r, "sin-configurar")
		return
	}
	e := estadoOAuth{Estado: azar(24), Verificador: azar(48), Usuario: ses.UserID, Vence: a.ahora().Add(plazoDelOAuth).Unix()}
	sellado, err := a.sellarEstado(e)
	if err != nil {
		a.s.log.Error("no se pudo empezar el OAuth de Mercado Pago", "error", err)
		alPanel(w, r, "error")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: cookieOAuth, Value: sellado, Path: rutaOAuth, MaxAge: int(plazoDelOAuth.Seconds()),
		HttpOnly: true, Secure: strings.HasPrefix(cfg.URLBase(), "https://"),
		// Lax y no Strict: la vuelta es una navegación que viene de
		// mercadopago.com.ar, y con Strict la cookie no llegaría.
		SameSite: http.SameSiteLaxMode,
	})
	q := url.Values{
		"client_id":             {cfg.ClienteID},
		"response_type":         {"code"},
		"platform_id":           {"mp"},
		"state":                 {e.Estado},
		"redirect_uri":          {cfg.URLVuelta()},
		"code_challenge":        {desafioPKCE(e.Verificador)},
		"code_challenge_method": {"S256"},
	}
	http.Redirect(w, r, strings.TrimSuffix(cfg.AuthURL, "/")+"/authorization?"+q.Encode(), http.StatusSeeOther)
}

func (a *API) vueltaMP(w http.ResponseWriter, r *http.Request) {
	// La cookie se borra pase lo que pase: un state sirve una sola vez.
	http.SetCookie(w, &http.Cookie{Name: cookieOAuth, Value: "", Path: rutaOAuth, MaxAge: -1, HttpOnly: true,
		Secure: strings.HasPrefix(a.s.cfg.URLBase(), "https://"), SameSite: http.SameSiteLaxMode})
	ses := a.soloAdmin(r)
	if ses == nil {
		alPanel(w, r, "sin-permiso")
		return
	}
	cfg := a.s.cfg
	if !cfg.OAuthConfigurado() {
		alPanel(w, r, "sin-configurar")
		return
	}
	q := r.URL.Query()
	if q.Get("error") != "" {
		// Tocó «Cancelar» en Mercado Pago.
		alPanel(w, r, "cancelado")
		return
	}
	ck, err := r.Cookie(cookieOAuth)
	if err != nil {
		alPanel(w, r, "vencido")
		return
	}
	e, ok := a.abrirEstado(ck.Value)
	if !ok || e.Estado == "" || q.Get("state") != e.Estado || e.Usuario != ses.UserID || a.ahora().Unix() > e.Vence {
		a.s.log.Warn("vuelta de Mercado Pago con un state que no coincide", "usuario", ses.UserID)
		alPanel(w, r, "vencido")
		return
	}
	codigo := q.Get("code")
	if codigo == "" || len(codigo) > 512 {
		alPanel(w, r, "error")
		return
	}
	cli := a.s.clienteHTTP()
	t, err := pedirToken(r.Context(), cli, cfg, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {codigo},
		"redirect_uri":  {cfg.URLVuelta()},
		"code_verifier": {e.Verificador},
	})
	if err != nil {
		a.s.log.Error("no se pudo cambiar el código de Mercado Pago por el token", "error", err)
		alPanel(w, r, "error")
		return
	}
	if t.RefreshToken == "" {
		// Sin refresh token el cobro se cortaría a los 180 días sin aviso:
		// la aplicación tiene que tener el permiso «offline_access».
		a.s.log.Error("Mercado Pago no devolvió refresh token: falta offline_access en la aplicación")
		alPanel(w, r, "sin-renovacion")
		return
	}
	cuenta := nombreDeLaCuenta(r.Context(), cli, cfg, t.AccessToken)
	if err := cfg.Conexion().guardarAlta(r.Context(), t, cuenta, ses.UserID); err != nil {
		a.s.log.Error("no se pudo guardar la cuenta de Mercado Pago", "error", err)
		alPanel(w, r, "error")
		return
	}
	nombre := cuenta
	if nombre == "" {
		nombre = textoDeID(t.UserID)
	}
	bitacora.Anotar(r.Context(), sqlc.New(a.s.pool), a.s.log, ses, sqlc.AccionAuditoriaEditar, "configuracion", "",
		"Conectó la cuenta de Mercado Pago "+nombre, map[string]any{"mpUserId": textoDeID(t.UserID)})
	alPanel(w, r, "conectado")
}

func (a *API) desconectarMP(w http.ResponseWriter, r *http.Request) {
	ses := a.soloAdmin(r)
	if ses == nil {
		alPanel(w, r, "sin-permiso")
		return
	}
	// Un formulario de otro sitio no trae la cookie de sesión (Lax), pero
	// por las dudas: solo desde el mismo origen.
	if o := r.Header.Get("Origin"); o != "" && o != "null" && strings.TrimSuffix(o, "/") != a.s.cfg.URLBase() {
		alPanel(w, r, "sin-permiso")
		return
	}
	cx := a.s.cfg.Conexion()
	if cx == nil {
		alPanel(w, r, "sin-configurar")
		return
	}
	borro, err := cx.Desconectar(r.Context())
	if err != nil {
		a.s.log.Error("no se pudo desconectar Mercado Pago", "error", err)
		alPanel(w, r, "error")
		return
	}
	if borro {
		bitacora.Anotar(r.Context(), sqlc.New(a.s.pool), a.s.log, ses, sqlc.AccionAuditoriaEliminar, "configuracion", "",
			"Desconectó la cuenta de Mercado Pago", nil)
	}
	alPanel(w, r, "desconectado")
}

func (a *API) sellarEstado(e estadoOAuth) (string, error) {
	j, err := json.Marshal(e)
	if err != nil {
		return "", err
	}
	return a.s.cfg.Conexion().cifrar(cookieOAuth, string(j))
}

func (a *API) abrirEstado(v string) (estadoOAuth, bool) {
	var e estadoOAuth
	if len(v) > 2048 {
		return e, false
	}
	if _, err := base64.RawURLEncoding.DecodeString(v); err != nil {
		return e, false
	}
	plano, err := a.s.cfg.Conexion().descifrar(cookieOAuth, v)
	if err != nil || json.Unmarshal([]byte(plano), &e) != nil {
		return e, false
	}
	return e, true
}
