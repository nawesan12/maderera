package pagos

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"mjbj/internal/sqlc"
)

// oauthMP simula /oauth/token y /users/me: comprueba el PKCE contra el
// desafío que vio la pantalla de autorización y que el refresh token se
// gaste una sola vez.
type oauthMP struct {
	mu       sync.Mutex
	desafio  string
	codigo   string
	refresh  string
	usados   map[string]bool
	cuerpos  []map[string]string
	refresco int
}

func (o *oauthMP) atender(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		o.mu.Lock()
		defer o.mu.Unlock()
		if r.URL.Path == "/users/me" {
			if r.Header.Get("Authorization") != "Bearer "+tokenMP {
				w.WriteHeader(401)
				return
			}
			_, _ = w.Write([]byte(`{"id":202809963,"nickname":"MADERERAJBJ","email":"cobros@mjbj.test","first_name":"Maderera","last_name":"JBJ"}`))
			return
		}
		var c map[string]string
		_ = json.NewDecoder(r.Body).Decode(&c)
		o.cuerpos = append(o.cuerpos, c)
		if c["client_id"] != "1370039936975514" || c["client_secret"] != "secreto-app" {
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"error":"invalid_client","message":"invalid client"}`))
			return
		}
		mal := func() {
			w.WriteHeader(400)
			_, _ = w.Write([]byte(`{"error":"invalid_grant","message":"invalid grant"}`))
		}
		switch c["grant_type"] {
		case "authorization_code":
			if c["code"] != o.codigo || o.usados[c["code"]] || desafioPKCE(c["code_verifier"]) != o.desafio ||
				c["redirect_uri"] != "http://mjbj.test/api/v1/admin/mercadopago/vuelta" {
				mal()
				return
			}
			o.usados[c["code"]] = true
			o.refresh = "TG-R1"
		case "refresh_token":
			if c["refresh_token"] != o.refresh || o.usados[c["refresh_token"]] {
				mal()
				return
			}
			o.usados[c["refresh_token"]] = true
			o.refresco++
			o.refresh = "TG-R2"
		default:
			mal()
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": tokenMP, "token_type": "Bearer", "expires_in": 15552000, "scope": "offline_access read write",
			"user_id": 202809963, "refresh_token": o.refresh, "public_key": "TEST-pk", "live_mode": false,
		})
	}
}

func TestConectarMercadoPagoPorOAuth(t *testing.T) {
	o := &oauthMP{codigo: "TG-codigo-1", usados: map[string]bool{}}
	clave := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	e := armarConBase(t, func(c *Config, pool *pgxpool.Pool, mp *simuladorMP) {
		mp.oauth = o.atender(t)
		c.Sitio = "http://mjbj.test"
		c.ClienteID, c.ClienteSecreto = "1370039936975514", "secreto-app"
		c.AuthURL = "https://auth.mercadopago.com.ar"
		cx, err := NuevaConexion(pool, clave)
		if err != nil {
			t.Fatal(err)
		}
		*c = c.ConConexion(cx)
	})
	ctx := context.Background()
	if e.s.cfg.Elegir() != nil || e.s.cfg.EstadoMercadoPago() != MercadoPagoApagado {
		t.Fatal("sin cuenta conectada no tiene que haber checkout")
	}

	entrar := func(correo string, rol sqlc.StaffRole) *http.Client {
		if _, err := e.ses.AltaDeStaff(ctx, correo, "una clave larga", "Persona", rol); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		if _, err := e.ses.Entrar(ctx, w, correo, "una clave larga", "", "", true); err != nil {
			t.Fatal(err)
		}
		jar, _ := cookiejar.New(nil)
		u, _ := url.Parse(e.srv.URL)
		jar.SetCookies(u, w.Result().Cookies())
		return &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	adm := entrar("admin@prueba.test", sqlc.StaffRoleAdmin)
	ven := entrar("ventas@prueba.test", sqlc.StaffRoleVendedor)
	base := e.srv.URL + "/api/v1/admin/mercadopago"

	ir := func(c *http.Client, metodo, u string) string {
		t.Helper()
		req, _ := http.NewRequest(metodo, u, nil)
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusSeeOther {
			t.Fatalf("%s %s: %d", metodo, u, res.StatusCode)
		}
		return res.Header.Get("Location")
	}
	// conectar devuelve el state y el desafío que ve Mercado Pago.
	conectar := func() url.Values {
		t.Helper()
		l := ir(adm, "GET", base+"/conectar")
		u, err := url.Parse(l)
		if err != nil || u.Host != "auth.mercadopago.com.ar" || u.Path != "/authorization" {
			t.Fatalf("conectar fue a %s", l)
		}
		q := u.Query()
		if q.Get("client_id") != "1370039936975514" || q.Get("code_challenge_method") != "S256" ||
			q.Get("redirect_uri") != "http://mjbj.test/api/v1/admin/mercadopago/vuelta" || q.Get("state") == "" {
			t.Fatalf("parámetros: %v", q)
		}
		o.mu.Lock()
		o.desafio = q.Get("code_challenge")
		o.mu.Unlock()
		return q
	}

	if l := ir(ven, "GET", base+"/conectar"); l != "/admin/pagos?mp=sin-permiso" {
		t.Fatalf("ventas: %s", l)
	}
	// Sin la cookie del inicio, la vuelta no sirve (un enlace armado por otro).
	if l := ir(ven, "GET", base+"/vuelta?code=TG-codigo-1&state=x"); l != "/admin/pagos?mp=sin-permiso" {
		t.Fatalf("ventas en la vuelta: %s", l)
	}
	q := conectar()
	if l := ir(adm, "GET", base+"/vuelta?code=TG-codigo-1&state=otro"); l != "/admin/pagos?mp=vencido" {
		t.Fatalf("state ajeno: %s", l)
	}
	// La cookie se gastó: el state bueno ya no sirve.
	if l := ir(adm, "GET", base+"/vuelta?code=TG-codigo-1&state="+q.Get("state")); l != "/admin/pagos?mp=vencido" {
		t.Fatalf("state reusado: %s", l)
	}
	q = conectar()
	if l := ir(adm, "GET", base+"/vuelta?error=access_denied&state="+q.Get("state")); l != "/admin/pagos?mp=cancelado" {
		t.Fatalf("cancelar: %s", l)
	}
	q = conectar()
	if l := ir(adm, "GET", base+"/vuelta?code=TG-codigo-1&state="+url.QueryEscape(q.Get("state"))); l != "/admin/pagos?mp=conectado" {
		t.Fatalf("conectar: %s", l)
	}

	// En la base, nada en claro.
	var acceso, refresco, cuenta string
	if err := e.pool.QueryRow(ctx, `SELECT access_token_cifrado, refresh_token_cifrado, cuenta FROM mercadopago_conexion`).Scan(&acceso, &refresco, &cuenta); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(acceso, tokenMP) || strings.Contains(refresco, "TG-R1") || cuenta != "MADERERAJBJ · cobros@mjbj.test" {
		t.Fatalf("guardado: %q %q %q", acceso, refresco, cuenta)
	}
	if n := e.numero(t, `SELECT count(*) FROM audit_log WHERE descripcion LIKE 'Conectó la cuenta de Mercado Pago%'`); n != 1 {
		t.Fatalf("bitácora: %v", n)
	}

	// Cobra con la cuenta conectada.
	p := e.s.cfg.Elegir()
	if p == nil || !p.Real() || e.s.cfg.EstadoMercadoPago() != MercadoPagoEncendido {
		t.Fatal("con la cuenta conectada el checkout tiene que abrir")
	}
	e.mp.pago("1001", "approved", "accredited", 100, "x")
	if r, err := p.ConsultarPago(ctx, "1001"); err != nil || r == nil {
		t.Fatalf("consultar con el token conectado: %v", err)
	}
	c, b := pedir(t, adm, "GET", e.srv.URL+"/api/v1/admin/pagos?periodo=mes", nil)
	if c != 200 || !strings.Contains(b, `"origen":"oauth"`) || !strings.Contains(b, `"dePrueba":true`) || strings.Contains(b, tokenMP) {
		t.Fatalf("panel: %d %s", c, b)
	}

	// Renovar: lejos del vencimiento no hace nada; cerca, gasta el refresh
	// token una vez y guarda el nuevo.
	cx := e.s.cfg.Conexion()
	if r, err := cx.Renovar(ctx, e.s.cfg, http.DefaultClient); err != nil || r["renovado"] != false {
		t.Fatalf("renovar temprano: %v %v", r, err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE mercadopago_conexion SET vence_at = now() + interval '10 days'`); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := cx.Renovar(ctx, e.s.cfg, http.DefaultClient); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if o.refresco != 1 {
		t.Fatalf("cinco renovaciones a la vez gastaron %d refresh tokens", o.refresco)
	}
	cx.olvidar()
	cu := cx.Vigente(ctx)
	if cu == nil || cu.RefreshToken != "TG-R2" || cu.Vence.Before(time.Now().Add(170*24*time.Hour)) || cu.RenovadoAt == nil {
		t.Fatalf("después de renovar: %+v", cu)
	}

	// El token vencido apaga el checkout sin esperar a nadie.
	if _, err := e.pool.Exec(ctx, `UPDATE mercadopago_conexion SET vence_at = now() - interval '1 minute'`); err != nil {
		t.Fatal(err)
	}
	cx.olvidar()
	if e.s.cfg.Elegir() != nil {
		t.Fatal("con el token vencido no tiene que haber checkout")
	}

	if l := ir(ven, "POST", base+"/desconectar"); l != "/admin/pagos?mp=sin-permiso" {
		t.Fatalf("ventas desconecta: %s", l)
	}
	if l := ir(adm, "POST", base+"/desconectar"); l != "/admin/pagos?mp=desconectado" {
		t.Fatalf("desconectar: %s", l)
	}
	if n := e.numero(t, `SELECT count(*) FROM mercadopago_conexion`); n != 0 {
		t.Fatal("la cuenta sigue guardada")
	}
}

// Otra clave no abre lo que cifró la primera, ni un campo se puede pasar
// por otro.
func TestCifradoDeLosTokens(t *testing.T) {
	a, _ := NuevaConexion(nil, base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef")))
	b, _ := NuevaConexion(nil, base64.StdEncoding.EncodeToString([]byte("fedcba9876543210fedcba9876543210")))
	s, err := a.cifrar("access_token", "APP_USR-x")
	if err != nil {
		t.Fatal(err)
	}
	if v, err := a.descifrar("access_token", s); err != nil || v != "APP_USR-x" {
		t.Fatalf("%q %v", v, err)
	}
	if _, err := a.descifrar("refresh_token", s); err == nil {
		t.Fatal("el access token cifrado pasó como refresh token")
	}
	if _, err := b.descifrar("access_token", s); err == nil {
		t.Fatal("otra clave lo abrió")
	}
	if _, err := NuevaConexion(nil, "corta"); err == nil {
		t.Fatal("una clave que no es de 32 bytes tiene que fallar")
	}
	if c, _ := NuevaConexion(nil, ""); c != nil {
		t.Fatal("sin clave no hay conexión")
	}
}
