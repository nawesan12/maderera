package cobros

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/fichas"
	"mjbj/internal/formato"
	"mjbj/internal/jsmath"
	"mjbj/internal/numeracion"
	"mjbj/internal/reglas"
	"mjbj/internal/sqlc"
	"mjbj/internal/ventas/fragmentos"
)

// ErrorDeCobro es un motivo que se puede mostrar tal cual. EmitirRecibo corre
// dentro de la transacción de quien cobra: si algo no cierra, devuelve esto,
// la transacción vuelve atrás entera y la pantalla recibe un motivo en
// castellano y no un error de Postgres.
type ErrorDeCobro struct{ Mensaje string }

func (e *ErrorDeCobro) Error() string { return e.Mensaje }

func errCobro(m string) error { return &ErrorDeCobro{m} }

// Caja es a qué caja entra el efectivo: un turno, «buscar» (la única abierta
// o la de la sucursal) o ninguna.
type Caja struct {
	TurnoID string
	Buscar  bool
}

// Cobro es lo que se cobra (Cobro del TS).
type Cobro struct {
	CustomerID *string
	RecibidoDe string
	BranchID   *string
	Origen     string // panel | mostrador | portal | mercado_pago | factura
	Concepto   *string
	Partes     []Parte
	Circuito   string // blanco | negro
	Caja       *Caja
	UsuarioID  *string
	// OrderID: el pedido que cobra el recibo, si cobra uno (lo resta
	// fragmentos.SinCobrarDelPedido).
	OrderID *string
	// Clave hace repetible el cobro (T3, hallazgo 14): la pantalla la genera
	// al abrir el diálogo, y un reintento —la respuesta se perdió, doble
	// clic— devuelve el mismo recibo en vez de dos recibos y dos entradas de
	// efectivo. Vacía, sin clave (los cobros que nacen de otra operación).
	Clave string
	// FueraDeLaCuenta: el recibo cobra un pedido cuya deuda no está en la
	// cuenta corriente (de contado, sin su «compra» asentada). Su pago
	// tampoco va a la cuenta: dejaba al cliente con saldo a favor, que «Me
	// deben» no suma, mientras el pedido seguía reclamando el total.
	FueraDeLaCuenta bool
	// AFavor es lo de más de un cobro FueraDeLaCuenta que queda a favor del
	// cliente (topeDelCobro): el cheque por más de lo que falta de un pedido
	// de contado. El recibo es uno, por el total, como el cheque (en la
	// cartera, en el reparto, en el rechazo); a la cuenta va solo lo de más,
	// con un movimiento atado al recibo. Así el pedido queda cobrado, la
	// cuenta a favor por la diferencia, y anular el recibo o rechazar el
	// cheque deja todo como si el cobro no hubiera existido (AnularRecibo
	// revierte el movimiento, no el total).
	AFavor float64
	// DejaAFavor: el recibo es lo de más de otro cobro (el aparte de la
	// transferencia de un pedido que trajo de más): lo que no paga deuda de
	// la cuenta queda a favor, sin destino, y no es seña de ningún pedido
	// abierto (receipts.a_favor, cobros.LoQueQuedaAFavor).
	DejaAFavor bool
	// DebeVisto es lo que debía el cliente cuando se abrió el cobro de su
	// cuenta (sin pedido), si la pantalla lo manda. Con eso, el segundo de
	// dos que cobran la misma deuda a la vez no la cobra otra vez entera
	// (DeudaQueCambio).
	DebeVisto *float64
}

// ReciboEmitido es lo que devuelve EmitirRecibo.
type ReciboEmitido struct {
	ReceiptID         string  `json:"receiptId"`
	Numero            string  `json:"numero"`
	Total             float64 `json:"total"`
	AccountMovementID *string `json:"accountMovementId"`
	// Algo que hay que decirle a quien cobró, aunque salió bien.
	Aviso *string `json:"aviso"`
	// AFavor: lo de más que quedó a favor en la cuenta (Cobro.AFavor).
	AFavor float64 `json:"-"`
	// Repetido: la clave ya tenía su recibo y se devolvió ese. Quien llama
	// no encola otra vez el aviso ni vuelve a marcar el pedido.
	Repetido bool `json:"-"`
}

// ErrClaveDeOtroCobro: la misma clave llegó con otro cobro adentro (otro
// monto, otro cliente, otro pedido). Devolver el recibo viejo como si nada
// haría creer que se cobró lo nuevo.
var ErrClaveDeOtroCobro = &ErrorDeCobro{"Ese cobro ya se registró con otros datos. Cerrá el cobro y volvé a abrirlo."}

// huella resume lo que cobra el recibo, para comparar un reintento.
func huella(c Cobro) string {
	h := sha256.New()
	escribir := func(s ...string) {
		for _, x := range s {
			h.Write([]byte(x))
			h.Write([]byte{0})
		}
	}
	opt := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	escribir(opt(c.CustomerID), opt(c.OrderID), c.Origen, c.Circuito)
	for _, p := range c.Partes {
		escribir(string(p.Medio), jsmath.Fijo2(ACentavos(p.Importe)), opt(p.ChequeID), opt(p.PaymentID))
		if p.Cheque != nil {
			escribir(p.Cheque.Numero, p.Cheque.Banco, p.Cheque.FechaPago.Format("2006-01-02"))
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// EmitirRecibo registra un cobro y emite su recibo. **Es la única forma de
// registrar un pago de un cliente** (lib/cobros/recibo.ts). En la
// transacción de quien llama:
//
//  1. numera el recibo (REC-0001, con el candado de la serie);
//  2. crea los cheques que vienen con el cobro, o ata los que ya existían;
//  3. deja **un** movimiento de cuenta corriente por el total;
//  4. si hay efectivo y se pidió, lo entra a la caja.
func EmitirRecibo(ctx context.Context, tx pgx.Tx, c Cobro) (ReciboEmitido, error) {
	q := sqlc.New(tx)
	// El recibo de un pedido toma el pedido: todos los que cobran un pedido
	// (el recibo, Mercado Pago, la transferencia conciliada) lo bloquean y
	// recién después cuentan lo cobrado. Quien ya lo tiene lo vuelve a
	// pedir sin trabarse; el que no, deja de colarse (revisión del 27/12:
	// el cobro a cuenta atado a un pedido no lo tomaba).
	if c.OrderID != nil {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM orders WHERE id = $1 FOR NO KEY UPDATE`, *c.OrderID); err != nil {
			return ReciboEmitido{}, err
		}
	}
	if p := Revisar(c.Partes, c.Circuito); p != "" {
		// Revisar es puro (golden del TS): el nombre del circuito lo pone la
		// regla etiqueta_del_circuito.
		return ReciboEmitido{}, errCobro(strings.Replace(p, "circuito B", reglas.Circuito(ctx, tx), 1))
	}
	// Aparte de Revisar, que es el revisarPartes del TS con su golden: la
	// fecha depende de hoy: el de la base, el mismo reloj que fecha el
	// recibo (con el de la máquina, un reloj corrido de la base frenaba
	// cheques que la base daba por buenos).
	var hoy time.Time
	if err := tx.QueryRow(ctx, `SELECT now()`).Scan(&hoy); err != nil {
		return ReciboEmitido{}, err
	}
	if p := RevisarFechasDeCheques(c.Partes, hoy); p != "" {
		return ReciboEmitido{}, errCobro(p)
	}
	total := TotalDePartes(importes(c.Partes))
	if err := revisarReferenciasUsadas(ctx, tx, c.Partes); err != nil {
		return ReciboEmitido{}, err
	}

	var marca *string
	if c.Clave != "" {
		// El candado serializa los reintentos antes de numerar: el que llega
		// segundo espera, encuentra el recibo y no gasta un número de la
		// serie (que no tiene huecos). El índice único de receipts.clave es
		// la red por si alguien llama sin el candado.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1::text))`, "recibo:"+c.Clave); err != nil {
			return ReciboEmitido{}, err
		}
		hecho, err := q.ReciboPorClave(ctx, &c.Clave)
		if err == nil {
			if hecho.Huella != huella(c) {
				return ReciboEmitido{}, ErrClaveDeOtroCobro
			}
			// Con lo que dejó a favor: el reintento perdía lo que quedó a favor.
			var aFavor float64
			if err := tx.QueryRow(ctx, `SELECT a_favor::float8 FROM receipts WHERE id = $1`, hecho.ID).Scan(&aFavor); err != nil {
				return ReciboEmitido{}, err
			}
			return ReciboEmitido{ReceiptID: hecho.ID, Numero: hecho.Numero, Total: hecho.Total, AccountMovementID: hecho.AccountMovementID,
				AFavor: aFavor, Repetido: true}, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return ReciboEmitido{}, err
		}
		h := huella(c)
		marca = &h
	}
	// Una ficha apagada (unida con otra o inactiva) no cobra: el recibo
	// quedaba en una cuenta que nadie mira (31/12/2026).
	if err := fichas.EnUso(ctx, tx, c.CustomerID); err != nil {
		return ReciboEmitido{}, err
	}
	if c.DebeVisto != nil && c.CustomerID != nil && c.OrderID == nil {
		if err := DeudaQueCambio(ctx, tx, *c.CustomerID, *c.DebeVisto, total); err != nil {
			return ReciboEmitido{}, err
		}
	}

	recibidoDe := strings.TrimSpace(c.RecibidoDe)
	if c.CustomerID != nil && recibidoDe == "" {
		cl, err := q.NombreDelCliente(ctx, *c.CustomerID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ReciboEmitido{}, errCobro("No se encontró el cliente.")
		}
		if err != nil {
			return ReciboEmitido{}, err
		}
		recibidoDe = cl.Nombre
		if cl.RazonSocial != nil && *cl.RazonSocial != "" {
			recibidoDe = *cl.RazonSocial
		}
	}
	if recibidoDe == "" {
		recibidoDe = "Consumidor final"
	}

	numero, err := numeracion.Recibo(ctx, tx)
	if err != nil {
		return ReciboEmitido{}, err
	}
	id, err := q.CrearRecibo(ctx, sqlc.CrearReciboParams{
		Numero: numero, CustomerID: c.CustomerID, RecibidoDe: recibidoDe, BranchID: c.BranchID,
		Total: jsmath.Fijo2(total), Origen: sqlc.OrigenRecibo(c.Origen), Concepto: c.Concepto, CreatedByUserID: c.UsuarioID,
		OrderID: c.OrderID, Clave: nuloSiVacio(c.Clave), Huella: marca,
	})
	if err != nil {
		return ReciboEmitido{}, err
	}
	circuito := c.Circuito
	if circuito == "" {
		circuito = "blanco"
	}
	for orden, p := range c.Partes {
		var cheque *string
		if EsCheque(p.Medio) {
			ch, err := chequeDeLaParte(ctx, tx, p, id, c.CustomerID, circuito, c.UsuarioID)
			if err != nil {
				return ReciboEmitido{}, err
			}
			cheque = &ch
		}
		var ref *string
		if p.Referencia != nil {
			if r := strings.TrimSpace(*p.Referencia); r != "" {
				ref = &r
			}
		}
		if err := q.CrearParteDeRecibo(ctx, sqlc.CrearParteDeReciboParams{
			ReceiptID: id, Medio: sqlc.MedioDeCobro(p.Medio), Importe: jsmath.Fijo2(ACentavos(p.Importe)),
			ChequeID: cheque, PaymentID: p.PaymentID, Referencia: ref, Orden: int32(orden),
		}); err != nil {
			return ReciboEmitido{}, err
		}
	}

	// Un solo movimiento por recibo, por el total: el detalle de con qué pagó
	// está en el recibo.
	r := ReciboEmitido{ReceiptID: id, Numero: numero, Total: total}
	if aFavor := jsmath.Redondear2(c.AFavor); c.CustomerID != nil && c.FueraDeLaCuenta && aFavor > 0.005 {
		if aFavor > total+0.005 {
			return ReciboEmitido{}, errCobro("Lo que queda a favor no puede pasar el recibo.")
		}
		detalle := "A favor: lo de más del recibo " + numero
		if c.Concepto != nil && *c.Concepto != "" {
			detalle = "A favor: lo de más del " + primeraEnMinuscula(*c.Concepto) + " — recibo " + numero
		}
		mov, err := q.AsentarMovimiento(ctx, sqlc.AsentarMovimientoParams{
			CustomerID: *c.CustomerID, Tipo: sqlc.TipoMovimientoCuentaPago, Monto: jsmath.Fijo2(-aFavor),
			Detalle: &detalle, Referencia: &numero, ReceiptID: &id, CreatedByUserID: c.UsuarioID,
		})
		if err != nil {
			return ReciboEmitido{}, err
		}
		r.AccountMovementID, r.AFavor = &mov, aFavor
		if err := q.AtarMovimientoAlRecibo(ctx, sqlc.AtarMovimientoAlReciboParams{ID: id, AccountMovementID: &mov}); err != nil {
			return ReciboEmitido{}, err
		}
	}
	if c.CustomerID != nil && !c.FueraDeLaCuenta {
		// El recibo de un pedido a cuenta corriente (o lo de más de otro
		// cobro) que pasa lo que la cuenta debía: lo de más le queda a favor,
		// y el recibo lo dice (receipts.a_favor).
		if c.OrderID != nil || c.DejaAFavor {
			var deuda float64
			if err := tx.QueryRow(ctx, `SELECT coalesce(sum(monto), 0)::float8 FROM account_movements WHERE customer_id = $1`,
				*c.CustomerID).Scan(&deuda); err != nil {
				return ReciboEmitido{}, err
			}
			if x := jsmath.Redondear2(total - max(deuda, 0)); x > 0.005 {
				r.AFavor = x
			}
		}
		detalle := "Recibo " + numero
		if c.Concepto != nil && *c.Concepto != "" {
			detalle = *c.Concepto + " — recibo " + numero
		}
		mov, err := q.AsentarMovimiento(ctx, sqlc.AsentarMovimientoParams{
			CustomerID: *c.CustomerID, Tipo: sqlc.TipoMovimientoCuentaPago, Monto: jsmath.Fijo2(-total),
			Detalle: &detalle, Referencia: &numero, ReceiptID: &id, CreatedByUserID: c.UsuarioID,
		})
		if err != nil {
			return ReciboEmitido{}, err
		}
		r.AccountMovementID = &mov
		if err := q.AtarMovimientoAlRecibo(ctx, sqlc.AtarMovimientoAlReciboParams{ID: id, AccountMovementID: &mov}); err != nil {
			return ReciboEmitido{}, err
		}
	}
	if r.AFavor > 0.005 {
		if _, err := tx.Exec(ctx, `UPDATE receipts SET a_favor = $2::numeric WHERE id = $1`, id, jsmath.Fijo2(r.AFavor)); err != nil {
			return ReciboEmitido{}, err
		}
	}
	// El reparto entre los circuitos se fija ahora y no se recalcula
	// (reparto.go): con cliente, o con el pedido que cobra (también el de
	// contado, que no toca la cuenta, y el que no tiene cliente: la cuenta es
	// la del pedido). Antes solo se fijaba con movimiento en la cuenta, y el
	// cobro de un pedido sin cliente iba entero al B. Sin cliente ni pedido
	// lo fija quien ata el recibo a la factura que cobra, que es de donde
	// sale la cuenta.
	if c.CustomerID != nil || c.OrderID != nil {
		if _, err := FijarReparto(ctx, tx, id); err != nil {
			return ReciboEmitido{}, err
		}
	}

	var efectivo []float64
	for _, p := range c.Partes {
		if p.Medio == "efectivo" {
			efectivo = append(efectivo, p.Importe)
		}
	}
	if monto := TotalDePartes(efectivo); monto > 0 && c.Caja != nil {
		aviso, err := efectivoALaCaja(ctx, q, *c.Caja, c.BranchID, monto, "Recibo "+numero+" — "+recibidoDe, c.UsuarioID)
		if err != nil {
			return ReciboEmitido{}, err
		}
		r.Aviso = aviso
	}
	return r, nil
}

func chequeDeLaParte(ctx context.Context, tx pgx.Tx, p Parte, recibo string, cliente *string, circuito string, usuario *string) (string, error) {
	q := sqlc.New(tx)
	if p.ChequeID != nil {
		ex, err := q.ChequePorID(ctx, *p.ChequeID)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", errCobro("Ese cheque ya no está.")
		}
		if err != nil {
			return "", err
		}
		// Uno informado llega acá al aceptarlo; uno de la cartera, si se lo
		// vuelve a usar. Cualquier otro estado ya no es plata disponible.
		if ex.Estado != sqlc.EstadoChequeInformado && ex.Estado != sqlc.EstadoChequeCartera {
			return "", errCobro("Ese cheque ya no está en cartera.")
		}
		// Uno de la cartera que ya entró por un recibo o por una venta ya
		// canceló deuda: volver a usarlo la cancelaría dos veces.
		if ex.Estado == sqlc.EstadoChequeCartera && (ex.ReceiptID != nil || ex.OrderPaymentID != nil) {
			return "", errCobro("Ese cheque ya se usó en otro cobro.")
		}
		if ex.CustomerID != nil && (cliente == nil || *ex.CustomerID != *cliente) {
			return "", errCobro("Ese cheque es de otro cliente.")
		}
		if math.Abs(float64(ex.Importe)-p.Importe) > 0.005 {
			return "", errCobro("El importe de la parte no coincide con el del cheque.")
		}
		return ex.ID, q.ChequeACartera(ctx, sqlc.ChequeACarteraParams{ID: ex.ID, ReceiptID: &recibo})
	}
	tipo := "fisico"
	if p.Medio == "echeq" {
		tipo = "echeq"
	}
	return RegistrarChequeRecibido(ctx, tx, ChequeRecibido{
		Tipo: tipo, Numero: p.Cheque.Numero, Banco: p.Cheque.Banco, Librador: p.Cheque.Librador,
		Emision: p.Cheque.Emision, FechaPago: p.Cheque.FechaPago, Importe: p.Importe, CustomerID: cliente,
		Circuito: circuito, ReceiptID: &recibo, UsuarioID: usuario,
	})
}

// ChequeRecibido es un cheque que entra a la cartera.
type ChequeRecibido struct {
	Tipo, Numero, Banco string
	Librador            *string
	Emision             *time.Time
	FechaPago           time.Time
	Importe             float64
	CustomerID          *string
	Circuito            string
	ReceiptID           *string
	OrderPaymentID      *string
	UsuarioID           *string
}

// RegistrarChequeRecibido lo crea, después de mirar que no esté ya: el
// índice único también lo frena, pero daría un error de Postgres y esto da
// un motivo que dice qué cheque es. Lo usan el recibo y la venta del
// mostrador.
func RegistrarChequeRecibido(ctx context.Context, tx pgx.Tx, d ChequeRecibido) (string, error) {
	q := sqlc.New(tx)
	numero := NormalizarNumeroDeCheque(d.Numero)
	banco := strings.TrimSpace(d.Banco)
	if _, err := q.ChequeRepetido(ctx, sqlc.ChequeRepetidoParams{Numero: numero, Banco: banco}); err == nil {
		return "", errCobro(NombreDelCheque(d.Tipo, &banco, numero) + " ya está cargado. Buscalo en la cartera.")
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	var librador *string
	if d.Librador != nil {
		if l := strings.TrimSpace(*d.Librador); l != "" {
			librador = &l
		}
	}
	circuito := d.Circuito
	if circuito == "" {
		circuito = "blanco"
	}
	return q.CrearChequeRecibido(ctx, sqlc.CrearChequeRecibidoParams{
		Tipo: sqlc.TipoCheque(d.Tipo), Numero: numero, Banco: &banco, Librador: librador, Emision: d.Emision,
		FechaPago: d.FechaPago, Importe: jsmath.Fijo2(ACentavos(d.Importe)), CustomerID: d.CustomerID,
		Circuito: sqlc.Circuito(circuito), ReceiptID: d.ReceiptID, OrderPaymentID: d.OrderPaymentID, CreatedByUserID: d.UsuarioID,
	})
}

// efectivoALaCaja entra el efectivo del cobro al turno de caja. Si no se
// puede decidir a cuál, el cobro sale igual y se devuelve el aviso.
func efectivoALaCaja(ctx context.Context, q *sqlc.Queries, c Caja, sucursal *string, monto float64, motivo string, usuario *string) (*string, error) {
	turno := c.TurnoID
	if turno == "" {
		turnos, err := q.CajasAbiertas(ctx)
		if err != nil {
			return nil, err
		}
		for _, t := range turnos {
			if sucursal != nil && t.BranchID == *sucursal {
				turno = t.ID
				break
			}
		}
		if turno == "" && len(turnos) == 1 {
			turno = turnos[0].ID
		}
		if turno == "" {
			aviso := "Hay varias cajas abiertas y no se pudo saber a cuál entra el efectivo: registralo a mano desde el mostrador."
			if len(turnos) == 0 {
				aviso = "No hay ninguna caja abierta, así que el efectivo no entró al arqueo."
			}
			return &aviso, nil
		}
	}
	// Con el turno compartido, como la venta del mostrador: un cierre que
	// arrancaba mientras el recibo confirmaba hacía el arqueo sin este
	// efectivo, y el movimiento entraba a un turno ya contado.
	estado, err := q.TurnoParaElEfectivo(ctx, turno)
	if err != nil {
		return nil, err
	}
	if estado != "abierta" {
		return nil, errCobro("La caja se acaba de cerrar. Abrila para cobrar en efectivo.")
	}
	return nil, q.EfectivoACaja(ctx, sqlc.EfectivoACajaParams{SessionID: turno, Monto: jsmath.Fijo2(monto), Motivo: &motivo, CreadoPor: usuario})
}

// AnularRecibo lo marca anulado (no se borra: el cliente tiene el papel),
// revierte el pago en la cuenta y anula sus cheques que siguen en cartera.
// El efectivo que entró a la caja no se saca solo: lo resuelve quien cuenta
// la caja.
func AnularRecibo(ctx context.Context, tx pgx.Tx, recibo, motivo string, usuario *string) (numero string, cliente *string, err error) {
	q := sqlc.New(tx)
	if err := q.BloquearRecibo(ctx, recibo); err != nil {
		return "", nil, err
	}
	r, err := q.ReciboPorID(ctx, recibo)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, errCobro("Ese recibo no está.")
	}
	if err != nil {
		return "", nil, err
	}
	if r.Estado == sqlc.EstadoReciboAnulado {
		return "", nil, errCobro("Ese recibo ya estaba anulado.")
	}
	// Una devolución ya le reintegró plata (receipt_refunds): anularlo
	// devolvería la deuda entera y el cierre revertiría el cobro entero, con
	// lo devuelto contado dos veces.
	var reintegrado bool
	if err := tx.QueryRow(ctx, `SELECT exists(SELECT 1 FROM receipt_refunds WHERE receipt_id = $1)`, recibo).Scan(&reintegrado); err != nil {
		return "", nil, err
	}
	if reintegrado {
		return "", nil, errCobro("De este recibo ya se devolvió plata con una devolución de la venta: no se anula.")
	}
	cheques, err := q.ChequesDelRecibo(ctx, recibo)
	if err != nil {
		return "", nil, err
	}
	for _, ch := range cheques {
		if ch == nil {
			continue
		}
		estado, err := q.EstadoDeCheque(ctx, *ch)
		if err == nil && estado != sqlc.EstadoChequeCartera {
			return "", nil, errCobro(MotivoDelChequeQueTraba(estado))
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return "", nil, err
		}
		if err := q.AnularCheque(ctx, *ch); err != nil {
			return "", nil, err
		}
	}
	var anulacion *string
	// Solo se revierte en la cuenta lo que pasó por la cuenta: el recibo de
	// un pedido de contado no la tocó (Cobro.FueraDeLaCuenta).
	if r.CustomerID != nil && r.AccountMovementID != nil {
		// Lo que ya volvió a la cuenta por reintegros parciales de Mercado
		// Pago de este recibo no se devuelve otra vez: la deuda vuelve por el
		// total menos esos tramos.
		var devuelto float64
		if err := tx.QueryRow(ctx, `SELECT coalesce(sum(f.importe), 0)::float8 FROM payment_refunds f
			WHERE f.account_movement_id IS NOT NULL
			  AND f.payment_id IN (SELECT payment_id FROM receipt_parts WHERE receipt_id = $1 AND payment_id IS NOT NULL)`, recibo).Scan(&devuelto); err != nil {
			return "", nil, err
		}
		// Vuelve lo que el recibo bajó de la cuenta: casi siempre su total;
		// del cobro de contado que dejó lo de más a favor (Cobro.AFavor),
		// solo eso.
		var bajo float64
		if err := tx.QueryRow(ctx, `SELECT (-monto)::float8 FROM account_movements WHERE id = $1`, *r.AccountMovementID).Scan(&bajo); err != nil {
			return "", nil, err
		}
		detalle := "Anulación del recibo " + r.Numero + ": " + motivo
		mov, err := q.AsentarMovimiento(ctx, sqlc.AsentarMovimientoParams{
			CustomerID: *r.CustomerID, Tipo: sqlc.TipoMovimientoCuentaAjuste, Monto: jsmath.Fijo2(jsmath.Redondear2(bajo - devuelto)),
			Detalle: &detalle, Referencia: &r.Numero, ReceiptID: &recibo, CreatedByUserID: usuario,
		})
		if err != nil {
			return "", nil, err
		}
		anulacion = &mov
	}
	if err := q.MarcarReciboAnulado(ctx, sqlc.MarcarReciboAnuladoParams{ID: recibo, MotivoAnulacion: &motivo,
		AnuladoPorUserID: usuario, AnulacionMovementID: anulacion}); err != nil {
		return "", nil, err
	}
	// El pedido que este recibo había dejado «Pagado» vuelve a deberse: con el
	// recibo anulado, la ficha seguía diciendo «Pagado» y nadie lo reclamaba
	// (recorrido de ventas, 17/12). Es la cuenta de CerrarElPedidoCobrado al
	// revés, y solo para los que se cobraron con recibos: lo cobrado en la
	// caja del mostrador (order_payments) no está en CobradoDelPedido.
	if _, err := tx.Exec(ctx, `
		UPDATE orders o SET estado_pago = 'pendiente', updated_at = now()
		WHERE o.id IN (SELECT rp.order_id FROM receipts rp WHERE rp.id = $1 AND rp.order_id IS NOT NULL
		               UNION SELECT f.order_id FROM invoice_payments ip JOIN invoices f ON f.id = ip.invoice_id
		                     WHERE ip.receipt_id = $1 AND f.order_id IS NOT NULL)
		  AND o.estado_pago = 'pagado' AND o.estado <> 'cancelado'
		  AND NOT EXISTS (SELECT 1 FROM order_payments op WHERE op.order_id = o.id)
		  AND `+fragmentos.CobradoDelPedido+` + 0.005 < `+fragmentos.ACobrarFueraDeLaCuenta, recibo); err != nil {
		return "", nil, err
	}
	// La retención que cargó este recibo deja de ser crédito fiscal (y el
	// certificado, corregido, se puede volver a cargar).
	if _, err := tx.Exec(ctx, `UPDATE retenciones_sufridas SET anulada_at = now() WHERE receipt_id = $1 AND anulada_at IS NULL`, recibo); err != nil {
		return "", nil, err
	}
	if err := sacarElEfectivoDelTurno(ctx, tx, recibo, r.Numero, motivo, usuario); err != nil {
		return "", nil, err
	}
	return r.Numero, r.CustomerID, nil
}

// sacarElEfectivoDelTurno saca de la caja el efectivo de un recibo anulado
// mientras su turno sigue abierto, como la anulación de una venta del
// mostrador. Antes quedaba adentro: «Debería haber» lo seguía sumando, el Z
// del mismo diálogo ya no lo listaba, y el cajero que devolvía la plata (o
// que anulaba un recibo mal hecho y emitía otro) cerraba con un faltante que
// además el cierre asentaba, con el cobro ya revertido por el recibo
// (recorrido del mostrador, 31/12: «Faltan los 46.800 del recibo anulado»).
//
// Con el turno ya cerrado no se toca nada: esa plata se contó en su arqueo,
// y lo que se devuelva hoy sale como un retiro del turno de hoy.
func sacarElEfectivoDelTurno(ctx context.Context, tx pgx.Tx, recibo, numero, motivo string, usuario *string) error {
	// El movimiento del recibo es el que anotó efectivoALaCaja: «Recibo
	// REC-0007 — …» (caja.MovimientoDelRecibo; sin importar caja acá).
	// FOR SHARE del turno: el cierre espera a que esto confirme.
	var turno string
	var monto float64
	err := tx.QueryRow(ctx, `
		SELECT s.id, m.monto::float8
		FROM cash_movements m JOIN cash_sessions s ON s.id = m.session_id
		WHERE split_part(substr(m.motivo, 8), ' —', 1) = $1 AND m.motivo LIKE 'Recibo ' || $1 || ' —%'
		  AND m.tipo = 'ingreso' AND m.expense_id IS NULL AND m.supplier_payment_id IS NULL
		  AND s.estado = 'abierta'
		LIMIT 1
		FOR SHARE OF s`, numero).Scan(&turno, &monto)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if monto < 0.005 {
		return nil
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO cash_movements (session_id, tipo, monto, motivo, creado_por)
		VALUES ($1, 'devolucion', $2::numeric, $3, $4)`,
		turno, jsmath.Fijo2(-monto), "Anulación del recibo "+numero+": "+motivo, usuario)
	return err
}

// DeudaQueCambio frena el cobro de una cuenta que, mientras se abría el
// diálogo, otro ya cobró: dos vendedores con «Debe $ 1.515.900» en pantalla
// cobraban los dos el total, y el cliente quedaba con $ 1.515.900 a favor y
// la caja esperando el doble de efectivo (recorrido del mostrador, 31/12).
//
// Toma la fila del cliente antes de contar (candado primero, cuenta
// después: progreso.md, 22/12), así el segundo ve lo que hizo el primero.
// Solo frena si la deuda bajó desde que se vio y lo que se cobra ahora pasa
// lo que queda: dos cobros parciales que entran juntos salen los dos, y lo
// de más que se confirmó con la deuda a la vista sigue quedando a favor.
func DeudaQueCambio(ctx context.Context, tx pgx.Tx, cliente string, debeVisto, total float64) error {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM customers WHERE id = $1 FOR NO KEY UPDATE`, cliente); err != nil {
		return err
	}
	saldo, err := sqlc.New(tx).SaldoDeCliente(ctx, cliente)
	if err != nil {
		return err
	}
	// Con saldo a favor, la pantalla muestra «debe $ 0»: se compara lo que se
	// debe, no el saldo (un cliente a favor que deja más no se frena).
	debe := max(saldo, 0)
	if debe >= max(debeVisto, 0)-0.005 || total <= debe+0.005 {
		return nil
	}
	if debe <= 0.005 {
		return errCobro("Mientras tanto otro cobró esta cuenta: ya no debe nada. Cerrá y fijate en sus movimientos antes de cobrar.")
	}
	return errCobro("Mientras tanto otro cobró parte de esta cuenta: ahora debe " + formato.Importe(debe) + ". Cerrá y volvé a abrir el cobro.")
}

// primeraEnMinuscula: «Cobro del pedido PED-1» → «cobro del pedido PED-1».
func primeraEnMinuscula(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	return strings.ToLower(string(r[0])) + string(r[1:])
}

func nuloSiVacio(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// revisarReferenciasUsadas frena una transferencia o un depósito cuya
// referencia ya está en otro recibo vivo (mes simulado, H253: la misma
// Sim-TRF-880101 canceló dos deudas de clientes distintos, y en el extracto
// hay una sola). Lo que vino del portal o de Mercado Pago trae su pago
// atado y no se mira: lo concilia Cobros.
func revisarReferenciasUsadas(ctx context.Context, tx pgx.Tx, partes []Parte) error {
	for _, p := range partes {
		if p.Medio != "transferencia" && p.Medio != "deposito" || p.Referencia == nil || p.PaymentID != nil {
			continue
		}
		ref := strings.TrimSpace(*p.Referencia)
		if ref == "" {
			continue
		}
		var numero string
		err := tx.QueryRow(ctx, `
			SELECT r.numero FROM receipt_parts rp JOIN receipts r ON r.id = rp.receipt_id
			WHERE r.estado <> 'anulado' AND rp.medio::text IN ('transferencia', 'deposito') AND lower(trim(rp.referencia)) = lower($1)
			LIMIT 1`, ref).Scan(&numero)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		return errCobro("La referencia " + ref + " ya está en el recibo " + numero + ": una transferencia cancela una sola vez.")
	}
	return nil
}

// MotivoDelChequeQueTraba es por qué no se anula un recibo con un cheque que
// ya salió de la cartera. El rechazado ya volvió a la cuenta: decir «si el
// banco lo rechaza» de uno rechazado confundía (M2S3-070).
func MotivoDelChequeQueTraba(estado sqlc.EstadoCheque) string {
	if estado == sqlc.EstadoChequeRechazado {
		return "Un cheque de este recibo ya se rechazó y volvió a la cuenta con una nota de débito: el recibo no se anula."
	}
	return "Un cheque de este recibo ya salió de la cartera: si el banco lo rechaza, se marca desde la cartera de cheques y la deuda vuelve sola."
}
