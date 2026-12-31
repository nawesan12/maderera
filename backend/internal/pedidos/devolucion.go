package pedidos

import (
	"context"
	"errors"
	"math"
	"strings"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/caja"
	"mjbj/internal/entregas"
	"mjbj/internal/facturacion"
	"mjbj/internal/faltantes"
	"mjbj/internal/formato"
	"mjbj/internal/jsmath"
	"mjbj/internal/numeracion"
	"mjbj/internal/plataforma"
	"mjbj/internal/reservas"
	"mjbj/internal/sqlc"
	"mjbj/internal/ventas"
	"mjbj/internal/ventas/fragmentos"
	"mjbj/internal/zodjs"
)

// La devolución de un pedido sin factura (mes simulado, 26/11/2026; migración
// 00232). La devolución parcial de Facturación nace de la factura y de su
// nota de crédito; un pedido que no se facturó no tenía camino: la vendedora
// cargaba el stock con un ajuste suelto, sin decir de qué pedido, y el pedido
// seguía cobrando lo devuelto.
//
// Las reglas:
//
//   - Solo sin factura viva: con factura, se devuelve desde la factura, que
//     emite la nota de crédito (lo emitido no se edita).
//   - De cada renglón sale primero lo que sigue en acopio (baja la reserva:
//     nunca salió del galpón) y el resto lo trae el cliente (vuelve al físico
//     de la sucursal del pedido). No se devuelve más de lo que se llevó.
//   - La plata: si el pedido es a cuenta corriente, una nota de crédito en
//     la cuenta; si no, baja lo que falta cobrar (destino «deuda», como en
//     Facturación), y no más que eso: lo ya cobrado vuelve por la caja o el
//     banco, que es la puerta de la plata (acreditarPago y emitirRecibo).
//   - Los candados, en el orden del remito: la serie de los remitos, el
//     pedido, y el stock. Una clave por intento: el doble clic devuelve la
//     misma devolución.

// RenglonDevuelto es cuánto vuelve de un renglón del pedido.
type RenglonDevuelto struct {
	OrderItemID string  `json:"orderItemId"`
	Cantidad    float64 `json:"cantidad"`
}

// DevolucionDelPedido es lo que contesta.
type DevolucionDelPedido struct {
	Ok       string  `json:"ok"`
	ID       string  `json:"id"`
	Importe  float64 `json:"importe"`
	Repetida bool    `json:"repetida,omitempty"`
}

// MsjDevolverDesdeLaFactura es el 422 de un pedido facturado.

const MsjDevolverDesdeLaFactura = "Está facturado: la devolución sale desde la factura, con su nota de crédito."

// DevolverSinFactura hace la devolución de un pedido sin factura.
func (s *Servicio) DevolverSinFactura(ctx context.Context, ses *auth.Sesion, pedido string, renglones []RenglonDevuelto, motivo, clave string) (*DevolucionDelPedido, error) {
	return s.DevolverSinFacturaPor(ctx, ses, pedido, renglones, motivo, clave, "")
}

// DevolverSinFacturaPor es DevolverSinFactura eligiendo por dónde vuelve la
// plata: "" es lo de siempre (la cuenta corriente o lo que falta cobrar);
// "caja" (sale efectivo del turno abierto de la sucursal del pedido) o
// "afuera" (el posnet o el banco) devuelven lo ya cobrado por donde entró, y
// no más (M2S2-022: el pedido cobrado y sin factura no tenía salida; M3S2-060:
// la venta del mostrador sin factura no se devolvía por una parte). La pide
// el panel; la del mostrador es DevolverSinFacturaDesde.
func (s *Servicio) DevolverSinFacturaPor(ctx context.Context, ses *auth.Sesion, pedido string, renglones []RenglonDevuelto, motivo, clave, plata string) (*DevolucionDelPedido, error) {
	return s.DevolverSinFacturaDesde(ctx, ses, pedido, renglones, motivo, clave, plata, false)
}

// DevolverSinFacturaDesde es DevolverSinFacturaPor diciendo si la pide el
// puesto del mostrador (devoluciones.origen): el cierre Z cuenta la del
// puesto y no la que hizo otra persona desde el panel a la cuenta.
func (s *Servicio) DevolverSinFacturaDesde(ctx context.Context, ses *auth.Sesion, pedido string, renglones []RenglonDevuelto, motivo, clave, plata string, delMostrador bool) (*DevolucionDelPedido, error) {
	motivo = zodjs.TrimJS(motivo)
	if plata != "" && plata != facturacion.DevolverPorCaja && plata != facturacion.DevolverPorAfuera && plata != facturacion.DevolverAFavor {
		return nil, plataforma.Invalido(map[string]string{"destino": "Elegí por dónde vuelve la plata."})
	}
	// A favor (casos, 60): sale de la caja y vuelve a entrar como pago a
	// cuenta (facturacion.DejarAFavor).
	aFavor := plata == facturacion.DevolverAFavor
	if aFavor {
		plata = facturacion.DevolverPorCaja
	}
	if motivo == "" {
		return nil, plataforma.Invalido(map[string]string{"motivo": "Escribí por qué devuelve."})
	}
	if clave == "" || len(clave) > 80 {
		return nil, plataforma.Invalido(map[string]string{"clave": "Falta la clave de la devolución."})
	}
	var out DevolucionDelPedido
	var numero, comoVolvio string
	err := s.enTransaccion(ctx, func(tx pgx.Tx) error {
		if err := numeracion.BloquearRemitos(ctx, tx); err != nil {
			return err
		}
		var ya struct {
			id      string
			importe float64
		}
		err := tx.QueryRow(ctx, `SELECT id::text, importe::float8 FROM devoluciones WHERE clave = $1`, clave).Scan(&ya.id, &ya.importe)
		if err == nil {
			out = DevolucionDelPedido{Ok: "Devolución registrada.", ID: ya.id, Importe: ya.importe, Repetida: true}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		p, err := bloquearPedido(ctx, tx, pedido)
		if err != nil {
			return err
		}
		numero = p.numero
		if p.estado == "cancelado" {
			return fallo("El pedido está cancelado.")
		}
		if aFavor && p.customerID == nil {
			return fallo("El pedido no tiene cliente: no hay cuenta donde dejarle el saldo a favor.")
		}
		var facturado, aCuenta bool
		var sucursal *string
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM invoices f WHERE f.order_id = o.id AND f.estado NOT IN ('anulada', 'borrador') AND f.tipo::text LIKE 'factura%'),
			       o.customer_id IS NOT NULL AND (coalesce(o.medio_pago = 'cuenta_corriente', false) OR EXISTS (SELECT 1 FROM account_movements am
			         WHERE am.customer_id = o.customer_id AND am.referencia = o.numero AND am.tipo = 'compra')),
			       o.branch_id::text
			FROM orders o WHERE o.id = $1`, pedido).Scan(&facturado, &aCuenta, &sucursal); err != nil {
			return err
		}
		if facturado {
			return fallo(MsjDevolverDesdeLaFactura)
		}

		saldo, err := entregas.SaldoConServicios(ctx, tx, pedido)
		if err != nil {
			return err
		}
		pendiente := map[string]float64{}
		entregado := map[string]float64{}
		for _, r := range saldo {
			pendiente[r.OrderItemID] = r.Pendiente
			entregado[r.OrderItemID] = r.Entregado
		}
		type item struct {
			descripcion, unidad string
			variante            *string
			cantidad, subtotal  float64
			factor              float64
			devuelto, traido    float64
			yaDevuelto          float64
		}
		items := map[string]item{}
		filas, err := tx.Query(ctx, `
			SELECT oi.id::text, oi.descripcion, oi.unidad, oi.variant_id::text, oi.cantidad::float8, oi.subtotal::float8, oi.stock_por_unidad::float8,
			       coalesce((SELECT sum(di.cantidad) FROM devolucion_items di WHERE di.order_item_id = oi.id), 0)::float8,
			       coalesce((SELECT sum(di.cantidad - di.del_acopio) FROM devolucion_items di WHERE di.order_item_id = oi.id), 0)::float8,
			       coalesce((SELECT sum(di.importe) FROM devolucion_items di WHERE di.order_item_id = oi.id), 0)::float8
			FROM order_items oi WHERE oi.order_id = $1`, pedido)
		if err != nil {
			return err
		}
		for filas.Next() {
			var id string
			var x item
			if err := filas.Scan(&id, &x.descripcion, &x.unidad, &x.variante, &x.cantidad, &x.subtotal, &x.factor, &x.devuelto, &x.traido, &x.yaDevuelto); err != nil {
				filas.Close()
				return err
			}
			items[id] = x
		}
		filas.Close()
		if err := filas.Err(); err != nil {
			return err
		}
		// Lo que se cobró de cada renglón, con el descuento del pedido.
		netos, err := netosDeLosRenglones(ctx, tx, pedido)
		if err != nil {
			return err
		}

		type vuelta struct {
			orderItem, variante             string
			cantidad, delAcopio, importe    float64
			unidadesAcopio, unidadesTraidas float64
			factor                          float64
			descripcion, unidad             string
		}
		var vueltas []vuelta
		var candados []reservas.Stock
		total := 0.0
		for _, r := range renglones {
			if r.Cantidad <= 0 || math.IsNaN(r.Cantidad) || math.IsInf(r.Cantidad, 0) {
				continue
			}
			x, ok := items[r.OrderItemID]
			if !ok {
				return fallo("Uno de los renglones no es de este pedido.")
			}
			if queda := ventas.CantidadDeStock(x.cantidad - x.devuelto); r.Cantidad > queda+1e-9 {
				return fallo(`De "` + x.descripcion + `" se puede devolver hasta ` + jsmath.Texto(queda) + `.`)
			}
			delAcopio := math.Min(r.Cantidad, pendiente[r.OrderItemID])
			traido := ventas.CantidadDeStock(r.Cantidad - delAcopio)
			if llevado := ventas.CantidadDeStock(entregado[r.OrderItemID] - x.traido); traido > llevado+1e-9 {
				return fallo(`De "` + x.descripcion + `", el cliente se llevó ` + jsmath.Texto(llevado) + `: no puede traer más.`)
			}
			v := vuelta{orderItem: r.OrderItemID, cantidad: r.Cantidad, delAcopio: delAcopio, descripcion: x.descripcion, unidad: x.unidad,
				importe: importeDeLaVuelta(netos[r.OrderItemID], x.cantidad, x.devuelto, x.yaDevuelto, r.Cantidad)}
			if x.variante != nil {
				v.variante = *x.variante
				v.factor = x.factor
				v.unidadesAcopio = ventas.UnidadesDeStock(delAcopio, x.factor)
				v.unidadesTraidas = ventas.UnidadesDeStock(traido, x.factor)
				if v.unidadesAcopio > 0 {
					enReserva, err := reservas.ReservasDelRenglon(ctx, tx, v.orderItem)
					if err != nil {
						return err
					}
					candados = append(candados, enReserva...)
					enFalta, err := faltantes.Stocks(ctx, tx, v.orderItem)
					if err != nil {
						return err
					}
					candados = append(candados, enFalta...)
				}
				if v.unidadesTraidas > 0 {
					if sucursal == nil {
						return fallo("El pedido no tiene sucursal: no se sabe a qué depósito vuelve.")
					}
					candados = append(candados, reservas.Stock{Variante: v.variante, Sucursal: *sucursal})
				}
			}
			total = ventas.ACentavos(total + v.importe)
			vueltas = append(vueltas, v)
		}
		if len(vueltas) == 0 {
			return fallo("Elegí qué devuelve.")
		}

		destino := "deuda"
		switch {
		case plata != "":
			destino = plata
		case aCuenta:
			destino = "cuenta"
		default:
			var falta float64
			if err := tx.QueryRow(ctx, `SELECT greatest(`+fragmentos.ACobrarDelPedido+` - `+fragmentos.CobradoDelPedido+`, 0)::float8
				FROM orders o WHERE o.id = $1`, pedido).Scan(&falta); err != nil {
				return err
			}
			if total > falta+0.005 {
				if falta <= 0.005 {
					return fallo("El pedido ya está cobrado: la plata vuelve por la caja o el banco, no desde acá.")
				}
				return fallo("Lo devuelto (" + formato.Importe(total) + ") pasa lo que falta cobrar (" + formato.Importe(falta) + ").")
			}
		}

		var salida *facturacion.PlataDeLaDevolucion
		if destino == facturacion.DevolverPorCaja || destino == facturacion.DevolverPorAfuera {
			salida, err = facturacion.PrepararPlata(ctx, tx, pedido, destino, total, sucursal)
			if m := facturacion.Mensaje(err); m != "" {
				return fallo(m)
			}
			if err != nil {
				return err
			}
		}

		origen := "panel"
		if delMostrador {
			origen = "mostrador"
		}
		// La que sale por la caja o por afuera lleva la sucursal: el cierre Z
		// del turno la lee por ahí.
		var sucursalDeLaPlata *string
		if salida != nil {
			sucursalDeLaPlata = sucursal
		}
		if err := tx.QueryRow(ctx, `INSERT INTO devoluciones (clave, order_id, importe, destino, motivo, created_by_user_id, origen, branch_id)
			VALUES ($1, $2, $3::numeric, $4, $5, $6, $7, $8) RETURNING id::text`,
			clave, pedido, jsmath.Fijo2(total), destino, motivo, ses.UserID, origen, sucursalDeLaPlata).Scan(&out.ID); err != nil {
			return err
		}
		for _, v := range vueltas {
			if _, err := tx.Exec(ctx, `INSERT INTO devolucion_items (devolucion_id, order_item_id, cantidad, del_acopio, al_stock, importe)
				VALUES ($1, $2, $3::numeric, $4::numeric, $5, $6::numeric)`, out.ID, v.orderItem, jsmath.Texto(ventas.CantidadDeStock(v.cantidad)),
				jsmath.Texto(ventas.CantidadDeStock(v.delAcopio)), v.variante != "", jsmath.Fijo2(v.importe)); err != nil {
				return err
			}
		}

		// El stock, con los candados juntos y en orden.
		if err := reservas.BloquearEnOrden(ctx, tx, candados); err != nil {
			return err
		}
		nota := "Devolución " + p.numero
		// Lo que vuelve al galpón o deja de estar apartado es primero de los
		// pedidos que esperan esa medida (faltantes), el más viejo primero.
		var liberados []reservas.Stock
		for _, v := range vueltas {
			if v.variante == "" {
				continue
			}
			traidas := v.unidadesTraidas
			// Lo que el depósito anotó que falta se devuelve primero: no
			// tiene reserva ni está en el galpón (faltantes).
			acopio := v.unidadesAcopio
			if v.delAcopio > 0 {
				faltaba, err := faltantes.Consumir(ctx, tx, v.orderItem, v.delAcopio, faltantes.Sacado, "Se devolvió: "+motivo)
				if err != nil {
					return err
				}
				if faltaba > 0 {
					acopio = math.Max(0, ventas.CantidadDeStock(acopio-ventas.UnidadesDeStock(faltaba, v.factor)))
				}
			}
			if acopio > 0 {
				bajo, bajadas, err := reservas.ReducirReserva(ctx, tx, v.orderItem, acopio)
				if err != nil {
					return err
				}
				for _, b := range bajadas {
					liberados = append(liberados, b.Stock)
				}
				// Lo que no alcanzó a bajar (un redondeo) es lo que se llevó.
				traidas = ventas.CantidadDeStock(traidas + math.Max(0, acopio-bajo))
			}
			if traidas <= 0 || sucursal == nil {
				continue
			}
			if _, err := tx.Exec(ctx, `INSERT INTO inventory (variant_id, branch_id, qty) VALUES ($1, $2, $3::numeric)
				ON CONFLICT (variant_id, branch_id) DO UPDATE SET qty = inventory.qty + excluded.qty, updated_at = now()`,
				v.variante, *sucursal, jsmath.Texto(traidas)); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO inventory_movements (variant_id, branch_id, type, qty, note, created_by_user_id, documento_tipo, documento_id)
				VALUES ($1, $2, 'devolucion', $3::numeric, $4, $5, 'devolucion', $6)`, v.variante, *sucursal, jsmath.Texto(traidas), nota, ses.UserID, out.ID); err != nil {
				return err
			}
			liberados = append(liberados, reservas.Stock{Variante: v.variante, Sucursal: *sucursal})
		}
		if _, err := faltantes.Reponer(ctx, tx, liberados, &ses.UserID, "la devolución de "+p.numero); err != nil {
			return err
		}

		// La plata.
		if salida != nil {
			if err := salida.Mover(ctx, tx, out.ID, nota, motivo, ses.UserID); err != nil {
				if m := facturacion.Mensaje(err); m != "" {
					return fallo(m)
				}
				return err
			}
			if aFavor {
				if _, err := facturacion.DejarAFavor(ctx, tx, *p.customerID, *sucursal, p.numero, clave, ses.UserID, total); err != nil {
					if m := facturacion.Mensaje(err); m != "" {
						return fallo(m)
					}
					return err
				}
			}
		} else if destino == "cuenta" {
			var mov string
			if err := tx.QueryRow(ctx, `INSERT INTO account_movements (customer_id, tipo, monto, detalle, referencia, created_by_user_id)
				VALUES ($1, 'nota_credito', $2::numeric, $3, $4, $5) RETURNING id::text`, *p.customerID, jsmath.Fijo2(-total),
				"Devolución del pedido "+p.numero+": "+motivo, p.numero, ses.UserID).Scan(&mov); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE devoluciones SET account_movement_id = $2 WHERE id = $1`, out.ID, mov); err != nil {
				return err
			}
		} else if _, err := tx.Exec(ctx, `UPDATE orders o SET estado_pago = 'pagado', updated_at = now()
			WHERE o.id = $1 AND o.estado_pago IN ('pendiente', 'rechazado')
			  AND `+fragmentos.CobradoDelPedido+` > 0.005 AND `+fragmentos.CobradoDelPedido+` + 0.005 >= `+fragmentos.ACobrarDelPedido, pedido); err != nil {
			return err
		}

		// En el historial del pedido, con lo que volvió.
		var partes []string
		for _, v := range vueltas {
			partes = append(partes, jsmath.Texto(v.cantidad)+" "+v.descripcion)
		}
		renglon := "Devolución · " + strings.Join(partes, ", ") + " · " + formato.Importe(total) + " · " + motivo
		switch destino {
		case facturacion.DevolverPorCaja:
			renglon += " · Sale de la caja"
			comoVolvio = "en efectivo de la caja"
			if aFavor {
				renglon = strings.Replace(renglon, " · Sale de la caja", " · Queda a favor en su cuenta", 1)
				comoVolvio = "como saldo a favor en su cuenta"
			}
		case facturacion.DevolverPorAfuera:
			renglon += " · Vuelve por el banco"
			// El medio por el que volvió, el mismo que dice el cierre Z.
			var medio string
			if err := tx.QueryRow(ctx, `SELECT `+caja.MedioDeLaDevolucion+` FROM devoluciones d WHERE d.id = $1`, out.ID).Scan(&medio); err != nil {
				return err
			}
			comoVolvio = "por " + medioDeLaVuelta(medio)
			// Repartida entre varios medios: todos, con su importe.
			if tramos, err := caja.TramosDeLaDevolucion(ctx, tx, out.ID); err != nil {
				return err
			} else if len(tramos) > 1 {
				partes := make([]string, len(tramos))
				for i, t := range tramos {
					partes[i] = medioDeLaVuelta(t.Medio) + " (" + formato.Importe(t.Importe) + ")"
				}
				comoVolvio = "por " + strings.Join(partes[:len(partes)-1], ", ") + " y " + partes[len(partes)-1]
			}
		case "cuenta":
			renglon += " · A la cuenta corriente"
			comoVolvio = "a la cuenta corriente"
		default:
			comoVolvio = "descontada de lo que falta cobrar"
		}
		if _, err := tx.Exec(ctx, `INSERT INTO order_status_history (order_id, estado, nota, created_by_user_id) VALUES ($1, $2, $3, $4)`,
			pedido, p.estado, renglon, ses.UserID); err != nil {
			return err
		}
		// Lo que quedaba en acopio volvió y lo demás ya se lo llevó: el
		// pedido queda entregado, como con el remito que se lleva lo último.
		if _, err := entregas.CerrarSiNoQuedaNada(ctx, tx, pedido, "Devolución: no queda nada por retirar", &ses.UserID); err != nil {
			return err
		}
		out.Importe = total
		// Cuánto y de dónde sale la plata (jornada del vendedor, 8).
		out.Ok = facturacion.TextoDeLaDevolucion(total, comoVolvio, "")
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !out.Repetida {
		// Con el medio: «por $ 22.221» no decía si salió del cajón, del banco o
		// de la cuenta (mes 23).
		s.anotar(ctx, ses, sqlc.AccionAuditoriaCrear, "devolucion", out.ID, "Devolución sin factura del pedido "+numero+" por "+formato.Importe(out.Importe)+", "+comoVolvio, nil)
	}
	return &out, nil
}

// medioDeLaVuelta es el medio de una devolución por afuera, para la
// bitácora.
func medioDeLaVuelta(medio string) string {
	if n, ok := map[string]string{
		"efectivo": "efectivo", "transferencia": "transferencia", "deposito": "depósito bancario", "cheque": "cheque", "echeq": "e-Cheq",
		"debito": "débito", "credito": "crédito", "tarjeta_debito": "débito",
		"tarjeta_credito": "crédito", "mercado_pago": "Mercado Pago", "cuenta_corriente": "cuenta corriente",
	}[medio]; ok {
		return n
	}
	return "el banco"
}

// ParaDevolverSinFactura es lo que necesita el diálogo de la devolución sin
// factura: cuánto queda por devolver de cada renglón (decía «de 8 u.» con
// dos ya devueltas) y por dónde puede volver la plata.
type ParaDevolverSinFactura struct {
	Renglones []RenglonQueQueda `json:"renglones"`
	// Deuda es lo que falta cobrar (lo devuelto la baja); ACuenta, que la
	// nota va a la cuenta corriente del cliente.
	Deuda   float64 `json:"deuda"`
	ACuenta bool    `json:"aCuenta"`
	// Caja y Afuera: lo cobrado en efectivo y por los demás medios que
	// todavía no volvió.
	Caja        float64 `json:"caja"`
	Afuera      float64 `json:"afuera"`
	CajaAbierta bool    `json:"cajaAbierta"`
	// ConCliente: se le puede dejar saldo a favor (casos, 60).
	ConCliente bool `json:"conCliente"`
}

// RenglonQueQueda es lo que todavía se puede devolver de un renglón, y la
// plata que vuelve si se devuelve todo eso (neto del descuento del pedido).
type RenglonQueQueda struct {
	OrderItemID string  `json:"orderItemId"`
	Queda       float64 `json:"queda"`
	Neto        float64 `json:"neto"`
}

// importeDeLaVuelta es la plata de devolver `cantidad` de un renglón que se
// cobró `neto` por `vendido`: la parte de lo que todavía no volvió. Lo
// último que queda devuelve justo lo que falta, sin el centavo de redondeo
// que sobraba de a partes. El diálogo hace la misma cuenta.
func importeDeLaVuelta(neto, vendido, devuelto, yaDevuelto, cantidad float64) float64 {
	queda := ventas.CantidadDeStock(vendido - devuelto)
	falta := ventas.ACentavos(math.Max(0, neto-yaDevuelto))
	if queda <= 0 {
		return 0
	}
	if cantidad >= queda-1e-9 {
		return falta
	}
	return ventas.ACentavos(float64(falta*cantidad) / queda)
}

// DatosDeDevolucion arma ParaDevolverSinFactura.
func (s *Servicio) DatosDeDevolucion(ctx context.Context, pedido string) (*ParaDevolverSinFactura, error) {
	out := ParaDevolverSinFactura{Renglones: []RenglonQueQueda{}}
	err := s.pool.QueryRow(ctx, `
		SELECT o.customer_id IS NOT NULL AND (coalesce(o.medio_pago = 'cuenta_corriente', false) OR EXISTS (SELECT 1 FROM account_movements am
		         WHERE am.customer_id = o.customer_id AND am.referencia = o.numero AND am.tipo = 'compra')),
		       greatest(`+fragmentos.ACobrarDelPedido+` - `+fragmentos.CobradoDelPedido+`, 0)::float8,
		       EXISTS (SELECT 1 FROM cash_sessions cs WHERE cs.branch_id = o.branch_id AND cs.estado = 'abierta'),
		       o.customer_id IS NOT NULL
		FROM orders o WHERE o.id = $1`, pedido).Scan(&out.ACuenta, &out.Deuda, &out.CajaAbierta, &out.ConCliente)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, noEsta("No se encontró el pedido.")
	}
	if err != nil {
		return nil, err
	}
	netos, err := netosDeLosRenglones(ctx, s.pool, pedido)
	if err != nil {
		return nil, err
	}
	filas, err := s.pool.Query(ctx, `
		SELECT oi.id::text, oi.cantidad::float8,
		       coalesce((SELECT sum(di.cantidad) FROM devolucion_items di WHERE di.order_item_id = oi.id), 0)::float8,
		       coalesce((SELECT sum(di.importe) FROM devolucion_items di WHERE di.order_item_id = oi.id), 0)::float8
		FROM order_items oi WHERE oi.order_id = $1 ORDER BY oi.id`, pedido)
	if err != nil {
		return nil, err
	}
	for filas.Next() {
		var r RenglonQueQueda
		var vendido, devuelto, yaDevuelto float64
		if err := filas.Scan(&r.OrderItemID, &vendido, &devuelto, &yaDevuelto); err != nil {
			filas.Close()
			return nil, err
		}
		r.Queda = ventas.CantidadDeStock(math.Max(0, vendido-devuelto))
		if r.Queda > 0 {
			r.Neto = importeDeLaVuelta(netos[r.OrderItemID], vendido, devuelto, yaDevuelto, r.Queda)
		}
		out.Renglones = append(out.Renglones, r)
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return nil, err
	}
	if !out.ACuenta {
		t, err := facturacion.TopesDelPedido(ctx, s.pool, pedido)
		if err != nil {
			return nil, err
		}
		out.Caja, out.Afuera = t.Caja, t.Afuera
	}
	return &out, nil
}
