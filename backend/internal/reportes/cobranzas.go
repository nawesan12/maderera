package reportes

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/jsmath"
)

// Las cobranzas del período (/admin/pagos).
//
// La pantalla se llamaba «Cobros» y mostraba solo los cobros en línea (la
// tabla payments): lo que se cobraba en el mostrador, desde la ficha de un
// cliente o con un cheque no aparecía, y el total del mes no era el de
// nadie. Ahora es toda la plata que entró de clientes:
//
//   - **Los recibos** emitidos en el período, de cualquier origen (el panel,
//     el mostrador, el portal, Mercado Pago, el cobro de una factura), con sus
//     partes: cada medio con su importe y, si es un cheque, el cheque. Los
//     anulados se listan marcados y no suman.
//   - **Los cobros en línea que ningún recibo nombra**: el pedido pagado en
//     el sitio con Mercado Pago o con una transferencia informada y
//     acreditada. No emiten recibo, pero son plata cobrada.
//   - **Las devoluciones que sacaron plata** (por la caja o por afuera), en
//     negativo y con la nota de crédito: la que se pagaba por «Otro medio»
//     no aparecía en ningún lado (mes simulado, M2S3-046). Se listan como
//     egreso y no cambian «Cobrado», que es lo que entró.
//
// Y, desde el mes simulado (H137/H349), **lo cobrado en el mostrador**: con
// 36 ventas cobradas la pantalla decía «Cobrado $ 0». Las ventas no se
// listan renglón por renglón (están en Caja, «Emitido en el mostrador»),
// pero suman en lo cobrado y en cada medio, sin la cuenta corriente, que no
// es plata. Lo que pagó un cheque que después rebotó no suma: no entró.

// ParteDeCobranza es un medio de un cobro.
type ParteDeCobranza struct {
	Medio    string  `json:"medio"`
	Importe  float64 `json:"importe"`
	ChequeID *string `json:"chequeId"`
}

// Cobranza es un renglón: un recibo o un cobro en línea sin recibo.
type Cobranza struct {
	ID         string    `json:"id"`
	Tipo       string    `json:"tipo"` // «recibo», «en-linea» o «devolucion» (en negativo)
	Numero     *string   `json:"numero"`
	Fecha      time.Time `json:"fecha"`
	Cliente    string    `json:"cliente"`
	CustomerID *string   `json:"customerId"`
	OrderID    *string   `json:"orderId"`
	// Pedido es el número del pedido que cobró (un recibo de un pedido
	// puntual no es de la cuenta corriente: mes simulado, H268).
	Pedido  *string           `json:"pedido"`
	Origen  string            `json:"origen"`
	Anulado bool              `json:"anulado"`
	Total   float64           `json:"total"`
	Partes  []ParteDeCobranza `json:"partes"`
}

// TotalPorMedio es lo cobrado por un medio en el período.
type TotalPorMedio struct {
	Medio    string  `json:"medio"`
	Total    float64 `json:"total"`
	Cantidad int     `json:"cantidad"`
}

// Cobranzas es la página pedida y los totales del período entero (sumados
// en la base, no en la página).
type Cobranzas struct {
	Filas    []Cobranza      `json:"filas"`
	Total    int             `json:"total"`
	Cobrado  float64         `json:"cobrado"`
	PorMedio []TotalPorMedio `json:"porMedio"`
	// Ventas es cuántas ventas del mostrador entraron en lo cobrado.
	Ventas int `json:"ventas"`
	// Devoluciones y Devuelto: los renglones de devolución de Total y lo que
	// sacaron. La tarjeta decía «7 cobros» con 6 cobros y una devolución
	// listada (cuadre de los números, 22/12/2026); lo devuelto no resta de
	// Cobrado, que es lo que entró, y se dice aparte.
	Devoluciones int     `json:"devoluciones"`
	Devuelto     float64 `json:"devuelto"`
}

// cobradoEnElMostrador son los pagos de las ventas del mostrador del
// período, sin la cuenta corriente ni los cheques rechazados, con el medio
// dicho como en los recibos.
const cobradoEnElMostrador = `
	SELECT CASE op.medio::text WHEN 'debito' THEN 'tarjeta_debito' WHEN 'credito' THEN 'tarjeta_credito' ELSE op.medio::text END AS medio,
	       op.importe, op.order_id
	FROM order_payments op JOIN orders o ON o.id = op.order_id
	WHERE o.origen = 'mostrador' AND o.estado <> 'cancelado' AND op.medio::text <> 'cuenta_corriente'
	  AND NOT EXISTS (SELECT 1 FROM cheques ch WHERE ch.order_payment_id = op.id AND ch.estado = 'rechazado')
	  AND ($1::timestamptz IS NULL OR op.created_at >= $1) AND ($2::timestamptz IS NULL OR op.created_at < $2)`

// chequeRechazadoDelRecibo es lo que de los recibos del período pagó un
// cheque que rebotó (el recibo queda emitido; la deuda volvió con una nota
// de débito).
const chequeRechazadoDelRecibo = `
	SELECT coalesce(sum(rp.importe), 0) FROM receipt_parts rp JOIN receipts r ON r.id = rp.receipt_id JOIN cheques ch ON ch.id = rp.cheque_id
	WHERE r.estado = 'emitido' AND ch.estado = 'rechazado'
	  AND ($1::timestamptz IS NULL OR r.created_at >= $1) AND ($2::timestamptz IS NULL OR r.created_at < $2)`

// cobranzasDelPeriodo: los recibos y los cobros en línea sin recibo, en un
// solo orden de fecha. Las fechas son instantes: el período en hora
// argentina.
const cobranzasDelPeriodo = `
	SELECT 'recibo' AS tipo, r.id, r.numero, r.created_at AS fecha, r.recibido_de AS cliente, r.customer_id, r.order_id AS order_id,
	       (SELECT o.numero FROM orders o WHERE o.id = r.order_id) AS pedido,
	       r.origen::text AS origen, r.estado = 'anulado' AS anulado, r.total
	FROM receipts r
	WHERE ($1::timestamptz IS NULL OR r.created_at >= $1) AND ($2::timestamptz IS NULL OR r.created_at < $2)
	UNION ALL
	SELECT 'en-linea', p.id, NULL, coalesce(p.acreditado_at, p.created_at), coalesce(cu.nombre, o.contacto_nombre, 'Sin ficha'),
	       p.customer_id, p.order_id, o.numero, p.proveedor::text, false, p.monto
	FROM payments p LEFT JOIN customers cu ON cu.id = p.customer_id LEFT JOIN orders o ON o.id = p.order_id
	WHERE p.estado = 'aprobado' AND p.proveedor IN ('mercado_pago', 'transferencia')
	  -- La transferencia que llega con el pedido ya cobrado queda en cero y
	  -- la plata va entera en su recibo (pagos.deMasDeLaTransferencia): el
	  -- renglón de $ 0 se listaba y se contaba como un cobro más.
	  AND p.monto > 0
	  AND NOT EXISTS (SELECT 1 FROM receipt_parts rp WHERE rp.payment_id = p.id)
	  AND ($1::timestamptz IS NULL OR coalesce(p.acreditado_at, p.created_at) >= $1)
	  AND ($2::timestamptz IS NULL OR coalesce(p.acreditado_at, p.created_at) < $2)
	UNION ALL
	SELECT 'devolucion', coalesce(d.nota_id, d.id), (SELECT lpad(n.punto_venta::text, 4, '0') || '-' || lpad(n.numero::text, 8, '0') FROM invoices n WHERE n.id = d.nota_id),
	       d.created_at, coalesce(cu.nombre, o.contacto_nombre, 'Sin ficha'), o.customer_id, d.order_id, o.numero, d.destino, false, -d.importe
	FROM devoluciones d JOIN orders o ON o.id = d.order_id LEFT JOIN customers cu ON cu.id = o.customer_id
	WHERE d.destino IN ('caja', 'afuera')
	  AND ($1::timestamptz IS NULL OR d.created_at >= $1) AND ($2::timestamptz IS NULL OR d.created_at < $2)`

// Cobranzas arma la página y los totales por medio.
func (s *Servicio) Cobranzas(ctx context.Context, p Periodo, limite, desplazamiento int) (Cobranzas, error) {
	out := Cobranzas{Filas: []Cobranza{}, PorMedio: []TotalPorMedio{}}
	var cobrado, devuelto jsmath.Num
	if err := s.lectura.QueryRow(ctx, `SELECT count(*)::int, coalesce(sum(total) FILTER (WHERE NOT anulado AND tipo <> 'devolucion'), 0),
		  (count(*) FILTER (WHERE tipo = 'devolucion'))::int, coalesce(-sum(total) FILTER (WHERE tipo = 'devolucion'), 0)
		FROM (`+cobranzasDelPeriodo+`) c`,
		p.Desde, p.Hasta).Scan(&out.Total, &cobrado, &out.Devoluciones, &devuelto); err != nil {
		return out, err
	}
	out.Devuelto = devuelto.F()
	var mostrador, rebotado jsmath.Num
	if err := s.lectura.QueryRow(ctx, `SELECT coalesce(sum(importe), 0), count(DISTINCT order_id)::int FROM (`+cobradoEnElMostrador+`) m`,
		p.Desde, p.Hasta).Scan(&mostrador, &out.Ventas); err != nil {
		return out, err
	}
	if err := s.lectura.QueryRow(ctx, chequeRechazadoDelRecibo, p.Desde, p.Hasta).Scan(&rebotado); err != nil {
		return out, err
	}
	out.Cobrado = jsmath.Redondear2(float64(cobrado.F()-rebotado.F()) + mostrador.F())

	// Por medio: las partes de los recibos emitidos y, de los cobros en
	// línea, el proveedor (mercado_pago o transferencia).
	rs, err := s.lectura.Query(ctx, `
		SELECT medio, sum(importe), count(*)::int FROM (
		  SELECT rp.medio::text AS medio, rp.importe FROM receipt_parts rp JOIN receipts r ON r.id = rp.receipt_id
		  WHERE r.estado = 'emitido' AND ($1::timestamptz IS NULL OR r.created_at >= $1) AND ($2::timestamptz IS NULL OR r.created_at < $2)
		    AND NOT EXISTS (SELECT 1 FROM cheques ch WHERE ch.id = rp.cheque_id AND ch.estado = 'rechazado')
		  UNION ALL
		  SELECT origen, total FROM (`+cobranzasDelPeriodo+`) c WHERE tipo = 'en-linea'
		  UNION ALL
		  SELECT medio, importe FROM (`+cobradoEnElMostrador+`) m
		) x GROUP BY medio ORDER BY sum(importe) DESC`, p.Desde, p.Hasta)
	if err != nil {
		return out, err
	}
	var m TotalPorMedio
	var total jsmath.Num
	if _, err := pgx.ForEachRow(rs, []any{&m.Medio, &total, &m.Cantidad}, func() error {
		m.Total = total.F()
		out.PorMedio = append(out.PorMedio, m)
		return nil
	}); err != nil {
		return out, err
	}

	rs, err = s.lectura.Query(ctx, `SELECT tipo, id, numero, fecha, cliente, customer_id, order_id, pedido, origen, anulado, total FROM (`+cobranzasDelPeriodo+`) c
		ORDER BY fecha DESC, id LIMIT $3 OFFSET $4`, p.Desde, p.Hasta, limite, desplazamiento)
	if err != nil {
		return out, err
	}
	recibos := []string{}
	indice := map[string]int{}
	devoluciones := []string{}
	indiceDev := map[string]int{}
	var c Cobranza
	if _, err := pgx.ForEachRow(rs, []any{&c.Tipo, &c.ID, &c.Numero, &c.Fecha, &c.Cliente, &c.CustomerID, &c.OrderID, &c.Pedido, &c.Origen, &c.Anulado, &total}, func() error {
		c.Total = total.F()
		c.Partes = []ParteDeCobranza{}
		if c.Tipo == "recibo" {
			indice[c.ID] = len(out.Filas)
			recibos = append(recibos, c.ID)
		} else if c.Tipo == "devolucion" {
			// Por dónde salió: el efectivo de la caja o, por afuera, cada
			// medio de los cobros que devolvió (devolucionesPorMedio).
			indiceDev[c.ID] = len(out.Filas)
			devoluciones = append(devoluciones, c.ID)
		} else {
			// El cobro en línea es una sola parte: su proveedor.
			c.Partes = append(c.Partes, ParteDeCobranza{Medio: c.Origen, Importe: c.Total})
		}
		out.Filas = append(out.Filas, c)
		return nil
	}); err != nil {
		return out, err
	}
	if len(devoluciones) > 0 {
		rs, err = s.lectura.Query(ctx, `
			SELECT coalesce(d.nota_id, d.id)::text, x.medio, -sum(x.importe) FROM devoluciones d JOIN LATERAL (
			  SELECT 'efectivo' AS medio, d.importe AS importe WHERE d.destino = 'caja'
			  UNION ALL
			  SELECT coalesce(p.medio, 'mercado_pago'), t.importe FROM payment_refunds t JOIN payments p ON p.id = t.payment_id
			    WHERE t.devolucion_id = d.id AND d.destino = 'afuera'
			  UNION ALL
			  SELECT t.medio::text, t.importe FROM receipt_refunds t WHERE t.devolucion_id = d.id AND d.destino = 'afuera') x ON true
			WHERE coalesce(d.nota_id, d.id)::text = ANY($1::text[]) GROUP BY 1, 2 ORDER BY 1, 2`, devoluciones)
		if err != nil {
			return out, err
		}
		var id string
		var parte ParteDeCobranza
		if _, err := pgx.ForEachRow(rs, []any{&id, &parte.Medio, &total}, func() error {
			parte.Importe = total.F()
			f := &out.Filas[indiceDev[id]]
			f.Partes = append(f.Partes, parte)
			return nil
		}); err != nil {
			return out, err
		}
	}
	if len(recibos) == 0 {
		return out, nil
	}
	rs, err = s.lectura.Query(ctx, `SELECT receipt_id, medio::text, importe, cheque_id FROM receipt_parts WHERE receipt_id = ANY($1::uuid[]) ORDER BY receipt_id, orden`, recibos)
	if err != nil {
		return out, err
	}
	var id string
	var parte ParteDeCobranza
	_, err = pgx.ForEachRow(rs, []any{&id, &parte.Medio, &total, &parte.ChequeID}, func() error {
		parte.Importe = total.F()
		f := &out.Filas[indice[id]]
		f.Partes = append(f.Partes, parte)
		return nil
	})
	return out, err
}
