// Package pagos son los cobros online y las transferencias: abrir el pago
// de un pedido o de una inscripción (Mercado Pago o el de demostración),
// el webhook en la misma dirección de siempre, acreditar, la conciliación del
// panel y lo que el cliente informa (comprobantes y cheques). Era lib/pagos,
// lib/dal/pagos.ts, lib/dal/admin/pagos.ts, app/(public)/pago-actions.ts,
// app/(public)/pago-demo y app/admin/pagos (tanda 6).
//
// **Acreditar es la única función que mueve plata** y tiene que poder
// llegar dos veces (el webhook y la vuelta del usuario, o los reintentos de
// Mercado Pago) y acreditar una sola: el mismo candado que el TS
// (pg_advisory_xact_lock(hashtext(pagoId))) y la comparación contra el
// estado que ya tiene la fila.
package pagos

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"mjbj/internal/cobros"
	"mjbj/internal/cola"
	"mjbj/internal/formato"
	"mjbj/internal/jsmath"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
	"mjbj/internal/ventas/fragmentos"
)

// TipoResultado es el trabajo de la cola que avisa un pago acreditado: lo
// atiende el worker (internal/notificaciones: el correo, el aviso al panel,
// el recibo, el de una inscripción).
const TipoResultado = "pago.resultado"

// TipoAviso es el aviso de Mercado Pago encolado por el webhook: lo atiende
// el worker de Go.
const TipoAviso = "pago.aviso"

// Servicio son los cobros.
type Servicio struct {
	pool  *pgxpool.Pool
	cfg   Config
	log   *slog.Logger
	ahora func() time.Time
	// SinCandado apaga el candado de acreditar (solo para ver fallar la
	// prueba de concurrencia).
	SinCandado bool
	// Proveedor reemplaza al que elige la configuración (pruebas).
	Proveedor func(nombre string) Proveedor
	// HTTP es con qué se habla con el OAuth de Mercado Pago (pruebas).
	HTTP *http.Client
}

func (s *Servicio) clienteHTTP() *http.Client {
	if s.HTTP != nil {
		return s.HTTP
	}
	return &http.Client{Timeout: 20 * time.Second}
}

// Nuevo arma el servicio.
func Nuevo(pool *pgxpool.Pool, cfg Config, log *slog.Logger) *Servicio {
	return &Servicio{pool: pool, cfg: cfg, log: log, ahora: time.Now}
}

// ConReloj cambia el reloj del servicio (las pruebas: tres meses simulados).
func (s *Servicio) ConReloj(ahora func() time.Time) *Servicio {
	s.ahora = ahora
	return s
}

func (s *Servicio) elegido() Proveedor { return s.cfg.Elegir() }

func (s *Servicio) porNombre(n string) Proveedor {
	if s.Proveedor != nil {
		return s.Proveedor(n)
	}
	return s.cfg.PorNombre(n)
}

// EnVivo: los cobros salen de verdad (no es el de demostración ni está
// apagado).
func (s *Servicio) EnVivo() bool {
	p := s.elegido()
	return p != nil && p.Real()
}

// Disponible: hay con qué cobrar en línea (Mercado Pago o el demo). Sin
// esto la tienda ofrecía Mercado Pago, creaba el pedido y «Pagar» decía que
// el pago online no estaba disponible (mes simulado, M2S2-002).
func (s *Servicio) Disponible() bool { return s.elegido() != nil }

// ModoDemo: las rutas de /pago-demo existen solo con el demo encendido.
func (s *Servicio) ModoDemo() bool { return s.cfg.ModoDemo() }

// sinPagoOnline es lo que ve quien quiere pagar con Mercado Pago cuando no
// hay token ni demo: un error claro, nunca un cobro que se apruebe solo.
func sinPagoOnline() error {
	return plataforma.NuevoProblema(http.StatusServiceUnavailable, "El pago online no está disponible. Podés pagar por transferencia o en la sucursal.")
}

func fallo(m string) error { return plataforma.NuevoProblema(http.StatusUnprocessableEntity, m) }

// ResultadoAcreditacion es lo que devuelve Acreditar.
type ResultadoAcreditacion struct {
	Cambio     bool    `json:"cambio"`
	Estado     string  `json:"estado"`
	OrderID    *string `json:"orderId"`
	CustomerID *string `json:"customerId"`
	Tipo       string  `json:"tipo"`
	Monto      float64 `json:"monto"`
	Motivo     *string `json:"motivo,omitempty"`
	ReceiptID  *string `json:"receiptId"`
	// Trabajo es el aviso encolado para el TS, si se acreditó.
	Trabajo *string `json:"trabajo,omitempty"`
	// DeMas es lo que una transferencia de un pedido trajo de más
	// (deMasDeLaTransferencia): AFavor si quedó en la cuenta del cliente,
	// con su recibo (ReciboAFavor); si no, hay que devolverlo.
	DeMas        float64 `json:"deMas,omitempty"`
	AFavor       bool    `json:"aFavor,omitempty"`
	ReciboAFavor string  `json:"reciboAFavor,omitempty"`
	// Entera: llegó con el pedido ya cobrado y toda es lo de más (el pago
	// queda en cero).
	Entera bool `json:"entera,omitempty"`
	// QuedaPorCobrar es lo que el pedido sigue debiendo después de
	// acreditarlo: entró menos de lo que faltaba.
	QuedaPorCobrar float64 `json:"quedaPorCobrar,omitempty"`
}

type filaDePago struct {
	id, tipo, proveedor, estado string
	orderID, customerID, medio  *string
	monto                       jsmath.Num
	movimiento                  *string
	acreditadoAt                *time.Time
	motivo                      *string
}

func texto(s string) *string { return &s }

// Acreditar es acreditarPago.
func (s *Servicio) Acreditar(ctx context.Context, pagoID string, r *PagoRemoto) (ResultadoAcreditacion, error) {
	var res ResultadoAcreditacion
	if !plataforma.UUIDValido(pagoID) {
		return ResultadoAcreditacion{Estado: "desconocido", Tipo: "pedido", Motivo: texto("El aviso no corresponde a ningún cobro nuestro.")}, nil
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		res = ResultadoAcreditacion{}
		if !s.SinCandado {
			if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1::text))`, pagoID); err != nil {
				return err
			}
		}
		var p filaDePago
		err := tx.QueryRow(ctx, `
			SELECT id, tipo::text, proveedor::text, estado::text, order_id, customer_id, medio, monto, account_movement_id, acreditado_at, motivo_rechazo
			FROM payments WHERE id = $1`, pagoID).
			Scan(&p.id, &p.tipo, &p.proveedor, &p.estado, &p.orderID, &p.customerID, &p.medio, &p.monto, &p.movimiento, &p.acreditadoAt, &p.motivo)
		if errors.Is(err, pgx.ErrNoRows) {
			res = ResultadoAcreditacion{Estado: "desconocido", Tipo: "pedido", Motivo: texto("El aviso no corresponde a ningún cobro nuestro.")}
			return nil
		}
		if err != nil {
			return err
		}
		nuestro := float64(p.monto)
		// Lo que entró al banco, según quien concilia la transferencia
		// (ConciliarPor): se acredita eso, no lo que informó el cliente.
		conciliado := r.Conciliado != nil && r.Estado == Aprobado && p.proveedor == "transferencia" && p.estado != Aprobado
		if conciliado {
			nuestro = jsmath.Redondear2(*r.Conciliado)
		}
		res = ResultadoAcreditacion{Estado: p.estado, OrderID: p.orderID, CustomerID: p.customerID, Tipo: p.tipo, Monto: nuestro}

		// Lo que ya se devolvió en reintegros parciales.
		var yaDevuelto float64
		if err := tx.QueryRow(ctx, `SELECT coalesce(sum(importe), 0)::float8 FROM payment_refunds WHERE payment_id = $1`, p.id).
			Scan(&yaDevuelto); err != nil {
			return err
		}
		// Un reintegro parcial deja el pago aprobado (Decidir lo vería
		// «igual»): se devuelve la parte nueva, una sola vez.
		if falta := ReintegroParcial(p.estado, nuestro, r, yaDevuelto); falta > 0 {
			acumulado := float64(yaDevuelto + falta)
			if err := reintegrarTramo(ctx, tx, p, r.ID, falta, acumulado, "Reintegro parcial del pago online"); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE payments SET detalle = $2, updated_at = now() WHERE id = $1`, pagoID, crudo(r)); err != nil {
				return err
			}
			res.Cambio = true
			return nil
		}

		decision, motivo := Decidir(p.estado, nuestro, r.Estado, r.Monto)
		switch decision {
		case Igual, Ignorar:
			return nil
		case Revision:
			if _, err := tx.Exec(ctx, `
				UPDATE payments SET estado = 'en_revision', proveedor_payment_id = $2, medio = $3, detalle = $4, motivo_rechazo = $5,
				       updated_at = now() WHERE id = $1`, pagoID, r.ID, r.Medio, crudo(r), motivo); err != nil {
				return err
			}
			res.Cambio, res.Estado, res.Motivo = true, "en_revision", &motivo
			return nil
		}

		// El aviso que llega tarde, con el pedido ya cancelado (casos, 37):
		// el cliente pagó y el pedido no existe más. Antes quedaba «pagado»
		// un pedido cancelado, con la mercadería liberada y nadie que
		// devolviera la plata. Queda en revisión, con lo que hay que hacer,
		// y la repetición del mismo aviso no lo vuelve a anotar.
		//
		// Con el pedido bloqueado: el cobro a mano desde la ficha o el
		// mostrador (cobros.CobrarPedido) también lo bloquea, así que los dos
		// no se cruzan y el segundo ve lo que hizo el primero.
		var falta float64
		var pedidoACuenta, entera bool
		var numero string
		var clienteDelPedido *string
		if r.Estado == Aprobado && p.orderID != nil {
			var estadoPedido string
			// El candado primero y la cuenta después, en otra consulta: la
			// que espera el candado lee los cobros con la foto de antes de
			// esperar, y no vería el recibo que acaba de entrar.
			if _, err := tx.Exec(ctx, `SELECT 1 FROM orders WHERE id = $1 FOR NO KEY UPDATE`, *p.orderID); err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, `SELECT o.estado::text, o.numero,
				       (`+fragmentos.ACobrarFueraDeLaCuenta+` - `+fragmentos.CobradoDelPedido+`)::float8, o.a_cuenta IS NOT NULL,
				       o.customer_id
				FROM orders o WHERE o.id = $1`, *p.orderID).Scan(&estadoPedido, &numero, &falta, &pedidoACuenta, &clienteDelPedido); err != nil {
				return err
			}
			if estadoPedido == "cancelado" {
				if p.estado == "en_revision" {
					return nil
				}
				motivo := "Se aprobó con el pedido " + numero + " ya cancelado: devolvé el pago desde Mercado Pago."
				medio := r.Medio
				if p.proveedor == "transferencia" {
					motivo = "Llegó con el pedido " + numero + " ya cancelado: devolvele la plata al cliente."
					medio = p.medio
				}
				if _, err := tx.Exec(ctx, `
					UPDATE payments SET estado = 'en_revision', proveedor_payment_id = $2, medio = $3, detalle = $4, motivo_rechazo = $5,
					       updated_at = now() WHERE id = $1`, pagoID, r.ID, medio, crudo(r), motivo); err != nil {
					return err
				}
				res.Cambio, res.Estado, res.Motivo = true, "en_revision", &motivo
				return nil
			}
			// **Ya estaba cobrado** (casos sin señal y a la vez, 13): el
			// cliente pagó en Mercado Pago mientras el vendedor le cobraba
			// el pedido en el mostrador, o la transferencia se acredita
			// después de un recibo por el total. Antes quedaba pagado dos
			// veces sin que nadie se enterara. Queda en revisión con lo que
			// hay que hacer, como el del pedido cancelado.
			//
			// La transferencia que llega con el pedido ya cobrado entero, de
			// un pedido con cliente: toda es lo de más (revisión del 29/12).
			// Le queda a favor con su recibo, como la que trae más de lo que
			// falta, y el pago queda en cero. Antes quedaba en revisión con
			// «devolvele la plata» mientras la pantalla decía que acreditarla
			// le dejaba saldo a favor, y no había cómo hacerlo. La pantalla
			// pregunta antes si es la misma transferencia con la que se
			// cobró: si lo es, se rechaza.
			if p.tipo == "pedido" && !pedidoACuenta && falta < 0.005 && p.proveedor == "transferencia" &&
				(clienteDelPedido != nil || p.customerID != nil) {
				entera, falta = true, 0
			}
			if p.tipo == "pedido" && !pedidoACuenta && falta < 0.005 && !entera {
				motivo := "Se aprobó con el pedido " + numero + " ya cobrado de otra forma: devolvé el pago desde Mercado Pago."
				medio := r.Medio
				if p.proveedor == "transferencia" {
					m, err := motivoDeTransferenciaYaCobrada(ctx, tx, *p.orderID, numero)
					if err != nil {
						return err
					}
					motivo = m
					medio = p.medio
				}
				if p.estado == "en_revision" && p.motivo != nil && *p.motivo == motivo {
					res.Estado, res.Motivo = "en_revision", &motivo
					return nil
				}
				if _, err := tx.Exec(ctx, `
					UPDATE payments SET estado = 'en_revision', proveedor_payment_id = $2, medio = $3, detalle = $4, motivo_rechazo = $5,
					       updated_at = now() WHERE id = $1`, pagoID, r.ID, medio, crudo(r), motivo); err != nil {
					return err
				}
				res.Cambio, res.Estado, res.Motivo = true, "en_revision", &motivo
				return nil
			}
		}

		acredita := r.Estado == Aprobado
		revierte := r.Estado == Reintegrado && p.estado == Aprobado
		movimiento := p.movimiento

		// El pago queda por lo que entró (y, si trajo de más, abajo baja a lo
		// que falta). Recién acá: si quedó en revisión arriba (el pedido
		// cancelado o ya cobrado), sigue diciendo lo informado.
		if conciliado && math.Abs(float64(nuestro-float64(p.monto))) >= 0.005 {
			if _, err := tx.Exec(ctx, `UPDATE payments SET monto = $2::numeric, updated_at = now() WHERE id = $1`, p.id, jsmath.Fijo2(nuestro)); err != nil {
				return err
			}
		}

		// La transferencia de un pedido por más de lo que falta: el cliente
		// informó lo que transfirió, o se cobró otra parte mientras esperaba
		// la verificación. El pago queda por lo que falta, y lo de más, a
		// favor del cliente con su recibo, o para devolver.
		if acredita && p.tipo == "pedido" && p.proveedor == "transferencia" && p.orderID != nil &&
			(falta > 0.005 || entera) && float64(nuestro) > falta+0.005 {
			d, err := deMasDeLaTransferencia(ctx, tx, p, numero, clienteDelPedido, nuestro, falta, r.ConciliadoPor)
			if err != nil {
				return err
			}
			res.DeMas, res.AFavor, res.ReciboAFavor, res.Entera = d.deMas, d.aFavor, d.recibo, entera
			nuestro = falta
			res.Monto = falta
		}

		if acredita && p.tipo == "deuda" && p.customerID != nil {
			// El pago de una deuda deja su recibo: EmitirRecibo escribe el
			// movimiento de la cuenta.
			transferencia := p.proveedor == "transferencia"
			origen, medio := "mercado_pago", cobros.Medio("mercado_pago")
			var ref *string
			if transferencia {
				origen, medio = "portal", "transferencia"
				if p.medio != nil && *p.medio == "deposito" {
					medio = "deposito"
				}
			} else {
				ref = &r.ID
			}
			id := p.id
			recibo, err := cobros.EmitirRecibo(ctx, tx, cobros.Cobro{
				CustomerID: p.customerID, Origen: origen, Concepto: texto("Pago de cuenta corriente"),
				Partes: []cobros.Parte{{Medio: medio, Importe: nuestro, PaymentID: &id, Referencia: ref}},
			})
			if err != nil {
				return err
			}
			movimiento = recibo.AccountMovementID
			res.ReceiptID = &recibo.ReceiptID
		}
		if acredita && p.tipo == "inscripcion" {
			if _, err := tx.Exec(ctx, `UPDATE event_registrations SET estado = 'confirmada', updated_at = now() WHERE payment_id = $1`, p.id); err != nil {
				return err
			}
		}
		if revierte && p.tipo == "inscripcion" {
			if _, err := tx.Exec(ctx, `UPDATE event_registrations SET estado = 'cancelada', updated_at = now() WHERE payment_id = $1`, p.id); err != nil {
				return err
			}
		}
		if revierte && p.tipo == "deuda" && p.customerID != nil {
			// La deuda vuelve: se anula el recibo (o, de antes de los recibos,
			// un ajuste suelto). Un asiento no se borra.
			//
			// Si alguien ya anuló el recibo a mano, la deuda ya volvió: el
			// reintegro está hecho. Antes AnularRecibo fallaba con «ya estaba
			// anulado» y el aviso se reintentaba para siempre, con el pago
			// aprobado en la base y reintegrado en Mercado Pago.
			var recibo, estadoRecibo string
			err := tx.QueryRow(ctx, `SELECT p.receipt_id, r.estado::text FROM receipt_parts p JOIN receipts r ON r.id = p.receipt_id
				WHERE p.payment_id = $1 LIMIT 1`, p.id).Scan(&recibo, &estadoRecibo)
			switch {
			case err == nil && estadoRecibo == string(sqlc.EstadoReciboAnulado):
			case (err == nil || errors.Is(err, pgx.ErrNoRows)) && yaDevuelto > 0:
				// Ya hubo reintegros parciales: el recibo no se anula (volvería
				// la deuda entera y lo parcial quedaría devuelto dos veces); se
				// devuelve lo que faltaba, como un tramo más.
				if falta := float64(nuestro - yaDevuelto); falta >= 0.01 {
					if err := reintegrarTramo(ctx, tx, p, r.ID, falta, nuestro, "Reintegro del pago online"); err != nil {
						return err
					}
				}
			case err == nil:
				if _, _, err := cobros.AnularRecibo(ctx, tx, recibo, "Reintegro del pago online", nil); err != nil {
					return err
				}
			case errors.Is(err, pgx.ErrNoRows):
				if _, err := tx.Exec(ctx, `
					INSERT INTO account_movements (customer_id, tipo, monto, detalle, referencia)
					VALUES ($1, 'ajuste', $2::numeric, 'Reintegro de un pago online', $3)`, *p.customerID, jsmath.Fijo2(nuestro), r.ID); err != nil {
					return err
				}
			default:
				return err
			}
		}
		medio := r.Medio
		if p.proveedor == "transferencia" {
			medio = p.medio
		}
		acreditado := p.acreditadoAt
		if acredita {
			ahora := s.ahora()
			acreditado = &ahora
		}
		if _, err := tx.Exec(ctx, `
			UPDATE payments SET estado = $2::estado_cobro, proveedor_payment_id = $3, medio = $4, detalle = $5, motivo_rechazo = $6,
			       account_movement_id = $7, acreditado_at = $8, updated_at = now()
			WHERE id = $1`, pagoID, r.Estado, r.ID, medio, crudo(r), r.MotivoRechazo, movimiento, acreditado); err != nil {
			return err
		}
		// La comisión de Mercado Pago, la que trae el aviso que lo acredita:
		// el cierre asienta Banco por el neto y la comisión aparte. Un aviso
		// sin el dato no borra lo que ya se sabía.
		if acredita && r.Comision != nil && r.Neto != nil {
			if _, err := tx.Exec(ctx, `UPDATE payments SET comision = $2::numeric, neto_acreditado = $3::numeric WHERE id = $1`,
				pagoID, jsmath.Fijo2(*r.Comision), jsmath.Fijo2(*r.Neto)); err != nil {
				return err
			}
		}
		var quedaPorCobrar float64
		if p.orderID != nil && (acredita || revierte) {
			estado := "pagado"
			if !acredita {
				estado = "reintegrado"
			}
			// Una transferencia por menos de lo que falta (el comprobante
			// que llegó por WhatsApp, con el importe que confirmó quien lo
			// cargó) no lo deja pagado: el resto se sigue debiendo. La del
			// portal va por lo que falta y no cambia nada.
			//
			// Y lo mismo con Mercado Pago (casos sin señal y a la vez, 16):
			// el cliente abrió el pago con el precio de antes y el vendedor
			// corrigió el pedido mientras pagaba. Pagaba $ 100.000 de un
			// pedido de $ 120.000 y quedaba «Pagado».
			if acredita {
				if err := tx.QueryRow(ctx, `SELECT greatest(`+fragmentos.ACobrarFueraDeLaCuenta+` - `+fragmentos.CobradoDelPedido+`, 0)::float8
					FROM orders o WHERE o.id = $1`, *p.orderID).Scan(&quedaPorCobrar); err != nil {
					return err
				}
				if quedaPorCobrar >= 0.005 {
					estado = "pendiente"
					res.QuedaPorCobrar = jsmath.Redondear2(quedaPorCobrar)
				}
			}
			if _, err := tx.Exec(ctx, `UPDATE orders SET estado_pago = $2::estado_pago, updated_at = now() WHERE id = $1`, *p.orderID, estado); err != nil {
				return err
			}
		}
		// El cobro en el historial del pedido, con quién lo acreditó (mes
		// simulado 2: el pedido web quedaba «Pagado» sin decir quién ni
		// cuándo). El cobro en línea no lleva recibo: el pago es la
		// constancia, y un recibo encima lo contaría dos veces en el cierre.
		if p.orderID != nil && acredita {
			como := "Mercado Pago"
			if p.proveedor == "transferencia" {
				como = "Transferencia acreditada"
				if p.medio != nil && *p.medio == "deposito" {
					como = "Depósito acreditado"
				}
			}
			nota := "Cobro " + formato.Importe(nuestro) + " · " + como
			if res.Entera {
				nota = como + " por " + formato.Importe(res.DeMas) + " con el pedido ya cobrado · a favor del cliente con el recibo " + res.ReciboAFavor
			} else if res.DeMas > 0.005 {
				if res.AFavor {
					nota += " · " + formato.Importe(res.DeMas) + " de más, a favor del cliente con el recibo " + res.ReciboAFavor
				} else {
					nota += " · " + formato.Importe(res.DeMas) + " de más: devolvéselos"
				}
			}
			// El pago que no cubre el pedido lo dice: el vendedor lo
			// corrigió mientras el cliente pagaba, y la diferencia se cobra
			// aparte.
			if quedaPorCobrar >= 0.005 && p.proveedor != "transferencia" {
				nota += " · falta cobrar " + formato.Importe(quedaPorCobrar) + ": el pedido cambió después de abrir el pago"
			}
			if _, err := tx.Exec(ctx, `INSERT INTO order_status_history (order_id, estado, nota, created_by_user_id)
				SELECT id, estado, $2, $3 FROM orders WHERE id = $1`, *p.orderID,
				nota, r.ConciliadoPor); err != nil {
				return err
			}
		}
		if p.orderID != nil && r.Estado == Rechazado {
			if _, err := tx.Exec(ctx, `UPDATE orders SET estado_pago = 'rechazado', updated_at = now() WHERE id = $1`, *p.orderID); err != nil {
				return err
			}
		}
		// Un pago que llega aprobado y ya con una parte devuelta (el aviso de
		// la aprobación se perdió): se acredita y se devuelve esa parte.
		if falta := ReintegroParcial(Aprobado, nuestro, r, yaDevuelto); acredita && falta > 0 {
			if err := reintegrarTramo(ctx, tx, p, r.ID, falta, float64(yaDevuelto+falta), "Reintegro parcial del pago online"); err != nil {
				return err
			}
		}
		res.Cambio, res.Estado = true, r.Estado
		if acredita {
			// El aviso al cliente y al panel, en la misma transacción: si el
			// pago se acredita, el aviso queda encolado; si no, tampoco.
			id, err := cola.Encolar(ctx, sqlc.New(tx), TipoResultado, map[string]any{
				"orderId": p.orderID, "customerId": p.customerID, "tipo": p.tipo, "detalle": "aprobado", "receiptId": res.ReceiptID,
			}, time.Time{})
			if err != nil {
				return err
			}
			res.Trabajo = &id
		}
		return nil
	})
	return res, err
}

type deMas struct {
	deMas  float64
	aFavor bool
	recibo string
}

// deMasDeLaTransferencia baja el pago de un pedido a lo que falta y hace
// algo con lo de más. Antes la del portal iba siempre por lo que faltaba al
// informarla, y si el cliente había transferido de más, eso no quedaba en
// ningún lado.
//
//   - Con cliente, lo de más queda a favor en su cuenta con un recibo
//     aparte, como una transferencia informada para la cuenta: el pago del
//     pedido no lleva recibo y el cierre lo cuenta solo, y el recibo cuenta
//     lo de más. Entre los dos, lo que entró al banco, una vez.
//   - Sin cliente no hay dónde dejarlo: el pago queda por lo que falta y la
//     conciliación dice «devolvele $ X».
func deMasDeLaTransferencia(ctx context.Context, tx pgx.Tx, p filaDePago, numero string, cliente *string,
	transferido, falta float64, quien *string) (deMas, error) {
	d := deMas{deMas: jsmath.Redondear2(transferido - falta)}
	if _, err := tx.Exec(ctx, `UPDATE payments SET monto = $2::numeric, updated_at = now() WHERE id = $1`, p.id, jsmath.Fijo2(falta)); err != nil {
		return d, err
	}
	if cliente == nil {
		cliente = p.customerID
	}
	if cliente == nil {
		return d, nil
	}
	medio := cobros.Medio("transferencia")
	if p.medio != nil && *p.medio == "deposito" {
		medio = "deposito"
	}
	concepto := "A favor: lo de más de la transferencia del pedido " + numero
	if falta < 0.005 {
		concepto = "A favor: la transferencia que llegó con el pedido " + numero + " ya cobrado"
	}
	// Todo a favor, sin destino (DejaAFavor): no es seña del pedido, que el
	// pago ya cobra. Sin la marca, el reparto lo tomaba como seña del pedido
	// abierto y se la aplicaba a su factura, que ya cancelaba el pago:
	// Deudores quedaba en negativo y el saldo a favor, fuera de Anticipos
	// (revisión del 29/12).
	recibo, err := cobros.EmitirRecibo(ctx, tx, cobros.Cobro{
		CustomerID: cliente, Origen: "portal", Concepto: &concepto, UsuarioID: quien, DejaAFavor: true,
		Partes: []cobros.Parte{{Medio: medio, Importe: d.deMas}},
	})
	if err != nil {
		return d, err
	}
	if _, err := cola.Encolar(ctx, sqlc.New(tx), cobros.TrabajoAvisoDeRecibo, map[string]string{"receiptId": recibo.ReceiptID}, time.Time{}); err != nil {
		return d, err
	}
	d.aFavor, d.recibo = true, recibo.Numero
	return d, nil
}

// reintegrarTramo anota un tramo devuelto de un pago (payment_refunds) y, si
// el pago canceló deuda, la devuelve a la cuenta del cliente con un ajuste
// con la referencia del pago de Mercado Pago. Si el recibo ya se había
// anulado a mano, la deuda entera ya volvió: el tramo se anota sin tocar la
// cuenta. El índice único sobre (pago, acumulado) frena un segundo tramo
// igual aunque faltara el candado.
//
// El pago de un pedido no tiene deuda que devolver: Mercado Pago le devuelve
// la plata a la tarjeta del cliente, y el tramo queda anotado para el
// cierre.
func reintegrarTramo(ctx context.Context, tx pgx.Tx, p filaDePago, remotoID string, importe, acumulado float64, detalle string) error {
	var tramo string
	err := tx.QueryRow(ctx, `
		INSERT INTO payment_refunds (payment_id, importe, acumulado, referencia) VALUES ($1, $2::numeric, $3::numeric, $4)
		ON CONFLICT (payment_id, acumulado) DO NOTHING RETURNING id`,
		p.id, jsmath.Fijo2(importe), jsmath.Fijo2(acumulado), remotoID).Scan(&tramo)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if p.tipo != "deuda" || p.customerID == nil {
		return nil
	}
	var recibo *string
	var anulado bool
	err = tx.QueryRow(ctx, `SELECT r.id, r.estado = 'anulado' FROM receipt_parts x JOIN receipts r ON r.id = x.receipt_id
		WHERE x.payment_id = $1 LIMIT 1`, p.id).Scan(&recibo, &anulado)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if anulado {
		return nil
	}
	var mov string
	if err := tx.QueryRow(ctx, `
		INSERT INTO account_movements (customer_id, tipo, monto, detalle, referencia, receipt_id)
		VALUES ($1, 'ajuste', $2::numeric, $3, $4, $5) RETURNING id`,
		*p.customerID, jsmath.Fijo2(importe), detalle, remotoID, recibo).Scan(&mov); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE payment_refunds SET account_movement_id = $2 WHERE id = $1`, tramo, mov)
	return err
}

func crudo(r *PagoRemoto) []byte {
	if len(r.Crudo) == 0 {
		return []byte("null")
	}
	return r.Crudo
}

// --- lib/pagos/webhook.ts ---

// ResultadoAviso es lo que pasó con un aviso.
type ResultadoAviso struct {
	Resultado  string  `json:"resultado"` // acreditado | actualizado | sin_cambios | repetido | ignorado | sin_firma | error
	Detalle    string  `json:"detalle,omitempty"`
	OrderID    *string `json:"orderId,omitempty"`
	CustomerID *string `json:"customerId,omitempty"`
	Tipo       string  `json:"tipo,omitempty"`
	Trabajo    *string `json:"trabajo,omitempty"`
}

// CargaAviso es el trabajo pago.aviso: lo que llegó al webhook.
type CargaAviso struct {
	Proveedor       string          `json:"proveedor"`
	Cuerpo          json.RawMessage `json:"cuerpo"`
	URL             string          `json:"url"`
	FirmaVerificada *bool           `json:"firmaVerificada"`
}

// ProcesarAviso es procesarAviso: el webhook (por la cola) y la pantalla de
// demostración pasan por acá. **No tira**: el problema queda en
// payment_events.error y vuelve como «error».
func (s *Servicio) ProcesarAviso(ctx context.Context, c CargaAviso) (ResultadoAviso, error) {
	prov := s.porNombre(c.Proveedor)
	if prov == nil {
		return ResultadoAviso{Resultado: "ignorado", Detalle: "Proveedor no configurado."}, nil
	}
	var cuerpo any
	_ = json.Unmarshal(c.Cuerpo, &cuerpo)
	var query map[string][]string
	if u, err := parsearURL(c.URL); err == nil {
		query = u
	}
	aviso := prov.InterpretarAviso(cuerpo, query)
	if aviso == nil || aviso.PagoRemotoID == "" {
		return ResultadoAviso{Resultado: "ignorado", Detalle: "El aviso no es sobre un pago."}, nil
	}
	// Con firma inválida no entra nada a la base: el registro del servidor
	// alcanza para rastrear una ráfaga.
	if c.FirmaVerificada != nil && !*c.FirmaVerificada {
		s.log.Warn("aviso de pago con firma inválida, descartado", "evento", aviso.EventoID)
		return ResultadoAviso{Resultado: "sin_firma"}, nil
	}
	proveedor := "mercado_pago"
	if c.Proveedor == "demo" {
		proveedor = "demo"
	}
	firma := "no_aplica"
	if c.FirmaVerificada != nil {
		firma = "true"
	}
	cuerpoGuardado := c.Cuerpo
	if len(cuerpoGuardado) == 0 || !json.Valid(cuerpoGuardado) {
		cuerpoGuardado = []byte("{}")
	}
	var evento string
	err := s.pool.QueryRow(ctx, `
		INSERT INTO payment_events (proveedor, evento_id, tipo, cuerpo, firma_valida)
		VALUES ($1::proveedor_pago, $2, $3, $4, $5)
		ON CONFLICT DO NOTHING RETURNING id`, proveedor, aviso.EventoID, aviso.Tipo, cuerpoGuardado, firma).Scan(&evento)
	if errors.Is(err, pgx.ErrNoRows) {
		// Ya estaba: si la vez anterior terminó con error, se retoma (uno
		// solo: el UPDATE condicional es el candado).
		err = s.pool.QueryRow(ctx, `
			UPDATE payment_events SET procesado_at = NULL, error = NULL
			WHERE proveedor = $1::proveedor_pago AND evento_id = $2 AND procesado_at IS NOT NULL AND error IS NOT NULL
			RETURNING id`, proveedor, aviso.EventoID).Scan(&evento)
		if errors.Is(err, pgx.ErrNoRows) {
			return ResultadoAviso{Resultado: "repetido"}, nil
		}
	}
	if err != nil {
		return ResultadoAviso{}, err
	}
	marcar := func(msg *string) {
		if _, err := s.pool.Exec(context.WithoutCancel(ctx), `UPDATE payment_events SET procesado_at = now(), error = $2 WHERE id = $1`, evento, msg); err != nil {
			s.log.Error("no se pudo marcar el aviso", "evento", evento, "error", err)
		}
	}
	remoto, err := prov.ConsultarPago(ctx, aviso.PagoRemotoID)
	if err != nil {
		marcar(texto(err.Error()))
		s.log.Error("pagos.webhook", "evento", aviso.EventoID, "error", err)
		return ResultadoAviso{Resultado: "error", Detalle: err.Error()}, nil
	}
	if remoto == nil {
		marcar(texto("El proveedor no reconoce ese pago."))
		return ResultadoAviso{Resultado: "ignorado"}, nil
	}
	// Por nuestra referencia y, si no vino, por el id del proveedor.
	var pago string
	var ref *string
	if remoto.Referencia != nil && plataforma.UUIDValido(*remoto.Referencia) {
		ref = remoto.Referencia
	}
	err = s.pool.QueryRow(ctx, `
		SELECT id FROM payments WHERE ($1::uuid IS NOT NULL AND id = $1::uuid)
		   OR (proveedor_payment_id = $2 AND conciliado_at IS NULL) LIMIT 1`, ref, remoto.ID).Scan(&pago)
	if errors.Is(err, pgx.ErrNoRows) {
		marcar(texto("Sin cobro local para " + remoto.ID + "."))
		return ResultadoAviso{Resultado: "ignorado"}, nil
	}
	if err != nil {
		marcar(texto(err.Error()))
		return ResultadoAviso{Resultado: "error", Detalle: err.Error()}, nil
	}
	r, err := s.Acreditar(ctx, pago, remoto)
	// Un cambio sobre un pago de un mes cerrado (des-reintegrarlo, rechazar
	// uno aprobado) lo frena la base: reintentarlo no lo arregla. Queda
	// anotado en el aviso para resolverlo a mano, sin reintentos.
	if mes, cerrado := plataforma.MesCerrado(err); cerrado {
		msg := "El pago es de " + mes + ", un mes cerrado: Mercado Pago lo cambió después del cierre. Revisalo a mano (reabrir el mes o asentar el ajuste)."
		marcar(&msg)
		s.log.Warn("pagos.webhook: mes cerrado", "evento", aviso.EventoID, "pago", pago, "mes", mes)
		return ResultadoAviso{Resultado: "mes_cerrado", Detalle: msg}, nil
	}
	if err != nil {
		marcar(texto(err.Error()))
		s.log.Error("pagos.webhook", "evento", aviso.EventoID, "error", err)
		return ResultadoAviso{Resultado: "error", Detalle: err.Error()}, nil
	}
	marcar(r.Motivo)
	out := ResultadoAviso{OrderID: r.OrderID, CustomerID: r.CustomerID, Tipo: r.Tipo, Trabajo: r.Trabajo}
	switch {
	case !r.Cambio:
		out.Resultado = "sin_cambios"
	case r.Estado == Aprobado:
		out.Resultado, out.Detalle = "acreditado", r.Estado
	default:
		out.Resultado, out.Detalle = "actualizado", r.Estado
	}
	return out, nil
}

// Manejador es el del trabajo pago.aviso en el worker: un «error» se
// reintenta (es lo que retoma el aviso).
func (s *Servicio) Manejador() cola.Manejador {
	return func(ctx context.Context, carga json.RawMessage) error {
		var c CargaAviso
		if err := json.Unmarshal(carga, &c); err != nil {
			return err
		}
		r, err := s.ProcesarAviso(ctx, c)
		if err != nil {
			return err
		}
		if r.Resultado == "error" {
			if r.Detalle == "" {
				r.Detalle = "El aviso de pago no se pudo procesar."
			}
			return errors.New(r.Detalle)
		}
		return nil
	}
}

// motivoDeTransferenciaYaCobrada es lo que queda en revisión cuando se
// concilia la transferencia de un pedido que ya se cobró (revisión del
// 23/12). Lo más común es que sea la misma plata: el vendedor vio la
// transferencia en el banco y la cobró con un recibo, y después el cliente
// mandó el comprobante. «Devolvele la plata» invitaba a devolver lo que
// nunca se cobró dos veces. Nombra el recibo y manda a fijarse primero.
func motivoDeTransferenciaYaCobrada(ctx context.Context, tx pgx.Tx, pedido, numero string) (string, error) {
	var recibo, medio string
	err := tx.QueryRow(ctx, `SELECT rc.numero, rp.medio::text FROM receipts rc JOIN receipt_parts rp ON rp.receipt_id = rc.id
		WHERE rc.estado = 'emitido' AND rc.id IN `+fragmentos.RecibosDelPedido("$1::uuid")+`
		ORDER BY (rp.medio::text IN ('transferencia', 'deposito')) DESC, rc.created_at DESC LIMIT 1`, pedido).Scan(&recibo, &medio)
	if errors.Is(err, pgx.ErrNoRows) {
		return "Llegó con el pedido " + numero + " ya cobrado de otra forma: devolvele la plata al cliente.", nil
	}
	if err != nil {
		return "", err
	}
	if medio == "transferencia" || medio == "deposito" {
		return "Llegó con el pedido " + numero + " ya cobrado con el recibo " + recibo + " (" + medio +
			"). Fijate primero si es la misma transferencia: si lo es, rechazá este comprobante; si es otra, devolvele la plata al cliente.", nil
	}
	return "Llegó con el pedido " + numero + " ya cobrado con el recibo " + recibo + ": devolvele la plata al cliente.", nil
}
