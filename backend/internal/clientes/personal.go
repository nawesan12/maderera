package clientes

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// El personal (mes simulado, H006): alta, puesto y baja desde el panel, con
// la bitácora. La cuenta la maneja auth; acá va lo que la ata a la venta.
//
// **El vendedor nace con el alta.** «Vendedores» es la lista de nombres para
// las comisiones y la ficha del cliente, y no sabía nada de los usuarios: los
// vendedores del mes simulado no aparecían y la ficha solo ofrecía «Sin
// asignar». Quien entra con puesto de ventas queda también en esa lista, con
// su nombre (el índice único de sellers es por nombre: si ya estaba, se
// reactiva). Al darle la baja se desactiva: no se le asignan clientes nuevos,
// y los que tenía siguen a su nombre.

// Personal es la lista de la pantalla.
func (s *Servicio) Personal(ctx context.Context) ([]auth.Persona, error) {
	return auth.ListarPersonal(ctx, s.pool)
}

// AltaDePersonal da de alta a alguien. Devuelve el mensaje para la pantalla,
// el nombre y, si entra sin clave, el token del link con que la elige
// (recorrido, M4-006: la dueña tenía que inventarla y pasarla por WhatsApp).
//
// hasta es el último día de un empleado de temporada (casos, 54), o "".
func (s *Servicio) AltaDePersonal(ctx context.Context, ses *auth.Sesion, nombre, correo, clave string, rol sqlc.StaffRole, hasta string) (mensaje, quien, token string, err error) {
	ahora := time.Now()
	dia, err := auth.LeerHasta(hasta, ahora)
	if err != nil {
		return "", "", "", err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		id, conSuClave, err := auth.AltaDePersonal(ctx, tx, correo, nombre, clave, rol, ahora)
		if err != nil {
			return err
		}
		if dia != nil {
			if _, err := auth.FijarHasta(ctx, tx, nil, id, dia); err != nil {
				return err
			}
		}
		if err := tx.QueryRow(ctx, `SELECT name FROM "user" WHERE id = $1`, id).Scan(&quien); err != nil {
			return err
		}
		if rol == sqlc.StaffRoleVendedor {
			if err := vendedorDe(ctx, tx, quien); err != nil {
				return err
			}
		}
		mensaje = quien + " ya puede entrar."
		switch {
		case conSuClave:
			mensaje = quien + " ya puede entrar, con la contraseña que ya tenía."
		case clave == "":
			if token, err = auth.NuevoEnlace(ctx, tx, id, auth.EnlaceClavePersonal, auth.VenceClavePersonal, ahora); err != nil {
				return err
			}
			mensaje = "Falta que " + quien + " elija su contraseña con el link."
		}
		desc := "Dio de alta a " + quien + " en el personal (" + nombreDelPuesto(rol) + ")"
		if dia != nil {
			desc += " hasta el " + diaDeTemporada(*dia)
			mensaje += " Hasta el " + diaDeTemporada(*dia) + "."
		}
		bitacora.Anotar(ctx, s.q.WithTx(tx), s.log, ses, sqlc.AccionAuditoriaCrear, "usuario", id, desc, nil)
		return nil
	})
	return mensaje, quien, token, err
}

// CambiarPuesto cambia el rol de alguien del personal.
func (s *Servicio) CambiarPuesto(ctx context.Context, ses *auth.Sesion, id string, rol sqlc.StaffRole) (string, error) {
	var mensaje string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		quien, err := auth.CambiarPuesto(ctx, tx, ses, id, rol)
		if err != nil {
			return err
		}
		if rol == sqlc.StaffRoleVendedor {
			if err := vendedorDe(ctx, tx, quien); err != nil {
				return err
			}
		}
		mensaje = "Puesto de " + quien + " cambiado."
		bitacora.Anotar(ctx, s.q.WithTx(tx), s.log, ses, sqlc.AccionAuditoriaEditar, "usuario", id,
			"Cambió el puesto de "+quien+" a "+nombreDelPuesto(rol), nil)
		return nil
	})
	return mensaje, err
}

// BajaDePersonal saca a alguien del personal.
func (s *Servicio) BajaDePersonal(ctx context.Context, ses *auth.Sesion, id string) (string, error) {
	var mensaje string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		quien, err := auth.BajaDePersonal(ctx, tx, ses, id)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE sellers SET activo = false WHERE nombre = $1`, quien); err != nil {
			return err
		}
		mensaje = quien + " ya no entra al panel."
		bitacora.Anotar(ctx, s.q.WithTx(tx), s.log, ses, sqlc.AccionAuditoriaEliminar, "usuario", id,
			"Dio de baja a "+quien+" del personal", nil)
		return nil
	})
	return mensaje, err
}

// Bajas son los que se dieron de baja del personal, para volver a habilitarlos.
func (s *Servicio) Bajas(ctx context.Context) ([]auth.ExPersona, error) {
	return auth.ListarBajas(ctx, s.pool)
}

// Reactivar le devuelve a alguien dado de baja el puesto que tenía. Como en
// el alta, la contraseña la elige la persona con el link: la de antes se
// borró con la baja.
func (s *Servicio) Reactivar(ctx context.Context, ses *auth.Sesion, id string) (mensaje, quien, token, correo string, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var nombre string
		var rol sqlc.StaffRole
		correo, nombre, rol, err = auth.DatosDeBaja(ctx, tx, id)
		if err != nil {
			return err
		}
		ahora := time.Now()
		_, conSuClave, err := auth.AltaDePersonal(ctx, tx, correo, nombre, "", rol, ahora)
		if err != nil {
			return err
		}
		quien = nombre
		if rol == sqlc.StaffRoleVendedor {
			if err := vendedorDe(ctx, tx, quien); err != nil {
				return err
			}
		}
		// Si mientras tanto se puso una clave como cliente, entra con esa.
		mensaje = quien + " vuelve al personal, con la contraseña que ya tenía."
		if !conSuClave {
			if token, err = auth.NuevoEnlace(ctx, tx, id, auth.EnlaceClavePersonal, auth.VenceClavePersonal, ahora); err != nil {
				return err
			}
			mensaje = quien + " vuelve al personal. Falta que elija su contraseña con el link."
		}
		bitacora.Anotar(ctx, s.q.WithTx(tx), s.log, ses, sqlc.AccionAuditoriaEditar, "usuario", id,
			"Volvió a dar de alta a "+quien+" en el personal ("+nombreDelPuesto(rol)+")", nil)
		return nil
	})
	return mensaje, quien, token, correo, err
}

// BlanquearClave le borra la contraseña a alguien del personal, le cierra las
// sesiones y devuelve el link con que elige una nueva (también va a su
// correo). Antes, quien se olvidaba la clave dependía del programador.
func (s *Servicio) BlanquearClave(ctx context.Context, ses *auth.Sesion, id string) (mensaje, quien, token, correo string, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if quien, err = auth.BlanquearClave(ctx, tx, ses, id); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT email FROM "user" WHERE id = $1`, id).Scan(&correo); err != nil {
			return err
		}
		if token, err = auth.NuevoEnlace(ctx, tx, id, auth.EnlaceClavePersonal, auth.VenceClavePersonal, time.Now()); err != nil {
			return err
		}
		mensaje = "La contraseña de " + quien + " ya no sirve. Falta que elija una nueva con el link."
		bitacora.Anotar(ctx, s.q.WithTx(tx), s.log, ses, sqlc.AccionAuditoriaEditar, "usuario", id,
			"Blanqueó la contraseña de "+quien, nil)
		return nil
	})
	return mensaje, quien, token, correo, err
}

// BorrarPIN le saca el PIN de autorización a otro administrador.
func (s *Servicio) BorrarPIN(ctx context.Context, ses *auth.Sesion, id string) (string, error) {
	var mensaje string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		quien, err := auth.BorrarPIN(ctx, tx, ses, id)
		if err != nil {
			return err
		}
		mensaje = "PIN de " + quien + " borrado: lo vuelve a cargar desde su nombre, arriba a la derecha."
		bitacora.Anotar(ctx, s.q.WithTx(tx), s.log, ses, sqlc.AccionAuditoriaEditar, "usuario", id,
			"Borró el PIN de autorización de "+quien, nil)
		return nil
	})
	return mensaje, err
}

// vendedorDe deja a la persona en la lista de vendedores, activa.
func vendedorDe(ctx context.Context, tx pgx.Tx, nombre string) error {
	_, err := tx.Exec(ctx, `INSERT INTO sellers (nombre, tipo) VALUES ($1, 'salon')
		ON CONFLICT (nombre) DO UPDATE SET activo = true`, nombre)
	return err
}

// nombreDelPersonal es el nombre de alguien del personal (404 si no es).
func (s *Servicio) nombreDelPersonal(ctx context.Context, id string) (string, error) {
	var nombre string
	err := s.pool.QueryRow(ctx, `SELECT u.name FROM "user" u JOIN profiles p ON p.user_id = u.id
		WHERE u.id = $1 AND p.role = 'staff'`, id).Scan(&nombre)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", plataforma.NuevoProblema(http.StatusNotFound, "No es del personal.")
	}
	return nombre, err
}

// SesionesDePersonal: dónde tiene el panel abierto (casos, 51). La sesión de
// quien mira, si es la suya, va marcada.
func (s *Servicio) SesionesDePersonal(ctx context.Context, ses *auth.Sesion, id string) ([]auth.SesionAbierta, error) {
	if _, err := s.nombreDelPersonal(ctx, id); err != nil {
		return nil, err
	}
	token := ""
	if id == ses.UserID {
		token = ses.Token()
	}
	return auth.SesionesDe(ctx, s.pool, id, token, time.Now())
}

// CerrarSesionesDePersonal cierra todas sus sesiones: el teléfono perdido o
// robado deja de abrir el panel en el próximo toque. A uno mismo le deja la
// de esta pantalla.
func (s *Servicio) CerrarSesionesDePersonal(ctx context.Context, ses *auth.Sesion, id string) (string, error) {
	nombre, err := s.nombreDelPersonal(ctx, id)
	if err != nil {
		return "", err
	}
	token := ""
	if id == ses.UserID {
		token = ses.Token()
	}
	n, err := auth.CerrarSesionesDe(ctx, s.pool, id, token)
	if err != nil {
		return "", err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "usuario", id,
		"Cerró las sesiones de "+nombre+" ("+strconv.FormatInt(n, 10)+")", nil)
	if n == 0 {
		return nombre + " no tenía otras sesiones abiertas.", nil
	}
	if n == 1 {
		return "Se cerró 1 sesión de " + nombre + ".", nil
	}
	return "Se cerraron " + strconv.FormatInt(n, 10) + " sesiones de " + nombre + ".", nil
}

// CerrarSesionDePersonal cierra una sola.
func (s *Servicio) CerrarSesionDePersonal(ctx context.Context, ses *auth.Sesion, id, sesion string) (string, error) {
	nombre, err := s.nombreDelPersonal(ctx, id)
	if err != nil {
		return "", err
	}
	cerro, err := auth.CerrarSesionDe(ctx, s.pool, id, sesion)
	if err != nil {
		return "", err
	}
	if !cerro {
		return "", plataforma.NuevoProblema(http.StatusNotFound, "Esa sesión ya estaba cerrada.")
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "usuario", id, "Cerró una sesión de "+nombre, nil)
	return "Sesión cerrada.", nil
}

// diaDeTemporada: «2027-03-15» es «15/03/2027».
func diaDeTemporada(d string) string {
	if len(d) != 10 {
		return d
	}
	return d[8:10] + "/" + d[5:7] + "/" + d[0:4]
}

// FijarHasta pone o saca el último día de alguien del personal (casos, 54).
func (s *Servicio) FijarHasta(ctx context.Context, ses *auth.Sesion, id, hasta string) (string, error) {
	dia, err := auth.LeerHasta(hasta, time.Now())
	if err != nil {
		return "", err
	}
	var mensaje string
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		quien, err := auth.FijarHasta(ctx, tx, ses, id, dia)
		if err != nil {
			return err
		}
		desc := "Le sacó la fecha de baja a " + quien
		mensaje = quien + " queda sin fecha."
		if dia != nil {
			desc = "Puso que " + quien + " entra hasta el " + diaDeTemporada(*dia)
			mensaje = quien + " entra hasta el " + diaDeTemporada(*dia) + "."
		}
		bitacora.Anotar(ctx, s.q.WithTx(tx), s.log, ses, sqlc.AccionAuditoriaEditar, "usuario", id, desc, nil)
		return nil
	})
	return mensaje, err
}

// nombreDelPuesto es el puesto como lo dice la pantalla de Personal (los
// rótulos de lib/roles.ts): la bitácora decía «(deposito)» y «a vendedor»
// (objeciones de la dueña, 21/12).
func nombreDelPuesto(rol sqlc.StaffRole) string {
	switch rol {
	case sqlc.StaffRoleAdmin:
		return "Administración"
	case sqlc.StaffRoleVendedor:
		return "Ventas"
	case sqlc.StaffRoleDeposito:
		return "Depósito"
	case sqlc.StaffRoleAserradero:
		return "Aserradero"
	case sqlc.StaffRoleContador:
		return "Contador"
	}
	return string(rol)
}
