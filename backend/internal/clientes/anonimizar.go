package clientes

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/formato"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// Un cliente pide que se borren sus datos (Ley 25.326, art. 16; casos de la
// dueña, 20). No se puede borrar la ficha: las facturas, los recibos y los
// remitos se conservan por ley (diez años, la ley de procedimiento fiscal) y
// llevan sus datos de receptor congelados en el comprobante. Lo que se borra
// es todo lo demás que lo identifica:
//
//   - la ficha queda como «Cliente anonimizado», sin CUIT, correo, teléfono,
//     dirección, rubro ni notas, y sin sus direcciones ni su seguimiento;
//   - en sus pedidos, presupuestos y cortes, el nombre y el contacto;
//   - sus conversaciones de WhatsApp, enteras, con los archivos;
//   - sus inscripciones a eventos, su solicitud de profesional y el nombre
//     de sus reseñas;
//   - su cuenta web: nombre, correo y clave, y se le cierran las sesiones;
//   - su nombre en la bitácora de la ficha.
//
// El correo queda en la lista de bajas de los correos (bajas_de_correo):
// es la única forma de que no le vuelva a llegar una campaña si alguien
// lo carga de nuevo.
//
// Se pide antes que la cuenta corriente esté en cero y que no haya nada en
// curso (un pedido sin entregar, un corte en el taller): ahí todavía hace
// falta saber a quién se le entrega o se le cobra.

// NombreAnonimizado es el nombre con que queda la ficha.
const NombreAnonimizado = "Cliente anonimizado"

// PalabraDeConfirmacion es lo que hay que escribir para confirmar: un
// toque equivocado no puede borrar a nadie.
const PalabraDeConfirmacion = "BORRAR"

// Anonimizar borra los datos personales de un cliente. Devuelve el mensaje
// para la pantalla y los archivos de WhatsApp que quedaron sin conversación
// (los borra quien llama, después de la transacción).
func (s *Servicio) Anonimizar(ctx context.Context, ses *auth.Sesion, id, confirmacion string) (string, []string, error) {
	if !plataforma.UUIDValido(id) {
		return "", nil, plataforma.NuevoProblema(http.StatusNotFound, "Esa ficha ya no está.")
	}
	if strings.ToUpper(strings.TrimSpace(confirmacion)) != PalabraDeConfirmacion {
		return "", nil, mal("confirmacion", "Escribí "+PalabraDeConfirmacion+" para confirmar.")
	}
	var archivos []string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var nombre string
		var razon, correo, userID *string
		var anonimizado *time.Time
		err := tx.QueryRow(ctx, `SELECT nombre, razon_social, email, user_id, anonimizado_at FROM customers WHERE id = $1 FOR UPDATE`, id).
			Scan(&nombre, &razon, &correo, &userID, &anonimizado)
		if errors.Is(err, pgx.ErrNoRows) {
			return plataforma.NuevoProblema(http.StatusNotFound, "Esa ficha ya no está.")
		}
		if err != nil {
			return err
		}
		if anonimizado != nil {
			return mal("confirmacion", "Sus datos ya se borraron el "+anonimizado.In(argentina).Format("02/01/2006")+".")
		}
		if err := s.puedeAnonimizarse(ctx, tx, id, userID); err != nil {
			return err
		}

		// Los correos que tenía, a la lista de bajas: que no le llegue más
		// ninguna campaña.
		correos := []string{}
		if correo != nil && strings.TrimSpace(*correo) != "" {
			correos = append(correos, strings.ToLower(strings.TrimSpace(*correo)))
		}
		if userID != nil {
			var deLaCuenta string
			if err := tx.QueryRow(ctx, `SELECT email FROM "user" WHERE id = $1`, *userID).Scan(&deLaCuenta); err == nil && deLaCuenta != "" {
				correos = append(correos, strings.ToLower(strings.TrimSpace(deLaCuenta)))
			}
		}
		for _, c := range correos {
			if _, err := tx.Exec(ctx, `INSERT INTO bajas_de_correo (email, origen) VALUES ($1, 'ley-25326') ON CONFLICT (email) DO NOTHING`, c); err != nil {
				return err
			}
		}

		// Los archivos de sus conversaciones, para borrarlos del disco.
		filas, err := tx.Query(ctx, `SELECT m.media_url FROM whatsapp_mensajes m JOIN whatsapp_conversaciones c ON c.id = m.conversacion_id
			WHERE c.customer_id = $1 AND m.media_url IS NOT NULL`, id)
		if err != nil {
			return err
		}
		if archivos, err = pgx.CollectRows(filas, pgx.RowTo[string]); err != nil {
			return err
		}

		sentencias := []string{
			`UPDATE customers SET nombre = $2, razon_social = NULL, cuit = NULL, email = NULL, telefono = NULL, direccion = NULL,
				rubro = NULL, asesor = NULL, notas = NULL, motivo_bloqueo = NULL, anonimizado_at = now(), updated_at = now() WHERE id = $1`,
			`DELETE FROM addresses WHERE customer_id = $1`,
			`DELETE FROM customer_follow_ups WHERE customer_id = $1`,
			`UPDATE orders SET contacto_nombre = $2, contacto_email = NULL, contacto_telefono = NULL, direccion_entrega = NULL, notas = NULL
				WHERE customer_id = $1`,
			`UPDATE quotes SET contacto_nombre = $2, contacto_email = NULL, contacto_telefono = NULL, notas = NULL WHERE customer_id = $1`,
			`UPDATE cutting_orders SET contacto_nombre = $2, contacto_telefono = NULL, notas = NULL WHERE customer_id = $1`,
			// La conversación entera: los mensajes se van con ella (cascade).
			`DELETE FROM whatsapp_conversaciones WHERE customer_id = $1`,
			`UPDATE product_reviews SET nombre = $2 WHERE customer_id = $1`,
		}
		for _, q := range sentencias {
			if _, err := tx.Exec(ctx, q, losQueUsa(q, id, NombreAnonimizado)...); err != nil {
				return err
			}
		}
		// Lo que puede estar atado a la ficha o a la cuenta web.
		cuenta := ""
		if userID != nil {
			cuenta = *userID
		}
		porFichaOCuenta := []string{
			`UPDATE event_registrations SET nombre = $3, email = 'anonimizado-' || id::text, telefono = NULL, notas = NULL
				WHERE customer_id = $1 OR ($2 <> '' AND user_id = $2)`,
			`UPDATE professional_applications SET nombre = $3, razon_social = NULL, cuit = NULL, documento_numero = 'anonimizado-' || id::text,
				email = '', telefono = '', localidad = NULL, matricula = NULL, mensaje = NULL, red_social = NULL
				WHERE customer_id = $1 OR ($2 <> '' AND user_id = $2)`,
			`UPDATE campana_envios SET email = 'anonimizado-' || id::text, nombre = NULL WHERE customer_id = $1`,
		}
		for _, q := range porFichaOCuenta {
			if _, err := tx.Exec(ctx, q, losQueUsa(q, id, cuenta, NombreAnonimizado)...); err != nil {
				return err
			}
		}
		if userID != nil {
			cuentaWeb := []string{
				`UPDATE "user" SET name = $2, email = 'anonimizado-' || id || '@invalido.mjbj', image = NULL, email_verified = false,
					updated_at = (now() at time zone 'utc') WHERE id = $1`,
				`UPDATE profiles SET telefono = NULL, cuit = NULL, razon_social = NULL, rubro = NULL, notas = NULL, updated_at = now() WHERE user_id = $1`,
				`DELETE FROM account WHERE user_id = $1`,
				`DELETE FROM session WHERE user_id = $1`,
				`DELETE FROM push_subscriptions WHERE user_id = $1`,
				`DELETE FROM verification WHERE value LIKE '%:' || $1`,
			}
			for _, q := range cuentaWeb {
				if _, err := tx.Exec(ctx, q, losQueUsa(q, *userID, NombreAnonimizado)...); err != nil {
					return err
				}
			}
		}
		// Su nombre en la bitácora de la ficha: lo que se hizo queda, sin
		// decir a quién.
		for _, n := range []*string{&nombre, razon} {
			if n == nil || len([]rune(strings.TrimSpace(*n))) < 3 {
				continue
			}
			if _, err := tx.Exec(ctx, `UPDATE audit_log SET descripcion = replace(descripcion, $3, $2)
				WHERE entidad = 'cliente' AND entidad_id = $1`, id, NombreAnonimizado, strings.TrimSpace(*n)); err != nil {
				return err
			}
		}
		bitacora.Anotar(ctx, s.q.WithTx(tx), s.log, ses, sqlc.AccionAuditoriaEliminar, "cliente", id,
			"Borró los datos personales de un cliente a su pedido (Ley 25.326). Sus comprobantes quedan.", nil)
		return nil
	})
	if err != nil {
		return "", nil, err
	}
	return "Listo: sus datos personales se borraron. Las facturas, recibos y remitos quedan, como pide la ley.", archivos, nil
}

// losQueUsa son los argumentos hasta el último $n que nombra la consulta:
// pgx rechaza los que sobran.
func losQueUsa(q string, args ...any) []any {
	n := 0
	for i := len(args); i > 0; i-- {
		if strings.Contains(q, "$"+strconv.Itoa(i)) {
			n = i
			break
		}
	}
	return args[:n]
}

// puedeAnonimizarse: la cuenta en cero y nada en curso. Del personal no se
// borra desde acá: primero se le da la baja.
func (s *Servicio) puedeAnonimizarse(ctx context.Context, tx pgx.Tx, id string, userID *string) error {
	if userID != nil {
		var personal bool
		if err := tx.QueryRow(ctx, `SELECT exists(SELECT 1 FROM profiles WHERE user_id = $1 AND role = 'staff')`, *userID).Scan(&personal); err != nil {
			return err
		}
		if personal {
			return mal("confirmacion", "Es del personal: primero dalo de baja en Personal.")
		}
	}
	var saldo float64
	if err := tx.QueryRow(ctx, `SELECT coalesce(sum(monto), 0)::float8 FROM account_movements WHERE customer_id = $1`, id).Scan(&saldo); err != nil {
		return err
	}
	if saldo > 0.009 {
		return mal("confirmacion", "Debe "+formato.Moneda(saldo)+" en la cuenta corriente: primero hay que cancelarla.")
	}
	if saldo < -0.009 {
		return mal("confirmacion", "Tiene "+formato.Moneda(-saldo)+" a favor en la cuenta corriente: primero devolvéselo.")
	}
	var pedidos []string
	filas, err := tx.Query(ctx, `SELECT numero FROM orders WHERE customer_id = $1 AND estado NOT IN ('entregado', 'cancelado') ORDER BY created_at LIMIT 3`, id)
	if err != nil {
		return err
	}
	if pedidos, err = pgx.CollectRows(filas, pgx.RowTo[string]); err != nil {
		return err
	}
	if len(pedidos) > 0 {
		return mal("confirmacion", "Tiene pedidos sin entregar ("+strings.Join(pedidos, ", ")+"): entregalos o cancelalos primero.")
	}
	var cortes []string
	filas, err = tx.Query(ctx, `SELECT numero FROM cutting_orders WHERE customer_id = $1 AND estado IN ('en-cola', 'en-proceso', 'terminado') ORDER BY created_at LIMIT 3`, id)
	if err != nil {
		return err
	}
	if cortes, err = pgx.CollectRows(filas, pgx.RowTo[string]); err != nil {
		return err
	}
	if len(cortes) > 0 {
		return mal("confirmacion", "Tiene cortes sin retirar ("+strings.Join(cortes, ", ")+"): primero tienen que salir del taller.")
	}
	return nil
}
