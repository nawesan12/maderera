package pedidos

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/sqlc"
)

// UnirLoDelCorreo pasa a la ficha de la cuenta los pedidos y presupuestos
// sin cliente hechos con su correo (17/12/2026). Lo llama auth al verificar
// el correo por primera vez (auth.AlVerificar), en la misma transacción:
// hasta acá los unía el local a mano (UnirAFicha), y la persona que se
// creaba la cuenta no veía su pedido.
//
// **Solo con el correo verificado.** Con uno sin verificar, cualquiera que
// se registrara con un correo ajeno se quedaba con los pedidos de otro.
//
// Las reglas son las de UnirAFicha: va a la ficha de la cuenta (la más
// vieja activa, si tiene varias), con su vendedor si el pedido no tenía, y
// sus pagos y cortes sin cliente van con él. Un pedido con recibos o
// comprobantes no se mueve: esos papeles ya salieron sin cliente y lo mira
// una persona, como desde el panel. Cada unión queda en la bitácora.
func UnirLoDelCorreo(log *slog.Logger) auth.AlVerificar {
	return func(ctx context.Context, tx pgx.Tx, ses *auth.Sesion) error {
		correo := strings.TrimSpace(ses.Correo)
		if correo == "" {
			return nil
		}
		var ficha, nombre string
		var vendedor, telefono *string
		err := tx.QueryRow(ctx, `SELECT id, nombre, seller_id::text, nullif(trim(telefono), '') FROM customers
			WHERE user_id = $1 AND active ORDER BY created_at, id LIMIT 1`, ses.UserID).Scan(&ficha, &nombre, &vendedor, &telefono)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		type unido struct{ tabla, id, numero string }
		var unidos []unido
		leer := func(sql string, tabla string) error {
			filas, err := tx.Query(ctx, sql, correo)
			if err != nil {
				return err
			}
			defer filas.Close()
			for filas.Next() {
				u := unido{tabla: tabla}
				if err := filas.Scan(&u.id, &u.numero); err != nil {
					return err
				}
				unidos = append(unidos, u)
			}
			return filas.Err()
		}
		if err := leer(`SELECT o.id, o.numero FROM orders o
			WHERE o.customer_id IS NULL AND o.contacto_email IS NOT NULL AND lower(trim(o.contacto_email)) = lower($1)
			  AND NOT EXISTS (SELECT 1 FROM receipts r WHERE r.order_id = o.id)
			  AND NOT EXISTS (SELECT 1 FROM invoices f WHERE f.order_id = o.id)
			ORDER BY o.created_at FOR NO KEY UPDATE OF o`, "orders"); err != nil {
			return err
		}
		if err := leer(`SELECT q.id, q.numero FROM quotes q
			WHERE q.customer_id IS NULL AND q.contacto_email IS NOT NULL AND lower(trim(q.contacto_email)) = lower($1)
			ORDER BY q.created_at FOR UPDATE OF q`, "quotes"); err != nil {
			return err
		}
		q := sqlc.New(tx)
		for _, u := range unidos {
			if _, err := tx.Exec(ctx, `UPDATE `+u.tabla+` SET customer_id = $2, seller_id = coalesce(seller_id, $3::uuid), updated_at = now() WHERE id = $1`,
				u.id, ficha, vendedor); err != nil {
				return err
			}
			entidad := "pedido"
			if u.tabla == "quotes" {
				entidad = "presupuesto"
				// Como al unirlo a mano: el nombre y el teléfono de la ficha.
				if _, err := tx.Exec(ctx, `UPDATE quotes SET contacto_nombre = $2, contacto_telefono = coalesce($3, contacto_telefono) WHERE id = $1`,
					u.id, nombre, telefono); err != nil {
					return err
				}
			} else {
				if _, err := tx.Exec(ctx, `UPDATE payments SET customer_id = $2, updated_at = now() WHERE order_id = $1 AND customer_id IS NULL`, u.id, ficha); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `UPDATE cutting_orders SET customer_id = $2, updated_at = now() WHERE order_id = $1 AND customer_id IS NULL`, u.id, ficha); err != nil {
					return err
				}
			}
			bitacora.Anotar(ctx, q, log, ses, sqlc.AccionAuditoriaEditar, entidad, u.id,
				"Unió "+u.numero+" a la ficha de "+nombre+" al confirmar su correo (era sin cliente, con ese correo)",
				map[string]any{"customerId": ficha, "correo": correo})
		}
		return nil
	}
}
