package cobros

import (
	"context"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"mjbj/internal/fiscal"
	"mjbj/internal/reglas"
	"mjbj/internal/ventas/fragmentos"
)

// ErrNoEsta es un recibo o una ficha que no existe.
var ErrNoEsta = errors.New("no está")

// ChequeListado es una fila de la cartera de cheques (lib/dal/admin/cheques.ts).
type ChequeListado struct {
	ID            string    `json:"id"`
	Sentido       string    `json:"sentido"`
	Tipo          string    `json:"tipo"`
	Numero        string    `json:"numero"`
	Banco         *string   `json:"banco"`
	Librador      *string   `json:"librador"`
	FechaPago     time.Time `json:"fechaPago"`
	Importe       float64   `json:"importe"`
	Estado        string    `json:"estado"`
	Cliente       *string   `json:"cliente"`
	CustomerID    *string   `json:"customerId"`
	Circuito      string    `json:"circuito"`
	Proveedor     *string   `json:"proveedor"`
	ProveedorID   *string   `json:"proveedorId"`
	Notas         *string   `json:"notas"`
	ReceiptID     *string   `json:"receiptId"`
	Recibo        *string   `json:"recibo"`
	MotivoRechazo *string   `json:"motivoRechazo"`
	// SaldoCliente es lo que debe el cliente hoy, solo en los informados:
	// aceptar uno de una cuenta ya saldada es cobrar de más (mes simulado,
	// H240).
	SaldoCliente *float64 `json:"saldoCliente"`
	// Cómo terminó un rechazado: no se aceptó (era informado, la cuenta no
	// cambió) o se le devolvió al cliente desde la cartera; si no, lo
	// rechazó el banco (M2S4-017, M2S3-088).
	NoAceptado bool `json:"noAceptado"`
	Devuelto   bool `json:"devuelto"`
	// EsperaCae es el cheque de una venta con su factura esperando el CAE:
	// la pantalla dice eso y no «Circuito B» (M2S1-061, M2S3-035).
	EsperaCae bool `json:"esperaCae"`
	// ClienteRazonSocial es la del cliente: el librador «RF Construcciones
	// SRL» del cliente Roberto Fernández (razón social RF Construcciones)
	// salía «De tercero» (mes 23, M3S3-043).
	ClienteRazonSocial *string `json:"clienteRazonSocial"`
	// Reclamo: el de un recibido sin cliente que rebotó (reclamo.go):
	// «pendiente» hasta que alguien dice si se cobró por otra vía o se
	// perdió; nil si no hizo falta. ReclamoMotivo es lo que se escribió.
	Reclamo       *string `json:"reclamo"`
	ReclamoMotivo *string `json:"reclamoMotivo"`
}

// EstadosVivos son los cheques que todavía mueven plata; el resto terminó.
const EstadosVivos = `('informado', 'cartera', 'depositado', 'entregado')`

// columnasDeCheque: el proveedor es el del último pago que lo nombra y no
// se anuló (un cheque de un pago anulado vuelve a la cartera y puede salir
// en otro: un JOIN directo lo repetía una vez por pago). Uno recibido que
// volvió a la cartera por un pago anulado no fue entregado a nadie: su
// tarjeta seguía diciendo «entregado a V3 Placas Costa» (mes 23). El propio
// de un pago anulado conserva a quién iba.
var columnasDeCheque = `
		SELECT ch.id, ch.sentido::text, ch.tipo::text, ch.numero, ch.banco, ch.librador, ch.fecha_pago, ch.importe::float8,
		  ch.estado::text, cu.nombre, ch.customer_id, ` + fragmentos.CircuitoDelCheque("ch") + `, pr.nombre, pr.id, ch.notas, ch.receipt_id, r.numero, ch.motivo_rechazo,
		  CASE WHEN ch.estado = 'informado' AND ch.customer_id IS NOT NULL THEN
		    (SELECT coalesce(sum(m.monto), 0)::float8 FROM account_movements m WHERE m.customer_id = ch.customer_id) END,
		  ch.estado = 'rechazado' AND EXISTS (SELECT 1 FROM cheque_estados ce WHERE ce.cheque_id = ch.id AND ce.desde = 'informado' AND ce.hacia = 'rechazado'),
		  ch.estado = 'rechazado' AND EXISTS (SELECT 1 FROM cheque_estados ce WHERE ce.cheque_id = ch.id AND ce.desde = 'cartera' AND ce.hacia = 'rechazado'),
		  ch.order_payment_id IS NOT NULL AND ` + fragmentos.ChequeEsperaCAE("ch") + `, nullif(cu.razon_social, ''),
		  ch.reclamo, ch.reclamo_motivo
		FROM cheques ch
		LEFT JOIN customers cu ON cu.id = ch.customer_id
		LEFT JOIN LATERAL (
		  SELECT su.id, su.nombre FROM supplier_payment_parts spp
		  JOIN supplier_payments sp ON sp.id = spp.payment_id JOIN suppliers su ON su.id = sp.supplier_id
		  WHERE spp.cheque_id = ch.id AND (sp.anulado_at IS NULL OR ch.sentido = 'entregado')
		  ORDER BY (sp.anulado_at IS NULL) DESC, sp.fecha DESC LIMIT 1) pr ON true
		LEFT JOIN receipts r ON r.id = ch.receipt_id`

func leerCheques(filas pgx.Rows) ([]ChequeListado, error) {
	return pgx.CollectRows(filas, func(r pgx.CollectableRow) (ChequeListado, error) {
		var c ChequeListado
		return c, r.Scan(&c.ID, &c.Sentido, &c.Tipo, &c.Numero, &c.Banco, &c.Librador, &c.FechaPago, &c.Importe, &c.Estado,
			&c.Cliente, &c.CustomerID, &c.Circuito, &c.Proveedor, &c.ProveedorID, &c.Notas, &c.ReceiptID, &c.Recibo, &c.MotivoRechazo, &c.SaldoCliente,
			&c.NoAceptado, &c.Devuelto, &c.EsperaCae, &c.ClienteRazonSocial, &c.Reclamo, &c.ReclamoMotivo)
	})
}

// Cheques es listarCheques: los vivos primero (por fecha de pago), después
// el resto. `estado` «vivos» trae solo los que todavía mueven plata (la
// pantalla pide los terminados aparte, de a páginas: BuscarCheques), y
// los rechazados sin cliente que esperan el reclamo: terminaron para el
// banco, no para la plata. «al-dia» es lo que abre la pantalla: los vivos
// menos los quietos (ver Quietos).
//
// Con soloBlanco (el contador, 17/12/2026) trae solo los del circuito
// blanco: el contador nunca ve el B (decisión de Nahuel, 25/11).
func Cheques(ctx context.Context, pool *pgxpool.Pool, estado, sentido string, soloBlanco ...bool) ([]ChequeListado, error) {
	if estado == "todos" {
		estado = ""
	}
	if sentido == "todos" {
		sentido = ""
	}
	filas, err := pool.Query(ctx, columnasDeCheque+`
		WHERE ($1 = '' OR ch.estado::text = $1
		       OR ($1 IN ('vivos', 'al-dia') AND (ch.estado IN `+EstadosVivos+` OR ch.reclamo = 'pendiente')))
		  AND ($1 <> 'al-dia' OR NOT `+Quietos+`)
		  AND ($2 = '' OR ch.sentido::text = $2)
		  AND (NOT $3 OR `+fragmentos.CircuitoDelCheque("ch")+` = 'blanco')
		ORDER BY CASE WHEN ch.estado IN `+EstadosVivos+` THEN 0 ELSE 1 END,
		  ch.fecha_pago, ch.created_at DESC`, estado, sentido, len(soloBlanco) > 0 && soloBlanco[0])
	if err != nil {
		return nil, err
	}
	return leerCheques(filas)
}

// Quietos son los depositados y los entregados (propios o endosados) cuya
// fecha de pago pasó hace más de 90 días sin que nadie marcara que se
// acreditaron, debitaron o rebotaron. Siguen vivos —la plata no se movió en
// el sistema—, pero no son lo del lunes: con un año de datos eran la mitad
// de la cartera (316 de 616) y la pantalla viajaba con 366 KB. Van en su
// grupo, de a páginas. Lo que está en la cartera, lo informado y lo que
// espera un reclamo nunca es quieto: es plata en la mano o por decidir.
const Quietos = `(ch.estado IN ('depositado', 'entregado') AND coalesce(ch.reclamo, '') <> 'pendiente'
		AND ch.fecha_pago < now() - interval '90 days')`

// FiltroDeCheques es lo que se busca en BuscarCheques.
type FiltroDeCheques struct {
	// Grupo: «terminados» (acreditados, rechazados y anulados), «quietos»
	// (Quietos) o «todos» (cualquiera, vivo o no).
	Grupo string
	// Busqueda: palabras sueltas, cada una en el número, el banco, el
	// librador, el cliente (nombre o razón social), el proveedor o el recibo.
	Busqueda string
	// Mes (aaaa-mm): los de fecha de pago en ese mes, en hora argentina.
	Mes                    string
	Limite, Desplazamiento int
	SoloBlanco             bool
}

// MesValido dice si `m` es aaaa-mm.
func MesValido(m string) bool {
	if len(m) != 7 {
		return false
	}
	_, err := time.Parse("2006-01", m)
	return err == nil
}

// condicionesDeCheques arma el WHERE de BuscarCheques y de la planilla.
func condicionesDeCheques(f FiltroDeCheques) (string, []any) {
	cond := []string{}
	args := []any{}
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	switch f.Grupo {
	case "terminados":
		cond = append(cond, "ch.estado NOT IN "+EstadosVivos+" AND ch.reclamo IS DISTINCT FROM 'pendiente'")
	case "quietos":
		cond = append(cond, Quietos)
	}
	if MesValido(f.Mes) {
		p := arg(f.Mes + "-01")
		cond = append(cond, "ch.fecha_pago >= "+p+"::timestamp AT TIME ZONE 'America/Argentina/Buenos_Aires'",
			"ch.fecha_pago < ("+p+"::timestamp + interval '1 month') AT TIME ZONE 'America/Argentina/Buenos_Aires'")
	}
	terminos := strings.Fields(f.Busqueda)
	if len(terminos) > 6 {
		terminos = terminos[:6]
	}
	for _, t := range terminos {
		p := arg("%" + t + "%")
		var col []string
		for _, c := range []string{"ch.numero", "ch.banco", "ch.librador", "cu.nombre", "cu.razon_social", "pr.nombre", "r.numero"} {
			col = append(col, "f_unaccent("+c+") ILIKE f_unaccent("+p+")")
		}
		cond = append(cond, "("+strings.Join(col, " OR ")+")")
	}
	if f.SoloBlanco {
		cond = append(cond, fragmentos.CircuitoDelCheque("ch")+" = 'blanco'")
	}
	if len(cond) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(cond, " AND "), args
}

// BuscarCheques es la cartera de a páginas, con el total y la suma de lo
// que coincide: los terminados, los quietos o cualquiera, por mes de pago y
// por texto. Lo terminado va por lo último que cambió; con mes o búsqueda,
// por fecha de pago (es como los mira el contador).
func BuscarCheques(ctx context.Context, pool *pgxpool.Pool, f FiltroDeCheques) ([]ChequeListado, int, float64, error) {
	where, args := condicionesDeCheques(f)
	desde := strings.Index(columnasDeCheque, "FROM cheques ch")
	var total int
	var suma float64
	if err := pool.QueryRow(ctx, `SELECT count(*)::int, coalesce(sum(ch.importe), 0)::float8 `+columnasDeCheque[desde:]+where, args...).Scan(&total, &suma); err != nil {
		return nil, 0, 0, err
	}
	orden := "ch.updated_at DESC, ch.id"
	if f.Grupo == "quietos" || MesValido(f.Mes) || strings.TrimSpace(f.Busqueda) != "" {
		orden = "ch.fecha_pago DESC, ch.id"
	}
	limite, desplazamiento := f.Limite, f.Desplazamiento
	if limite <= 0 || limite > 200 {
		limite = 30
	}
	n := len(args)
	filas, err := pool.Query(ctx, columnasDeCheque+where+`
		ORDER BY `+orden+`
		LIMIT $`+strconv.Itoa(n+1)+` OFFSET $`+strconv.Itoa(n+2), append(args, limite, max(desplazamiento, 0))...)
	if err != nil {
		return nil, 0, 0, err
	}
	out, err := leerCheques(filas)
	return out, total, suma, err
}

// ChequesTerminados son los acreditados, rechazados y anulados, lo último
// que cambió primero, de a `limite`, con cuántos hay. Antes salían todos,
// sin tope, debajo de la cartera: con los años, la pantalla eran miles. Un
// rechazado que espera el reclamo no terminó: va con los vivos.
// Con soloBlanco, como en Cheques: solo los del circuito blanco.
func ChequesTerminados(ctx context.Context, pool *pgxpool.Pool, limite, desplazamiento int, soloBlanco ...bool) ([]ChequeListado, int, error) {
	out, total, _, err := BuscarCheques(ctx, pool, FiltroDeCheques{Grupo: "terminados", Limite: limite, Desplazamiento: desplazamiento,
		SoloBlanco: len(soloBlanco) > 0 && soloBlanco[0]})
	return out, total, err
}

// PlanillaFiltrada es la planilla del contador: todos los cheques o, con
// `mes`, los de fecha de pago en ese mes; en el orden de Cheques.
func PlanillaFiltrada(ctx context.Context, pool *pgxpool.Pool, mes string, soloBlanco bool) ([]ChequeListado, error) {
	where, args := condicionesDeCheques(FiltroDeCheques{Mes: mes, SoloBlanco: soloBlanco})
	filas, err := pool.Query(ctx, columnasDeCheque+where+`
		ORDER BY CASE WHEN ch.estado IN `+EstadosVivos+` THEN 0 ELSE 1 END, ch.fecha_pago, ch.created_at DESC`, args...)
	if err != nil {
		return nil, err
	}
	return leerCheques(filas)
}

// ChequeEnCartera es uno recibido que se puede entregar a un proveedor.
type ChequeEnCartera struct {
	ID        string    `json:"id"`
	Numero    string    `json:"numero"`
	Banco     *string   `json:"banco"`
	FechaPago time.Time `json:"fechaPago"`
	Importe   float64   `json:"importe"`
	Tipo      string    `json:"tipo"`
	Cliente   *string   `json:"cliente"`
	// Circuito es en el que está el valor (fragmentos.CircuitoDelCheque):
	// la pantalla de pagos solo ofrece endosar los del circuito del pago.
	Circuito string `json:"circuito"`
	// EsperaCae es el de una venta con su factura esperando el CAE, y
	// Trabado que la regla «endoso_espera_cae» no deja endosarlo hasta el
	// CAE (mes 23, M2S2-040): la pantalla lo muestra apagado, como los del
	// otro circuito.
	EsperaCae bool `json:"esperaCae"`
	Trabado   bool `json:"trabado"`
}

// EnCartera es chequesEnCartera.
func EnCartera(ctx context.Context, pool *pgxpool.Pool) ([]ChequeEnCartera, error) {
	alCae := reglas.Es(ctx, pool, reglas.EndosoEsperaCAE, "al_cae")
	filas, err := pool.Query(ctx, `
		SELECT ch.id, ch.numero, ch.banco, ch.fecha_pago, ch.importe::float8, ch.tipo::text, cu.nombre, `+fragmentos.CircuitoDelCheque("ch")+`,
		  ch.order_payment_id IS NOT NULL AND `+fragmentos.ChequeEsperaCAE("ch")+`
		FROM cheques ch LEFT JOIN customers cu ON cu.id = ch.customer_id
		WHERE ch.estado = 'cartera' AND ch.sentido = 'recibido'
		ORDER BY ch.fecha_pago`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(filas, func(r pgx.CollectableRow) (ChequeEnCartera, error) {
		var c ChequeEnCartera
		err := r.Scan(&c.ID, &c.Numero, &c.Banco, &c.FechaPago, &c.Importe, &c.Tipo, &c.Cliente, &c.Circuito, &c.EsperaCae)
		c.Trabado = c.EsperaCae && alCae
		return c, err
	})
}

// MovimientoDelResumen es un renglón del resumen de cuenta, con el saldo
// corrido.
type MovimientoDelResumen struct {
	ID         string    `json:"id"`
	Fecha      time.Time `json:"fecha"`
	Tipo       string    `json:"tipo"`
	Detalle    *string   `json:"detalle"`
	Referencia *string   `json:"referencia"`
	ReceiptID  *string   `json:"receiptId"`
	Monto      float64   `json:"monto"`
	Saldo      float64   `json:"saldo"`
	// ReciboNumero es el número del recibo de ReceiptID: la referencia de
	// una nota de débito por un cheque rechazado es el número del cheque, y
	// el portal decía «Recibo 55500321» (H303).
	ReciboNumero *string `json:"reciboNumero,omitempty"`
	// Comprobante es lo que va en la columna «Comprobante» del renglón,
	// cuando no es la referencia: la devolución que va a la cuenta tiene de
	// referencia la factura (con eso se enlaza el movimiento con su factura),
	// pero el papel que la respalda es la nota de crédito, y el resumen
	// mostraba la factura (recorrido del contador, 2/1/2027).
	Comprobante *string `json:"comprobante,omitempty"`
}

// notaDeLaDevolucion trae, por el movimiento (m), la nota de crédito de la
// devolución que lo asentó: tipo, punto de venta y número.
const notaDeLaDevolucion = `LEFT JOIN devoluciones dv ON dv.account_movement_id = m.id
	LEFT JOIN invoices nc ON nc.id = dv.nota_id`

// comprobanteDeLaNota arma «Nota de crédito B 0003-00000012».
func comprobanteDeLaNota(tipo *string, pv, numero *int64) *string {
	if tipo == nil || pv == nil || numero == nil {
		return nil
	}
	t := fiscal.NombreComprobante(*tipo) + " " + fiscal.NumeroFormateado(*pv, *numero)
	return &t
}

// ClienteDelResumen es el encabezado del resumen.
type ClienteDelResumen struct {
	ID            string  `json:"id"`
	Nombre        string  `json:"nombre"`
	RazonSocial   *string `json:"razonSocial"`
	Cuit          *string `json:"cuit"`
	Direccion     *string `json:"direccion"`
	LimiteCredito float64 `json:"limiteCredito"`
}

// ResumenDeCuenta es resumenDeCuenta: todos los movimientos del más viejo al
// más nuevo, con el saldo después de cada uno, y el aging.
type ResumenDeCuenta struct {
	Cliente     ClienteDelResumen      `json:"cliente"`
	Movimientos []MovimientoDelResumen `json:"movimientos"`
	Saldo       float64                `json:"saldo"`
	Aging       Aging                  `json:"aging"`
}

func redondear2(v float64) float64 { return math.Floor(v*100+0.5) / 100 }

// Resumen es resumenDeCuenta; ErrNoEsta si no hay ficha.
func Resumen(ctx context.Context, pool *pgxpool.Pool, cliente string, hoy time.Time) (*ResumenDeCuenta, error) {
	var r ResumenDeCuenta
	err := pool.QueryRow(ctx, `SELECT id, nombre, razon_social, cuit, direccion, limite_credito::float8 FROM customers WHERE id = $1`, cliente).
		Scan(&r.Cliente.ID, &r.Cliente.Nombre, &r.Cliente.RazonSocial, &r.Cliente.Cuit, &r.Cliente.Direccion, &r.Cliente.LimiteCredito)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoEsta
	}
	if err != nil {
		return nil, err
	}
	filas, err := pool.Query(ctx, `SELECT m.id, m.created_at, m.tipo::text, m.detalle, m.referencia, m.receipt_id, m.monto::float8,
		nc.tipo::text, nc.punto_venta::int8, nc.numero::int8
		FROM account_movements m `+notaDeLaDevolucion+` WHERE m.customer_id = $1 ORDER BY m.created_at`, cliente)
	if err != nil {
		return nil, err
	}
	acumulado := 0.0
	r.Movimientos, err = pgx.CollectRows(filas, func(f pgx.CollectableRow) (MovimientoDelResumen, error) {
		var m MovimientoDelResumen
		var tipo *string
		var pv, numero *int64
		err := f.Scan(&m.ID, &m.Fecha, &m.Tipo, &m.Detalle, &m.Referencia, &m.ReceiptID, &m.Monto, &tipo, &pv, &numero)
		m.Comprobante = comprobanteDeLaNota(tipo, pv, numero)
		m.Detalle = DetalleParaElCliente(m.Detalle)
		acumulado += m.Monto
		m.Saldo = redondear2(acumulado)
		return m, err
	})
	if err != nil {
		return nil, err
	}
	movs := make([]Movimiento, len(r.Movimientos))
	for i, m := range r.Movimientos {
		movs[i] = Movimiento{m.Monto, m.Fecha}
	}
	r.Saldo = redondear2(acumulado)
	r.Aging = CalcularAging(movs, hoy)
	return &r, nil
}

// CuentaCorriente es miCuentaCorriente del portal: los movimientos del más
// nuevo al más viejo, con el saldo después de cada uno (sin redondear, como
// el TS), y lo disponible del límite.
type CuentaCorriente struct {
	Saldo         float64                `json:"saldo"`
	LimiteCredito float64                `json:"limiteCredito"`
	Disponible    float64                `json:"disponible"`
	Movimientos   []MovimientoDelResumen `json:"movimientos"`
}

// DelCliente es la cuenta corriente para el portal.
func DelCliente(ctx context.Context, pool *pgxpool.Pool, cliente string, limite float64) (CuentaCorriente, error) {
	c := CuentaCorriente{LimiteCredito: limite, Movimientos: []MovimientoDelResumen{}}
	filas, err := pool.Query(ctx, `SELECT m.id, m.created_at, m.tipo::text, m.detalle, m.referencia, m.receipt_id, m.monto::float8, r.numero,
		nc.tipo::text, nc.punto_venta::int8, nc.numero::int8
		FROM account_movements m LEFT JOIN receipts r ON r.id = m.receipt_id `+notaDeLaDevolucion+`
		WHERE m.customer_id = $1 ORDER BY m.created_at`, cliente)
	if err != nil {
		return c, err
	}
	movs, err := pgx.CollectRows(filas, func(f pgx.CollectableRow) (MovimientoDelResumen, error) {
		var m MovimientoDelResumen
		var tipo *string
		var pv, numero *int64
		err := f.Scan(&m.ID, &m.Fecha, &m.Tipo, &m.Detalle, &m.Referencia, &m.ReceiptID, &m.Monto, &m.ReciboNumero, &tipo, &pv, &numero)
		m.Comprobante = comprobanteDeLaNota(tipo, pv, numero)
		m.Detalle = DetalleParaElCliente(m.Detalle)
		c.Saldo += m.Monto
		m.Saldo = c.Saldo
		return m, err
	})
	if err != nil {
		return c, err
	}
	for i := len(movs) - 1; i >= 0; i-- {
		c.Movimientos = append(c.Movimientos, movs[i])
	}
	c.Disponible = math.Max(limite-c.Saldo, 0)
	return c, nil
}

// ParteDelRecibo es un medio del recibo, con su cheque si lo es.
type ParteDelRecibo struct {
	Medio      string       `json:"medio"`
	Importe    float64      `json:"importe"`
	Referencia *string      `json:"referencia"`
	Cheque     *ChequeParte `json:"cheque"`
}

// ChequeParte es el cheque de una parte.
type ChequeParte struct {
	ID        string    `json:"id"`
	Tipo      string    `json:"tipo"`
	Numero    string    `json:"numero"`
	Banco     *string   `json:"banco"`
	Librador  *string   `json:"librador"`
	FechaPago time.Time `json:"fechaPago"`
	Estado    string    `json:"estado"`
}

// ClienteDelRecibo es a quién se le emitió.
type ClienteDelRecibo struct {
	ID        string  `json:"id"`
	Cuit      *string `json:"cuit"`
	Direccion *string `json:"direccion"`
}

// ReciboCompleto es lo que necesitan el PDF y los avisos (lib/dal/recibos.ts).
type ReciboCompleto struct {
	ID              string            `json:"id"`
	Numero          string            `json:"numero"`
	Fecha           time.Time         `json:"fecha"`
	Estado          string            `json:"estado"`
	Origen          string            `json:"origen"`
	Concepto        *string           `json:"concepto"`
	Total           float64           `json:"total"`
	RecibidoDe      string            `json:"recibidoDe"`
	MotivoAnulacion *string           `json:"motivoAnulacion"`
	AnuladoAt       *time.Time        `json:"anuladoAt"`
	Cliente         *ClienteDelRecibo `json:"cliente"`
	Partes          []ParteDelRecibo  `json:"partes"`
	SaldoDespues    *float64          `json:"saldoDespues"`
	EmitidoPor      *string           `json:"emitidoPor"`
	// AFavor es lo de más que el recibo dejó a favor en la cuenta
	// (receipts.a_favor) y Pedido, el número del pedido que cobra: el PDF y
	// el aviso dicen cuánto se aplicó al pedido y cuánto quedó a favor.
	AFavor float64 `json:"-"`
	Pedido *string `json:"-"`
}

// Recibo es reciboCompleto; ErrNoEsta si no hay. El saldo después es el de
// la cuenta hasta el movimiento del recibo, incluido.
func Recibo(ctx context.Context, pool *pgxpool.Pool, id string) (*ReciboCompleto, error) {
	var r ReciboCompleto
	var cliente, cuit, direccion, movimiento *string
	err := pool.QueryRow(ctx, `
		SELECT r.id, r.numero, r.created_at, r.estado::text, r.origen::text, r.concepto, r.total::float8, r.recibido_de,
		  r.motivo_anulacion, r.anulado_at, r.customer_id, r.account_movement_id, c.cuit, c.direccion, u.name,
		  r.a_favor::float8, o.numero
		FROM receipts r LEFT JOIN customers c ON c.id = r.customer_id LEFT JOIN "user" u ON u.id = r.created_by_user_id
		LEFT JOIN orders o ON o.id = r.order_id
		WHERE r.id = $1`, id).Scan(&r.ID, &r.Numero, &r.Fecha, &r.Estado, &r.Origen, &r.Concepto, &r.Total, &r.RecibidoDe,
		&r.MotivoAnulacion, &r.AnuladoAt, &cliente, &movimiento, &cuit, &direccion, &r.EmitidoPor, &r.AFavor, &r.Pedido)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoEsta
	}
	if err != nil {
		return nil, err
	}
	if cliente != nil {
		r.Cliente = &ClienteDelRecibo{*cliente, cuit, direccion}
	}
	filas, err := pool.Query(ctx, `
		SELECT p.medio::text, p.importe::float8, p.referencia, ch.id, ch.tipo::text, ch.numero, ch.banco, ch.librador, ch.fecha_pago, ch.estado::text
		FROM receipt_parts p LEFT JOIN cheques ch ON ch.id = p.cheque_id
		WHERE p.receipt_id = $1 ORDER BY p.orden`, id)
	if err != nil {
		return nil, err
	}
	r.Partes, err = pgx.CollectRows(filas, func(f pgx.CollectableRow) (ParteDelRecibo, error) {
		var p ParteDelRecibo
		var chID, tipo, numero, estado *string
		var fecha *time.Time
		var banco, librador *string
		err := f.Scan(&p.Medio, &p.Importe, &p.Referencia, &chID, &tipo, &numero, &banco, &librador, &fecha, &estado)
		if err == nil && chID != nil {
			p.Cheque = &ChequeParte{*chID, deref(tipo), deref(numero), banco, librador, *fecha, deref(estado)}
		}
		return p, err
	})
	if err != nil {
		return nil, err
	}
	if cliente != nil && movimiento != nil {
		var s float64
		if err := pool.QueryRow(ctx, `SELECT coalesce(sum(monto), 0)::float8 FROM account_movements
			WHERE customer_id = $1 AND created_at <= (SELECT created_at FROM account_movements WHERE id = $2)`, *cliente, *movimiento).Scan(&s); err != nil {
			return nil, err
		}
		r.SaldoDespues = &s
	}
	return &r, nil
}

// DuenoDelRecibo es clienteDelRecibo: el cliente (nil si se emitió sin
// ficha); ErrNoEsta si no hay recibo.
func DuenoDelRecibo(ctx context.Context, pool *pgxpool.Pool, id string) (*string, error) {
	var c *string
	err := pool.QueryRow(ctx, `SELECT customer_id FROM receipts WHERE id = $1`, id).Scan(&c)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoEsta
	}
	return c, err
}
