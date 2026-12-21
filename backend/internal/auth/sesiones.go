package auth

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Las sesiones abiertas de una cuenta (casos de la tercera tanda, 51: «perdí
// el celular»). La dueña ve dónde tiene el panel abierto y cierra una o
// todas; también las de alguien del personal. Las sesiones viven en la base
// (tabla session): borrar la fila corta el acceso en el próximo pedido, sin
// esperar a que venza la cookie.
//
// Nunca sale el token: la sesión se nombra por su id, que no abre nada.

// SesionAbierta es una sesión sin vencer.
type SesionAbierta struct {
	ID          string `json:"id"`
	Dispositivo string `json:"dispositivo"`
	// IP es desde dónde se entró (la del último ingreso con esa sesión).
	IP    *string   `json:"ip"`
	Desde time.Time `json:"desde"`
	// Usada: la última renovación, que pasa como mucho una vez por día.
	Usada  time.Time `json:"usada"`
	Actual bool      `json:"actual"`
}

var (
	reAndroid = regexp.MustCompile(`Android`)
	reIPhone  = regexp.MustCompile(`iPhone|iPod`)
	reIPad    = regexp.MustCompile(`iPad`)
)

// Dispositivo dice el navegador y el aparato en palabras («Chrome en un
// Android»), a partir del User-Agent.
func Dispositivo(ua string) string {
	if strings.TrimSpace(ua) == "" {
		return "Dispositivo sin identificar"
	}
	nav := "Navegador"
	switch {
	case strings.Contains(ua, "Edg/"):
		nav = "Edge"
	case strings.Contains(ua, "OPR/"):
		nav = "Opera"
	case strings.Contains(ua, "SamsungBrowser"):
		nav = "Samsung Internet"
	case strings.Contains(ua, "Firefox/") || strings.Contains(ua, "FxiOS"):
		nav = "Firefox"
	case strings.Contains(ua, "Chrome/") || strings.Contains(ua, "CriOS"):
		nav = "Chrome"
	case strings.Contains(ua, "Safari/"):
		nav = "Safari"
	}
	equipo := ""
	switch {
	case reIPhone.MatchString(ua):
		equipo = "un iPhone"
	case reIPad.MatchString(ua):
		equipo = "un iPad"
	case reAndroid.MatchString(ua):
		equipo = "un Android"
		if !strings.Contains(ua, "Mobile") {
			equipo = "una tablet Android"
		}
	case strings.Contains(ua, "Windows"):
		equipo = "Windows"
	case strings.Contains(ua, "Macintosh") || strings.Contains(ua, "Mac OS X"):
		equipo = "una Mac"
	case strings.Contains(ua, "CrOS"):
		equipo = "una Chromebook"
	case strings.Contains(ua, "Linux"):
		equipo = "Linux"
	}
	if equipo == "" {
		return nav
	}
	return nav + " en " + equipo
}

// Sesiones son las sesiones sin vencer de la cuenta, la más usada primero.
// tokenActual marca la de quien pregunta ("" si mira las de otro).
func (s *Servicio) Sesiones(ctx context.Context, userID, tokenActual string) ([]SesionAbierta, error) {
	return SesionesDe(ctx, s.pool, userID, tokenActual, s.ahora())
}

// SesionesDe es Sesiones con la base dada (el panel de Personal).
func SesionesDe(ctx context.Context, db *pgxpool.Pool, userID, tokenActual string, ahora time.Time) ([]SesionAbierta, error) {
	// El vencimiento se compara en Go, como al leer la sesión: las columnas
	// son timestamp sin zona, guardadas en UTC.
	filas, err := db.Query(ctx, `SELECT id, coalesce(user_agent, ''), nullif(ip_address, ''), created_at, updated_at, token = $2, expires_at
		FROM session WHERE user_id = $1 ORDER BY token = $2 DESC, updated_at DESC, created_at DESC`, userID, tokenActual)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	out := []SesionAbierta{}
	for filas.Next() {
		var a SesionAbierta
		var ua string
		var vence time.Time
		if err := filas.Scan(&a.ID, &ua, &a.IP, &a.Desde, &a.Usada, &a.Actual, &vence); err != nil {
			return nil, err
		}
		if !vence.After(ahora) {
			continue
		}
		a.Actual = a.Actual && tokenActual != ""
		a.Dispositivo = Dispositivo(ua)
		out = append(out, a)
	}
	return out, filas.Err()
}

// CerrarSesion cierra una sesión de la cuenta (la de otro usuario no: el id
// va con el dueño). Dice si cerró algo.
func (s *Servicio) CerrarSesion(ctx context.Context, userID, id string) (bool, error) {
	return CerrarSesionDe(ctx, s.pool, userID, id)
}

// CerrarSesionDe es CerrarSesion con la base dada.
func CerrarSesionDe(ctx context.Context, db *pgxpool.Pool, userID, id string) (bool, error) {
	t, err := db.Exec(ctx, `DELETE FROM session WHERE user_id = $1 AND id = $2`, userID, id)
	if err != nil {
		return false, err
	}
	return t.RowsAffected() > 0, nil
}

// CerrarSesiones cierra todas las sesiones de la cuenta menos la de
// tokenActual ("" las cierra todas). Devuelve cuántas cerró.
func (s *Servicio) CerrarSesiones(ctx context.Context, userID, tokenActual string) (int64, error) {
	return CerrarSesionesDe(ctx, s.pool, userID, tokenActual)
}

// CerrarSesionesDe es CerrarSesiones con la base dada.
func CerrarSesionesDe(ctx context.Context, db *pgxpool.Pool, userID, tokenActual string) (int64, error) {
	t, err := db.Exec(ctx, `DELETE FROM session WHERE user_id = $1 AND token <> $2`, userID, tokenActual)
	if err != nil {
		return 0, err
	}
	return t.RowsAffected(), nil
}

// Token es el de la sesión de quien pide (para no cerrarse a sí mismo).
func (s *Sesion) Token() string {
	if s == nil {
		return ""
	}
	return s.token
}
