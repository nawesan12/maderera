package reportes

import (
	"context"
	"math"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/cobros"
	"mjbj/internal/jsmath"
	"mjbj/internal/reglas"
	"mjbj/internal/ventas/fragmentos"
)

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// Los asientos de cobro del cierre. Antes salían solo de los cobros de una
// factura (invoice_payments): lo que se cobraba con recibo sin pasar por una
// factura —la cuenta corriente desde la ficha o el mostrador, Mercado Pago,
// una transferencia, un cheque aceptado, una retención— no se asentaba, y
// «Deudores por ventas» del CSV no coincidía con las cuentas corrientes.
//
// Ahora hay tres fuentes que no se pisan:
//
//   - **Los recibos** (receipts + receipt_parts): toda la plata que entra de
//     un cliente fuera del carrito pasa por cobros.EmitirRecibo, también el
//     cobro de una factura. El recibo emitido en el período se asienta; el
//     anulado, además, con su contraasiento en la fecha de anulación.
//   - **Los cobros de una factura sin recibo** (invoice_payments con
//     receipt_id nulo): los de antes de los recibos. Los que tienen recibo
//     ya están en el recibo y no se asientan otra vez.
//   - **Los pagos sin recibo** (payments que ninguna parte de recibo
//     nombra): la venta del mostrador cobrada al contado y el pedido pagado
//     en línea no emiten recibo. Se asientan contra Deudores **solo si el
//     pedido tiene factura** (con CAE), que es la que debitó Deudores, y si
//     esa factura no tiene cobros propios de antes de los recibos (los de
//     invoice_payments sin recibo, que ya se asientan solos). Lo que se le
//     cobró con un recibo no cuenta: el recibo se asienta aparte, y con eso
//     la venta mixta del mostrador cuya parte a cuenta corriente se cobraba
//     después desde Facturación perdía hacia atrás el cobro con tarjeta, y
//     Deudores quedaba debiendo esa parte para siempre (también en meses ya
//     entregados). La fecha es la del cobro o, si la
//     factura salió después, la de la factura: así un mes ya cerrado no
//     cambia porque se facture tarde. Una venta sin factura no tiene asiento
//     de venta, así que tampoco de cobro. También entran los pagos de deuda
//     de antes de los recibos.
//
// Los reintegros (el pago reintegrado, la venta del mostrador anulada, los
// tramos de un reintegro parcial en payment_refunds) son el cobro al revés.

// reciboAAsentar es un recibo del período con sus partes.
type reciboAAsentar struct {
	id, numero, cliente string
	emitido             time.Time
	anulado             *time.Time
	partes              []ParteDeRecibo
}

func recibos2partes(rs []*reciboAAsentar) map[string]*[]ParteDeRecibo {
	out := make(map[string]*[]ParteDeRecibo, len(rs))
	for _, r := range rs {
		out[r.id] = &r.partes
	}
	return out
}

// retencionesPorImpuesto parte la «retencion» de cada recibo en las de cada
// impuesto (retenciones_sufridas del recibo), así cada una va a la cuenta de
// su impuesto. Si no suman lo mismo que la parte (un recibo viejo, una carga
// a mano), la parte queda entera y va a Retenciones sufridas.
func (s *Servicio) retencionesPorImpuesto(ctx context.Context, partes map[string]*[]ParteDeRecibo) error {
	if len(partes) == 0 {
		return nil
	}
	ids := make([]string, 0, len(partes))
	for id := range partes {
		ids = append(ids, id)
	}
	rs, err := s.pool.Query(ctx, `SELECT receipt_id::text, impuesto::text, sum(importe)::float8 FROM retenciones_sufridas
		WHERE receipt_id = ANY($1::uuid[]) GROUP BY receipt_id, impuesto ORDER BY receipt_id, impuesto`, ids)
	if err != nil {
		return err
	}
	defer rs.Close()
	porRecibo := map[string][]ParteDeRecibo{}
	for rs.Next() {
		var id, impuesto string
		var importe float64
		if err := rs.Scan(&id, &impuesto, &importe); err != nil {
			return err
		}
		porRecibo[id] = append(porRecibo[id], ParteDeRecibo{Medio: "retencion", Importe: importe, Impuesto: impuesto})
	}
	if err := rs.Err(); err != nil {
		return err
	}
	for id, sufridas := range porRecibo {
		ps := partes[id]
		var enParte, enSufridas float64
		var resto []ParteDeRecibo
		for _, p := range *ps {
			if p.Medio == "retencion" {
				enParte = float64(enParte + p.Importe)
			} else {
				resto = append(resto, p)
			}
		}
		for _, p := range sufridas {
			enSufridas = float64(enSufridas + p.Importe)
		}
		if math.Abs(enParte-enSufridas) > toleranciaAsiento {
			continue
		}
		*ps = append(sufridas, resto...)
	}
	return nil
}

func mayorFecha(a time.Time, b *time.Time) time.Time {
	if b != nil && b.After(a) {
		return *b
	}
	return a
}

func entre(t, desde, hasta time.Time) bool { return !t.Before(desde) && !t.After(hasta) }

// repartoHasta recorre las cuentas hasta `hasta` (cobros.RepartirCobros).
// Solo lee: los recibos de antes que no tienen el reparto fijado se calculan
// con la misma regla que los fijaría (cobros.FijarRepartosDeAntes, el
// comando «mjbj repartos»), pero no se guardan. Mirar el cierre es un GET.
//
// La vista del cierre pide a la vez los pendientes y los asientos de los dos
// circuitos, y los tres reparten hasta el mismo instante: el que llega
// mientras otro ya está calculando espera ese mismo cálculo (compartido) en
// vez de hacer el suyo. **El resultado es de todos los que lo esperaron:
// nadie lo puede modificar** (CalcularAging copia antes de ordenar,
// CsvDeudores ordena sus propias claves). No se guarda nada después: el que
// llega cuando terminó reparte de nuevo, con los hechos de ese momento.
func (s *Servicio) repartoHasta(ctx context.Context, hasta time.Time) (cobros.ResultadoDelReparto, error) {
	if l, ok := ctx.Value(claveDelLote{}).(*loteDeEventos); ok && !hasta.After(l.hasta) {
		return cobros.RepartirCobros(l.hastaEl(hasta)), nil
	}
	return compartido(ctx, &s.repartos, strconv.FormatInt(hasta.UnixNano(), 10), func(c context.Context) (cobros.ResultadoDelReparto, error) {
		return s.cargarReparto(c, hasta)
	})
}

// loteDeEventos son los hechos de las cuentas leídos una vez para todo un
// pedido que reparte hasta más de un instante: el paquete del mes reparte
// hasta el fin del mes (los asientos) y hasta ahora (los deudores). Los
// eventos hasta un instante anterior son los mismos con fecha hasta ahí
// (CargarEventos filtra cada rama por la fecha que devuelve, y lo que trae
// de cada recibo no depende de hasta dónde se lee), y RepartirCobros los
// ordena por cuenta, fecha, tipo e id: el reparto sale igual que leyéndolos
// de nuevo, con una ida menos a la base (TestElLoteReparteIgual).
type loteDeEventos struct {
	hasta time.Time
	ev    []cobros.EventoDeCuenta
}

type claveDelLote struct{}

// hastaEl son los eventos del lote con fecha hasta `hasta`.
func (l *loteDeEventos) hastaEl(hasta time.Time) []cobros.EventoDeCuenta {
	out := make([]cobros.EventoDeCuenta, 0, len(l.ev))
	for _, e := range l.ev {
		if !e.Fecha.After(hasta) {
			out = append(out, e)
		}
	}
	return out
}

// conLoteDeEventos lee los eventos hasta `hasta` y los deja en el contexto:
// desde ahí, repartoHasta de ese instante o de uno anterior reparte con
// ellos en vez de volver a leerlos.
func (s *Servicio) conLoteDeEventos(ctx context.Context, hasta time.Time) (context.Context, error) {
	ev, err := s.cargarEventos(ctx, hasta)
	if err != nil {
		return ctx, err
	}
	return context.WithValue(ctx, claveDelLote{}, &loteDeEventos{hasta: hasta, ev: ev}), nil
}

// cargarReparto lee los eventos por el pool de los reportes, en una
// transacción de solo lectura: apaga el JIT y fuerza el plan a medida
// (cobros.PlanDelReparto), y es REPEATABLE READ porque CargarEventos son dos
// consultas (los eventos y los pendientes de los recibos) que tienen que ver
// la misma foto de la base. Reparte afuera, con la conexión ya devuelta: el
// pool de los reportes tiene cuatro.
func (s *Servicio) cargarReparto(ctx context.Context, hasta time.Time) (cobros.ResultadoDelReparto, error) {
	ev, err := s.cargarEventos(ctx, hasta)
	if err != nil {
		return cobros.ResultadoDelReparto{}, err
	}
	return cobros.RepartirCobros(ev), nil
}

// cargarEventos es la lectura de cargarReparto.
func (s *Servicio) cargarEventos(ctx context.Context, hasta time.Time) ([]cobros.EventoDeCuenta, error) {
	var ev []cobros.EventoDeCuenta
	err := pgx.BeginTxFunc(ctx, s.lectura, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
		if _, err := cobros.PlanDelReparto(ctx, tx); err != nil {
			return err
		}
		if s.alCargarReparto != nil {
			if err := s.alCargarReparto(ctx, tx); err != nil {
				return err
			}
		}
		var err error
		ev, err = cobros.CargarEventos(ctx, tx, hasta, "")
		return err
	})
	return ev, err
}

// compartido corre f una sola vez para todos los que piden la misma clave
// mientras está en curso. f corre con un contexto propio: si el primero que
// llegó se va (cambió de mes, cerró la pestaña), los demás siguen esperando
// el mismo cálculo y no reciben su «context canceled». Pero cuando se va el
// último, el cálculo se cancela: la clave es el instante, cada mes es un
// cálculo distinto, y el contador que pasa de octubre a julio con las
// flechas dejaba cuatro repartos sin nadie que los esperara, cada uno con
// una de las cuatro conexiones del pool de los reportes, y el mes que de
// verdad miraba esperaba a que se liberaran. El tope deja pasar el minuto
// por sentencia de ese pool.
func compartido[T any](ctx context.Context, g *grupo, clave string, f func(context.Context) (T, error)) (T, error) {
	g.mu.Lock()
	if g.en == nil {
		g.en = map[string]*llamada{}
	}
	l, ok := g.en[clave]
	if !ok {
		c, cancelar := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
		l = &llamada{cancelar: cancelar, listo: make(chan struct{})}
		g.en[clave] = l
		go func() {
			defer close(l.listo)
			defer cancelar()
			v, err := f(c)
			g.mu.Lock()
			l.val, l.err = v, err
			if g.en[clave] == l {
				delete(g.en, clave)
			}
			g.mu.Unlock()
		}()
	}
	l.esperan++
	g.mu.Unlock()

	var cero T
	select {
	case <-l.listo:
		if l.err != nil {
			return cero, l.err
		}
		return l.val.(T), nil
	case <-ctx.Done():
		g.mu.Lock()
		l.esperan--
		if l.esperan == 0 {
			l.cancelar()
			// El que llegue después no se suma a un cálculo cancelado.
			if g.en[clave] == l {
				delete(g.en, clave)
			}
		}
		g.mu.Unlock()
		return cero, ctx.Err()
	}
}

// grupo son los cálculos en curso de compartido, por clave.
type grupo struct {
	mu sync.Mutex
	en map[string]*llamada
}

type llamada struct {
	esperan  int
	cancelar context.CancelFunc
	listo    chan struct{}
	val      any
	err      error
}

// asientosDeCobro son los cobros del período, con idesde/ihasta ya en el
// mes argentino (son instantes), y el reparto hasta ihasta.
//
// Los recibos se asientan con su reparto entre los circuitos
// (cobros.Reparto): lo que cancela facturas con CAE contra Deudores, la seña
// contra Anticipos de clientes y lo que paga ventas sin factura en el
// circuito B. Cuando sale la factura de una seña, el anticipo se le aplica.
//
// También devuelve los cheques del mostrador cuyo rechazo asentó el cobro
// (asientosDeCheques los saltea).
func (s *Servicio) asientosDeCobro(ctx context.Context, idesde, ihasta time.Time, reparto cobros.ResultadoDelReparto) ([]Asiento, map[string]bool, error) {
	alCobro := map[string]bool{}
	a, err := s.asientosDeCobroEn(ctx, idesde, ihasta, reparto, alCobro)
	return a, alCobro, err
}

func (s *Servicio) asientosDeCobroEn(ctx context.Context, idesde, ihasta time.Time, reparto cobros.ResultadoDelReparto, alCobro map[string]bool) ([]Asiento, error) {
	asientos := []Asiento{}
	for _, ap := range reparto.Aplicaciones {
		if !entre(ap.Fecha, idesde, ihasta) {
			continue
		}
		e := ap.Evento
		concepto := "Aplica anticipo · " + NombreComprobante(e.TipoComprobante) + " " + NumeroFormateado(e.PuntoVenta, e.Numero) + " · " + e.Cliente
		if ap.Importe < 0 {
			concepto = "Desaplica anticipo · anulación del recibo " + e.Cliente
		}
		asientos = append(asientos, AsientoDeAplicacion(ap.Fecha, concepto, ap.Importe))
	}

	// 1. Los cobros de una factura de antes de los recibos.
	rs, err := s.lectura.Query(ctx, `
		SELECT p.fecha, i.tipo::text, i.punto_venta, i.numero, i.receptor_nombre, p.monto, p.medio::text
		FROM invoice_payments p JOIN invoices i ON i.id = p.invoice_id
		WHERE p.fecha >= $1 AND p.fecha <= $2 AND p.medio <> 'cuenta_corriente' AND p.receipt_id IS NULL
		ORDER BY p.fecha`, idesde, ihasta)
	if err != nil {
		return nil, err
	}
	for rs.Next() {
		var fecha time.Time
		var tipo, cliente, medio string
		var pv, nro int64
		var monto jsmath.Num
		if err := rs.Scan(&fecha, &tipo, &pv, &nro, &cliente, &monto, &medio); err != nil {
			rs.Close()
			return nil, err
		}
		asientos = append(asientos, AsientoDeCobro(CobroAAsentar{Fecha: fecha,
			Comprobante: NombreComprobante(tipo) + " " + NumeroFormateado(pv, nro), Cliente: cliente, Importe: monto.F(), Medio: medio}))
	}
	rs.Close()
	if err := rs.Err(); err != nil {
		return nil, err
	}

	// 2. Los recibos emitidos o anulados en el período.
	rs, err = s.lectura.Query(ctx, `
		SELECT r.id, r.numero, r.recibido_de, r.created_at, r.anulado_at, p.medio::text, p.importe, coalesce(ch.circuito = 'negro', false),
		       coalesce(pg.comision, 0)::float8
		FROM receipts r JOIN receipt_parts p ON p.receipt_id = r.id LEFT JOIN cheques ch ON ch.id = p.cheque_id
		LEFT JOIN payments pg ON pg.id = p.payment_id
		WHERE (r.created_at >= $1 AND r.created_at <= $2) OR (r.anulado_at >= $1 AND r.anulado_at <= $2)
		ORDER BY r.created_at, r.id, p.orden`, idesde, ihasta)
	if err != nil {
		return nil, err
	}
	var recibos []*reciboAAsentar
	porID := map[string]*reciboAAsentar{}
	for rs.Next() {
		var id, numero, cliente, medio string
		var emitido time.Time
		var anulado *time.Time
		var importe jsmath.Num
		var negro bool
		var comision float64
		if err := rs.Scan(&id, &numero, &cliente, &emitido, &anulado, &medio, &importe, &negro, &comision); err != nil {
			rs.Close()
			return nil, err
		}
		r, ok := porID[id]
		if !ok {
			r = &reciboAAsentar{id: id, numero: numero, cliente: cliente, emitido: emitido, anulado: anulado}
			porID[id] = r
			recibos = append(recibos, r)
		}
		r.partes = append(r.partes, ParteDeRecibo{Medio: medio, Importe: importe.F(), Negro: negro, Comision: comision})
	}
	rs.Close()
	if err := rs.Err(); err != nil {
		return nil, err
	}
	if err := s.retencionesPorImpuesto(ctx, recibos2partes(recibos)); err != nil {
		return nil, err
	}
	for _, r := range recibos {
		// El reparto (CargarEventos de todas las cuentas) ve todo recibo
		// hasta ihasta, como último recurso con la clave «r:», y toda
		// anulación hasta ihasta. Lo que no ve se hizo después de su foto de
		// la base: entre que se leyó y esta consulta, una ventana que el
		// reparto compartido estira a lo que tarda (1,5 s con la base
		// fijada). Se deja para la próxima lectura, igual que lo deja el
		// reparto: asentarlo sin él descuadraba el mes en curso (el recibo
		// sin reparto, o la anulación sin su «Desaplica anticipo» y fuera de
		// reparto.Deudores, que encendía «El listado de deudores no da el
		// mayor»). Antes era un error que había que reintentar.
		rep, ok := reparto.Recibos[r.id]
		if !ok {
			continue
		}
		if r.anulado != nil && !reparto.Anulados[r.id] {
			r.anulado = nil
		}
		if entre(r.emitido, idesde, ihasta) {
			asientos = append(asientos, AsientosDeRecibo(ReciboAAsentar{Fecha: r.emitido, Numero: r.numero, Cliente: r.cliente,
				Partes: r.partes, Reparto: &rep})...)
		}
		// La anulación, con el mismo reparto al revés (con lo que pasó del B al
		// archivo del estudio al facturarse su pedido, desde ahí).
		if r.anulado != nil && entre(*r.anulado, idesde, ihasta) {
			anula := ConPase(rep, reparto.Pasado[r.id])
			asientos = append(asientos, AsientosDeRecibo(ReciboAAsentar{Fecha: *r.anulado, Numero: r.numero, Cliente: r.cliente,
				Partes: r.partes, Anulacion: true, Reparto: &anula})...)
		}
	}

	// Lo que los recibos habían mandado al B y pasó al estudio porque su
	// pedido se facturó (cobros.Pase).
	if err := s.asientosDePases(ctx, idesde, ihasta, reparto, &asientos); err != nil {
		return nil, err
	}

	// 3. El tramo de un reintegro parcial de un pago con recibo: solo el que
	// devolvió deuda a la cuenta (con movimiento), igual que la cuenta. Vuelve
	// a cada circuito en la proporción del reparto del recibo.
	rs, err = s.lectura.Query(ctx, `
		SELECT f.created_at, f.importe, r.numero, r.recibido_de, x.medio::text, r.id
		FROM payment_refunds f
		JOIN receipt_parts x ON x.payment_id = f.payment_id
		JOIN receipts r ON r.id = x.receipt_id
		WHERE f.account_movement_id IS NOT NULL AND f.created_at >= $1 AND f.created_at <= $2
		ORDER BY f.created_at`, idesde, ihasta)
	if err != nil {
		return nil, err
	}
	for rs.Next() {
		var fecha time.Time
		var importe jsmath.Num
		var numero, cliente, medio, recibo string
		if err := rs.Scan(&fecha, &importe, &numero, &cliente, &medio, &recibo); err != nil {
			rs.Close()
			return nil, err
		}
		c := CobroAAsentar{Fecha: fecha, Comprobante: "parcial del recibo " + numero, Cliente: cliente, Importe: importe.F(), Medio: medio}
		rep, ok := reparto.Recibos[recibo]
		if !ok {
			asientos = append(asientos, AsientoDeReintegro(c))
			continue
		}
		asientos = append(asientos, AsientosDeTramo(c, cobros.TramoPorCircuito(ConPase(rep, reparto.PasadoAl(recibo, fecha)), importe.F()))...)
	}
	rs.Close()
	if err := rs.Err(); err != nil {
		return nil, err
	}

	// 3b. Lo que una devolución de la venta le devolvió a un recibo
	// (receipt_refunds): por caja o por el banco, con el reparto del recibo,
	// como el tramo de arriba. Sin esto la nota de crédito acreditaba
	// Deudores, la caja tenía la salida y el CSV no tenía el reintegro.
	rs, err = s.lectura.Query(ctx, `
		SELECT t.created_at, t.importe, r.numero, r.recibido_de, t.medio::text, r.id, `+cobros.ReintegroDeLoFacturado+`,
		  coalesce((SELECT d.destino::text FROM devoluciones d WHERE d.id = t.devolucion_id), '')
		FROM receipt_refunds t JOIN receipts r ON r.id = t.receipt_id
		WHERE t.created_at >= $1 AND t.created_at <= $2
		ORDER BY t.created_at, t.id`, idesde, ihasta)
	if err != nil {
		return nil, err
	}
	for rs.Next() {
		var fecha time.Time
		var importe jsmath.Num
		var numero, cliente, medio, recibo string
		var facturado bool
		var destino string
		if err := rs.Scan(&fecha, &importe, &numero, &cliente, &medio, &recibo, &facturado, &destino); err != nil {
			rs.Close()
			return nil, err
		}
		// Lo que no vuelve en efectivo vuelve por el banco, aunque se haya
		// cobrado con un cheque: ese cheque ya no está en Valores a depositar.
		// Lo devuelto «por otro medio» no se sabe de dónde salió: va a
		// Movimientos a imputar hasta que el estudio diga (M3S1-052).
		switch {
		case destino == "afuera":
			medio = MedioAImputar
		case medio != "efectivo":
			medio = "transferencia"
		}
		c := CobroAAsentar{Fecha: fecha, Comprobante: "por devolución del recibo " + numero, Cliente: cliente, Importe: importe.F(), Medio: medio}
		// Lo devuelto de una factura con CAE vuelve entero al blanco, contra
		// la nota de crédito (cobros.ReintegroDeLoFacturado); lo demás, con el
		// reparto del recibo.
		rep, ok := reparto.Recibos[recibo]
		if facturado || !ok {
			asientos = append(asientos, AsientoDeReintegro(c))
			continue
		}
		asientos = append(asientos, AsientosDeTramo(c, cobros.TramoPorCircuito(ConPase(rep, reparto.PasadoAl(recibo, fecha)), importe.F()))...)
	}
	rs.Close()
	if err := rs.Err(); err != nil {
		return nil, err
	}

	// 4. Los pagos sin recibo: la venta del mostrador y el pedido en línea
	// facturados, y la deuda pagada antes de los recibos. Qué cae en el
	// período (el cobro, el reintegro o un tramo) se decide en Go, con la
	// fecha corrida a la de la factura.
	//
	// Solo los pagos con alguna fecha desde el principio del período
	// (pagosConAlgoDesde): los demás no pueden dejar nada en él. Antes eran
	// los 23.000 cobros del año, cada uno con sus subconsultas, para el
	// asiento de un mes (docs/volumen.md).
	//
	// Los candidatos van unidos a payments, no en un IN del WHERE: con el IN
	// y el orden por created_at, Postgres recorría payments por el índice de
	// la fecha y buscaba cada pago en la lista entera de candidatos (con tres
	// años y un mes viejo, más de dos minutos). Sin período (la historia
	// entera), payments sola.
	pagos, args := `payments p`, []any{}
	if idesde.After(time.Date(2000, 1, 2, 0, 0, 0, 0, time.UTC)) {
		pagos, args = `(`+pagosConAlgoDesde+`) k JOIN payments p ON p.id = k.id`, []any{idesde}
	}
	rs, err = s.lectura.Query(ctx, `
		SELECT p.id, p.tipo::text, coalesce(p.medio, ''), p.monto, coalesce(p.comision, 0)::float8, p.estado::text, coalesce(p.reintegrado_at, p.updated_at),
		       -- La fecha de asiento del cobro, fijada al pasar (01180).
		       p.asentado_at,
		       f.fecha_asiento, f.tipo, f.punto_venta, f.numero, o.numero,
		       coalesce(f.receptor_nombre, nullif(c.razon_social, ''), c.nombre, o.contacto_nombre, ''),
		       coalesce((SELECT json_agg(json_build_object('fecha', `+cobros.FechaDelTramo("x")+`, 'importe', x.importe::float8,
		                                           'devolucion', x.devolucion_id IS NOT NULL) ORDER BY x.created_at)
		                 FROM payment_refunds x WHERE x.payment_id = p.id), '[]'::json),
		       -- Si el pedido ya estaba facturado (con CAE o esperándolo) cuando
		       -- se cobró: la venta fiscal del mostrador, o una factura de antes.
		       coalesce(o.comprobante = 'fiscal', false) OR EXISTS (SELECT 1 FROM invoices i WHERE i.order_id = p.order_id AND i.tipo::text LIKE 'factura%'
		         AND i.estado <> 'borrador' AND i.created_at <= greatest(p.asentado_at, p.created_at)),
		       -- Cuándo llegó el CAE de esa factura (arca_log), como el reparto.
		       coalesce((SELECT max(l.created_at) FROM arca_log l WHERE l.invoice_id = f.id AND l.exito
		                   AND l.operacion IN ('FECAESolicitar', 'FECompConsultar')), f.fecha_asiento),
		       -- Cuándo se emitió la primera factura del pedido, con CAE o sin él.
		       (SELECT least(i.created_at, i.fecha_emision) FROM invoices i WHERE i.order_id = p.order_id AND i.tipo::text LIKE 'factura%'
		         AND i.estado <> 'borrador' AND i.cae_ambiente IS DISTINCT FROM 'homologacion' ORDER BY i.created_at, i.id LIMIT 1),
		       -- Los cheques de este cobro del mostrador que rebotaron y le
		       -- devolvieron la deuda al cliente (la nota de débito), con la
		       -- fecha con la que los asienta el cierre (M2S3-005).
		       CASE WHEN p.medio IN ('cheque', 'echeq') AND p.proveedor = 'mostrador' THEN
		         (SELECT coalesce(json_agg(json_build_object('id', c.id::text, 'fecha', `+fragmentos.FechaDelCheque("c", "e.at")+`,
		                  'importe', c.importe::float8) ORDER BY e.at), '[]'::json)
		          FROM order_payments op JOIN cheques c ON c.order_payment_id = op.id
		          JOIN cheque_estados e ON e.cheque_id = c.id AND e.hacia = 'rechazado' AND e.desde IN ('cartera', 'depositado')
		          WHERE op.order_id = p.order_id AND op.medio::text = p.medio AND op.importe = p.monto AND c.sentido = 'recibido'
		            AND EXISTS (SELECT 1 FROM account_movements m WHERE m.cheque_id = c.id AND m.tipo = 'nota_debito'))
		       ELSE '[]'::json END
		FROM `+pagos+`
		LEFT JOIN orders o ON o.id = p.order_id
		LEFT JOIN customers c ON c.id = p.customer_id
		LEFT JOIN LATERAL (
		  SELECT i.id, i.fecha_asiento, i.tipo::text AS tipo, i.punto_venta, i.numero, i.receptor_nombre FROM invoices i
		  WHERE i.order_id = p.order_id AND i.tipo::text LIKE 'factura%' AND i.estado <> 'borrador' AND i.cae IS NOT NULL
		    AND i.cae_ambiente IS DISTINCT FROM 'homologacion'
		  ORDER BY (i.estado = 'anulada'), i.fecha_asiento LIMIT 1) f ON true
		WHERE p.estado IN ('aprobado', 'reintegrado')
		  -- El pago en cero no es un cobro: la transferencia que llegó con el
		  -- pedido ya cobrado entero (deMasDeLaTransferencia) queda aprobada
		  -- en $ 0, y dejaba «Cobro del pedido» en cero en el diario del B.
		  -- Como el reparto (eventosSQL), que no la ve.
		  AND p.monto <> 0
		  AND NOT EXISTS (SELECT 1 FROM receipt_parts x WHERE x.payment_id = p.id)
		  AND ((p.tipo = 'pedido' AND (f.id IS NULL
		        OR NOT EXISTS (SELECT 1 FROM invoice_payments ip WHERE ip.invoice_id = f.id AND ip.medio <> 'cuenta_corriente'
		                          AND ip.receipt_id IS NULL)))
		    OR (p.tipo = 'deuda' AND p.customer_id IS NOT NULL))
		-- En un orden fijo: dos cobros asentados en el mismo instante (los de
		-- un pedido que se factura después, con la fecha de la factura)
		-- salían en el orden físico de la tabla, que cambia con cada UPDATE.
		ORDER BY p.created_at, p.id`, args...)
	if err != nil {
		return nil, err
	}
	sinCae, err := reglas.Valor(ctx, s.pool, reglas.AsientoSinCAE)
	if err != nil {
		rs.Close()
		return nil, err
	}
	antes, err := reglas.Valor(ctx, s.pool, reglas.CobroAntesDeFacturar)
	if err != nil {
		rs.Close()
		return nil, err
	}
	for rs.Next() {
		var id, tipo, medio, estado, cliente string
		var facturadaAlCobrar bool
		var caeAt, emitida *time.Time
		var monto jsmath.Num
		var comision float64
		var actualizado, cobrado time.Time
		var factura *time.Time
		var tipoFactura, pedido *string
		var pv, nro *int64
		var tramos []struct {
			Fecha   time.Time `json:"fecha"`
			Importe float64   `json:"importe"`
			// Devolucion: el tramo lo dejó una devolución de la venta y no un
			// aviso de Mercado Pago.
			Devolucion bool `json:"devolucion"`
		}
		var rechazos []struct {
			ID      string    `json:"id"`
			Fecha   time.Time `json:"fecha"`
			Importe float64   `json:"importe"`
		}
		if err := rs.Scan(&id, &tipo, &medio, &monto, &comision, &estado, &actualizado, &cobrado, &factura, &tipoFactura, &pv, &nro, &pedido,
			&cliente, &tramos, &facturadaAlCobrar, &caeAt, &emitida, &rechazos); err != nil {
			rs.Close()
			return nil, err
		}
		// El cobro de un pedido que no tenía factura con CAE el día que se
		// cobró (H160): contra qué va hasta que la factura salga, según las
		// reglas. La venta facturada que espera el CAE va al archivo del
		// estudio contra Anticipos de clientes (o la transitoria, con esa
		// regla) y se imputa a Deudores cuando llega el CAE: la plata entra a
		// la Caja o al Banco el día que entró (mes simulado, M2S1-007). Antes
		// no tenía asiento hasta el CAE y el depósito de la caja sí: la Caja
		// del estudio terminaba el mes en −$ 3,8 millones. La regla
		// «asiento_sin_cae» decide solo contra qué cuenta espera.
		if tipo == "pedido" {
			contra, circuito := "", ""
			imputacion := factura
			caeDespues := factura == nil || caeAt == nil || caeAt.After(cobrado)
			espera := Cuentas.AnticiposDeClientes
			if sinCae == "transitoria" {
				espera = Cuentas.CobrosAImputar
			}
			var pase *time.Time
			switch {
			case facturadaAlCobrar && caeDespues:
				contra = espera
				if factura != nil {
					f := mayorFecha(cobrado, factura)
					imputacion = &f
				}
			case facturadaAlCobrar:
			case factura == nil || factura.After(cobrado):
				contra, circuito = Cuentas.VentasSinFactura, CircuitoNegro
				if antes == "anticipos" {
					contra, circuito = Cuentas.AnticiposDeClientes, ""
				}
				if circuito == CircuitoNegro && emitida != nil && emitida.After(cobrado) {
					pase = emitida
				}
			}
			if contra == "" && factura == nil {
				continue
			}
			if contra != "" {
				if medio == "" || medio == "cuenta_corriente" {
					continue
				}
				deLaFactura := ""
				if tipoFactura != nil {
					deLaFactura = NombreComprobante(*tipoFactura) + " " + NumeroFormateado(*pv, *nro) + " (pedido " + deref(pedido) + ")"
				}
				c := CobroAntesDeLaFactura{CobroAAsentar: CobroAAsentar{Fecha: cobrado, Comprobante: "del pedido " + deref(pedido), Cliente: cliente,
					Medio: medio, Importe: monto.F(), Comision: comision}, Contra: contra, Circuito: circuito, Factura: imputacion, DeLaFactura: deLaFactura,
					Pase: pase, ContraDelPase: espera}
				devuelto := 0.0
				for _, t := range tramos {
					devuelto = float64(devuelto + t.Importe)
					c.Tramos = append(c.Tramos, TramoDeCobro{Fecha: t.Fecha, Importe: t.Importe, Devolucion: t.Devolucion})
				}
				if resto := float64(monto.F() - devuelto); estado == "reintegrado" && resto > toleranciaAsiento {
					c.Tramos = append(c.Tramos, TramoDeCobro{Fecha: actualizado, Importe: resto, Entero: true})
				}
				// El cheque que rebotó antes de la factura con CAE da vuelta el
				// cobro donde esperaba (Anticipos, o el B): no fue un pago. El
				// que rebota después va a Deudores (asientosDeCheques).
				for _, r := range rechazos {
					if alCobro[r.ID] || (c.Factura != nil && !r.Fecha.Before(*c.Factura)) {
						continue
					}
					alCobro[r.ID] = true
					c.Tramos = append(c.Tramos, TramoDeCobro{Fecha: r.Fecha, Importe: r.Importe, Rechazo: true})
				}
				for _, a := range AsientosDelCobroAntesDeLaFactura(c) {
					if entre(a.Fecha, idesde, ihasta) {
						asientos = append(asientos, a)
					}
				}
				continue
			}
		}
		comprobante := "de cuenta corriente"
		if tipo == "pedido" && tipoFactura != nil {
			comprobante = NombreComprobante(*tipoFactura) + " " + NumeroFormateado(*pv, *nro)
			if pedido != nil {
				comprobante += " (pedido " + *pedido + ")"
			}
		}
		c := CobroAAsentar{Comprobante: comprobante, Cliente: cliente, Medio: medio, Importe: monto.F()}
		if f := mayorFecha(cobrado, factura); entre(f, idesde, ihasta) {
			c.Fecha = f
			// Banco por lo que acreditó Mercado Pago, la comisión aparte.
			cobro := c
			cobro.Comision = comision
			asientos = append(asientos, AsientoDeCobro(cobro))
		}
		devuelto := 0.0
		for _, t := range tramos {
			devuelto = float64(devuelto + t.Importe)
			if f := mayorFecha(t.Fecha, factura); entre(f, idesde, ihasta) {
				r := c
				r.Fecha, r.Importe, r.Comprobante = f, t.Importe, "parcial "+comprobante
				// Lo que una devolución saca de un cobro con cheque vuelve por el
				// banco: el cheque sigue en cartera (en Valores a depositar) y
				// se deposita entero. La misma regla que la 3b.
				if t.Devolucion && (medio == "cheque" || medio == "echeq") {
					r.Medio = "transferencia"
				}
				asientos = append(asientos, AsientoDeReintegro(r))
			}
		}
		// Reintegrado entero: lo que no se devolvió ya en tramos.
		if resto := float64(monto.F() - devuelto); estado == "reintegrado" && resto > toleranciaAsiento {
			if f := mayorFecha(actualizado, factura); entre(f, idesde, ihasta) {
				r := c
				r.Fecha, r.Importe = f, resto
				// Devuelto entero de una vez: el cobro al revés, con su
				// comisión. Después de tramos parciales, lo que falta sale
				// del banco como los tramos (cuánto de la comisión devolvió
				// Mercado Pago en cada uno no lo dice el aviso).
				if devuelto == 0 {
					r.Comision = comision
				}
				asientos = append(asientos, AsientoDeReintegro(r))
			}
		}
	}
	rs.Close()
	if err := rs.Err(); err != nil {
		return nil, err
	}
	for i := range asientos {
		asientos[i].Instante = true
	}
	return asientos, nil
}

// pagosConAlgoDesde son los cobros sin recibo que tienen alguna fecha desde
// $1 (nulo: ninguno). Toda fecha con la que asientosDeCobroEn asienta un
// cobro sale de estas, o es la mayor de dos de ellas:
//
//   - el cobro: asentado_at (01180: acreditado_at, cobrada_at o created_at
//     del pedido del mostrador, conciliado_at o created_at del pago, corrida
//     al primer mes abierto si llegó tarde); antes se armaba con ellas, y
//     sus ramas siguen: acreditado_at, cobrada_at o created_at del pedido (del
//     mostrador), conciliado_at o created_at del pago;
//   - la factura del pedido (fecha_asiento, que nunca es anterior a
//     fecha_emision) y la primera emitida
//     (least(created_at, fecha_emision));
//   - cada tramo devuelto (fragmentos.FechaDelTramo: su created_at o la
//     fecha de la nota de crédito de su devolución);
//   - el reintegro entero (reintegrado_at; antes updated_at, que se deja);
//   - el rechazo de un cheque del pedido (fragmentos.FechaDelCheque: el
//     cambio de estado, o la primera factura del pedido).
//
// Un pago con todas sus fechas antes de $1 no deja nada en el período, y
// tampoco marca en alCobro un cheque del período: el rechazo que marcaría
// tiene su fecha entre las de arriba. Cada rama va por un índice de fecha
// (01170): el costo es el de lo que pasó desde $1, no el de la historia.
const pagosConAlgoDesde = `
  SELECT p.id FROM payments p WHERE p.created_at >= $1 OR p.updated_at >= $1 OR p.acreditado_at >= $1 OR p.conciliado_at >= $1
    OR p.asentado_at >= $1 OR p.reintegrado_at >= $1
  UNION
  SELECT p.id FROM orders o JOIN payments p ON p.order_id = o.id WHERE o.created_at >= $1 OR o.cobrada_at >= $1
  UNION
  SELECT p.id FROM invoices i JOIN payments p ON p.order_id = i.order_id WHERE i.fecha_emision >= $1 OR i.created_at >= $1 OR i.fecha_asiento >= $1
  UNION
  SELECT t.payment_id FROM payment_refunds t WHERE t.created_at >= $1
  UNION
  SELECT t.payment_id FROM invoices dn JOIN devoluciones dd ON dd.nota_id = dn.id JOIN payment_refunds t ON t.devolucion_id = dd.id
  WHERE dn.fecha_emision >= $1
  UNION
  SELECT p.id FROM cheque_estados e JOIN cheques c ON c.id = e.cheque_id JOIN order_payments op ON op.id = c.order_payment_id
    JOIN payments p ON p.order_id = op.order_id
  WHERE e.at >= $1`

// asientosDePases son los pases del período (cobros.Pase), con el número
// del recibo y el nombre de la factura.
func (s *Servicio) asientosDePases(ctx context.Context, idesde, ihasta time.Time, reparto cobros.ResultadoDelReparto, out *[]Asiento) error {
	var del []cobros.Pase
	for _, p := range reparto.Pases {
		if entre(p.Fecha, idesde, ihasta) {
			del = append(del, p)
		}
	}
	if len(del) == 0 {
		return nil
	}
	recibos, facturas := []string{}, []string{}
	for _, p := range del {
		recibos = append(recibos, p.Recibo)
		if p.Factura != "" {
			facturas = append(facturas, p.Factura)
		}
	}
	nombres := map[string][2]string{}
	rs, err := s.lectura.Query(ctx, `SELECT id::text, numero, recibido_de FROM receipts WHERE id = ANY($1::uuid[])`, recibos)
	if err != nil {
		return err
	}
	var id, a, b string
	if _, err := pgx.ForEachRow(rs, []any{&id, &a, &b}, func() error { nombres[id] = [2]string{a, b}; return nil }); err != nil {
		return err
	}
	rs, err = s.lectura.Query(ctx, `SELECT id::text, tipo::text, punto_venta, numero FROM invoices WHERE id = ANY($1::uuid[])`, facturas)
	if err != nil {
		return err
	}
	var tipo string
	var pv, nro int64
	deFactura := map[string]string{}
	if _, err := pgx.ForEachRow(rs, []any{&id, &tipo, &pv, &nro}, func() error {
		deFactura[id] = NombreComprobante(tipo) + " " + NumeroFormateado(pv, nro)
		return nil
	}); err != nil {
		return err
	}
	for _, p := range del {
		n := nombres[p.Recibo]
		*out = append(*out, AsientosDePase(p, n[0], n[1], deFactura[p.Factura])...)
	}
	return nil
}
