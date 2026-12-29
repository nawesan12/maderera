package pagos

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/formato"
	"mjbj/internal/jsmath"
	"mjbj/internal/sqlc"
	"mjbj/internal/ventas/fragmentos"
)

// ComprobanteRecibido es la foto o el PDF de una transferencia que el
// cliente mandó por WhatsApp, y que alguien de la bandeja carga en el
// pedido (migración 01100).
type ComprobanteRecibido struct {
	Pedido    string // id del pedido
	Importe   float64
	Archivo   *Archivo
	MensajeID string       // whatsapp_mensajes.id
	Sesion    *auth.Sesion // quién lo cargó
}

// CargarComprobanteRecibido deja la transferencia en revisión, como la que
// sube el cliente desde la página del pedido (SubirComprobante): el mismo
// archivo privado, el mismo estado, y la acredita o la rechaza quien
// concilia. Lo distinto es que la carga una persona del panel, con el
// importe que confirmó, y queda quién fue y de qué mensaje salió.
//
// Quién puede elegir qué pedido (nunca uno de otro teléfono) lo decide la
// bandeja antes de llamar acá.
func (s *Servicio) CargarComprobanteRecibido(ctx context.Context, x Extras, c ComprobanteRecibido) (string, error) {
	if c.Sesion == nil {
		return "", fallo("Entrá de nuevo al panel.")
	}
	if err := revisarArchivo(c.Archivo); err != nil {
		return "", err
	}
	// Lo carga la casa: sin el tope del portal, pero con techo. Un NaN o un
	// infinito pasaban el «< 0,01» y rompían el insert (o guardaban «NaN»),
	// y un cero de más se cargaba igual (revisión de seguridad del 29/12).
	if m := importeDeLaCasa(c.Importe); m != "" {
		return "", fallo(m)
	}
	importe := jsmath.Redondear2(c.Importe)
	url, err := s.guardar(x, c.Archivo)
	if err != nil {
		return "", err
	}
	var pagoID, numero string
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var cliente *string
		var sePuede bool
		var falta float64
		// El pedido bloqueado: dos comprobantes a la vez no pasan los dos el
		// tope de lo que falta.
		err := tx.QueryRow(ctx, `SELECT o.numero, o.customer_id FROM orders o WHERE o.id = $1 FOR NO KEY UPDATE`, c.Pedido).Scan(&numero, &cliente)
		if errors.Is(err, pgx.ErrNoRows) {
			return fallo("No encontramos ese pedido.")
		}
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT `+fragmentos.SePuedeInformarTransferencia+`, (`+fragmentos.FaltaPagarPorTransferencia+`)::float8 FROM orders o WHERE o.id = $1`, c.Pedido).
			Scan(&sePuede, &falta); err != nil {
			return err
		}
		if !sePuede || falta < 0.01 {
			return fallo("El pedido " + numero + " no tiene nada para pagar por transferencia: ya está pagado, cancelado o con el pago en revisión.")
		}
		// Por más de lo que falta se carga igual: es lo que transfirió. Al
		// acreditarla, lo de más le queda a favor al cliente o se le
		// devuelve (deMasDeLaTransferencia). Antes no se podía cargar.
		err = tx.QueryRow(ctx, `
			INSERT INTO payments (order_id, customer_id, tipo, proveedor, medio, monto, estado, comprobante_url, created_by_user_id, whatsapp_mensaje_id)
			VALUES ($1, $2, 'pedido', 'transferencia', 'transferencia', $3::numeric, 'en_revision', $4, $5, $6)
			RETURNING id`,
			c.Pedido, cliente, jsmath.Fijo2(importe), url, c.Sesion.UserID, c.MensajeID).Scan(&pagoID)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return fallo("Ese mensaje ya se cargó como comprobante.")
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE orders SET estado_pago = 'pendiente', updated_at = now() WHERE id = $1`, c.Pedido)
		return err
	})
	if err != nil {
		// El archivo ya no lo usa nadie.
		_ = x.Disco.Borrar(url)
		return "", err
	}
	bitacora.Anotar(ctx, sqlc.New(s.pool), s.log, c.Sesion, sqlc.AccionAuditoriaCrear, "pago", pagoID,
		"Cargó el comprobante de "+formato.Importe(importe)+" del pedido "+numero+" que llegó por WhatsApp", nil)
	return pagoID, nil
}
