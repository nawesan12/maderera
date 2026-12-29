package conector

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"mjbj/internal/api/claudeapi"
	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/plataforma"
	"mjbj/internal/roles"
	"mjbj/internal/sqlc"
)

// Las conexiones en el panel (api/claude.yaml): la pantalla /admin/claude,
// donde el admin ve y corta las de todos, y la sección de Mi cuenta, donde
// cada uno ve y corta las suyas. «Desconectar» revoca la conexión y borra
// sus tokens: el de acceso deja de servir en el pedido siguiente (verificar
// mira revocada_at en cada llamada) y el de renovar ya no saca otro.

// API son los handlers de api/claude.yaml. No necesita el servidor MCP
// entero (que a su vez necesita la API del panel armada): solo la base.
type API struct{ s *Servicio }

// NuevaAPI arma los handlers del panel. `base` es BETTER_AUTH_URL.
func NuevaAPI(pool *pgxpool.Pool, log *slog.Logger, base string) *API {
	return &API{s: &Servicio{pool: pool, q: sqlc.New(pool), log: log, base: strings.TrimSuffix(base, "/"),
		ahora: func() time.Time { return time.Now().UTC() }}}
}

var _ claudeapi.StrictServerInterface = (*API)(nil)

type respuestaPanel struct {
	codigo int
	v      any
}

func (o respuestaPanel) escribir(w http.ResponseWriter) error {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(o.codigo)
	return json.NewEncoder(w).Encode(plataforma.SinNulos(o.v))
}

func (o respuestaPanel) VisitConexionesConClaudeResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuestaPanel) VisitDesconectarDeClaudeResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuestaPanel) VisitMisConexionesConClaudeResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuestaPanel) VisitDesconectarMiClaudeResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}

func (a *API) lista(ctx context.Context, userID string) (respuestaPanel, error) {
	cs, err := a.s.Conexiones(ctx, userID)
	if err != nil {
		return respuestaPanel{}, err
	}
	return respuestaPanel{http.StatusOK, map[string]any{"direccion": a.s.Recurso(), "conexiones": cs}}, nil
}

// ConexionesConClaude es la pantalla /admin/claude: las de todos.
func (a *API) ConexionesConClaude(ctx context.Context, _ claudeapi.ConexionesConClaudeRequestObject) (claudeapi.ConexionesConClaudeResponseObject, error) {
	if _, err := auth.Exigir(ctx, roles.QuienEntra("/admin/claude")...); err != nil {
		return nil, err
	}
	return a.lista(ctx, "")
}

// MisConexionesConClaude es la sección de Mi cuenta: las propias.
func (a *API) MisConexionesConClaude(ctx context.Context, _ claudeapi.MisConexionesConClaudeRequestObject) (claudeapi.MisConexionesConClaudeResponseObject, error) {
	ses, err := auth.Exigir(ctx, roles.QuienEntra("/admin/mi-contrasena")...)
	if err != nil {
		return nil, err
	}
	return a.lista(ctx, ses.UserID)
}

// DesconectarDeClaude: el admin corta la de cualquiera.
func (a *API) DesconectarDeClaude(ctx context.Context, req claudeapi.DesconectarDeClaudeRequestObject) (claudeapi.DesconectarDeClaudeResponseObject, error) {
	ses, err := auth.Exigir(ctx, roles.QuienEntra("/admin/claude")...)
	if err != nil {
		return nil, err
	}
	return a.desconectar(ctx, ses, req.Id.String(), "")
}

// DesconectarMiClaude: cada uno corta las suyas; la de otro da 404, igual
// que una que no existe.
func (a *API) DesconectarMiClaude(ctx context.Context, req claudeapi.DesconectarMiClaudeRequestObject) (claudeapi.DesconectarMiClaudeResponseObject, error) {
	ses, err := auth.Exigir(ctx, roles.QuienEntra("/admin/mi-contrasena")...)
	if err != nil {
		return nil, err
	}
	return a.desconectar(ctx, ses, req.Id.String(), ses.UserID)
}

func (a *API) desconectar(ctx context.Context, ses *auth.Sesion, id, deQuien string) (respuestaPanel, error) {
	var app, persona string
	err := a.s.pool.QueryRow(ctx, `SELECT c.app, u.name FROM conector_conexiones c JOIN "user" u ON u.id = c.user_id
		WHERE c.id::text = $1 AND ($2 = '' OR c.user_id = $2)`, id, deQuien).Scan(&app, &persona)
	if err != nil {
		return respuestaPanel{}, plataforma.NuevoProblema(http.StatusNotFound, "Esa conexión no existe.")
	}
	ok, err := a.s.revocarConexion(ctx, id, deQuien, "Desconectada desde el panel por "+ses.Nombre)
	if err != nil {
		return respuestaPanel{}, err
	}
	if ok {
		desc := "Desconectó " + nombreDeApp(app)
		if deQuien == "" && persona != "" {
			desc += " de " + persona
		}
		bitacora.Anotar(context.WithoutCancel(ctx), a.s.q, a.s.log, ses, sqlc.AccionAuditoriaEliminar, "conector", id, desc, nil)
	}
	return respuestaPanel{http.StatusOK, map[string]any{"ok": nombreDeApp(app) + " quedó desconectado."}}, nil
}

// Limpiar borra lo que el conector deja tirado: las apps que se registraron
// y nunca terminaron de conectarse en 24 horas (cada «Agregar conector» que
// se abandona deja una, y las pruebas de humo también), los códigos vencidos,
// los tokens vencidos y las vistas previas vencidas. Las conexiones cortadas
// hace más de 90 días (el panel ya no las muestra) se van con su app si no
// le queda otra. La llama el registro de una app nueva y la limpieza diaria
// del worker.
func Limpiar(ctx context.Context, pool *pgxpool.Pool) (map[string]int64, error) {
	pasos := []struct{ clave, sql string }{
		{"conexionesViejas", `DELETE FROM conector_conexiones WHERE revocada_at < now() - interval '90 days'`},
		{"apps", `DELETE FROM conector_clientes c WHERE c.creado_at < now() - interval '24 hours'
			AND NOT EXISTS (SELECT 1 FROM conector_conexiones x WHERE x.cliente_id = c.id)`},
		// Una hora de margen: un código que llega dos veces poco después de
		// vencer todavía revoca la conexión que abrió (usarCodigo).
		{"codigos", `DELETE FROM conector_codigos WHERE vence_at < now() - interval '1 hour'`},
		{"tokens", `DELETE FROM conector_tokens WHERE vence_at < now() - interval '1 day'`},
		{"vistasPrevias", `DELETE FROM conector_vistas_previas WHERE vence_at < now() - interval '1 day'`},
	}
	out := map[string]int64{}
	for _, p := range pasos {
		t, err := pool.Exec(ctx, p.sql)
		if err != nil {
			return out, err
		}
		out[p.clave] = t.RowsAffected()
	}
	return out, nil
}
