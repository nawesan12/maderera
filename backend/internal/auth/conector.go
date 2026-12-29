package auth

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/sqlc"
)

// Lo que necesita el conector de Claude (internal/conector): probar la clave
// del panel sin abrir una sesión del navegador, y armar la sesión de quien
// autorizó una conexión con su perfil de hoy.

// Credenciales verifica el correo y la clave, como Entrar, pero no abre una
// sesión ni escribe cookies: el conector entrega su propio token. Tarda lo
// mismo exista o no el correo.
func (s *Servicio) Credenciales(ctx context.Context, correo, clave string) (*Sesion, error) {
	fila, err := s.q.CuentaConClave(ctx, normalizarCorreo(correo))
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && fila.Password == nil) {
		_, _ = verificarClave(hashDeRelleno, clave)
		return nil, ErrCredenciales
	}
	if err != nil {
		return nil, err
	}
	ok, err := verificarClave(*fila.Password, clave)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrCredenciales
	}
	return s.SesionDelUsuario(ctx, fila.ID)
}

// SesionDelUsuario es la sesión de una persona con el perfil que tiene
// ahora: si la dieron de baja del personal o le cambiaron el puesto, el
// conector lo ve en el pedido siguiente. Nil si el usuario no existe.
func (s *Servicio) SesionDelUsuario(ctx context.Context, userID string) (*Sesion, error) {
	ses := &Sesion{UserID: userID, Rol: sqlc.UserRoleCliente}
	var rol *sqlc.UserRole
	err := s.pool.QueryRow(ctx, `SELECT u.name, u.email, p.role, p.staff_role, p.price_list_id
		FROM "user" u LEFT JOIN profiles p ON p.user_id = u.id WHERE u.id = $1`, userID).
		Scan(&ses.Nombre, &ses.Correo, &rol, &ses.RolStaff, &ses.ListaPrecio)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if rol != nil {
		ses.Rol = *rol
	}
	return ses, nil
}
