package mostrador

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/entregas"
	"mjbj/internal/jsmath"
	"mjbj/internal/plataforma"
)

// PrevistaDeAnulacion es lo que va a pasar si se anula la venta, para
// decirlo en el diálogo antes de confirmar (casos de la dueña, 13): la plata
// que sale de la caja abierta, la deuda que se cancela, lo que hay que
// devolver por el posnet o el banco, los cheques que vuelven, lo que vuelve
// al stock y la factura que espera su nota de crédito. Solo lee, con las
// mismas cuentas y los mismos rechazos que anularEnTransaccion: lo que dice
// el diálogo es lo que después hace la anulación.
type PrevistaDeAnulacion struct {
	Numero string  `json:"numero"`
	Total  float64 `json:"total"`
	// NoSePuede es el motivo por el que no se puede anular (vacío si se puede).
	NoSePuede string `json:"noSePuede"`
	// Efectivo sale del turno abierto de Sucursal; CajaAbierta dice si hay.
	Efectivo    float64 `json:"efectivo"`
	Sucursal    string  `json:"sucursal"`
	CajaAbierta bool    `json:"cajaAbierta"`
	// Cuenta es la deuda que se cancela en la cuenta corriente.
	Cuenta float64 `json:"cuenta"`
	// PorAfuera es lo que se devuelve por el posnet o el banco.
	PorAfuera float64  `json:"porAfuera"`
	Cheques   []string `json:"cheques"`
	// Renglones con producto: vuelven al stock si volvió la mercadería.
	Renglones int `json:"renglones"`
	// La factura que queda viva y pide la nota de crédito (o la baja, sin CAE).
	FacturaID     *string `json:"facturaId"`
	Factura       *string `json:"factura"`
	FacturaSinCAE bool    `json:"facturaSinCae"`
	// Cortes en la cola o en la máquina que se caen con la venta.
	Cortes int `json:"cortes"`
	// CobraCortes son los cortes de otro pedido cuyo cobro es esta venta (el
	// pedido aparte de «Cobrar aparte»): anulada, lo de esos cortes queda
	// otra vez sin cobrar. El diálogo no decía nada (recorrido del 29/12).
	CobraCortes []string `json:"cobraCortes"`
}

// Prever arma la PrevistaDeAnulacion de una venta del mostrador.
func (s *Servicio) Prever(ctx context.Context, pedido string) (PrevistaDeAnulacion, error) {
	p := PrevistaDeAnulacion{Cheques: []string{}, CobraCortes: []string{}}
	if !plataforma.UUIDValido(pedido) {
		p.NoSePuede = "No encontramos la venta."
		return p, nil
	}
	var origen, estado string
	var total jsmath.Num
	var sucursal *string
	err := s.pool.QueryRow(ctx, `SELECT o.numero, o.origen::text, o.estado::text, o.total, b.name,
		  EXISTS (SELECT 1 FROM cash_sessions cs WHERE cs.branch_id = coalesce(o.caja_branch_id, o.branch_id) AND cs.estado = 'abierta'),
		  (SELECT count(*)::int FROM order_items i WHERE i.order_id = o.id AND i.variant_id IS NOT NULL),
		  (SELECT count(*)::int FROM cutting_orders c WHERE c.order_id = o.id AND c.estado IN ('en-cola', 'en-proceso'))
		FROM orders o LEFT JOIN branches b ON b.id = coalesce(o.caja_branch_id, o.branch_id) WHERE o.id = $1`, pedido).
		Scan(&p.Numero, &origen, &estado, &total, &sucursal, &p.CajaAbierta, &p.Renglones, &p.Cortes)
	if errors.Is(err, pgx.ErrNoRows) {
		p.NoSePuede = "No encontramos la venta."
		return p, nil
	}
	if err != nil {
		return p, err
	}
	p.Total = total.F()
	if sucursal != nil {
		p.Sucursal = *sucursal
	}
	no := func(m string) {
		if p.NoSePuede == "" {
			p.NoSePuede = m
		}
	}
	switch {
	case origen != "mostrador":
		no("Esto anula ventas de mostrador. Un pedido del sitio se cancela desde Pedidos.")
	case estado == "cancelado":
		no("Esa venta ya estaba anulada.")
	}
	// Por medio, sin lo que ya devolvieron las devoluciones parciales.
	err = s.pool.QueryRow(ctx, `
		SELECT greatest(0, coalesce((SELECT sum(importe) FROM order_payments WHERE order_id = o.id AND medio = 'efectivo'),
		                            CASE WHEN o.medio_pago = 'efectivo' AND NOT EXISTS (SELECT 1 FROM order_payments WHERE order_id = o.id) THEN o.total END, 0)
		         - coalesce((SELECT sum(importe) FROM devoluciones WHERE order_id = o.id AND destino = 'caja'), 0))::float8,
		       greatest(0, coalesce((SELECT sum(importe) FROM order_payments WHERE order_id = o.id AND medio = 'cuenta_corriente'),
		                            CASE WHEN o.medio_pago = 'cuenta_corriente' AND NOT EXISTS (SELECT 1 FROM order_payments WHERE order_id = o.id) THEN o.total END, 0)
		         - coalesce((SELECT sum(importe) FROM devoluciones WHERE order_id = o.id AND destino = 'cuenta'), 0))::float8,
		       greatest(0, coalesce((SELECT sum(pa.monto - coalesce((SELECT sum(t.importe) FROM payment_refunds t WHERE t.payment_id = pa.id), 0))
		         FROM payments pa WHERE pa.order_id = o.id AND pa.estado = 'aprobado'
		           AND coalesce(pa.medio, '') NOT IN ('efectivo', 'cuenta_corriente', 'cheque')), 0))::float8
		FROM orders o WHERE o.id = $1`, pedido).Scan(&p.Efectivo, &p.Cuenta, &p.PorAfuera)
	if err != nil {
		return p, err
	}
	// Con detalle de pagos manda el detalle: el medio único es de las viejas.
	p.Efectivo, p.Cuenta, p.PorAfuera = jsmath.Redondear2(p.Efectivo), jsmath.Redondear2(p.Cuenta), jsmath.Redondear2(p.PorAfuera)
	filas, err := s.pool.Query(ctx, `SELECT c.numero, c.estado::text FROM cheques c
		JOIN order_payments op ON op.id = c.order_payment_id WHERE op.order_id = $1 ORDER BY c.numero`, pedido)
	if err != nil {
		return p, err
	}
	var numero, estadoCheque string
	if _, err := pgx.ForEachRow(filas, []any{&numero, &estadoCheque}, func() error {
		switch estadoCheque {
		case "cartera":
			p.Cheques = append(p.Cheques, numero)
		case "anulado":
		default:
			no("El cheque N° " + numero + " de esta venta ya salió de la cartera. Resolvelo desde Cheques antes de anular.")
		}
		return nil
	}); err != nil {
		return p, err
	}
	filas, err = s.pool.Query(ctx, `SELECT numero FROM cutting_orders
		WHERE cargo_order_id = $1 AND order_id IS DISTINCT FROM $1 AND estado <> 'cancelado' ORDER BY numero`, pedido)
	if err != nil {
		return p, err
	}
	if p.CobraCortes, err = pgx.CollectRows(filas, pgx.RowTo[string]); err != nil {
		return p, err
	}
	if m, err := corteQueFrenaLaAnulacion(ctx, s.pool, pedido); err != nil {
		return p, err
	} else if m != "" {
		no(m)
	}
	var conRetiro bool
	if err := s.pool.QueryRow(ctx, `SELECT exists(SELECT 1 FROM deliveries WHERE order_id = $1 AND estado <> 'anulada'
		AND NOT (estado = 'preparada' AND notas IS NOT DISTINCT FROM $2))`, pedido, entregas.NotaConstanciaACuenta).Scan(&conRetiro); err != nil {
		return p, err
	}
	if conRetiro {
		no("Ya salió mercadería con remito: lo que queda por retirar se devuelve con «Devolver», y para anular toda la venta primero se anula el remito en «Entregas y acopio».")
	}
	var fid, fnum, ftipo string
	var sinCAE bool
	err = s.pool.QueryRow(ctx, `SELECT id::text, lpad(punto_venta::text, 4, '0') || '-' || lpad(numero::text, 8, '0'), tipo::text, cae IS NULL
		FROM invoices WHERE order_id = $1 AND estado <> 'anulada' AND tipo::text LIKE 'factura%' ORDER BY created_at LIMIT 1`, pedido).
		Scan(&fid, &fnum, &ftipo, &sinCAE)
	if err == nil {
		nombre := "Factura " + strings.ToUpper(ftipo[len(ftipo)-1:]) + " " + fnum
		p.FacturaID, p.Factura, p.FacturaSinCAE = &fid, &nombre, sinCAE
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return p, err
	}
	if p.Efectivo > 0 && !p.CajaAbierta {
		no("La venta fue en efectivo y no hay caja abierta en " + p.Sucursal + ". Abrí la caja para poder devolver la plata.")
	}
	return p, nil
}
