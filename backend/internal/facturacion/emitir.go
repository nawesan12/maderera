package facturacion

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/clientes"
	"mjbj/internal/fiscal"
	"mjbj/internal/jsmath"
	"mjbj/internal/plataforma"
	"mjbj/internal/reglas"
)

// ErrorDeEmision es un motivo de negocio que se muestra tal cual (el
// `{ error }` que devolvían las funciones de emitir.ts). Dentro de una
// transacción, devolverlo la deshace entera.
type ErrorDeEmision struct{ Mensaje string }

func (e *ErrorDeEmision) Error() string { return e.Mensaje }

func errEmision(m string) error { return &ErrorDeEmision{m} }

// Mensaje saca el motivo de un ErrorDeEmision, o "" si es otra cosa.
func Mensaje(err error) string {
	var e *ErrorDeEmision
	if errors.As(err, &e) {
		return e.Mensaje
	}
	return ""
}

// Linea es un renglón a emitir (LineaAEmitir).
type Linea struct {
	fiscal.LineaEntrada
	// En una nota parcial: qué renglón del original corrige.
	ItemOrigenID *string `json:"itemOrigenId,omitempty"`
	// De qué renglón del pedido sale (la factura de una venta): la
	// devolución sabe así qué variante vuelve al stock.
	OrderItemID *string `json:"-"`
}

// DatosEmision es DatosEmision de emitir.ts.
type DatosEmision struct {
	CustomerID           *string          `json:"customerId"`
	OrderID              *string          `json:"orderId"`
	ReceptorNombre       string           `json:"receptorNombre"`
	ReceptorCuit         *string          `json:"receptorCuit"`
	ReceptorCondicionIva string           `json:"receptorCondicionIva"`
	ReceptorDomicilio    *string          `json:"receptorDomicilio"`
	Lineas               []Linea          `json:"lineas"`
	PuntoVentaID         *string          `json:"puntoVentaId"`
	FechaVencimiento     *time.Time       `json:"fechaVencimiento"`
	Observaciones        *string          `json:"observaciones"`
	CreatedByUserID      *string          `json:"createdByUserId"`
	ComprobanteOrigenID  *string          `json:"comprobanteOrigenId"`
	TributosDados        []fiscal.Tributo `json:"tributosDados"`
	// SucursalID: con qué punto de venta sale si no viene PuntoVentaID ni
	// pedido (la factura manual de contado, con su caja).
	SucursalID *string `json:"-"`
}

type punto struct {
	id     string
	numero int64
}

// resolverPuntoVenta: el pedido; si no, el de la sucursal (casos, 44: el
// Aserradero factura con el suyo); si no, el primero activo «para toda la
// empresa»; y si todos son de alguna sucursal, el primero activo por número.
// Cada punto de venta numera por su lado (ClaveDeLock y el máximo son por
// número de punto de venta y tipo).
func resolverPuntoVenta(ctx context.Context, c consultor, id, sucursal *string) (*punto, error) {
	var p punto
	if id != nil && plataforma.UUIDValido(*id) {
		err := c.QueryRow(ctx, `SELECT id, numero FROM puntos_venta WHERE id = $1`, *id).Scan(&p.id, &p.numero)
		if err == nil {
			return &p, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}
	if sucursal != nil && plataforma.UUIDValido(*sucursal) {
		err := c.QueryRow(ctx, `SELECT id, numero FROM puntos_venta WHERE activo AND branch_id = $1 ORDER BY numero LIMIT 1`,
			*sucursal).Scan(&p.id, &p.numero)
		if err == nil {
			return &p, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}
	err := c.QueryRow(ctx, `SELECT id, numero FROM puntos_venta WHERE activo ORDER BY branch_id IS NOT NULL, numero LIMIT 1`).Scan(&p.id, &p.numero)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &p, err
}

// siguienteNumero es siguienteNumeroComprobante: con el candado del punto de
// venta y el tipo (la misma clave del TS), el mayor entre el máximo emitido y
// el piso del sistema anterior, más uno. Dentro de la transacción que crea el
// comprobante: si algo falla, el número no se quema.
func (s *Servicio) siguienteNumero(ctx context.Context, tx pgx.Tx, puntoVenta int64, tipo string) (int64, error) {
	if !s.sinCandado {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, fiscal.ClaveDeLock(puntoVenta, tipo)); err != nil {
			return 0, err
		}
	}
	var maximo, piso int64
	if err := tx.QueryRow(ctx, `SELECT coalesce(max(numero), 0)::bigint FROM invoices WHERE punto_venta = $1 AND tipo = $2::tipo_comprobante`,
		puntoVenta, tipo).Scan(&maximo); err != nil {
		return 0, err
	}
	err := tx.QueryRow(ctx, `SELECT numero_inicial FROM puntos_venta WHERE numero = $1 LIMIT 1`, puntoVenta).Scan(&piso)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return 0, err
	}
	return max(maximo, piso) + 1, nil
}

// EmitirEnTransaccion es emitirEnTransaccion: decide la letra (o usa la
// forzada, en las notas), calcula los importes, toma el número y guarda el
// comprobante en estado «emitida». El CAE va después y por separado.
func (s *Servicio) EmitirEnTransaccion(ctx context.Context, tx pgx.Tx, d DatosEmision, tipoForzado string) (string, error) {
	if len(d.Lineas) == 0 {
		return "", errEmision("El comprobante no tiene ningún renglón cargado.")
	}
	config, err := emisorEn(ctx, tx)
	if err != nil {
		return "", err
	}
	if config.Cuit == nil || *config.Cuit == "" {
		return "", errEmision("Falta cargar el CUIT de la empresa antes de poder facturar. Se configura en ARCA › Datos del emisor.")
	}
	sucursal := d.SucursalID
	if sucursal == nil && d.OrderID != nil {
		if err := tx.QueryRow(ctx, `SELECT branch_id::text FROM orders WHERE id = $1`, *d.OrderID).Scan(&sucursal); err != nil &&
			!errors.Is(err, pgx.ErrNoRows) {
			return "", err
		}
	}
	p, err := resolverPuntoVenta(ctx, tx, d.PuntoVentaID, sucursal)
	if err != nil {
		return "", err
	}
	if p == nil {
		return "", errEmision("No hay ningún punto de venta cargado. Se configura en ARCA › Puntos de venta.")
	}
	tipo := tipoForzado
	if tipo == "" {
		l, err := letraPara(ctx, tx, config.CondicionIva, d.ReceptorCondicionIva)
		if err != nil {
			return "", err
		}
		tipo = fiscal.TipoFactura(l)
	}
	// La factura de una venta cuyo cheque ya se endosó en un pago del B no se
	// emite. Con la factura, el cheque pasa al blanco (CircuitoDelCheque) y
	// la sección 4 asienta su cobro contra Valores a depositar del estudio,
	// pero el endoso salió por el B: ese valor quedaba debitado para siempre.
	// El candado sobre los cheques del pedido espera a un endoso en curso
	// (compras.registrarParte bloquea el cheque antes de mirar su circuito),
	// así que lo que se lee después ya incluye el que confirmó.
	if d.OrderID != nil && fiscal.EsFactura(tipo) {
		if _, err := tx.Exec(ctx, `SELECT ch.id FROM cheques ch JOIN order_payments op ON op.id = ch.order_payment_id
			WHERE op.order_id = $1 FOR UPDATE OF ch`, *d.OrderID); err != nil {
			return "", err
		}
		var numero *string
		if err := tx.QueryRow(ctx, `SELECT min(ch.numero) FROM cheques ch JOIN order_payments op ON op.id = ch.order_payment_id
			JOIN supplier_payment_parts x ON x.cheque_id = ch.id JOIN supplier_payments sp ON sp.id = x.payment_id
			WHERE op.order_id = $1 AND sp.circuito = 'negro' AND sp.anulado_at IS NULL`, *d.OrderID).Scan(&numero); err != nil {
			return "", err
		}
		if numero != nil {
			return "", errEmision("El cheque N° " + *numero + " de esta venta ya se endosó en un pago del " + reglas.Circuito(ctx, tx) + ": al facturarla pasaría al lado de las facturas. Anulá ese pago antes de facturar.")
		}
	}
	// Una A sin CUIT válido del receptor no llega a numerarse: venga de un
	// pedido, del mostrador o de una ficha sin CUIT, ARCA la rechazaría.
	if fiscal.LetraDe(tipo) == "A" {
		if m := faltaCuitParaLaA(fiscal.ResponsableInscripto, d.ReceptorCuit); m != "" {
			return "", errEmision(m)
		}
	}
	// Cualquier letra: el documento que se manda tiene que ser uno. Una B con
	// un CUIT de verificador mal (una ficha vieja, la API interna) iba a ARCA
	// con DocTipo 80 y se rechazaba (10015) con el número ya tomado; uno de
	// nueve o diez números salía como consumidor final sin documento, con el
	// número impreso en el papel y no en ARCA. Se frena antes de numerar.
	//
	// La nota de crédito o débito sobre un comprobante no pasa por acá: lleva
	// el documento del original, y ARCA lo recibe igual que lo recibió el
	// original (fiscal.DocumentoReceptor sobre el mismo receptor_cuit). Una B
	// de antes de este chequeo, con nueve números o un CUIT raro, salió sin
	// documento, y frenarla acá dejaba esa factura sin cómo anularse.
	if d.ComprobanteOrigenID == nil && d.ReceptorCuit != nil && strings.TrimSpace(*d.ReceptorCuit) != "" {
		if _, m := clientes.LeerDocumento(*d.ReceptorCuit); m != "" {
			return "", errEmision("El documento del cliente no sirve para facturar: " + m)
		}
	}
	entradas := make([]fiscal.LineaEntrada, len(d.Lineas))
	for i, l := range d.Lineas {
		entradas[i] = l.LineaEntrada
		// Sin alícuota vale 21; otra que no está en la lista no se factura.
		if l.Alicuota != nil && !fiscal.AlicuotaValida(*l.Alicuota) {
			return "", errEmision(`"` + l.Descripcion + `": ` + fiscal.MensajeAlicuota)
		}
	}
	// La percepción de IIBB sale del padrón de ARBA, receptor por receptor
	// (fiscal.PercepcionIibb): antes era una alícuota para todos, también
	// para el consumidor final.
	percibe, alicuota := false, 0.0
	if config.PercibeIibb && d.TributosDados == nil && d.ReceptorCuit != nil {
		dia := s.ahora().In(fiscal.Argentina).Format("2006-01-02")
		fila, err := filaDelPadron(ctx, tx, *d.ReceptorCuit, dia)
		if err != nil {
			return "", err
		}
		// La alícuota de quien no figura vale solo si hay un padrón vigente
		// en el que no figura. Con el padrón vencido no figura nadie: a cada
		// inscripto se le percibía la de «no figura», aunque estuviera en el
		// padrón con 0,5 % o exento, y eso solo se corrige con notas.
		vigente, err := hayPadronVigente(ctx, tx, s.ahora())
		if err != nil {
			return "", err
		}
		var sinPadron *float64
		if config.AlicuotaIibbSinPadron != nil && vigente {
			x := jsmath.Numero(*config.AlicuotaIibbSinPadron)
			sinPadron = &x
		}
		alicuota, percibe = fiscal.PercepcionIibb(d.ReceptorCondicionIva, *d.ReceptorCuit, fila, dia, sinPadron)
	}
	im := fiscal.Importes(entradas, d.TributosDados, percibe, alicuota)
	// Una B sin documento desde el umbral: ARCA la rechaza y el número
	// quemado traba a los que vienen detrás. Se frena antes de tomarlo.
	umbral, err := fiscal.UmbralVigente(ctx, tx, s.ahora())
	if err != nil {
		return "", err
	}
	if m := fiscal.FaltaIdentificarDesde(tipo, im.Total, d.ReceptorCuit, umbral); m != "" {
		return "", errEmision(m)
	}

	numero, err := s.siguienteNumero(ctx, tx, p.numero, tipo)
	if err != nil {
		return "", err
	}
	var id string
	f := jsmath.Fijo2
	if err := tx.QueryRow(ctx, `INSERT INTO invoices (tipo, punto_venta_id, punto_venta, numero, estado, customer_id, order_id,
		receptor_nombre, receptor_cuit, receptor_condicion_iva, receptor_domicilio, neto, iva21, iva105, iva27, exento, tributos, total,
		comprobante_origen_id, fecha_vencimiento, observaciones, created_by_user_id)
		VALUES ($1::tipo_comprobante, $2, $3, $4, 'emitida', $5, $6, $7, $8, $9::condicion_iva, $10, $11::numeric, $12::numeric,
		$13::numeric, $14::numeric, $15::numeric, $16::numeric, $17::numeric, $18, $19, $20, $21) RETURNING id`,
		tipo, p.id, p.numero, numero, d.CustomerID, d.OrderID, d.ReceptorNombre, d.ReceptorCuit, d.ReceptorCondicionIva,
		d.ReceptorDomicilio, f(im.Totales.Neto), f(im.Iva21), f(im.Iva105), f(im.Iva27), f(im.Totales.Exento), f(im.TotalTributos),
		f(im.Total), d.ComprobanteOrigenID, d.FechaVencimiento, d.Observaciones, d.CreatedByUserID).Scan(&id); err != nil {
		return "", err
	}
	lote := &pgx.Batch{}
	for i, l := range im.Totales.Lineas {
		lote.Queue(`INSERT INTO invoice_items (invoice_id, descripcion, unidad, cantidad, precio_unitario, alicuota_iva, neto, iva, subtotal,
			invoice_item_origen_id, orden, order_item_id) VALUES ($1, $2, $3, $4::numeric, $5::numeric, $6::numeric, $7::numeric, $8::numeric, $9::numeric, $10, $11, $12)`,
			id, l.Descripcion, l.Unidad, f(l.Cantidad), jsmath.ToFixed(l.PrecioUnitarioNeto, 4), f(l.Alicuota), f(l.Neto), f(l.Iva),
			f(l.Subtotal), d.Lineas[i].ItemOrigenID, i, d.Lineas[i].OrderItemID)
	}
	for _, t := range im.Tributos {
		lote.Queue(`INSERT INTO invoice_tributos (invoice_id, codigo, descripcion, base_imponible, alicuota, importe)
			VALUES ($1, $2, $3, $4::numeric, $5::numeric, $6::numeric)`, id, t.Codigo, t.Descripcion, f(t.Base), f(t.Alicuota), f(t.Importe))
	}
	if err := tx.SendBatch(ctx, lote).Close(); err != nil {
		return "", err
	}
	return id, nil
}

// EmitirComprobante es emitirComprobante: en su propia transacción. Un fallo
// que no es de negocio sale como «No se pudo emitir el comprobante».
func (s *Servicio) EmitirComprobante(ctx context.Context, d DatosEmision) (string, error) {
	var id string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		id, err = s.EmitirEnTransaccion(ctx, tx, d, "")
		return err
	})
	return id, s.comoEmision(err, "fiscal.emitir", "No se pudo emitir el comprobante. Intentá de nuevo.")
}

// comoEmision deja pasar un ErrorDeEmision y cambia cualquier otro por el
// mensaje genérico (anotando el error de verdad).
func (s *Servicio) comoEmision(err error, scope, generico string) error {
	if err == nil || Mensaje(err) != "" {
		return err
	}
	s.log.Error("emisión", "scope", scope, "error", err)
	return errEmision(generico)
}
