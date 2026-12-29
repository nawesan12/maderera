// Package conector es el ERP como servidor MCP remoto (29/12/2026, pedido de
// Nahuel: «lo usarían todos, que se pueda ver todo»).
//
// Se agrega en claude.ai (Configuración → Conectores → «Agregar conector
// personalizado») o en Claude Code con
//
//	claude mcp add --transport http mjbj https://<dominio>/mcp
//
// y cada persona del personal entra con su usuario del panel. Las piezas:
//
//   - OAuth 2.1 (oauth.go), como pide la especificación de MCP para un
//     servidor remoto: los metadatos (RFC 9728 y RFC 8414), el registro
//     dinámico de la app (RFC 7591), /oauth/authorize con PKCE S256, el
//     token con renovación rotativa y la revocación (RFC 7009). Los tokens se
//     guardan hasheados (tokens.go).
//   - Las herramientas (herramientas.go): cada una es una ruta GET de la API
//     del panel llamada adentro del proceso con la sesión de quien autorizó.
//     **El control de acceso es el del panel, no uno nuevo**: el handler de
//     cada ruta exige la pantalla que la usa (roles.QuienEntra) y le saca el
//     circuito B al contador, igual que cuando lo pide el navegador. La
//     lista de herramientas que ve cada rol se filtra además con
//     roles.PuedeEntrar, para que Claude no ofrezca lo que va a dar 403.
//   - Lo que escribe (escritura.go): cargar una lista de precios o la de un
//     proveedor y la ficha de un proveedor, siempre en dos pasos (vista
//     previa y confirmar), con los mismos handlers del panel.
//
// Nada mueve plata, factura ni manda mensajes.
package conector

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"mjbj/internal/auth"
	"mjbj/internal/fotoslote"
	"mjbj/internal/limites"
	"mjbj/internal/migracion"
	"mjbj/internal/plataforma"
	"mjbj/internal/reportes"
	"mjbj/internal/sqlc"
)

// Config es lo que el conector lee del entorno.
type Config struct {
	// Redirecciones suma direcciones de vuelta exactas a la lista blanca
	// (separadas por coma), para otra app de MCP que no sea Claude. Vacío:
	// solo claude.ai, claude.com y la compu propia (Claude Code).
	Redirecciones []string `env:"CONECTOR_REDIRECCIONES" envSeparator:","`
}

// Los tiempos de vida.
const (
	VenceCodigo   = 10 * time.Minute
	VenceAcceso   = time.Hour
	VenceRenovar  = 30 * 24 * time.Hour
	VenceVista    = 30 * time.Minute
	Alcance       = "erp"
	prefijoAcceso = "mjbj_a_"
	prefijoRenov  = "mjbj_r_"
)

// Servicio es el conector entero: OAuth, MCP y el panel de conexiones.
type Servicio struct {
	pool     *pgxpool.Pool
	q        *sqlc.Queries
	sesiones *auth.Servicio
	lim      *limites.Limitador
	log      *slog.Logger
	cfg      Config
	// base es la dirección pública del sitio, sin barra final
	// (https://mjbj.iamnaw.dev): el emisor de OAuth y el recurso (base/mcp).
	base string
	// interno es la API del panel sin la lectura de la cookie: las
	// herramientas la llaman con la sesión del token en el contexto.
	interno  http.Handler
	reportes *reportes.Servicio
	ahora    func() time.Time
	mcp      http.Handler
	// fotos carga las fotos de los productos (fotos.go); nil: sin esas
	// herramientas.
	fotos *fotoslote.Servicio
	// migracion es el importador de productos (productos.go); nil: sin esa
	// herramienta.
	migracion *migracion.Servicio
	porRol
}

// Nuevo arma el conector. `base` es la URL pública (BETTER_AUTH_URL) e
// `interno` la API ya validada contra los contratos (sin el middleware de la
// sesión: la pone el conector).
func Nuevo(pool *pgxpool.Pool, sesiones *auth.Servicio, lim *limites.Limitador, log *slog.Logger, cfg Config, base string, interno http.Handler, rep *reportes.Servicio) *Servicio {
	s := &Servicio{
		pool: pool, q: sqlc.New(pool), sesiones: sesiones, lim: lim, log: log, cfg: cfg,
		base: strings.TrimSuffix(base, "/"), interno: interno, reportes: rep,
		ahora: func() time.Time { return time.Now().UTC() },
	}
	s.mcp = s.manejadorMCP()
	return s
}

// Recurso es la dirección del servidor MCP (RFC 8707): la que la persona
// escribe en claude.ai.
func (s *Servicio) Recurso() string { return s.base + "/mcp" }

// Es dice si la ruta es del conector: Caddy las manda a Go y la API las
// atiende antes de la sesión por cookie.
func Es(ruta string) bool {
	return ruta == "/mcp" || strings.HasPrefix(ruta, "/mcp/") || strings.HasPrefix(ruta, "/oauth/") ||
		strings.HasPrefix(ruta, "/.well-known/oauth-") || strings.HasPrefix(ruta, fotoslote.RutaSubida)
}

// ServeHTTP atiende todo lo del conector.
func (s *Servicio) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ruta := r.URL.Path
	switch {
	case ruta == "/.well-known/oauth-protected-resource" || ruta == "/.well-known/oauth-protected-resource/mcp":
		s.metadatosDelRecurso(w, r)
	case ruta == "/.well-known/oauth-authorization-server" || ruta == "/.well-known/oauth-authorization-server/mcp":
		s.metadatosDelServidor(w, r)
	case ruta == "/oauth/register":
		s.registrar(w, r)
	case ruta == "/oauth/authorize":
		s.autorizar(w, r)
	case ruta == "/oauth/token":
		s.token(w, r)
	case ruta == "/oauth/revoke":
		s.revocar(w, r)
	case strings.HasPrefix(ruta, fotoslote.RutaSubida) && s.fotos != nil:
		s.fotos.ManejadorDeSubida(s.sesiones.SesionDelUsuario).ServeHTTP(w, r)
	case ruta == "/mcp" || ruta == "/mcp/":
		s.mcp.ServeHTTP(w, r)
	default:
		plataforma.EscribirProblema(w, plataforma.NuevoProblema(http.StatusNotFound, "Esa ruta no existe."))
	}
}

// --- ayudas ---

// secreto es un valor al azar de 32 bytes, en base64 sin relleno.
func secreto(prefijo string) string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err) // sin azar no hay nada seguro que hacer
	}
	return prefijo + base64.RawURLEncoding.EncodeToString(b)
}

// hash es lo que se guarda de un token o un código: SHA-256 en hexa. Los
// tokens tienen 256 bits de azar, así que no hace falta un hash lento.
func hash(v string) string {
	h := sha256.Sum256([]byte(v))
	return hex.EncodeToString(h[:])
}

// cors abre la ruta a cualquier origen sin credenciales: los metadatos, el
// registro y el token no usan cookies, y un cliente de MCP en el navegador
// (el inspector) los pide desde otro origen. /oauth/authorize y /mcp no.
func cors(w http.ResponseWriter, r *http.Request, metodos string) bool {
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("Access-Control-Allow-Methods", metodos+", OPTIONS")
	h.Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Mcp-Protocol-Version")
	h.Set("Access-Control-Max-Age", "600")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return true
	}
	return false
}

// grabador guarda la respuesta de la API interna.
type grabador struct {
	cabeceras http.Header
	estado    int
	cuerpo    bytes.Buffer
}

func (g *grabador) Header() http.Header { return g.cabeceras }
func (g *grabador) WriteHeader(c int) {
	if g.estado == 0 {
		g.estado = c
	}
}
func (g *grabador) Write(b []byte) (int, error) {
	if g.estado == 0 {
		g.estado = http.StatusOK
	}
	return g.cuerpo.Write(b)
}

// claveIP lleva la IP de quien llamó al conector hasta la API interna.
type claveIP struct{}

// pedirInterno llama a la API del panel adentro del proceso con la sesión de
// la conexión: el mismo contrato, la misma validación y los mismos permisos
// que cuando la llama Next con la cookie.
func (s *Servicio) pedirInterno(ctx context.Context, ses *auth.Sesion, metodo, ruta string, consulta url.Values, cuerpo io.Reader, tipo string) (int, http.Header, []byte) {
	u := "http://api.interna" + ruta
	if len(consulta) > 0 {
		u += "?" + consulta.Encode()
	}
	r, err := http.NewRequestWithContext(auth.ConSesion(ctx, ses), metodo, u, cuerpo)
	if err != nil {
		return http.StatusInternalServerError, nil, nil
	}
	if tipo != "" {
		r.Header.Set("Content-Type", tipo)
	}
	r.Header.Set("Accept", "application/json")
	// La IP de quien usa el conector, para los límites y la bitácora.
	r.RemoteAddr = "127.0.0.1:0"
	if ip, _ := ctx.Value(claveIP{}).(string); ip != "" {
		r.Header.Set("X-Forwarded-For", ip)
	}
	g := &grabador{cabeceras: http.Header{}}
	s.interno.ServeHTTP(g, r)
	if g.estado == 0 {
		g.estado = http.StatusOK
	}
	return g.estado, g.cabeceras, g.cuerpo.Bytes()
}
