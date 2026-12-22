package auth

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"mjbj/internal/plataforma"
)

// Personas con acceso a una cuenta de cliente (casos del portal y el
// reparto, 6; migración 01040).
//
// Una cuenta de cliente es una ficha de `customers`. Su titular es
// `customers.user_id`, y entra como siempre. Los demás (el empleado del
// carpintero, la otra arquitecta del estudio) están en `customer_people`,
// cada uno con su usuario y con lo que el titular le deja hacer.
//
// Una persona puede estar en varias cuentas: la suya, si compra para ella,
// y las de quienes la invitaron. Ve una por vez; la elegida queda en la
// sesión (`session.cuenta_id`) y, si no eligió, ve la suya, o la primera a
// la que la invitaron. **La cuenta se resuelve contra la base en cada
// pedido**: si el titular le saca el acceso, la próxima lectura ya no la
// encuentra, aunque la sesión siga viva.
//
// Todo lo del portal que antes buscaba «la ficha de user_id» pasa por
// CuentaDe: nunca se mezcla la cuenta de una persona con la de otra, y el
// id de la ficha nunca sale del navegador.

// Permisos son lo que el titular le deja hacer a una persona. El titular
// tiene todos.
type Permisos struct {
	// Precios: ver los precios de la lista de la cuenta (sin esto ve los del
	// público) y los importes de sus pedidos y presupuestos. Sin esto, la
	// persona sigue los pedidos sin ver cuánto salen (revisión de
	// seguridad, 22/12/2026: el permiso solo se miraba en el catálogo, y los
	// pedidos y presupuestos de la cuenta le mostraban la lista igual).
	Precios bool `json:"precios"`
	// Pedidos: hacer pedidos y presupuestos, aceptarlos, pedir cambios.
	Pedidos bool `json:"pedidos"`
	// Cuenta: ver la cuenta corriente, el saldo y los comprobantes.
	Cuenta bool `json:"cuenta"`
	// Pagar: pagar pedidos y la deuda.
	Pagar bool `json:"pagar"`
}

// PermisosPorDefecto son los de una persona recién invitada: lo que
// necesita quien retira y encarga (ver precios y pedir), sin la plata.
var PermisosPorDefecto = Permisos{Precios: true, Pedidos: true}

// Normalizar hace que los permisos tengan sentido juntos: quien pide ve lo
// que paga, quien paga ve lo que debe, y quien ve la cuenta (los importes
// de cada compra) ve los precios.
func (p Permisos) Normalizar() Permisos {
	if p.Pagar {
		p.Cuenta = true
	}
	if p.Pedidos || p.Cuenta {
		p.Precios = true
	}
	return p
}

var todos = Permisos{Precios: true, Pedidos: true, Cuenta: true, Pagar: true}

// Cuenta es la cuenta de cliente para la que actúa una sesión.
type Cuenta struct {
	ClienteID string   `json:"clienteId"`
	Nombre    string   `json:"nombre"`
	Titular   bool     `json:"titular"`
	Permisos  Permisos `json:"permisos"`
	// Elegida: es la que está viendo (en la lista de CuentasDe).
	Elegida bool `json:"elegida"`
}

// Puede es un atajo para los permisos.
func (c *Cuenta) Puede(permiso func(Permisos) bool) bool {
	return c != nil && permiso(c.Permisos)
}

// Los permisos, para Puede y Exigir.
var (
	VerPrecios     = func(p Permisos) bool { return p.Precios }
	HacerPedidos   = func(p Permisos) bool { return p.Pedidos }
	VerCuenta      = func(p Permisos) bool { return p.Cuenta }
	Pagar          = func(p Permisos) bool { return p.Pagar }
	NadaEnEspecial = func(Permisos) bool { return true }
)

// Consultor es lo que necesita CuentaDe: el pool o una transacción.
type Consultor interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// cuentasSQL son las cuentas de un usuario: la suya (titular) y aquellas en
// las que es persona y aceptó la invitación, solo de fichas activas. La
// primera es la que ve: la elegida ($2) si todavía puede verla; si no, la
// suya; si no, la más vieja de las que aceptó.
//
// Una invitación sin aceptar no cuenta (revisión de seguridad, 22/12/2026):
// valía desde que se creaba, y a quien no tenía ficha propia la cuenta del
// que lo invitó le quedaba por defecto sin haberla elegido, así que lo que
// compraba o presupuestaba quedaba a nombre de esa cuenta.
const cuentasSQL = `
	SELECT id, nombre, titular, ver_precios, hacer_pedidos, ver_cuenta, pagar FROM (
	  SELECT c.id::text, c.nombre, true AS titular, true AS ver_precios, true AS hacer_pedidos, true AS ver_cuenta, true AS pagar,
	         0 AS orden, c.created_at
	  FROM customers c WHERE c.user_id = $1 AND c.active
	  UNION ALL
	  SELECT c.id::text, c.nombre, false, p.ver_precios, p.hacer_pedidos, p.ver_cuenta, p.pagar, 1, p.created_at
	  FROM customer_people p JOIN customers c ON c.id = p.customer_id AND c.active
	  WHERE p.user_id = $1 AND c.user_id IS DISTINCT FROM $1 AND p.aceptada_at IS NOT NULL
	) t
	ORDER BY (id = $2::text) DESC, orden, created_at, id`

func leerCuentas(ctx context.Context, db Consultor, userID string, elegida *string) ([]Cuenta, error) {
	filas, err := db.Query(ctx, cuentasSQL, userID, elegida)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	out := []Cuenta{}
	for filas.Next() {
		var c Cuenta
		if err := filas.Scan(&c.ClienteID, &c.Nombre, &c.Titular, &c.Permisos.Precios, &c.Permisos.Pedidos,
			&c.Permisos.Cuenta, &c.Permisos.Pagar); err != nil {
			return nil, err
		}
		if c.Titular {
			c.Permisos = todos
		}
		out = append(out, c)
	}
	if len(out) > 0 {
		out[0].Elegida = true
	}
	return out, filas.Err()
}

// CuentaDe es la cuenta para la que actúa la sesión, o nil si no tiene
// ninguna (el personal, o quien todavía no compró).
func CuentaDe(ctx context.Context, db Consultor, ses *Sesion) (*Cuenta, error) {
	if ses == nil {
		return nil, nil
	}
	var c Cuenta
	err := db.QueryRow(ctx, cuentasSQL+` LIMIT 1`, ses.UserID, ses.CuentaElegida).Scan(&c.ClienteID, &c.Nombre, &c.Titular,
		&c.Permisos.Precios, &c.Permisos.Pedidos, &c.Permisos.Cuenta, &c.Permisos.Pagar)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if c.Titular {
		c.Permisos = todos
	}
	c.Elegida = true
	return &c, nil
}

// ClienteDeLaSesion es el id de la ficha para la que actúa la sesión si
// tiene el permiso, o nil. Es el reemplazo de «SELECT id FROM customers
// WHERE user_id = $1»: sin el permiso, es como si no tuviera cuenta.
func ClienteDeLaSesion(ctx context.Context, db Consultor, ses *Sesion, permiso func(Permisos) bool) (*string, error) {
	c, err := CuentaDe(ctx, db, ses)
	if err != nil || c == nil || !permiso(c.Permisos) {
		return nil, err
	}
	return &c.ClienteID, nil
}

// PersonaDe es el usuario que va en persona_user_id de lo que hace la
// sesión para la cuenta: nil si lo hace el titular (o sin cuenta).
func PersonaDe(c *Cuenta, ses *Sesion) *string {
	if c == nil || c.Titular || ses == nil {
		return nil
	}
	return &ses.UserID
}

// CuentasDe son todas las cuentas que puede ver la sesión; la primera es la
// que está viendo.
func CuentasDe(ctx context.Context, db Consultor, ses *Sesion) ([]Cuenta, error) {
	if ses == nil {
		return []Cuenta{}, nil
	}
	return leerCuentas(ctx, db, ses.UserID, ses.CuentaElegida)
}

// ErrSinPermiso es lo que lee quien intenta algo que el titular no le dejó.
var ErrSinPermiso = plataforma.NuevoProblema(http.StatusForbidden, "El titular de la cuenta no te dio permiso para esto. Pedíselo a él.")

// ExigirCuenta pide que la sesión actúe para una cuenta con el permiso.
func ExigirCuenta(ctx context.Context, db Consultor, permiso func(Permisos) bool) (*Sesion, *Cuenta, error) {
	ses, err := ExigirSesion(ctx)
	if err != nil {
		return nil, nil, err
	}
	c, err := CuentaDe(ctx, db, ses)
	if err != nil {
		return nil, nil, err
	}
	if c == nil {
		return nil, nil, plataforma.NuevoProblema(http.StatusNotFound, "Tu usuario todavía no tiene una cuenta de cliente.")
	}
	if !permiso(c.Permisos) {
		return nil, nil, ErrSinPermiso
	}
	return ses, c, nil
}

// ElegirCuenta cambia la cuenta que ve la sesión. Solo a una que puede ver:
// otra, 404 (no se confirma que exista).
func ElegirCuenta(ctx context.Context, db Consultor, ses *Sesion, cliente string) (*Cuenta, error) {
	if ses == nil || !plataforma.UUIDValido(cliente) {
		return nil, plataforma.NuevoProblema(http.StatusNotFound, "No encontramos esa cuenta.")
	}
	cuentas, err := leerCuentas(ctx, db, ses.UserID, &cliente)
	if err != nil {
		return nil, err
	}
	if len(cuentas) == 0 || cuentas[0].ClienteID != cliente {
		return nil, plataforma.NuevoProblema(http.StatusNotFound, "No encontramos esa cuenta.")
	}
	// La suya se guarda como nula: si mañana la ficha se vincula a otra,
	// sigue viendo la que corresponde.
	var guardar *string
	if !cuentas[0].Titular {
		guardar = &cliente
	}
	if _, err := db.Exec(ctx, `UPDATE session SET cuenta_id = $2, updated_at = (now() at time zone 'utc') WHERE token = $1`, ses.token, guardar); err != nil {
		return nil, err
	}
	ses.CuentaElegida = guardar
	return &cuentas[0], nil
}

// CerrarSesionesEnLaCuenta corta el acceso de una persona a una cuenta: borra
// las sesiones que la estaban viendo y, si no le queda otra cuenta, todas
// las suyas (no le queda nada que ver) y sus links sin usar. Lo llama quien
// borra la fila de customer_people, en la misma transacción.
func CerrarSesionesEnLaCuenta(ctx context.Context, db Consultor, userID, cliente string) error {
	if _, err := db.Exec(ctx, `DELETE FROM session WHERE user_id = $1 AND cuenta_id = $2`, userID, cliente); err != nil {
		return err
	}
	var leQueda bool
	if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM customers WHERE user_id = $1 AND active)
		OR EXISTS (SELECT 1 FROM customer_people WHERE user_id = $1)
		OR EXISTS (SELECT 1 FROM profiles WHERE user_id = $1 AND role = 'staff')`, userID).Scan(&leQueda); err != nil {
		return err
	}
	if leQueda {
		return nil
	}
	if _, err := db.Exec(ctx, `DELETE FROM session WHERE user_id = $1`, userID); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `DELETE FROM verification WHERE value = $1 OR value LIKE $1 || ':%'`, EnlaceInvitacion+":"+userID)
	return err
}
