package conector

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
)

// Lo que se guarda en la base: las apps registradas, los códigos, las
// conexiones y sus tokens. De los tokens y los códigos, solo el hash.

// Cliente es una app registrada.
type Cliente struct {
	ID            string
	Nombre        string
	Redirecciones []string
}

func (s *Servicio) crearCliente(ctx context.Context, nombre string, redirecciones []string, ip string) (Cliente, error) {
	c := Cliente{ID: secreto("mjbj_c_")[:31], Nombre: nombre, Redirecciones: redirecciones}
	_, err := s.pool.Exec(ctx, `INSERT INTO conector_clientes (id, nombre, redirecciones, ip) VALUES ($1, $2, $3, $4)`,
		c.ID, c.Nombre, c.Redirecciones, ip)
	return c, err
}

// cliente es la app por su id, o nil.
func (s *Servicio) cliente(ctx context.Context, id string) (*Cliente, error) {
	c := Cliente{ID: id}
	err := s.pool.QueryRow(ctx, `SELECT nombre, redirecciones FROM conector_clientes WHERE id = $1`, id).Scan(&c.Nombre, &c.Redirecciones)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// pedidoDeCodigo es lo que queda atado al código hasta que se cambia por el
// token.
type pedidoDeCodigo struct {
	ClienteID   string
	UserID      string
	Redireccion string
	Desafio     string
	Recurso     string
	Alcance     string
}

func (s *Servicio) crearCodigo(ctx context.Context, p pedidoDeCodigo) (string, error) {
	codigo := secreto("mjbj_k_")
	_, err := s.pool.Exec(ctx, `INSERT INTO conector_codigos (hash, cliente_id, user_id, redireccion, desafio, recurso, alcance, vence_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, hash(codigo), p.ClienteID, p.UserID, p.Redireccion, p.Desafio, p.Recurso, p.Alcance,
		s.ahora().Add(VenceCodigo))
	return codigo, err
}

var (
	errCodigoInvalido = errors.New("el código no vale")
	errCodigoUsado    = errors.New("el código ya se usó")
)

// usarCodigo lo marca usado y devuelve lo que tenía atado. Un código que
// llega dos veces es de alguien que lo robó en el camino: la conexión que
// abrió el primero se revoca (OAuth 2.1, 4.1.3).
func (s *Servicio) usarCodigo(ctx context.Context, codigo string) (pedidoDeCodigo, error) {
	var p pedidoDeCodigo
	var vence time.Time
	var usado *time.Time
	var conexion *string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT cliente_id, user_id, redireccion, desafio, recurso, alcance, vence_at, usado_at, conexion_id::text
			FROM conector_codigos WHERE hash = $1 FOR UPDATE`, hash(codigo)).
			Scan(&p.ClienteID, &p.UserID, &p.Redireccion, &p.Desafio, &p.Recurso, &p.Alcance, &vence, &usado, &conexion)
		if err != nil {
			return err
		}
		if usado == nil {
			_, err = tx.Exec(ctx, `UPDATE conector_codigos SET usado_at = now() WHERE hash = $1`, hash(codigo))
		}
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return p, errCodigoInvalido
	}
	if err != nil {
		return p, err
	}
	if usado != nil {
		if conexion != nil {
			_, _ = s.revocarConexion(ctx, *conexion, "", "Código usado dos veces")
		}
		return p, errCodigoUsado
	}
	if vence.Before(s.ahora()) {
		return p, errCodigoInvalido
	}
	return p, nil
}

// Tokens es el par que se entrega.
type Tokens struct {
	Acceso, Renovar string
	ConexionID      string
}

// abrirConexion crea la conexión y su primer par de tokens.
func (s *Servicio) abrirConexion(ctx context.Context, codigo string, p pedidoDeCodigo, app, ip, agente string) (Tokens, error) {
	var t Tokens
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO conector_conexiones (cliente_id, user_id, app, recurso, ip, agente)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING id::text`, p.ClienteID, p.UserID, app, p.Recurso, ip, recortar(agente, 300)).
			Scan(&t.ConexionID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE conector_codigos SET conexion_id = $2 WHERE hash = $1`, hash(codigo), t.ConexionID); err != nil {
			return err
		}
		return s.emitir(ctx, tx, &t)
	})
	return t, err
}

func (s *Servicio) emitir(ctx context.Context, tx pgx.Tx, t *Tokens) error {
	t.Acceso, t.Renovar = secreto(prefijoAcceso), secreto(prefijoRenov)
	ahora := s.ahora()
	_, err := tx.Exec(ctx, `INSERT INTO conector_tokens (hash, conexion_id, tipo, vence_at) VALUES
		($1, $3, 'acceso', $4), ($2, $3, 'renovar', $5)`, hash(t.Acceso), hash(t.Renovar), t.ConexionID,
		ahora.Add(VenceAcceso), ahora.Add(VenceRenovar))
	return err
}

var (
	errRenovarInvalido = errors.New("el token de renovar no vale")
)

// gracia es cuánto se perdona que llegue otra vez el mismo token de renovar
// (dos pedidos de Claude que se cruzan): se rechaza sin revocar. Pasado ese
// tiempo, que vuelva un token ya cambiado es señal de que lo tiene otro, y
// la conexión entera se revoca (OAuth 2.1, 4.3.1).
const gracia = 30 * time.Second

// renovar cambia el token de renovar por un par nuevo.
func (s *Servicio) renovar(ctx context.Context, renovar, clienteID string) (Tokens, string, error) {
	var t Tokens
	var userID string
	robado := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var vence time.Time
		var usado, revocada *time.Time
		var cliente string
		err := tx.QueryRow(ctx, `SELECT t.conexion_id::text, t.vence_at, t.usado_at, c.revocada_at, c.cliente_id, c.user_id
			FROM conector_tokens t JOIN conector_conexiones c ON c.id = t.conexion_id
			WHERE t.hash = $1 AND t.tipo = 'renovar' FOR UPDATE OF t`, hash(renovar)).
			Scan(&t.ConexionID, &vence, &usado, &revocada, &cliente, &userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errRenovarInvalido
		}
		if err != nil {
			return err
		}
		if revocada != nil || vence.Before(s.ahora()) || (clienteID != "" && cliente != clienteID) {
			return errRenovarInvalido
		}
		if usado != nil {
			robado = s.ahora().Sub(*usado) > gracia
			return errRenovarInvalido
		}
		if _, err := tx.Exec(ctx, `UPDATE conector_tokens SET usado_at = now() WHERE hash = $1`, hash(renovar)); err != nil {
			return err
		}
		// Los de acceso viejos de esta conexión mueren con la renovación.
		if _, err := tx.Exec(ctx, `DELETE FROM conector_tokens WHERE conexion_id = $1 AND (vence_at < now() OR (tipo = 'acceso'))`,
			t.ConexionID); err != nil {
			return err
		}
		return s.emitir(ctx, tx, &t)
	})
	if robado {
		// Afuera de la transacción, que se deshizo: la revocación queda.
		if _, e := s.revocarConexion(ctx, t.ConexionID, "", "Token de renovar usado dos veces"); e != nil {
			return t, userID, e
		}
	}
	return t, userID, err
}

// Acceso es lo que dice un token de acceso válido.
type Acceso struct {
	ConexionID string
	App        string
	Vence      time.Time
	Sesion     *auth.Sesion
}

// verificar devuelve la conexión del token de acceso, o nil si no vale:
// vencido, revocado, para otro recurso o de alguien que ya no es del
// personal.
func (s *Servicio) verificar(ctx context.Context, token string) (*Acceso, error) {
	var a Acceso
	var userID, recurso string
	var revocada *time.Time
	err := s.pool.QueryRow(ctx, `SELECT c.id::text, c.app, t.vence_at, c.user_id, c.recurso, c.revocada_at
		FROM conector_tokens t JOIN conector_conexiones c ON c.id = t.conexion_id
		WHERE t.hash = $1 AND t.tipo = 'acceso'`, hash(token)).Scan(&a.ConexionID, &a.App, &a.Vence, &userID, &recurso, &revocada)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if revocada != nil || !a.Vence.After(s.ahora()) || !s.recursoValido(recurso) {
		return nil, nil
	}
	ses, err := s.sesiones.SesionDelUsuario(ctx, userID)
	if err != nil {
		return nil, err
	}
	if ses == nil || !ses.EsStaff() {
		return nil, nil
	}
	a.Sesion = ses
	return &a, nil
}

// revocarConexion la da de baja. `userID` vacío: cualquiera (lo usa el
// propio conector); si no, solo si es de esa persona.
func (s *Servicio) revocarConexion(ctx context.Context, id, userID, por string) (bool, error) {
	t, err := s.pool.Exec(ctx, `UPDATE conector_conexiones SET revocada_at = now(), revocada_por = $3
		WHERE id::text = $1 AND revocada_at IS NULL AND ($2 = '' OR user_id = $2)`, id, userID, por)
	if err != nil {
		return false, err
	}
	if t.RowsAffected() > 0 {
		_, err = s.pool.Exec(ctx, `DELETE FROM conector_tokens WHERE conexion_id::text = $1`, id)
	}
	return t.RowsAffected() > 0, err
}

// revocarPorToken es la revocación de RFC 7009: el token (de acceso o de
// renovar) da de baja su conexión entera.
func (s *Servicio) revocarPorToken(ctx context.Context, token string) error {
	var id string
	err := s.pool.QueryRow(ctx, `SELECT conexion_id::text FROM conector_tokens WHERE hash = $1`, hash(token)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = s.revocarConexion(ctx, id, "", "La app pidió cerrar la conexión")
	return err
}

// anotarUso cuenta una llamada de la conexión.
func (s *Servicio) anotarUso(ctx context.Context, conexion string) {
	if _, err := s.pool.Exec(ctx, `UPDATE conector_conexiones SET usada_at = now(), llamadas = llamadas + 1 WHERE id::text = $1`, conexion); err != nil {
		s.log.Error("conector: no se pudo anotar el uso", "error", err)
	}
}

// Conexion es una fila del panel.
type Conexion struct {
	ID          string     `json:"id"`
	App         string     `json:"app"`
	UserID      string     `json:"-"`
	Persona     string     `json:"persona"`
	Correo      string     `json:"correo"`
	Rol         *string    `json:"rol"`
	Creada      time.Time  `json:"creada"`
	Usada       *time.Time `json:"usada"`
	Llamadas    int32      `json:"llamadas"`
	Revocada    *time.Time `json:"cortada"`
	RevocadaPor *string    `json:"cortadaPor"`
	Vigente     bool       `json:"vigente"`
}

// Conexiones lista las conexiones: todas (userID vacío) o las de una
// persona, de la más nueva a la más vieja. Las revocadas de hace más de 90
// días no se muestran.
func (s *Servicio) Conexiones(ctx context.Context, userID string) ([]Conexion, error) {
	filas, err := s.pool.Query(ctx, `
		SELECT c.id::text, c.app, c.user_id, u.name, u.email, p.staff_role::text, c.creada_at, c.usada_at, c.llamadas,
		       c.revocada_at, c.revocada_por,
		       c.revocada_at IS NULL AND EXISTS (SELECT 1 FROM conector_tokens t WHERE t.conexion_id = c.id AND t.tipo = 'renovar'
		         AND t.usado_at IS NULL AND t.vence_at > now())
		FROM conector_conexiones c
		JOIN "user" u ON u.id = c.user_id
		LEFT JOIN profiles p ON p.user_id = c.user_id
		WHERE ($1 = '' OR c.user_id = $1) AND (c.revocada_at IS NULL OR c.revocada_at > now() - interval '90 days')
		ORDER BY c.revocada_at IS NOT NULL, coalesce(c.usada_at, c.creada_at) DESC
		LIMIT 200`, userID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	out := []Conexion{}
	for filas.Next() {
		var c Conexion
		if err := filas.Scan(&c.ID, &c.App, &c.UserID, &c.Persona, &c.Correo, &c.Rol, &c.Creada, &c.Usada, &c.Llamadas,
			&c.Revocada, &c.RevocadaPor, &c.Vigente); err != nil {
			return nil, err
		}
		c.App = nombreDeApp(c.App)
		out = append(out, c)
	}
	return out, filas.Err()
}

func recortar(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}
