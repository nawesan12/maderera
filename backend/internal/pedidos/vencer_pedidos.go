package pedidos

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/bitacora"
	"mjbj/internal/cola"
	"mjbj/internal/sqlc"
)

// Los pedidos de la tienda y del bot que nadie paga (revisión de seguridad,
// 22/12/2026). Quedaban «pendiente» con la mercadería reservada para
// siempre: con armar pedidos y no pagarlos se dejaba al sitio sin stock. El
// worker los cancela pasado el plazo con la misma cancelación del panel
// (cancelarEnTx: libera la reserva, deja el historial y cierra lo que el
// cliente había pedido cambiar), los marca vencidos y le avisa al cliente.
//
// Qué vence:
//   - Lo que se paga antes de preparar (Mercado Pago, que es lo del bot, y
//     la transferencia) a las PEDIDOS_VENCEN_HORAS (48 de arranque).
//   - Lo que se paga al retirar en el local (efectivo, débito), a las
//     PEDIDOS_AL_RETIRAR_VENCEN_HORAS (una semana; 0 = nunca): es una
//     compra que el cliente piensa pagar en el mostrador, pero tampoco
//     puede reservar para siempre.
//
// Qué no vence nunca:
//   - Lo que cargó el personal: el mostrador, el teléfono, el presupuesto
//     pasado a pedido (origen distinto de «tienda») o un pedido de la tienda
//     armado por alguien del personal.
//   - La cuenta corriente y los pedidos mayoristas de Moldava: se cobran
//     después, por la cuenta.
//   - Lo que ya empezó a pagarse: un pago en revisión (el comprobante o la
//     transferencia informada), uno pendiente de Mercado Pago (un pago en
//     efectivo en un Rapipago que todavía no se acreditó), uno aprobado o
//     un cobro parcial.
//   - Lo que alguien del local ya movió: un pedido en preparación o más
//     adelante ya no está «pendiente».
//   - Lo que tiene un corte en el taller: cortado o no, lo resuelve una
//     persona.
//
// No hay recordatorio antes de vencer: no existe un aviso de «tu pedido
// está por vencer» (ni correo ni plantilla de WhatsApp) y no se inventa uno.

// ConfigVencimiento son los plazos, en horas.
type ConfigVencimiento struct {
	Horas          int `env:"PEDIDOS_VENCEN_HORAS" envDefault:"48"`
	HorasAlRetirar int `env:"PEDIDOS_AL_RETIRAR_VENCEN_HORAS" envDefault:"168"`
}

// NotaDeVencido es lo que queda en el historial del pedido (lo lee el panel).
func NotaDeVencido(horas int) string {
	return "Venció sin pagar a las " + strconv.Itoa(horas) + " h: se canceló solo y la mercadería volvió a estar disponible."
}

// Vencido es un pedido que el worker canceló.
type Vencido struct {
	ID, Numero string
}

// candidatosAVencer: los pedidos que vencieron, el más viejo primero. La
// misma condición se vuelve a mirar con la fila bloqueada (sigueVenciendo).
const candidatosAVencer = `
	SELECT o.id::text FROM orders o
	WHERE o.estado = 'pendiente' AND o.estado_pago = 'pendiente' AND o.origen = 'tienda' AND NOT o.mayorista
	  AND o.vencido_at IS NULL
	  AND ((o.medio_pago IN ('mercado_pago', 'transferencia') AND o.created_at < $1)
	    OR ($3 AND o.medio_pago IN ('efectivo', 'debito', 'credito') AND o.created_at < $2))
	  AND NOT EXISTS (SELECT 1 FROM profiles pr WHERE pr.user_id = o.created_by_user_id AND pr.role = 'staff')
	  AND NOT EXISTS (SELECT 1 FROM payments p WHERE p.order_id = o.id
	    AND p.estado IN ('pendiente', 'en_revision', 'aprobado', 'reintegrado'))
	  AND NOT EXISTS (SELECT 1 FROM receipts r WHERE r.order_id = o.id AND r.estado = 'emitido')
	  AND NOT EXISTS (SELECT 1 FROM cutting_orders c WHERE c.order_id = o.id AND c.estado <> 'cancelado')`

// errYaNoVence: entre la búsqueda y el candado, el pedido se pagó, se movió
// o lo canceló una persona. No es un error: se saltea.
var errYaNoVence = errors.New("ya no vence")

// VencerSinPagar cancela los pedidos vencidos y devuelve cuáles. Uno que no
// se pudo cancelar (un mes cerrado, por ejemplo) se saltea y queda para la
// próxima vuelta, sin frenar a los demás.
func (s *Servicio) VencerSinPagar(ctx context.Context, cfg ConfigVencimiento) ([]Vencido, error) {
	if cfg.Horas <= 0 {
		return nil, nil
	}
	ahora := s.ahora()
	limite := ahora.Add(-time.Duration(cfg.Horas) * time.Hour)
	limiteAlRetirar := ahora.Add(-time.Duration(cfg.HorasAlRetirar) * time.Hour)
	filas, err := s.pool.Query(ctx, candidatosAVencer+` ORDER BY o.created_at LIMIT 200`, limite, limiteAlRetirar, cfg.HorasAlRetirar > 0)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(filas, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	var vencidos []Vencido
	for _, id := range ids {
		var numero, nota string
		err := s.enTransaccion(ctx, func(tx pgx.Tx) error {
			var horas int
			_, err := cancelarEnTx(ctx, tx, nil, id, &nota, func(p *filaDePedido) error {
				// Con la fila bloqueada: lo que la hacía vencer sigue igual.
				var sigue bool
				var alRetirar bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS (`+candidatosAVencer+` AND o.id = $4), o.medio_pago::text NOT IN ('mercado_pago', 'transferencia')
					FROM orders o WHERE o.id = $4`, limite, limiteAlRetirar, cfg.HorasAlRetirar > 0, id).Scan(&sigue, &alRetirar); err != nil {
					return err
				}
				if !sigue {
					return errYaNoVence
				}
				numero = p.numero
				horas = cfg.Horas
				if alRetirar {
					horas = cfg.HorasAlRetirar
				}
				nota = NotaDeVencido(horas)
				return nil
			}, false)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE orders SET vencido_at = now() WHERE id = $1`, id); err != nil {
				return err
			}
			// El aviso al cliente: el de pedido cancelado, por el canal que
			// tenga (notificaciones.CambioDeEstado lo dice como vencido).
			_, err = cola.Encolar(ctx, sqlc.New(tx), TrabajoCambioDeEstado, map[string]string{"orderId": id, "estado": "cancelado"}, time.Time{})
			return err
		})
		if errors.Is(err, errYaNoVence) {
			continue
		}
		if err != nil {
			s.log.Warn("no se pudo vencer un pedido sin pagar", "pedido", id, "error", err)
			continue
		}
		bitacora.AnotarDelSistema(ctx, s.q, s.log, sqlc.AccionAuditoriaAnular, "pedido", id, "Canceló "+numero+": "+nota)
		vencidos = append(vencidos, Vencido{ID: id, Numero: numero})
	}
	return vencidos, nil
}
