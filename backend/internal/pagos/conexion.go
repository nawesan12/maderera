package pagos

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// La cuenta de Mercado Pago conectada por OAuth.
//
// La maderera no copia un access token a mano: desde /admin/pagos alguien con
// rol admin toca «Conectar Mercado Pago», entra con la cuenta de la maderera
// y autoriza a la aplicación «MJBJ Plataforma» (MP_CLIENT_ID). Mercado Pago
// vuelve a /api/v1/admin/mercadopago/vuelta con un código que se cambia por
// el access token y el refresh token de esa cuenta. Se guardan cifrados en
// mercadopago_conexion (una fila) y el worker los renueva antes de que
// venzan (duran 180 días).
//
// MP_ACCESS_TOKEN en el entorno sigue mandando si está puesto: es lo que se
// usaba antes, y lo que usan las pruebas.

// Conexion lee y guarda la cuenta conectada. La comparten la API y el worker
// (cada uno con la suya), así que se relee de la base cada `releerCada`: si
// se conecta desde el panel, el worker lo ve enseguida.
type Conexion struct {
	pool  *pgxpool.Pool
	aead  cipher.AEAD
	ahora func() time.Time

	mu    sync.Mutex
	cache *CuentaConectada
	leida time.Time
}

const releerCada = 30 * time.Second

// CuentaConectada es lo que hace falta para cobrar con la cuenta de la
// maderera, ya descifrado.
type CuentaConectada struct {
	Token        string
	RefreshToken string
	UserID       string
	Cuenta       string
	PublicKey    string
	DePrueba     bool
	Vence        time.Time
	RenovadoAt   *time.Time
	ConectadaAt  time.Time
}

// NuevaConexion recibe MP_CLAVE_CIFRADO (32 bytes en base64). Sin clave
// devuelve nil: no hay dónde guardar un token, y el OAuth queda apagado.
func NuevaConexion(pool *pgxpool.Pool, claveB64 string) (*Conexion, error) {
	if claveB64 == "" {
		return nil, nil
	}
	clave, err := base64.StdEncoding.DecodeString(claveB64)
	if err != nil || len(clave) != 32 {
		return nil, errors.New("MP_CLAVE_CIFRADO tiene que ser de 32 bytes en base64 (openssl rand -base64 32)")
	}
	bloque, err := aes.NewCipher(clave)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(bloque)
	if err != nil {
		return nil, err
	}
	return &Conexion{pool: pool, aead: aead, ahora: time.Now}, nil
}

// cifrar sella un token. El nombre del campo va como dato asociado: el
// refresh token cifrado no se puede pasar por el access token.
func (c *Conexion) cifrar(campo, plano string) (string, error) {
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(c.aead.Seal(nonce, nonce, []byte(plano), []byte(campo))), nil
}

func (c *Conexion) descifrar(campo, sellado string) (string, error) {
	crudo, err := base64.RawURLEncoding.DecodeString(sellado)
	if err != nil || len(crudo) < c.aead.NonceSize() {
		return "", errors.New("token cifrado ilegible")
	}
	plano, err := c.aead.Open(nil, crudo[:c.aead.NonceSize()], crudo[c.aead.NonceSize():], []byte(campo))
	if err != nil {
		// Otra MP_CLAVE_CIFRADO que la que lo cifró.
		return "", errors.New("no se pudo descifrar el token de Mercado Pago (¿cambió MP_CLAVE_CIFRADO?)")
	}
	return string(plano), nil
}

// leer trae la fila de la base, descifrada. nil si no hay cuenta conectada.
func (c *Conexion) leer(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, paraActualizar bool) (*CuentaConectada, error) {
	sql := `SELECT mp_user_id, cuenta, access_token_cifrado, refresh_token_cifrado, public_key,
	               de_prueba, vence_at, renovado_at, created_at
	          FROM mercadopago_conexion WHERE id = 1`
	if paraActualizar {
		sql += ` FOR UPDATE`
	}
	var (
		cu             CuentaConectada
		token, refresh string
	)
	err := q.QueryRow(ctx, sql).Scan(&cu.UserID, &cu.Cuenta, &token, &refresh, &cu.PublicKey,
		&cu.DePrueba, &cu.Vence, &cu.RenovadoAt, &cu.ConectadaAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if cu.Token, err = c.descifrar("access_token", token); err != nil {
		return nil, err
	}
	if cu.RefreshToken, err = c.descifrar("refresh_token", refresh); err != nil {
		return nil, err
	}
	return &cu, nil
}

// Vigente es la cuenta conectada, de la memoria si se leyó hace poco. Si la
// base no responde se sigue con la última que se leyó.
func (c *Conexion) Vigente(ctx context.Context) *CuentaConectada {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.leida.IsZero() && c.ahora().Sub(c.leida) < releerCada {
		return c.cache
	}
	ctx, cancelar := context.WithTimeout(ctx, 3*time.Second)
	defer cancelar()
	cu, err := c.leer(ctx, c.pool, false)
	if err != nil {
		slog.Default().Error("no se pudo leer la cuenta de Mercado Pago", "error", err)
		return c.cache
	}
	c.cache, c.leida = cu, c.ahora()
	return cu
}

// olvidar fuerza a releer la base en el próximo pedido.
func (c *Conexion) olvidar() {
	c.mu.Lock()
	c.leida = time.Time{}
	c.mu.Unlock()
}

// tokenOAuth es lo que devuelve /oauth/token.
type tokenOAuth struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	UserID       any    `json:"user_id"`
	PublicKey    string `json:"public_key"`
	LiveMode     *bool  `json:"live_mode"`
}

// guardarAlta escribe la cuenta recién conectada con los tokens cifrados.
func (c *Conexion) guardarAlta(ctx context.Context, t tokenOAuth, cuenta, porUsuario string) error {
	acceso, err := c.cifrar("access_token", t.AccessToken)
	if err != nil {
		return err
	}
	refresco, err := c.cifrar("refresh_token", t.RefreshToken)
	if err != nil {
		return err
	}
	dePrueba := strings.HasPrefix(t.AccessToken, "TEST-") || (t.LiveMode != nil && !*t.LiveMode)
	var por *string
	if porUsuario != "" {
		por = &porUsuario
	}
	_, err = c.pool.Exec(ctx, `
		INSERT INTO mercadopago_conexion
		       (id, mp_user_id, cuenta, access_token_cifrado, refresh_token_cifrado, public_key,
		        de_prueba, vence_at, renovado_at, conectado_por, created_at, updated_at)
		VALUES (1, $1, $2, $3, $4, $5, $6, $7, NULL, $8, now(), now())
		ON CONFLICT (id) DO UPDATE SET
		       mp_user_id = EXCLUDED.mp_user_id, cuenta = EXCLUDED.cuenta,
		       access_token_cifrado = EXCLUDED.access_token_cifrado,
		       refresh_token_cifrado = EXCLUDED.refresh_token_cifrado,
		       public_key = EXCLUDED.public_key, de_prueba = EXCLUDED.de_prueba,
		       vence_at = EXCLUDED.vence_at, renovado_at = NULL,
		       conectado_por = EXCLUDED.conectado_por, created_at = now(), updated_at = now(),
		       error = NULL, error_at = NULL`,
		textoDeID(t.UserID), cuenta, acceso, refresco, t.PublicKey, dePrueba,
		c.ahora().Add(vigencia(t)), por)
	c.olvidar()
	return err
}

// vigencia: lo que dice Mercado Pago, o 180 días si no lo dice.
func vigencia(t tokenOAuth) time.Duration {
	if t.ExpiresIn > 0 {
		return time.Duration(t.ExpiresIn) * time.Second
	}
	return 180 * 24 * time.Hour
}

func textoDeID(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return fmt.Sprintf("%.0f", x)
	}
	return fmt.Sprint(v)
}

// Desconectar borra la cuenta: el checkout se apaga en menos de
// `releerCada` en el worker y en el acto en la API.
func (c *Conexion) Desconectar(ctx context.Context) (bool, error) {
	tag, err := c.pool.Exec(ctx, `DELETE FROM mercadopago_conexion WHERE id = 1`)
	c.olvidar()
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// RenovarAntes: el worker renueva cuando faltan menos de 60 días. Con la
// tarea diaria hay dos meses de reintentos antes de que el token venza.
const RenovarAntes = 60 * 24 * time.Hour

// Renovar cambia el refresh token por un par nuevo si hace falta. El refresh
// token de Mercado Pago sirve una sola vez: la fila se bloquea para que dos
// procesos no lo gasten a la vez y uno se quede con el viejo.
func (c *Conexion) Renovar(ctx context.Context, cfg Config, cli *http.Client) (map[string]any, error) {
	if c == nil || !cfg.OAuthConfigurado() {
		return map[string]any{"renovado": false, "motivo": "sin OAuth"}, nil
	}
	tx, err := c.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	cu, err := c.leer(ctx, tx, true)
	if err != nil {
		return nil, err
	}
	if cu == nil {
		return map[string]any{"renovado": false, "motivo": "sin cuenta conectada"}, nil
	}
	if cu.Vence.Sub(c.ahora()) > RenovarAntes {
		return map[string]any{"renovado": false, "vence": cu.Vence}, nil
	}
	t, err := pedirToken(ctx, cli, cfg, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {cu.RefreshToken},
	})
	if err != nil {
		// El refresh token rechazado no se arregla solo: hay que volver a
		// conectar (casos de la cuarta tanda, 74).
		if t := err.Error(); strings.Contains(t, "invalid_grant") || strings.Contains(t, "respondió 401") || strings.Contains(t, "respondió 403") {
			c.anotarRechazo(ctx, "Mercado Pago no renovó el permiso de la cuenta conectada.")
		}
		return nil, fmt.Errorf("renovar el token de Mercado Pago: %w", err)
	}
	acceso, err := c.cifrar("access_token", t.AccessToken)
	if err != nil {
		return nil, err
	}
	refresco := cu.RefreshToken
	if t.RefreshToken != "" {
		refresco = t.RefreshToken
	}
	refrescoCifrado, err := c.cifrar("refresh_token", refresco)
	if err != nil {
		return nil, err
	}
	vence := c.ahora().Add(vigencia(t))
	if _, err := tx.Exec(ctx, `
		UPDATE mercadopago_conexion
		   SET access_token_cifrado = $1, refresh_token_cifrado = $2, vence_at = $3,
		       renovado_at = now(), updated_at = now()
		 WHERE id = 1`, acceso, refrescoCifrado, vence); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	c.olvidar()
	c.limpiarRechazo(ctx)
	return map[string]any{"renovado": true, "vence": vence}, nil
}

// pedirToken es POST /oauth/token con las credenciales de la aplicación.
func pedirToken(ctx context.Context, cli *http.Client, cfg Config, campos url.Values) (tokenOAuth, error) {
	cuerpo := map[string]string{"client_id": cfg.ClienteID, "client_secret": cfg.ClienteSecreto}
	for k, v := range campos {
		cuerpo[k] = v[0]
	}
	if cfg.OAuthDePrueba {
		// Pide un token de prueba (TEST-…): cobra solo con tarjetas de prueba.
		cuerpo["test_token"] = "true"
	}
	j, _ := json.Marshal(cuerpo)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(cfg.API, "/")+"/oauth/token", strings.NewReader(string(j)))
	if err != nil {
		return tokenOAuth{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	res, err := cli.Do(req)
	if err != nil {
		return tokenOAuth{}, err
	}
	defer res.Body.Close()
	var t tokenOAuth
	var crudo map[string]any
	dec := json.NewDecoder(http.MaxBytesReader(nil, res.Body, 1<<20))
	if err := dec.Decode(&crudo); err != nil {
		return tokenOAuth{}, fmt.Errorf("Mercado Pago respondió %d sin JSON", res.StatusCode)
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		// Nunca el cuerpo entero: puede traer el código.
		return tokenOAuth{}, fmt.Errorf("Mercado Pago respondió %d: %v %v", res.StatusCode, crudo["error"], crudo["message"])
	}
	j, _ = json.Marshal(crudo)
	_ = json.Unmarshal(j, &t)
	if t.AccessToken == "" {
		return tokenOAuth{}, errors.New("Mercado Pago no devolvió el access token")
	}
	return t, nil
}

// nombreDeLaCuenta pregunta a /users/me cómo se llama la cuenta, para que el
// panel diga con cuál se está cobrando. Si falla, queda el id.
func nombreDeLaCuenta(ctx context.Context, cli *http.Client, cfg Config, token string) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(cfg.API, "/")+"/users/me", nil)
	if err != nil {
		return ""
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := cli.Do(req)
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return ""
	}
	var u struct {
		Nickname  string `json:"nickname"`
		Email     string `json:"email"`
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
	}
	if json.NewDecoder(http.MaxBytesReader(nil, res.Body, 1<<20)).Decode(&u) != nil {
		return ""
	}
	nombre := strings.TrimSpace(u.FirstName + " " + u.LastName)
	switch {
	case u.Nickname != "" && u.Email != "":
		return u.Nickname + " · " + u.Email
	case u.Email != "":
		return u.Email
	case u.Nickname != "":
		return u.Nickname
	}
	return nombre
}

// desafioPKCE es el code_challenge S256 del verificador.
func desafioPKCE(verificador string) string {
	h := sha256.Sum256([]byte(verificador))
	return base64.RawURLEncoding.EncodeToString(h[:])
}

func azar(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// CuentaDelPanel es lo que ve /admin/pagos de la conexión: nunca un token.
type CuentaDelPanel struct {
	// Origen: «entorno» si cobra con MP_ACCESS_TOKEN, «oauth» si con la
	// cuenta conectada, «ninguno» si no hay con qué.
	Origen      string     `json:"origen"`
	Conectable  bool       `json:"conectable"`
	Cuenta      string     `json:"cuenta"`
	DePrueba    bool       `json:"dePrueba"`
	Vence       *time.Time `json:"vence"`
	Vencida     bool       `json:"vencida"`
	ConectadaAt *time.Time `json:"conectadaAt"`
	RenovadaAt  *time.Time `json:"renovadaAt"`
}

func (s *Servicio) CuentaDelPanel(ctx context.Context) CuentaDelPanel {
	c := CuentaDelPanel{Origen: "ninguno", Conectable: s.cfg.OAuthConfigurado()}
	if s.cfg.AccessToken != "" {
		c.Origen = "entorno"
		c.DePrueba = strings.HasPrefix(s.cfg.AccessToken, "TEST-")
		return c
	}
	cu := s.cfg.Conexion().Vigente(ctx)
	if cu == nil {
		return c
	}
	c.Origen = "oauth"
	c.Cuenta = cu.Cuenta
	if c.Cuenta == "" {
		c.Cuenta = "Usuario " + cu.UserID
	}
	c.DePrueba = cu.DePrueba
	c.Vence, c.ConectadaAt, c.RenovadaAt = &cu.Vence, &cu.ConectadaAt, cu.RenovadoAt
	c.Vencida = !cu.Vence.After(s.ahora())
	return c
}
