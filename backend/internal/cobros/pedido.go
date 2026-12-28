package cobros

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/cola"
	"mjbj/internal/formato"
	"mjbj/internal/jsmath"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
	"mjbj/internal/ventas/fragmentos"
)

// ErrSinCaja es el cobro en efectivo sin turno abierto en la sucursal del
// pedido. Lleva la sucursal y su fondo de cambio para que la pantalla abra
// la caja ahí mismo con el fondo de siempre (abierta con $0 a las apuradas,
// el turno cerraba con una diferencia falsa). Un pedido sin sucursal (de la
// tienda, del bot) no sabe en qué caja entra: lleva las sucursales para
// elegir, las de caja abierta si hay, y si no todas.
type ErrSinCaja struct {
	Sucursal   string
	FondoBase  float64
	Sucursales []SucursalParaCobrar
}

// SucursalParaCobrar es una de las opciones de un pedido sin sucursal.
type SucursalParaCobrar struct {
	ID      string  `json:"id"`
	Nombre  string  `json:"nombre"`
	Abierta bool    `json:"abierta"`
	Fondo   float64 `json:"fondo"`
}

func (e *ErrSinCaja) Error() string {
	if e.Sucursal == "" && len(e.Sucursales) > 0 {
		return "Elegí en qué caja entra el efectivo."
	}
	return "Abrí la caja para cobrar en efectivo."
}

// CobrarPedido cobra un pedido desde su ficha (T3, hallazgo 5): **pasa por
// EmitirRecibo como cualquier cobro**. Reemplaza a «marcar cobrado», que
// cambiaba el estado sin recibo, sin registro de pago y sin pasar por la
// caja: el efectivo de un pedido entregado no entraba al arqueo y nadie
// podía decir con qué se había pagado.
//
//   - Sin cliente también: el recibo sale a nombre del contacto del pedido.
//   - No cobra más que el saldo (el total menos lo cobrado en línea y los
//     recibos vivos del pedido).
//   - El efectivo entra al turno abierto de la sucursal del pedido; sin
//     turno, no se cobra en efectivo. Una transferencia o Mercado Pago sin
//     caja abierta sí: esa plata ya está en el banco.
//   - «Pagado» sale de la suma de lo cobrado, no de un botón.
//   - La clave hace repetible el cobro.
//   - Un pedido sin sucursal cobra el efectivo en la que se elige
//     (`sucursal`); sin elegir, en la única caja abierta.
//   - El efectivo entra a la caja donde está la plata (mes simulado): el
//     fletero trae a Casa Central el efectivo de un pedido del Aserradero,
//     y cobrarlo pedía abrir un turno del Aserradero que nadie iba a
//     contar. Si la sucursal del pedido no tiene la caja abierta y otra sí,
//     se elige entre las abiertas (y la del pedido, para abrirla); la
//     elegida (`sucursal`) manda.
func (s *Servicio) CobrarPedido(ctx context.Context, ses *auth.Sesion, pedido, partesCrudas, clave, sucursal string) (ResultadoDeCobro, error) {
	if !plataforma.UUIDValido(pedido) {
		return ResultadoDeCobro{}, plataforma.NuevoProblema(404, "No se encontró el pedido.")
	}
	partes, e := LeerPartes(partesCrudas)
	if e != "" {
		return ResultadoDeCobro{}, plataforma.Invalido(map[string]string{"partes": e})
	}
	if ConRetencion(partes) {
		return ResultadoDeCobro{}, plataforma.Invalido(map[string]string{"partes": "Una retención se carga desde la cuenta del cliente, con su certificado."})
	}
	var r ReciboEmitido
	var numero string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		var p struct {
			numero, contacto, estado string
			cliente, sucursal        *string
			saldo                    float64
			fuera                    bool
		}
		// El candado primero y el saldo después, en otra consulta (casos
		// sin señal y a la vez, 13): con FOR UPDATE en la misma consulta,
		// la que esperaba el candado leía los cobros con la foto de antes de
		// esperar. Mercado Pago acreditaba el pedido mientras tanto y este
		// cobro no lo veía: quedaba cobrado dos veces.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM orders WHERE id = $1 FOR NO KEY UPDATE`, pedido); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `
			SELECT o.numero, o.contacto_nombre, o.estado::text, o.customer_id, o.branch_id,
			       greatest(`+fragmentos.ACobrarFueraDeLaCuenta+` - `+fragmentos.CobradoDelPedido+`, 0)::float8,
			       `+fragmentos.DeudaFueraDeLaCuenta+`
			FROM orders o WHERE o.id = $1`, pedido).
			Scan(&p.numero, &p.contacto, &p.estado, &p.cliente, &p.sucursal, &p.saldo, &p.fuera)
		if errors.Is(err, pgx.ErrNoRows) {
			return plataforma.NuevoProblema(404, "No se encontró el pedido.")
		}
		if err != nil {
			return err
		}
		numero = p.numero
		if p.estado == "cancelado" {
			return errCobro("El pedido está cancelado.")
		}
		if p.saldo, err = topeDeLaCuenta(ctx, tx, p.saldo, p.fuera, p.cliente); err != nil {
			return err
		}
		// Un reintento con la misma clave pasa antes del tope: el saldo ya
		// incluye ese recibo.
		total := TotalDePartes(importes(partes))
		var yaEsta bool
		if clave != "" {
			if err := tx.QueryRow(ctx, `SELECT exists(SELECT 1 FROM receipts WHERE clave = $1)`, clave).Scan(&yaEsta); err != nil {
				return err
			}
		}
		if !yaEsta {
			if err := topeDelCobro(p.numero, p.saldo, total, p.cliente != nil, !p.fuera); err != nil {
				return err
			}
		}
		var c *Caja
		if hayEfectivo(partes) {
			turno, err := turnoParaElEfectivo(ctx, tx, q, p.sucursal, sucursal)
			if err != nil {
				return err
			}
			c = &Caja{TurnoID: turno}
		}
		concepto := "Cobro del pedido " + p.numero
		cobro := Cobro{CustomerID: p.cliente, RecibidoDe: p.contacto, BranchID: p.sucursal, Origen: "panel", Concepto: &concepto,
			Partes: partes, Caja: c, UsuarioID: &ses.UserID, OrderID: &pedido, Clave: clave,
			// La deuda de un pedido de contado no está en la cuenta: el pago
			// tampoco.
			FueraDeLaCuenta: p.fuera}
		if p.cliente != nil {
			// Con cliente, el recibo va a su nombre (la razón social).
			cobro.RecibidoDe = ""
		}
		if r, err = EmitirRecibo(ctx, tx, cobro); err != nil {
			return err
		}
		if r.Repetido {
			return nil
		}
		if err := CerrarElPedidoCobrado(ctx, tx, pedido); err != nil {
			return err
		}
		if p.cliente != nil {
			_, err = cola.Encolar(ctx, q, TrabajoAvisoDeRecibo, map[string]string{"receiptId": r.ReceiptID}, time.Time{})
		}
		return err
	})
	if err != nil {
		return ResultadoDeCobro{}, comoProblema(err)
	}
	if !r.Repetido {
		bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaCobrar, "pedido", pedido,
			"Cobró "+numero+" con el recibo "+r.Numero+" por "+formato.Importe(r.Total), map[string]any{"receiptId": r.ReceiptID})
	}
	return ResultadoDeCobro{Ok: "Recibo " + r.Numero + " emitido.", Aviso: r.Aviso, ReceiptID: &r.ReceiptID}, nil
}

// topeDeLaCuenta es lo que falta de un pedido a cuenta corriente (`fuera`
// falso): no más de lo que el cliente debe en la cuenta. Ese pedido se paga
// por la cuenta, y un recibo desde la ficha del cliente lo salda sin estar
// atado al pedido. Sin este tope, la ficha del pedido seguía ofreciendo
// «Cobrar $ 804.000» con la cuenta en cero, y cobrarlo dejaba un saldo a
// favor que nadie había pagado de más (recorrido de ventas, 17/12).
func topeDeLaCuenta(ctx context.Context, tx pgx.Tx, falta float64, fuera bool, cliente *string) (float64, error) {
	if fuera || cliente == nil {
		return falta, nil
	}
	var deuda float64
	if err := tx.QueryRow(ctx, `SELECT coalesce(sum(monto), 0)::float8 FROM account_movements WHERE customer_id = $1`,
		*cliente).Scan(&deuda); err != nil {
		return 0, err
	}
	if deuda < falta {
		return max(jsmath.Redondear2(deuda), 0), nil
	}
	return falta, nil
}

// topeDelCobro frena el cobro de un pedido que ya está cobrado y el que
// pasa lo que falta, con lo que hay que hacer en cada caso. Lo usan el cobro
// desde el pedido (CobrarPedido) y el de la cuenta atado a un pedido
// (CobrarAClienteEn), con el pedido ya tomado: el segundo de dos cobros a la
// vez ve el primero y para acá (revisión del 27/12).
//
// Lo de más solo pasa cuando el recibo va a la cuenta del cliente
// (`enLaCuenta`: un pedido a cuenta corriente, con cliente): sobra en la
// cuenta y le queda a favor, o paga una deuda vieja, como el pago a cuenta
// desde la ficha. El diálogo lo ofrece («Dejar $ X a favor») y el pedido lo
// rechazaba (revisión del 28/12). El recibo de un pedido de contado no toca
// la cuenta (Cobro.FueraDeLaCuenta): lo de más no quedaría en ningún lado,
// y se cobra aparte, desde la ficha del cliente.
func topeDelCobro(numero string, falta, total float64, conCliente, enLaCuenta bool) error {
	if falta < 0.005 {
		if conCliente {
			return errCobro(numero + " ya está cobrado. Si el cliente quiere dejar plata a favor, cobrala desde su ficha.")
		}
		return errCobro(numero + " ya está cobrado.")
	}
	if total <= falta+0.005 || (conCliente && enLaCuenta) {
		return nil
	}
	m := "A " + numero + " le faltan " + formato.Importe(falta) + ": no se puede cobrar más que eso."
	if conCliente {
		m += " Cobrá eso acá, y lo de más desde la ficha del cliente: le queda a favor."
	} else {
		m += " El pedido no tiene cliente para dejarle lo de más a favor: devolvé la diferencia."
	}
	return errCobro(m)
}

// turnoParaElEfectivo es el turno donde entra el efectivo de un pedido de
// la sucursal `delPedido`: el de la elegida (`elegida`) o el de la suya. Sin
// turno devuelve el ErrSinCaja con lo que hay que abrir o elegir.
func turnoParaElEfectivo(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, delPedido *string, elegida string) (string, error) {
	donde := delPedido
	if plataforma.UUIDValido(elegida) {
		donde = &elegida
	}
	turno, err := turnoDelPedido(ctx, q, donde)
	if err != nil {
		return "", err
	}
	if turno == "" && donde != nil && donde == delPedido {
		// La del pedido está cerrada: si hay otra abierta, se elige.
		if err := otrasCajas(ctx, tx, *donde); err != nil {
			return "", err
		}
	}
	if turno == "" {
		return "", sinCaja(ctx, tx, donde)
	}
	return turno, nil
}

// CajaDelCobro es lo que diría el cobro en efectivo del pedido antes de
// cobrarlo: nil si hay caja, o el ErrSinCaja con lo que hay que abrir o
// elegir. El diálogo lo muestra al abrirse (mes simulado: la caja aparecía
// recién después del primer «Registrar»).
func (s *Servicio) CajaDelCobro(ctx context.Context, pedido string) (*ErrSinCaja, error) {
	if !plataforma.UUIDValido(pedido) {
		return nil, plataforma.NuevoProblema(404, "No se encontró el pedido.")
	}
	var falta *ErrSinCaja
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var sucursal *string
		err := tx.QueryRow(ctx, `SELECT branch_id::text FROM orders WHERE id = $1`, pedido).Scan(&sucursal)
		if errors.Is(err, pgx.ErrNoRows) {
			return plataforma.NuevoProblema(404, "No se encontró el pedido.")
		}
		if err != nil {
			return err
		}
		_, err = turnoParaElEfectivo(ctx, tx, s.q.WithTx(tx), sucursal, "")
		if errors.As(err, &falta) {
			return nil
		}
		return err
	})
	return falta, err
}

// CajaDelCobroACuenta es lo mismo para el cobro desde la ficha, sin pedido:
// la regla de CobrarAClienteEn sin sucursal (la única caja abierta, o
// elegir). El diálogo de la ficha lo muestra al abrirse, como el del pedido
// (mes simulado, H132: sin caja, el aviso aparecía recién al registrar).
func (s *Servicio) CajaDelCobroACuenta(ctx context.Context) (*ErrSinCaja, error) {
	var falta *ErrSinCaja
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		turno, err := turnoDelPedido(ctx, s.q.WithTx(tx), nil)
		if err != nil || turno != "" {
			return err
		}
		if err := sinCaja(ctx, tx, nil); !errors.As(err, &falta) {
			return err
		}
		return nil
	})
	return falta, err
}

func hayEfectivo(partes []Parte) bool {
	for _, p := range partes {
		if p.Medio == "efectivo" {
			return true
		}
	}
	return false
}

// turnoDelPedido es el turno abierto de la sucursal del pedido. Un pedido
// sin sucursal (de la tienda) cae en la única caja abierta; con varias, no
// se sabe a cuál y se cobra desde el mostrador.
func turnoDelPedido(ctx context.Context, q *sqlc.Queries, sucursal *string) (string, error) {
	turnos, err := q.CajasAbiertas(ctx)
	if err != nil {
		return "", err
	}
	for _, t := range turnos {
		if sucursal != nil && t.BranchID == *sucursal {
			return t.ID, nil
		}
	}
	if sucursal == nil && len(turnos) == 1 {
		return turnos[0].ID, nil
	}
	return "", nil
}

// otrasCajas: la sucursal del pedido no tiene la caja abierta. Si otra sí,
// devuelve el ErrSinCaja con las abiertas y la del pedido para elegir dónde
// entra el efectivo; si no hay ninguna abierta, nil (se abre la del pedido).
func otrasCajas(ctx context.Context, tx pgx.Tx, delPedido string) error {
	filas, err := tx.Query(ctx, `
		SELECT b.id::text, b.name, exists(SELECT 1 FROM cash_sessions cs WHERE cs.branch_id = b.id AND cs.estado = 'abierta'), b.fondo_base
		FROM branches b WHERE b.active ORDER BY b.sort_order, b.name`)
	if err != nil {
		return err
	}
	todas, err := pgx.CollectRows(filas, func(r pgx.CollectableRow) (SucursalParaCobrar, error) {
		var o SucursalParaCobrar
		var fondo jsmath.Num
		err := r.Scan(&o.ID, &o.Nombre, &o.Abierta, &fondo)
		o.Fondo = fondo.F()
		return o, err
	})
	if err != nil {
		return err
	}
	var opciones []SucursalParaCobrar
	hayAbierta := false
	for _, o := range todas {
		if o.Abierta {
			hayAbierta = true
		}
		if o.Abierta || o.ID == delPedido {
			opciones = append(opciones, o)
		}
	}
	if !hayAbierta {
		return nil
	}
	return &ErrSinCaja{Sucursales: opciones}
}

// sinCaja arma el ErrSinCaja: con la sucursal y su fondo, o, sin sucursal,
// con las opciones para elegir.
func sinCaja(ctx context.Context, tx pgx.Tx, sucursal *string) error {
	if sucursal != nil {
		e := &ErrSinCaja{Sucursal: *sucursal}
		var fondo jsmath.Num
		if err := tx.QueryRow(ctx, `SELECT fondo_base FROM branches WHERE id::text = $1`, *sucursal).Scan(&fondo); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		e.FondoBase = fondo.F()
		return e
	}
	filas, err := tx.Query(ctx, `
		SELECT b.id::text, b.name, exists(SELECT 1 FROM cash_sessions cs WHERE cs.branch_id = b.id AND cs.estado = 'abierta'), b.fondo_base
		FROM branches b WHERE b.active ORDER BY b.sort_order, b.name`)
	if err != nil {
		return err
	}
	todas, err := pgx.CollectRows(filas, func(r pgx.CollectableRow) (SucursalParaCobrar, error) {
		var o SucursalParaCobrar
		var fondo jsmath.Num
		err := r.Scan(&o.ID, &o.Nombre, &o.Abierta, &fondo)
		o.Fondo = fondo.F()
		return o, err
	})
	if err != nil {
		return err
	}
	var abiertas []SucursalParaCobrar
	for _, o := range todas {
		if o.Abierta {
			abiertas = append(abiertas, o)
		}
	}
	if len(abiertas) > 0 {
		return &ErrSinCaja{Sucursales: abiertas}
	}
	return &ErrSinCaja{Sucursales: todas}
}
