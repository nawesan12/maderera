package portal

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/plataforma"
	"mjbj/internal/push"
	"mjbj/internal/sqlc"
)

// Lo que el cliente pide desde el seguimiento de un pedido (casos, 30):
// cambiar la dirección de entrega o cancelarlo, mientras no salió. No toca
// el pedido: le llega al personal, que lo resuelve desde la ficha. La
// cancelación de un pedido pagado va por «Cancelar pedido», que hace el
// reintegro (decisión del 19/11: primero el reintegro, y solo quien maneja
// plata); al cancelarlo, la solicitud queda hecha sola.

// Solicitud es una de esas peticiones.
type Solicitud struct {
	ID         string     `json:"id"`
	Tipo       string     `json:"tipo"`
	Direccion  *string    `json:"direccion"`
	Motivo     *string    `json:"motivo"`
	Estado     string     `json:"estado"`
	CreatedAt  time.Time  `json:"createdAt"`
	ResueltaAt *time.Time `json:"resueltaAt"`
}

// estadosQueNoSalieron son los del pedido en que todavía se puede cambiar.
var estadosQueNoSalieron = map[string]bool{"pendiente": true, "preparando": true, "listo": true}

// SePuedeCambiar dice si el pedido todavía no salió: ni en camino, ni
// entregado (tampoco en parte), ni cancelado.
func (s *Servicio) sePuedeCambiar(ctx context.Context, orderID, estado string) (bool, error) {
	if !estadosQueNoSalieron[estado] {
		return false, nil
	}
	var salio bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM deliveries WHERE order_id = $1 AND estado = 'entregada')`, orderID).Scan(&salio)
	return !salio, err
}

// SolicitudesDe son las del pedido, la más nueva primero.
func (s *Servicio) SolicitudesDe(ctx context.Context, orderID string) ([]Solicitud, error) {
	filas, err := s.pool.Query(ctx, `SELECT id, tipo, direccion, motivo, estado, created_at, resuelta_at
		FROM pedido_solicitudes WHERE order_id = $1 ORDER BY created_at DESC LIMIT 10`, orderID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(filas, pgx.RowToStructByPos[Solicitud])
}

// Solicitar guarda lo que pide el cliente: lo autoriza lo mismo que ver el
// seguimiento (el token del enlace o la sesión del dueño). El personal no
// pide: resuelve. Una persona de la cuenta que entra con su sesión pide
// solo con permiso de hacer pedidos (revisión de seguridad, 22/12/2026:
// quien solo sigue los pedidos cancelaba o cambiaba la dirección).
func (s *Servicio) Solicitar(ctx context.Context, ses *auth.Sesion, numero, token, tipo, direccion, motivo string) (string, error) {
	if ses != nil && ses.EsStaff() && token == "" {
		return "", ErrNoEsta
	}
	p, c, err := s.seguir(ctx, ses, numero, token)
	if err != nil {
		return "", err
	}
	if c != nil && !c.Puede(auth.HacerPedidos) {
		return "", auth.ErrSinPermiso
	}
	direccion, motivo = strings.TrimSpace(direccion), strings.TrimSpace(motivo)
	switch tipo {
	case "direccion":
		if p.TipoEntrega != "envio" {
			return "", plataforma.Invalido(map[string]string{"tipo": "Este pedido es para retirar: no lleva dirección."})
		}
		if plataforma.LargoJS(direccion) < 6 {
			return "", plataforma.Invalido(map[string]string{"direccion": "Escribí la dirección nueva: calle, número y localidad."})
		}
		if plataforma.LargoJS(direccion) > 200 {
			return "", plataforma.Invalido(map[string]string{"direccion": "La dirección es muy larga."})
		}
	case "cancelar":
		direccion = ""
	default:
		return "", plataforma.Invalido(map[string]string{"tipo": "No entendimos qué querés cambiar."})
	}
	if plataforma.LargoJS(motivo) > 300 {
		return "", plataforma.Invalido(map[string]string{"motivo": "El comentario es muy largo."})
	}
	puede, err := s.sePuedeCambiar(ctx, p.ID, p.Estado)
	if err != nil {
		return "", err
	}
	if !puede {
		return "", plataforma.Invalido(map[string]string{"tipo": "El pedido ya salió: escribinos por WhatsApp y lo vemos."})
	}
	var dir, mot *string
	if direccion != "" {
		dir = &direccion
	}
	if motivo != "" {
		mot = &motivo
	}
	// Pedirlo de nuevo corrige la abierta (el índice deja una por tipo).
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO pedido_solicitudes (order_id, tipo, direccion, motivo) VALUES ($1, $2, $3, $4)
		ON CONFLICT (order_id, tipo) WHERE estado = 'pendiente'
		DO UPDATE SET direccion = EXCLUDED.direccion, motivo = EXCLUDED.motivo, created_at = now()`,
		p.ID, tipo, dir, mot); err != nil {
		return "", err
	}
	que := "cancelar el pedido"
	if tipo == "direccion" {
		que = "cambiar la dirección a «" + direccion + "»"
	}
	bitacora.AnotarDelSistema(ctx, sqlc.New(s.pool), slog.Default(), sqlc.AccionAuditoriaEditar, "pedido", p.ID,
		p.Cliente+" pidió "+que+" desde el seguimiento de "+p.Numero)
	if s.push != nil {
		titulo := "Quiere cancelar · " + p.Numero
		if tipo == "direccion" {
			titulo = "Cambio de dirección · " + p.Numero
		}
		go s.push.Avisar(context.WithoutCancel(ctx), push.Aviso{
			Titulo: titulo, Cuerpo: p.Cliente + " pidió " + que + ".",
			URL: "/admin/pedidos/" + p.ID, Pantalla: "/admin/pedidos", Etiqueta: "pedido_solicitud",
		})
	}
	if tipo == "direccion" {
		return "Listo, le avisamos al local. Te confirmamos el cambio por WhatsApp o por correo.", nil
	}
	if p.EstadoPago == "pagado" {
		return "Listo, le avisamos al local. Cuando lo cancelemos te devolvemos la plata por el mismo medio y te avisamos.", nil
	}
	return "Listo, le avisamos al local. Te confirmamos la cancelación por WhatsApp o por correo.", nil
}

// ErrSolicitudCerrada es la que ya se resolvió.
var ErrSolicitudCerrada = errors.New("la solicitud ya se resolvió")

// ResolverSolicitud la cierra desde la ficha del pedido: «aplicar» pone la
// dirección nueva en el pedido; «hecha» y «descartada» solo la cierran.
func (s *Servicio) ResolverSolicitud(ctx context.Context, ses *auth.Sesion, orderID, id, accion string) (string, error) {
	estado := map[string]string{"aplicar": "hecha", "hecha": "hecha", "descartar": "descartada"}[accion]
	if estado == "" {
		return "", plataforma.Invalido(map[string]string{"accion": "No entendimos qué hacer con el pedido del cliente."})
	}
	var msg string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var tipo, numero string
		var direccion *string
		err := tx.QueryRow(ctx, `UPDATE pedido_solicitudes ps SET estado = $3, resuelta_at = now(), resuelta_por = $4
			FROM orders o WHERE ps.id = $1 AND ps.order_id = $2 AND o.id = ps.order_id AND ps.estado = 'pendiente'
			RETURNING ps.tipo, ps.direccion, o.numero`, id, orderID, estado, ses.UserID).Scan(&tipo, &direccion, &numero)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrSolicitudCerrada
		}
		if err != nil {
			return err
		}
		switch {
		case accion == "aplicar" && tipo == "direccion" && direccion != nil:
			if _, err := tx.Exec(ctx, `UPDATE orders SET direccion_entrega = $2, updated_at = now() WHERE id = $1`, orderID, *direccion); err != nil {
				return err
			}
			msg = "Listo: el pedido va a «" + *direccion + "». Avisale al cliente."
			bitacora.Anotar(ctx, sqlc.New(tx), slog.Default(), ses, sqlc.AccionAuditoriaEditar, "pedido", orderID,
				"Dirección de entrega de "+numero+" cambiada a pedido del cliente: "+*direccion, nil)
		case estado == "descartada":
			msg = "Listo, quedó descartado. Avisale al cliente por qué."
			bitacora.Anotar(ctx, sqlc.New(tx), slog.Default(), ses, sqlc.AccionAuditoriaEditar, "pedido", orderID,
				"Pedido del cliente descartado en "+numero, nil)
		default:
			msg = "Listo, quedó resuelto."
			bitacora.Anotar(ctx, sqlc.New(tx), slog.Default(), ses, sqlc.AccionAuditoriaEditar, "pedido", orderID,
				"Pedido del cliente resuelto en "+numero, nil)
		}
		return nil
	})
	if errors.Is(err, ErrSolicitudCerrada) {
		return "", plataforma.Invalido(map[string]string{"accion": "Eso ya lo resolvió alguien. Recargá la página."})
	}
	return msg, err
}
