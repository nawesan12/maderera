package portal

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// Personas con acceso a la cuenta (casos del portal y el reparto, 6; la
// resolución de la cuenta está en auth/cuenta.go).
//
// El titular invita por correo: si la persona no tiene usuario se le crea
// uno sin clave, y si ya tiene (porque compra para ella, o porque otro
// cliente la invitó) la invitación queda pendiente hasta que la acepta. El
// link de invitación va **solo a su correo**: con él se entra como esa
// persona, así que el titular nunca lo ve; usarlo es aceptar, y recién ahí
// la cuenta se suma a las suyas (auth.CuentaDe). Sin aceptar no ve nada ni
// compra a nombre de nadie. El celular queda anotado para que el titular le
// avise por WhatsApp desde su teléfono.
//
// Invitar, cambiar permisos y sacar el acceso los hace solo el titular (y
// sacar, también el panel). Todo queda en la bitácora del cliente.

// MaxPersonas es el tope de personas por cuenta, e InvitacionesPorDia el de
// invitaciones: cada una manda un correo, y una cuenta tomada no tiene que
// poder usarse para mandar correos a cualquiera.
const (
	MaxPersonas        = 20
	InvitacionesPorDia = 10
)

// InvitacionesPorDiaEnTotal es el tope de todas las cuentas juntas: con el
// de cada cuenta solo, abrir cuentas nuevas alcanzaba para mandar correos
// de la maderera en masa (revisión de seguridad, 22/12/2026). Es variable
// para que las pruebas lo bajen.
var InvitacionesPorDiaEnTotal = 60

// Persona es alguien con acceso a la cuenta.
type Persona struct {
	ID          string        `json:"id"`
	Nombre      string        `json:"nombre"`
	Correo      string        `json:"correo"`
	Telefono    *string       `json:"telefono"`
	Permisos    auth.Permisos `json:"permisos"`
	CreatedAt   time.Time     `json:"createdAt"`
	EntroAt     *time.Time    `json:"entroAt"`
	InvitadoPor *string       `json:"invitadoPor"`
}

// Invitacion es lo que sale por correo al invitar.
type Invitacion struct {
	Correo, Nombre, Cuenta, InvitadoPor, Token string
}

// AlInvitar manda el correo de la invitación (lo arma cmd/mjbj con el sitio
// y el despachador de avisos; en las pruebas, el proveedor falso).
type AlInvitar func(ctx context.Context, inv Invitacion)

// ConInvitaciones le da al servicio con qué mandar las invitaciones.
func (s *Servicio) ConInvitaciones(f AlInvitar) *Servicio {
	s.alInvitar = f
	return s
}

const columnasDePersona = `p.id::text, u.name, u.email, p.telefono, p.ver_precios, p.hacer_pedidos, p.ver_cuenta, p.pagar, p.created_at, p.entro_at,
	(SELECT nullif(trim(i.name), '') FROM "user" i WHERE i.id = p.invitado_por_user_id)`

func escanearPersona(f pgx.Row) (Persona, error) {
	var p Persona
	err := f.Scan(&p.ID, &p.Nombre, &p.Correo, &p.Telefono, &p.Permisos.Precios, &p.Permisos.Pedidos, &p.Permisos.Cuenta,
		&p.Permisos.Pagar, &p.CreatedAt, &p.EntroAt, &p.InvitadoPor)
	return p, err
}

// Personas son las de la cuenta, la más nueva primero.
func (s *Servicio) Personas(ctx context.Context, cliente string) ([]Persona, error) {
	if !plataforma.UUIDValido(cliente) {
		return []Persona{}, nil
	}
	filas, err := s.pool.Query(ctx, `SELECT `+columnasDePersona+`
		FROM customer_people p JOIN "user" u ON u.id = p.user_id
		WHERE p.customer_id = $1 ORDER BY p.created_at DESC, p.id`, cliente)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	out := []Persona{}
	for filas.Next() {
		p, err := escanearPersona(filas)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, filas.Err()
}

// FormInvitacion es lo que carga el titular.
type FormInvitacion struct {
	Nombre, Correo, Telefono string
	Permisos                 *auth.Permisos
}

// ErrDemasiadas es el tope de invitaciones del día.
var ErrDemasiadas = plataforma.NuevoProblema(http.StatusTooManyRequests, "Ya mandaste muchas invitaciones hoy. Probá mañana.")

// ErrDemasiadasEnTotal es el tope de todas las cuentas juntas.
var ErrDemasiadasEnTotal = plataforma.NuevoProblema(http.StatusTooManyRequests, "Hoy ya salieron muchas invitaciones desde el sitio. Probá mañana.")

// msjNoSePuedeInvitar es el de un correo que no se invita sin decir por
// qué: «es de alguien de la maderera» confirmaba qué correos son del
// personal (revisión de seguridad, 22/12/2026).
const msjNoSePuedeInvitar = "No podemos invitar a ese correo. Probá con otro."

// Invitar suma a una persona a la cuenta del titular y le manda el link.
func (s *Servicio) Invitar(ctx context.Context, ses *auth.Sesion, c *Cliente, f FormInvitacion) (Persona, error) {
	var p Persona
	if c == nil || !c.Titular {
		return p, plataforma.NuevoProblema(http.StatusForbidden, "Solo el titular de la cuenta invita personas.")
	}
	nombre := strings.Join(strings.Fields(f.Nombre), " ")
	correo := strings.ToLower(strings.TrimSpace(f.Correo))
	telefono, err := opcional("telefono", f.Telefono, 40)
	if err != nil {
		return p, err
	}
	switch {
	case plataforma.LargoJS(nombre) < 2:
		return p, mal("nombre", "Escribí su nombre.")
	case plataforma.LargoJS(nombre) > 100:
		return p, mal("nombre", "El nombre es muy largo.")
	case !plataforma.CorreoValido(correo):
		return p, mal("correo", "Revisá el correo: así no le llega.")
	case strings.EqualFold(correo, strings.TrimSpace(ses.Correo)):
		return p, mal("correo", "Ese es tu correo: vos ya tenés acceso.")
	}
	permisos := auth.PermisosPorDefecto
	if f.Permisos != nil {
		permisos = f.Permisos.Normalizar()
	}
	var token string
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Dos invitaciones a la vez no pasan juntas el tope.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('personas:' || $1::text))`, c.ID); err != nil {
			return err
		}
		var cuantas, hoy int
		if err := tx.QueryRow(ctx, `SELECT (SELECT count(*)::int FROM customer_people WHERE customer_id = $1),
			(SELECT count(*)::int FROM audit_log WHERE entidad = 'cliente' AND entidad_id = $1::text AND descripcion LIKE 'Invitó a %'
			  AND created_at > now() - interval '1 day')`, c.ID).Scan(&cuantas, &hoy); err != nil {
			return err
		}
		if cuantas >= MaxPersonas {
			return mal("correo", "Ya hay muchas personas con acceso. Sacale el acceso a alguien que no lo use.")
		}
		if hoy >= InvitacionesPorDia {
			return ErrDemasiadas
		}
		// El tope de todas las cuentas, con un candado de todas: dos cuentas
		// a la vez no lo pasan juntas.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('personas:invitaciones-del-dia'))`); err != nil {
			return err
		}
		var enTotal int
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM audit_log WHERE entidad = 'cliente' AND descripcion LIKE 'Invitó a %'
			AND created_at > now() - interval '1 day'`).Scan(&enTotal); err != nil {
			return err
		}
		if enTotal >= InvitacionesPorDiaEnTotal {
			return ErrDemasiadasEnTotal
		}
		var usuario string
		var pendiente *string
		var personal, titular, yaEsta bool
		err := tx.QueryRow(ctx, `SELECT u.id, coalesce(pr.role::text = 'staff', false),
			  EXISTS (SELECT 1 FROM customers x WHERE x.id = $2 AND x.user_id = u.id),
			  EXISTS (SELECT 1 FROM customer_people x WHERE x.customer_id = $2 AND x.user_id = u.id AND x.aceptada_at IS NOT NULL),
			  (SELECT x.id::text FROM customer_people x WHERE x.customer_id = $2 AND x.user_id = u.id AND x.aceptada_at IS NULL)
			FROM "user" u LEFT JOIN profiles pr ON pr.user_id = u.id WHERE u.email = $1`, correo, c.ID).Scan(&usuario, &personal, &titular, &yaEsta, &pendiente)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			// Sin usuario: uno sin clave, que entra con el link. No se le
			// crea ficha: no compra para él, compra para la cuenta.
			if usuario, err = auth.CrearCuentaSinClave(ctx, sqlc.New(tx), nombre, correo, time.Now().UTC()); err != nil {
				return err
			}
		case err != nil:
			return err
		case personal:
			// El personal entra solo con clave y no actúa como cliente. El
			// mensaje no dice por qué: confirmaría qué correo es del personal.
			return mal("correo", msjNoSePuedeInvitar)
		case titular:
			return mal("correo", "Ese correo ya es el del titular de la cuenta.")
		case yaEsta:
			return mal("correo", "Esa persona ya tiene acceso.")
		}
		// Invitada y sin aceptar: se le manda de nuevo, con lo que el
		// titular eligió ahora (el link de antes deja de servir).
		fila := tx.QueryRow(ctx, `WITH p AS (
			  INSERT INTO customer_people (customer_id, user_id, ver_precios, hacer_pedidos, ver_cuenta, pagar, telefono, invitado_por_user_id)
			  VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			  ON CONFLICT (customer_id, user_id) DO UPDATE SET ver_precios = excluded.ver_precios, hacer_pedidos = excluded.hacer_pedidos,
			    ver_cuenta = excluded.ver_cuenta, pagar = excluded.pagar, telefono = coalesce(excluded.telefono, customer_people.telefono),
			    invitado_por_user_id = excluded.invitado_por_user_id, created_at = now()
			  WHERE customer_people.aceptada_at IS NULL
			  RETURNING *)
			SELECT `+columnasDePersona+` FROM p JOIN "user" u ON u.id = p.user_id`,
			c.ID, usuario, permisos.Precios, permisos.Pedidos, permisos.Cuenta, permisos.Pagar, telefono, ses.UserID)
		if p, err = escanearPersona(fila); errors.Is(err, pgx.ErrNoRows) {
			return mal("correo", "Esa persona ya tiene acceso.")
		} else if err != nil {
			return err
		}
		if token, err = auth.NuevoEnlaceDeInvitacion(ctx, tx, usuario, p.ID, time.Now()); err != nil {
			return err
		}
		desc := "Invitó a " + p.Nombre + " (" + p.Correo + ") a la cuenta web"
		if pendiente != nil {
			desc += ", otra vez: no había aceptado"
		}
		bitacora.Anotar(ctx, sqlc.New(tx), slog.Default(), ses, sqlc.AccionAuditoriaCrear, "cliente", c.ID, desc, map[string]any{"permisos": permisos})
		return nil
	})
	if err != nil {
		return Persona{}, err
	}
	if s.alInvitar != nil {
		s.alInvitar(ctx, Invitacion{Correo: p.Correo, Nombre: p.Nombre, Cuenta: c.Nombre, InvitadoPor: ses.Nombre, Token: token})
	}
	return p, nil
}

// CambiarPermisos es lo que el titular le deja hacer a una persona.
func (s *Servicio) CambiarPermisos(ctx context.Context, ses *auth.Sesion, c *Cliente, persona string, permisos auth.Permisos) (auth.Permisos, error) {
	if c == nil || !c.Titular {
		return permisos, plataforma.NuevoProblema(http.StatusForbidden, "Solo el titular de la cuenta cambia los permisos.")
	}
	if !plataforma.UUIDValido(persona) {
		return permisos, plataforma.NuevoProblema(http.StatusNotFound, "Esa persona no tiene acceso a tu cuenta.")
	}
	permisos = permisos.Normalizar()
	var nombre string
	var antes auth.Permisos
	err := s.pool.QueryRow(ctx, `WITH viejo AS (SELECT * FROM customer_people WHERE id = $1 AND customer_id = $2 FOR UPDATE)
		UPDATE customer_people p SET ver_precios = $3, hacer_pedidos = $4, ver_cuenta = $5, pagar = $6
		FROM viejo v JOIN "user" u ON u.id = v.user_id WHERE p.id = v.id
		RETURNING u.name, v.ver_precios, v.hacer_pedidos, v.ver_cuenta, v.pagar`,
		persona, c.ID, permisos.Precios, permisos.Pedidos, permisos.Cuenta, permisos.Pagar).
		Scan(&nombre, &antes.Precios, &antes.Pedidos, &antes.Cuenta, &antes.Pagar)
	if errors.Is(err, pgx.ErrNoRows) {
		return permisos, plataforma.NuevoProblema(http.StatusNotFound, "Esa persona no tiene acceso a tu cuenta.")
	}
	if err != nil {
		return permisos, err
	}
	if antes != permisos {
		bitacora.Anotar(ctx, sqlc.New(s.pool), slog.Default(), ses, sqlc.AccionAuditoriaEditar, "cliente", c.ID,
			"Cambió lo que puede hacer "+nombre+" en la cuenta web", map[string]any{"antes": antes, "despues": permisos})
	}
	return permisos, nil
}

// SacarAcceso borra a la persona de la cuenta y le corta las sesiones que la
// estaban viendo. Lo usan el titular (desdeElPanel false, con su cuenta) y
// el panel (con la ficha del cliente).
func (s *Servicio) SacarAcceso(ctx context.Context, ses *auth.Sesion, cliente, persona string, desdeElPanel bool) (string, error) {
	noEsta := plataforma.NuevoProblema(http.StatusNotFound, "Esa persona ya no tiene acceso.")
	if !plataforma.UUIDValido(cliente) || !plataforma.UUIDValido(persona) {
		return "", noEsta
	}
	var nombre, correo string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var usuario string
		err := tx.QueryRow(ctx, `DELETE FROM customer_people p USING "user" u
			WHERE p.id = $1 AND p.customer_id = $2 AND u.id = p.user_id RETURNING p.user_id, u.name, u.email`, persona, cliente).
			Scan(&usuario, &nombre, &correo)
		if errors.Is(err, pgx.ErrNoRows) {
			return noEsta
		}
		if err != nil {
			return err
		}
		// El link de la invitación, si todavía no lo usó, deja de servir.
		if err := auth.BorrarInvitacion(ctx, tx, usuario, persona); err != nil {
			return err
		}
		if err := auth.CerrarSesionesEnLaCuenta(ctx, tx, usuario, cliente); err != nil {
			return err
		}
		desc := "Le sacó el acceso a la cuenta web a " + nombre + " (" + correo + ")"
		if desdeElPanel {
			desc = "Desde el panel: " + desc
		}
		bitacora.Anotar(ctx, sqlc.New(tx), slog.Default(), ses, sqlc.AccionAuditoriaEliminar, "cliente", cliente, desc, nil)
		return nil
	})
	if err != nil {
		return "", err
	}
	return "Listo, " + nombre + " ya no entra a la cuenta.", nil
}

// quienDe es cómo se nombra en un aviso al panel a quien hizo algo: el
// cliente, o «Juan, de Carpintería López».
func quienDe(ctx context.Context, db auth.Consultor, c *Cliente) string {
	if c == nil {
		return ""
	}
	if c.persona == nil {
		return c.Nombre
	}
	var nombre string
	if err := db.QueryRow(ctx, `SELECT name FROM "user" WHERE id = $1`, *c.persona).Scan(&nombre); err != nil || strings.TrimSpace(nombre) == "" {
		return c.Nombre
	}
	return strings.TrimSpace(nombre) + ", de " + c.Nombre
}
