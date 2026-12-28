// Package faltantes es el faltante desde el pedido (la jornada del depósito,
// 27/12/2026; migración 01220).
//
// El depósito, preparando un pedido, descubre que falta algo: la placa está
// rota, no está o se había contado mal. Eso que falta estaba reservado para
// el mismo pedido, y el ajuste con motivo «Faltante» del Stock no lo podía
// bajar: no deja el físico por debajo de lo reservado (stock.AjustarCon).
//
// | Momento                      | Físico        | Reserva del renglón | Faltante      |
// |------------------------------|---------------|---------------------|---------------|
// | Se anota (rota, no está…)    | baja          | baja                | abierto       |
// | Se anota (vendido sin stock) | no cambia     | baja                | abierto       |
// | Entra mercadería             | (la entrada)  | sube                | se repone     |
// | Se cambia o se saca a mano   | no cambia     | no cambia           | se cierra     |
//
// Disponible = físico − reservado queda igual al anotar: lo que baja de un
// lado baja del otro (cada sucursal lo suyo), y nada queda negativo. Si en
// el estante de esa sucursal hay libre, se le aparta al renglón en el acto
// (físico 10, dos reservadas, una rota: se aparta otra y no falta nada); el
// faltante es solo por lo que no hay. Mientras haya un faltante
// abierto el pedido «espera mercadería»: no se marca listo y ese renglón no
// sale con un remito (lo demás sí, si se retira de a partes).
//
// Los candados, en el orden de siempre: la fila del pedido, después el stock
// (reservas.Bloquear) y recién después las filas de pedido_faltantes. Quien
// repone mercadería (una recepción, un traslado) ya tiene el candado del
// stock y toma las filas de los faltantes después: el mismo orden. Quien
// cierra los faltantes de un pedido (cancelar, anular) toma antes el stock
// de esos faltantes (StocksDelPedido).
//
// Reponer, con el stock tomado, escribe en otros pedidos (su historial, su
// reserva): la clave foránea de esas escrituras pide FOR KEY SHARE sobre la
// fila de orders. Por eso la fila del pedido se bloquea en todo el backend
// con FOR NO KEY UPDATE, que ordena a los que escriben el pedido entre sí
// pero no frena una clave foránea: con FOR UPDATE, el remito, el faltante,
// la corrección o la cancelación de ese pedido (con la fila tomada,
// esperando el stock) y Reponer (con el stock, esperando la fila) se
// trababan (40P01). Tomar la fila del pedido dentro de Reponer no lo
// arregla: ya tiene el stock, y sería el orden al revés. Mandar la
// asignación a la cola, después del commit, tampoco hacía falta: la dejaba
// asíncrona (la ficha seguiría «esperando» un rato después de la recepción)
// y abría una ventana en la que lo que entró lo toma otra venta. No se
// borra ningún pedido con la fila tomada, así que FOR UPDATE no protegía
// nada más.
//
// Nada sale solo al cliente: el aviso es al vendedor que tomó el pedido y a
// administración (pedido.faltante), y la ficha le arma el WhatsApp para que
// lo mande quien atiende.
package faltantes

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/catalogo"
	"mjbj/internal/cola"
	"mjbj/internal/formato"
	"mjbj/internal/jsmath"
	"mjbj/internal/pdf"
	"mjbj/internal/plataforma"
	"mjbj/internal/reservas"
	"mjbj/internal/sqlc"
	"mjbj/internal/ventas"
)

// TrabajoAnotado es el aviso al vendedor y a administración de un faltante
// recién anotado. Carga: {"faltanteId"}.
const TrabajoAnotado = "pedido.faltante"

// TrabajoRepuesto es el aviso al depósito de un pedido al que ya no le falta
// nada: vuelve a preparar. Carga: {"orderId"}.
const TrabajoRepuesto = "pedido.repuesto"

// Motivos es por qué falta, como lo elige el depósito.
var Motivos = map[string]string{
	"rota":        "Está rota",
	"no_esta":     "No está",
	"mal_contado": "Se contó mal",
	"sin_stock":   "Se vendió sin stock",
}

// OrdenDeMotivos es el orden de los botones.
var OrdenDeMotivos = []string{"rota", "no_esta", "mal_contado", "sin_stock"}

// motivoCorto es el motivo dicho dentro de una oración («2 placas · MDF (rota)»).
var motivoCorto = map[string]string{
	"rota": "rota", "no_esta": "no está", "mal_contado": "se contó mal", "sin_stock": "se vendió sin stock",
}

// notaDelMovimiento es el comienzo de la nota del movimiento de stock: con
// esto lo encuentran las pérdidas del año (stock.Perdidas) y el libro de
// movimientos (stock.ConceptoDe). Lo vendido sin stock no mueve el físico.
var notaDelMovimiento = map[string]string{
	"rota": "Rotura en el pedido", "no_esta": "Faltante en el pedido", "mal_contado": "Conteo en el pedido",
}

// Servicio anota faltantes y los lee.
type Servicio struct {
	pool *pgxpool.Pool
	q    *sqlc.Queries
	log  *slog.Logger
}

// Nuevo arma el servicio.
func Nuevo(pool *pgxpool.Pool, log *slog.Logger) *Servicio {
	return &Servicio{pool: pool, q: sqlc.New(pool), log: log}
}

func fallo(m string) error { return plataforma.NuevoProblema(http.StatusUnprocessableEntity, m) }

// Pedido es lo que manda el depósito: cuánto falta de un renglón y por qué.
type Pedido struct {
	OrderItemID string
	Cantidad    float64
	Motivo      string
	Nota        string
}

// Anotado es lo que contesta.
type Anotado struct {
	Ok     string `json:"ok"`
	ID     string `json:"id"`
	Numero string `json:"numero"`
	Estado string `json:"estado"`
	// Falta es lo que quedó faltando (en la unidad del renglón); Aparto, lo
	// que se tomó del estante en su lugar. Sin falta no nace faltante (ID
	// vacío) ni sale aviso.
	Falta  float64 `json:"-"`
	Aparto float64 `json:"-"`
}

// DocumentoDelMovimiento es el documento_tipo del movimiento de stock de un
// faltante: una pérdida (rotura, faltante, conteo), que el cierre asienta
// contra Diferencias de inventario con su texto. «pedido» es la reposición
// sin cargo a un cliente (stock.AjustarCon), que va a Costo de ventas.
const DocumentoDelMovimiento = "faltante"

// cuanto es «2 placas · MDF 18 mm», como lo dice el remito.
func cuanto(cantidad float64, unidad, descripcion string) string {
	return formato.Cantidad(cantidad) + " " + pdf.UnidadPara(unidad, cantidad, descripcion) + " · " + descripcion
}

// Pendiente es lo que falta entregar de un renglón: lo pedido, menos lo que
// se devolvió del acopio, menos lo que salió con remitos vivos (la misma
// cuenta de entregas.SaldoDeAcopio, que este paquete no puede importar).
const pendienteDelRenglon = `greatest(oi.cantidad - coalesce((SELECT sum(di.del_acopio) FROM devolucion_items di
	    JOIN devoluciones dv ON dv.id = di.devolucion_id WHERE di.order_item_id = oi.id), 0), 0)
	  - coalesce((SELECT sum(di.cantidad) FROM delivery_items di JOIN deliveries d ON d.id = di.delivery_id
	    WHERE di.order_item_id = oi.id AND d.estado <> 'anulada'), 0)`

// Anotar baja el físico y la reserva del renglón por lo que falta, en una
// transacción, y deja el pedido esperando mercadería. Un pedido «listo»
// vuelve a «preparando»: ya no está armado.
func (s *Servicio) Anotar(ctx context.Context, ses *auth.Sesion, pedido string, p Pedido) (*Anotado, error) {
	p.Nota = strings.TrimSpace(p.Nota)
	if _, ok := Motivos[p.Motivo]; !ok {
		return nil, plataforma.Invalido(map[string]string{"motivo": "Elegí por qué falta."})
	}
	cantidad := ventas.CantidadDeStock(p.Cantidad)
	if !(cantidad > 0) || math.IsInf(cantidad, 0) || cantidad >= 1e7 {
		return nil, plataforma.Invalido(map[string]string{"cantidad": "Poné cuánto falta."})
	}
	if plataforma.LargoJS(p.Nota) > 300 {
		return nil, plataforma.Invalido(map[string]string{"nota": "La nota va en 300 letras o menos."})
	}
	if !plataforma.UUIDValido(pedido) || !plataforma.UUIDValido(p.OrderItemID) {
		return nil, plataforma.NuevoProblema(http.StatusNotFound, "No se encontró el pedido.")
	}
	var out Anotado
	var descripcion, unidad, cliente string
	err := plataforma.EnTransaccion(ctx, s.pool, func(tx pgx.Tx) error {
		out = Anotado{} // reintento (40P01, 55P03): de cero
		var estado string
		var sucursalPedido *string
		err := tx.QueryRow(ctx, `SELECT o.numero, o.estado::text, o.branch_id::text, coalesce(c.nombre, o.contacto_nombre, '')
			FROM orders o LEFT JOIN customers c ON c.id = o.customer_id WHERE o.id = $1 FOR NO KEY UPDATE OF o`, pedido).
			Scan(&out.Numero, &estado, &sucursalPedido, &cliente)
		if errors.Is(err, pgx.ErrNoRows) {
			return plataforma.NuevoProblema(http.StatusNotFound, "No se encontró el pedido.")
		}
		if err != nil {
			return err
		}
		switch estado {
		case "cancelado":
			return fallo(out.Numero + " está cancelado.")
		case "en-camino", "entregado":
			// Lo que ya salió y no llegó es otra cosa: «Le faltó algo», que
			// repone sin cargo.
			return fallo(out.Numero + " ya salió: si al cliente le faltó algo, es «Le faltó algo».")
		}
		var variante *string
		var factor, pendiente float64
		err = tx.QueryRow(ctx, `SELECT oi.variant_id::text, oi.descripcion, oi.unidad, oi.stock_por_unidad::float8, (`+pendienteDelRenglon+`)::float8
			FROM order_items oi WHERE oi.id = $1 AND oi.order_id = $2`, p.OrderItemID, pedido).
			Scan(&variante, &descripcion, &unidad, &factor, &pendiente)
		if errors.Is(err, pgx.ErrNoRows) {
			return fallo("Ese renglón no es de " + out.Numero + ".")
		}
		if err != nil {
			return err
		}
		if variante == nil {
			return fallo(`"` + descripcion + `" no sale del depósito: no tiene stock que bajar.`)
		}
		if factor <= 0 {
			factor = 1
		}
		var abierto float64
		if err := tx.QueryRow(ctx, `SELECT coalesce(sum(cantidad - repuesto), 0)::float8 FROM pedido_faltantes
			WHERE order_item_id = $1 AND estado = 'abierto'`, p.OrderItemID).Scan(&abierto); err != nil {
			return err
		}
		porAnotar := ventas.CantidadDeStock(pendiente - abierto)
		if cantidad > porAnotar+0.0005 {
			if porAnotar <= 0.0005 {
				return fallo("De " + descripcion + " ya está anotado todo lo que falta entregar.")
			}
			return plataforma.Invalido(map[string]string{"cantidad": "De " + descripcion + " quedan " + formato.Cantidad(porAnotar) +
				" por entregar: no pueden faltar más."})
		}
		enStock := ventas.UnidadesDeStock(cantidad, factor)

		// La sucursal es la de la reserva del renglón (de ahí iba a salir);
		// sin reserva, de donde sale el pedido.
		var sucursal string
		err = tx.QueryRow(ctx, `SELECT branch_id::text FROM stock_reservations WHERE order_item_id = $1 AND estado = 'activa'
			ORDER BY created_at LIMIT 1`, p.OrderItemID).Scan(&sucursal)
		if errors.Is(err, pgx.ErrNoRows) {
			var ok bool
			if sucursal, ok, err = reservas.SucursalDeSalida(ctx, tx, pedido, sucursalPedido); err != nil {
				return err
			} else if !ok {
				return fallo("No hay ninguna sucursal activa.")
			}
		} else if err != nil {
			return err
		}
		enReserva, err := reservas.ReservasDelRenglon(ctx, tx, p.OrderItemID)
		if err != nil {
			return err
		}
		if err := reservas.BloquearEnOrden(ctx, tx, append(enReserva, reservas.Stock{Variante: *variante, Sucursal: sucursal})); err != nil {
			return err
		}
		bajoDeReserva, bajadas, err := reservas.ReducirReserva(ctx, tx, p.OrderItemID, enStock)
		if err != nil {
			return err
		}

		// El físico: lo que se rompió, no está o se contó de más deja de
		// estar, en la sucursal donde estaba apartado (cada Bajada de la
		// reserva, en la suya). Lo del renglón que no tenía reserva (lo que
		// «Sumar al pedido» agrega desde un corte, cortes/sumar.go) también
		// estaba en el estante de la sucursal de salida: baja de ahí. Nunca
		// por debajo de cero, y nada si se vendió sin stock.
		bajas := map[string]float64{}
		var ordenBajas []string
		sumar := func(suc string, q float64) {
			if _, ok := bajas[suc]; !ok {
				ordenBajas = append(ordenBajas, suc)
			}
			bajas[suc] = ventas.CantidadDeStock(bajas[suc] + q)
		}
		for _, b := range bajadas {
			sumar(b.Sucursal, b.Cantidad)
		}
		if resto := ventas.CantidadDeStock(enStock - bajoDeReserva); resto > 0.0005 {
			sumar(sucursal, resto)
		}
		var nombreSucursal string
		if err := tx.QueryRow(ctx, `SELECT name FROM branches WHERE id = $1`, sucursal).Scan(&nombreSucursal); err != nil {
			return err
		}
		baja := 0.0
		if p.Motivo != "sin_stock" {
			for _, suc := range ordenBajas {
				var previo float64
				if err := tx.QueryRow(ctx, `SELECT coalesce((SELECT qty FROM inventory WHERE variant_id = $1 AND branch_id = $2), 0)::float8`,
					*variante, suc).Scan(&previo); err != nil {
					return err
				}
				b := ventas.CantidadDeStock(math.Min(bajas[suc], math.Max(previo, 0)))
				if b <= 0 {
					continue
				}
				nuevo := ventas.CantidadDeStock(previo - b)
				if _, err := tx.Exec(ctx, `UPDATE inventory SET qty = $3::numeric, updated_at = now() WHERE variant_id = $1 AND branch_id = $2`,
					*variante, suc, jsmath.Texto(nuevo)); err != nil {
					return err
				}
				nota := notaDelMovimiento[p.Motivo] + " " + out.Numero + " (" + formato.Cantidad(previo) + " → " + formato.Cantidad(nuevo) + ")"
				if p.Nota != "" {
					nota += " · " + p.Nota
				}
				// documento_tipo «faltante» (no «pedido»): el cierre lo asienta
				// como pérdida, contra Diferencias de inventario, y no como la
				// reposición sin cargo a un cliente (reportes.asientosDeInventario).
				if _, err := tx.Exec(ctx, `INSERT INTO inventory_movements (variant_id, branch_id, type, qty, note, created_by_user_id, documento_tipo, documento_id, costo_unitario)
					VALUES ($1, $2, 'egreso', $3::numeric, $4, $5, '`+DocumentoDelMovimiento+`', $6, `+catalogo.CostoDeAjuste("$1")+`)`,
					*variante, suc, jsmath.Texto(-b), nota, ses.UserID, pedido); err != nil {
					return err
				}
				baja = ventas.CantidadDeStock(baja + b)
			}
		}

		// Lo que hay libre en el estante de esa sucursal (físico − reservado,
		// ya con la baja) se le aparta al renglón: con 8 libres y una rota,
		// el pedido no espera mercadería. Faltante, solo por lo que no hay.
		var libre float64
		if err := tx.QueryRow(ctx, `SELECT coalesce((SELECT qty - reservado FROM inventory WHERE variant_id = $1 AND branch_id = $2), 0)::float8`,
			*variante, sucursal).Scan(&libre); err != nil {
			return err
		}
		cubre := ventas.CantidadDeStock(math.Min(math.Max(libre, 0), enStock))
		if cubre > 0.0005 {
			if err := reservas.VolverAReservar(ctx, tx, []reservas.ReservaDeVuelta{{OrderID: pedido, OrderItemID: p.OrderItemID,
				VariantID: *variante, BranchID: sucursal, Cantidad: cubre}}); err != nil {
				return err
			}
		}
		falta := 0.0
		if cubre < enStock-0.0005 {
			falta = ventas.CantidadDeStock(float64(enStock-cubre) / factor)
			if falta <= 0 {
				falta = 0.001
			}
		}
		out.Falta, out.Aparto = falta, ventas.CantidadDeStock(cantidad-falta)
		if out.Aparto < 0 {
			out.Aparto = 0
		}
		out.Estado = estado
		if falta == 0 {
			// No falta nada: se dio de baja lo roto y quedó apartado otro.
			historia := "Se dio de baja " + cuanto(cantidad, unidad, descripcion) + " (" + motivoCorto[p.Motivo] + ", " + nombreSucursal +
				"): se apartó otro igual del estante"
			if p.Nota != "" {
				historia += " · " + p.Nota
			}
			_, err := tx.Exec(ctx, `INSERT INTO order_status_history (order_id, estado, nota, created_by_user_id) VALUES ($1, $2::estado_pedido, $3, $4)`,
				pedido, out.Estado, historia, ses.UserID)
			return err
		}
		var nota *string
		if p.Nota != "" {
			nota = &p.Nota
		}
		if err := tx.QueryRow(ctx, `INSERT INTO pedido_faltantes (order_id, order_item_id, variant_id, branch_id, descripcion, unidad, cantidad,
			bajo_del_fisico, motivo, nota, created_by_user_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7::numeric, $8::numeric, $9, $10, $11) RETURNING id::text`,
			pedido, p.OrderItemID, *variante, sucursal, descripcion, unidad, jsmath.Texto(falta), jsmath.Texto(baja), p.Motivo, nota, ses.UserID).
			Scan(&out.ID); err != nil {
			return err
		}
		if estado == "listo" {
			out.Estado = "preparando"
			if _, err := tx.Exec(ctx, `UPDATE orders SET estado = 'preparando', updated_at = now() WHERE id = $1`, pedido); err != nil {
				return err
			}
		}
		historia := "Espera mercadería: falta " + cuanto(falta, unidad, descripcion) + " (" + motivoCorto[p.Motivo] + ", " + nombreSucursal + ")"
		if out.Aparto > 0 {
			historia += " · se apartó " + formato.Cantidad(out.Aparto) + " del estante"
		}
		if p.Nota != "" {
			historia += " · " + p.Nota
		}
		if _, err := tx.Exec(ctx, `INSERT INTO order_status_history (order_id, estado, nota, created_by_user_id) VALUES ($1, $2::estado_pedido, $3, $4)`,
			pedido, out.Estado, historia, ses.UserID); err != nil {
			return err
		}
		_, err = cola.Encolar(ctx, sqlc.New(tx), TrabajoAnotado, map[string]string{"faltanteId": out.ID}, time.Time{})
		return err
	})
	if err != nil {
		return nil, err
	}
	que := cuanto(cantidad, unidad, descripcion)
	if out.Falta == 0 {
		bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "pedido", pedido,
			out.Numero+": se dio de baja "+que+" ("+motivoCorto[p.Motivo]+") y se apartó otro del estante", map[string]any{"motivo": p.Motivo})
		out.Ok = "Se dio de baja " + que + " y se apartó otro igual del estante: " + out.Numero + " no espera nada."
		return &out, nil
	}
	falta := cuanto(out.Falta, unidad, descripcion)
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "pedido", pedido,
		out.Numero+": falta "+falta+" ("+motivoCorto[p.Motivo]+")", map[string]any{"faltanteId": out.ID, "motivo": p.Motivo})
	out.Ok = out.Numero + " espera mercadería: falta " + falta + "."
	if out.Aparto > 0 {
		out.Ok += " Se apartó " + formato.Cantidad(out.Aparto) + " del estante."
	}
	out.Ok += " Se les avisó a quien lo vendió y a administración."
	return &out, nil
}

// --- lo que se lee ---

// Faltante es uno abierto, como lo muestra la ficha del pedido.
type Faltante struct {
	ID          string    `json:"id"`
	OrderItemID *string   `json:"orderItemId"`
	VariantID   string    `json:"variantId"`
	BranchID    string    `json:"branchId"`
	Sucursal    string    `json:"sucursal"`
	Descripcion string    `json:"descripcion"`
	Unidad      string    `json:"unidad"`
	Cantidad    float64   `json:"cantidad"`
	Anotado     float64   `json:"anotado"`
	Motivo      string    `json:"motivo"`
	MotivoTexto string    `json:"motivoTexto"`
	Nota        *string   `json:"nota"`
	Quien       *string   `json:"quien"`
	CreatedAt   time.Time `json:"createdAt"`
	// EnOtras es lo disponible de esa medida en las otras sucursales activas
	// (para traerlo con un traslado), en la unidad del renglón.
	EnOtras []EnOtraSucursal `json:"enOtras"`
	// StockPorUnidad: cuánto stock es cada unidad del renglón.
	StockPorUnidad float64 `json:"stockPorUnidad"`
}

// EnOtraSucursal es cuánto hay libre en otra sucursal.
type EnOtraSucursal struct {
	BranchID   string  `json:"branchId"`
	Sucursal   string  `json:"sucursal"`
	Disponible float64 `json:"disponible"`
	// EnStock es lo mismo en la unidad de stock: lo que pide el traslado.
	EnStock float64 `json:"enStock"`
}

// Consultor es lo mínimo para leer: el pool o una transacción.
type Consultor interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Abiertos son los faltantes abiertos del pedido, el más viejo primero, con
// lo que hay de cada medida en las otras sucursales.
func Abiertos(ctx context.Context, db Consultor, pedido string) ([]Faltante, error) {
	out := []Faltante{}
	if !plataforma.UUIDValido(pedido) {
		return out, nil
	}
	filas, err := db.Query(ctx, `
		SELECT f.id::text, f.order_item_id::text, f.variant_id::text, f.branch_id::text, b.name, f.descripcion, f.unidad,
		       (f.cantidad - f.repuesto)::float8, f.cantidad::float8, f.motivo, f.nota, u.name, f.created_at,
		       coalesce(oi.stock_por_unidad, 1)::float8
		FROM pedido_faltantes f
		JOIN branches b ON b.id = f.branch_id
		LEFT JOIN order_items oi ON oi.id = f.order_item_id
		LEFT JOIN "user" u ON u.id = f.created_by_user_id
		WHERE f.order_id = $1 AND f.estado = 'abierto'
		ORDER BY f.created_at, f.id`, pedido)
	if err != nil {
		return nil, err
	}
	for filas.Next() {
		var f Faltante
		if err := filas.Scan(&f.ID, &f.OrderItemID, &f.VariantID, &f.BranchID, &f.Sucursal, &f.Descripcion, &f.Unidad, &f.Cantidad, &f.Anotado,
			&f.Motivo, &f.Nota, &f.Quien, &f.CreatedAt, &f.StockPorUnidad); err != nil {
			filas.Close()
			return nil, err
		}
		if f.StockPorUnidad <= 0 {
			f.StockPorUnidad = 1
		}
		f.Cantidad = ventas.CantidadDeStock(f.Cantidad)
		f.MotivoTexto = Motivos[f.Motivo]
		f.EnOtras = []EnOtraSucursal{}
		out = append(out, f)
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		f := &out[i]
		rs, err := db.Query(ctx, `
			SELECT b.id::text, b.name, greatest(coalesce(i.qty, 0) - coalesce(i.reservado, 0), 0)::float8
			FROM branches b LEFT JOIN inventory i ON i.branch_id = b.id AND i.variant_id = $1
			WHERE b.active AND b.id <> $2 AND coalesce(i.qty, 0) - coalesce(i.reservado, 0) > 0.0005
			ORDER BY b.sort_order`, f.VariantID, f.BranchID)
		if err != nil {
			return nil, err
		}
		for rs.Next() {
			var o EnOtraSucursal
			if err := rs.Scan(&o.BranchID, &o.Sucursal, &o.EnStock); err != nil {
				rs.Close()
				return nil, err
			}
			o.Disponible = math.Floor(o.EnStock/f.StockPorUnidad*1000+1e-9) / 1000
			if o.Disponible > 0 {
				f.EnOtras = append(f.EnOtras, o)
			}
		}
		rs.Close()
		if err := rs.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// PorRenglon es cuánto falta (abierto) de cada renglón del pedido, en la
// unidad del renglón.
func PorRenglon(ctx context.Context, db Consultor, pedido string) (map[string]float64, error) {
	out := map[string]float64{}
	filas, err := db.Query(ctx, `SELECT order_item_id::text, sum(cantidad - repuesto)::float8 FROM pedido_faltantes
		WHERE order_id = $1 AND estado = 'abierto' AND order_item_id IS NOT NULL GROUP BY order_item_id`, pedido)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	for filas.Next() {
		var id string
		var n float64
		if err := filas.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = ventas.CantidadDeStock(n)
	}
	return out, filas.Err()
}

// EsperaMercaderia es el 422 del pedido que quiere quedar listo o salir
// entero con un faltante abierto; nil si no le falta nada.
func EsperaMercaderia(ctx context.Context, db Consultor, pedido string) error {
	fs, err := Abiertos(ctx, db, pedido)
	if err != nil || len(fs) == 0 {
		return err
	}
	return fallo("Espera mercadería: falta " + QueFalta(fs) + ". Queda listo cuando llegue, o cambiá o sacá ese renglón.")
}

// QueFalta es «2 placas · MDF 18 mm y 1 tirante · Pino», junto.
func QueFalta(fs []Faltante) string {
	partes := make([]string, len(fs))
	for i, f := range fs {
		partes[i] = cuanto(f.Cantidad, f.Unidad, f.Descripcion)
	}
	switch len(partes) {
	case 0:
		return ""
	case 1:
		return partes[0]
	}
	return strings.Join(partes[:len(partes)-1], ", ") + " y " + partes[len(partes)-1]
}

// Mensaje es el WhatsApp para el cliente, ya armado: lo manda a mano quien
// atiende (nada sale solo). Con un producto para ofrecer en su lugar, lo
// pregunta.
func Mensaje(cliente, numero string, fs []Faltante) string {
	nombre := strings.TrimSpace(cliente)
	if i := strings.IndexByte(nombre, ' '); i > 0 {
		nombre = nombre[:i]
	}
	saludo := "Hola"
	if nombre != "" {
		saludo += " " + nombre
	}
	return saludo + ", te escribimos de la Maderera Juan B. Justo. Preparando tu pedido " + numero + " nos encontramos con que falta " +
		QueFalta(fs) + ". Te avisamos apenas llegue. Si preferís, lo cambiamos por otra medida o producto: decinos y te pasamos el precio."
}

// --- lo que resuelve ---

// Repuesto es un pedido al que la entrada de mercadería le devolvió algo.
type Repuesto struct {
	OrderID string
	Numero  string
	// Completo: ya no le falta nada; vuelve a preparar.
	Completo bool
}

// Reponer le da lo que entró a los pedidos que esperan esas medidas en esas
// sucursales, el faltante más viejo primero, mientras haya disponible
// (físico − reservado). Corre en la transacción de quien sube el stock, que
// ya tiene (o toma acá) el candado de cada stock. `por` dice de dónde vino
// («la recepción 0001-…», «el traslado TRA-0012»): queda en el historial.
//
// Devuelve los pedidos que recibieron algo. Al que ya no le falta nada le
// deja el aviso al depósito en la cola (pedido.repuesto).
func Reponer(ctx context.Context, tx pgx.Tx, stocks []reservas.Stock, usuario *string, por string) ([]Repuesto, error) {
	return ReponerPrimero(ctx, tx, stocks, usuario, por, "")
}

// ReponerPrimero es Reponer, pero lo que entra va primero a los faltantes de
// `pedido` (el traslado que se pidió para él, «Traer de otra sucursal») y
// después, lo que sobre, a los demás, el más viejo primero.
func ReponerPrimero(ctx context.Context, tx pgx.Tx, stocks []reservas.Stock, usuario *string, por, pedido string) ([]Repuesto, error) {
	if len(stocks) == 0 {
		return nil, nil
	}
	// Solo los que tienen algo esperando: la mayoría de las entradas no.
	vars := make([]string, 0, len(stocks))
	sucs := make([]string, 0, len(stocks))
	for _, s := range stocks {
		vars = append(vars, s.Variante)
		sucs = append(sucs, s.Sucursal)
	}
	var esperan []reservas.Stock
	filas, err := tx.Query(ctx, `SELECT DISTINCT f.variant_id::text, f.branch_id::text FROM pedido_faltantes f
		JOIN unnest($1::uuid[], $2::uuid[]) AS s(v, b) ON s.v = f.variant_id AND s.b = f.branch_id
		WHERE f.estado = 'abierto'`, vars, sucs)
	if err != nil {
		return nil, err
	}
	for filas.Next() {
		var s reservas.Stock
		if err := filas.Scan(&s.Variante, &s.Sucursal); err != nil {
			filas.Close()
			return nil, err
		}
		esperan = append(esperan, s)
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return nil, err
	}
	if len(esperan) == 0 {
		return nil, nil
	}
	sort.Slice(esperan, func(i, j int) bool {
		if esperan[i].Variante != esperan[j].Variante {
			return esperan[i].Variante < esperan[j].Variante
		}
		return esperan[i].Sucursal < esperan[j].Sucursal
	})
	if err := reservas.BloquearEnOrden(ctx, tx, esperan); err != nil {
		return nil, err
	}
	tocados := map[string]*Repuesto{}
	var orden []string
	for _, s := range esperan {
		type abierto struct {
			id, pedido, numero, descripcion, unidad string
			item                                    *string
			falta, factor                           float64
		}
		rs, err := tx.Query(ctx, `
			SELECT f.id::text, f.order_id::text, o.numero, f.order_item_id::text, f.descripcion, f.unidad,
			       (f.cantidad - f.repuesto)::float8, coalesce(oi.stock_por_unidad, 1)::float8
			FROM pedido_faltantes f JOIN orders o ON o.id = f.order_id
			LEFT JOIN order_items oi ON oi.id = f.order_item_id
			WHERE f.variant_id = $1 AND f.branch_id = $2 AND f.estado = 'abierto'
			ORDER BY f.order_id::text = $3 DESC, f.created_at, f.id
			FOR UPDATE OF f`, s.Variante, s.Sucursal, pedido)
		if err != nil {
			return nil, err
		}
		var abiertos []abierto
		for rs.Next() {
			var a abierto
			if err := rs.Scan(&a.id, &a.pedido, &a.numero, &a.item, &a.descripcion, &a.unidad, &a.falta, &a.factor); err != nil {
				rs.Close()
				return nil, err
			}
			if a.factor <= 0 {
				a.factor = 1
			}
			abiertos = append(abiertos, a)
		}
		rs.Close()
		if err := rs.Err(); err != nil {
			return nil, err
		}
		for _, a := range abiertos {
			if a.item == nil {
				continue
			}
			var libre float64
			if err := tx.QueryRow(ctx, `SELECT coalesce((SELECT qty - reservado FROM inventory WHERE variant_id = $1 AND branch_id = $2), 0)::float8`,
				s.Variante, s.Sucursal).Scan(&libre); err != nil {
				return nil, err
			}
			libre = ventas.CantidadDeStock(libre)
			if libre <= 0.0005 {
				break
			}
			faltaEnStock := ventas.UnidadesDeStock(a.falta, a.factor)
			// De defensa: nunca más de lo que el renglón tiene sin apartar
			// (lo pendiente menos lo ya reservado). Si un remito se llevó lo
			// que faltaba (la carrera del 27/12), el faltante sobra y una
			// reserva de más quedaba activa para siempre.
			var pendiente, reservado float64
			if err := tx.QueryRow(ctx, `SELECT (`+pendienteDelRenglon+`)::float8,
				coalesce((SELECT sum(r.cantidad) FROM stock_reservations r WHERE r.order_item_id = oi.id AND r.estado = 'activa'), 0)::float8
				FROM order_items oi WHERE oi.id = $1`, *a.item).Scan(&pendiente, &reservado); err != nil {
				return nil, err
			}
			tope := math.Max(0, ventas.CantidadDeStock(ventas.UnidadesDeStock(pendiente, a.factor)-reservado))
			necesita := math.Min(faltaEnStock, tope)
			darEnStock := ventas.CantidadDeStock(math.Min(libre, necesita))
			// En la unidad del renglón; si se completa, exacto (sin restos
			// de redondeo que lo dejen abierto por 0,001).
			dar := ventas.CantidadDeStock(darEnStock / a.factor)
			completo := darEnStock >= necesita-0.0005
			if completo {
				dar = a.falta
			}
			if !(dar > 0) {
				continue
			}
			if darEnStock > 0 {
				if err := reservas.VolverAReservar(ctx, tx, []reservas.ReservaDeVuelta{{OrderID: a.pedido, OrderItemID: *a.item,
					VariantID: s.Variante, BranchID: s.Sucursal, Cantidad: darEnStock}}); err != nil {
					return nil, err
				}
			}
			resolucion := "Llegó con " + por
			if necesita < faltaEnStock-0.0005 {
				resolucion = "Ya estaba apartado (" + por + ")"
			}
			if completo {
				_, err = tx.Exec(ctx, `UPDATE pedido_faltantes SET repuesto = cantidad, estado = 'repuesto', resuelto_at = now(), resolucion = $2
					WHERE id = $1`, a.id, resolucion)
			} else {
				_, err = tx.Exec(ctx, `UPDATE pedido_faltantes SET repuesto = least(repuesto + $2::numeric, cantidad) WHERE id = $1`,
					a.id, jsmath.Texto(dar))
			}
			if err != nil {
				return nil, err
			}
			nota := "Llegó " + cuanto(dar, a.unidad, a.descripcion) + " con " + por
			if darEnStock <= 0 {
				nota = "Ya no falta " + cuanto(dar, a.unidad, a.descripcion) + ": estaba apartado"
			}
			if !completo {
				nota += " · faltan " + formato.Cantidad(ventas.CantidadDeStock(a.falta-dar))
			}
			if _, err := tx.Exec(ctx, `INSERT INTO order_status_history (order_id, estado, nota, created_by_user_id)
				SELECT id, estado, $2, $3 FROM orders WHERE id = $1`, a.pedido, nota, usuario); err != nil {
				return nil, err
			}
			if _, ok := tocados[a.pedido]; !ok {
				tocados[a.pedido] = &Repuesto{OrderID: a.pedido, Numero: a.numero}
				orden = append(orden, a.pedido)
			}
		}
	}
	out := make([]Repuesto, 0, len(orden))
	for _, id := range orden {
		r := tocados[id]
		var quedan bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pedido_faltantes WHERE order_id = $1 AND estado = 'abierto')`, id).Scan(&quedan); err != nil {
			return nil, err
		}
		r.Completo = !quedan
		if r.Completo {
			if _, err := tx.Exec(ctx, `INSERT INTO order_status_history (order_id, estado, nota, created_by_user_id)
				SELECT id, estado, 'Ya no le falta nada: vuelve a preparar', $2 FROM orders WHERE id = $1`, id, usuario); err != nil {
				return nil, err
			}
			if _, err := cola.Encolar(ctx, sqlc.New(tx), TrabajoRepuesto, map[string]string{"orderId": id}, time.Time{}); err != nil {
				return nil, err
			}
		}
		out = append(out, *r)
	}
	return out, nil
}

// Stocks son los stocks (variante, sucursal) de los faltantes abiertos de un
// renglón: quien los va a consumir los suma a sus candados.
func Stocks(ctx context.Context, db Consultor, orderItemID string) ([]reservas.Stock, error) {
	return stocksDe(ctx, db, `order_item_id = $1`, orderItemID)
}

// StocksDelPedido son los stocks de todos los faltantes abiertos del pedido:
// quien los cierra (CerrarDelPedido) toma antes esos candados, en el orden de
// siempre (pedido → stock → filas de pedido_faltantes). Cerrarlos primero y
// pedir el stock después se trababa con Reponer, que tiene el stock y quiere
// esas filas (40P01).
func StocksDelPedido(ctx context.Context, db Consultor, pedido string) ([]reservas.Stock, error) {
	return stocksDe(ctx, db, `order_id = $1`, pedido)
}

func stocksDe(ctx context.Context, db Consultor, donde, id string) ([]reservas.Stock, error) {
	filas, err := db.Query(ctx, `SELECT DISTINCT variant_id::text, branch_id::text FROM pedido_faltantes
		WHERE `+donde+` AND estado = 'abierto'`, id)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	var out []reservas.Stock
	for filas.Next() {
		var s reservas.Stock
		if err := filas.Scan(&s.Variante, &s.Sucursal); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, filas.Err()
}

// Como se cierra a mano un faltante.
const (
	Cambiado = "cambiado"
	Sacado   = "sacado"
)

// Consumir da por resuelto hasta `cantidad` (en la unidad del renglón) de lo
// que falta de un renglón, porque se lo cambió por otra cosa o se lo sacó
// (una corrección que baja la cantidad, una devolución del acopio). Lo que
// falta no tiene reserva: quien llama baja la reserva solo por el resto.
// Devuelve cuánto consumió.
func Consumir(ctx context.Context, tx pgx.Tx, orderItemID string, cantidad float64, como, resolucion string) (float64, error) {
	if !(cantidad > 0) {
		return 0, nil
	}
	if como != Cambiado && como != Sacado {
		como = Sacado
	}
	stocks, err := Stocks(ctx, tx, orderItemID)
	if err != nil || len(stocks) == 0 {
		return 0, err
	}
	if err := reservas.BloquearEnOrden(ctx, tx, stocks); err != nil {
		return 0, err
	}
	filas, err := tx.Query(ctx, `SELECT id::text, (cantidad - repuesto)::float8 FROM pedido_faltantes
		WHERE order_item_id = $1 AND estado = 'abierto' ORDER BY created_at DESC, id FOR UPDATE`, orderItemID)
	if err != nil {
		return 0, err
	}
	type abierto struct {
		id    string
		falta float64
	}
	var abiertos []abierto
	for filas.Next() {
		var a abierto
		if err := filas.Scan(&a.id, &a.falta); err != nil {
			filas.Close()
			return 0, err
		}
		abiertos = append(abiertos, a)
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return 0, err
	}
	consumido := 0.0
	for _, a := range abiertos {
		queda := ventas.CantidadDeStock(cantidad - consumido)
		if queda <= 0.0005 {
			break
		}
		toma := math.Min(queda, a.falta)
		if toma >= a.falta-0.0005 {
			toma = a.falta
			_, err = tx.Exec(ctx, `UPDATE pedido_faltantes SET repuesto = cantidad, estado = $2, resuelto_at = now(), resolucion = $3 WHERE id = $1`,
				a.id, como, resolucion)
		} else {
			_, err = tx.Exec(ctx, `UPDATE pedido_faltantes SET repuesto = least(repuesto + $2::numeric, cantidad) WHERE id = $1`, a.id, jsmath.Texto(toma))
		}
		if err != nil {
			return 0, err
		}
		consumido = ventas.CantidadDeStock(consumido + toma)
	}
	return consumido, nil
}

// CerrarDelPedido da por anulados los faltantes abiertos de un pedido que se
// cancela: ya no espera nada. Quien llama ya tomó los candados de
// StocksDelPedido (y la fila del pedido).
func CerrarDelPedido(ctx context.Context, tx pgx.Tx, pedido, resolucion string) error {
	_, err := tx.Exec(ctx, `UPDATE pedido_faltantes SET estado = 'anulado', resuelto_at = now(), resolucion = $2
		WHERE order_id = $1 AND estado = 'abierto'`, pedido, resolucion)
	return err
}

// Demanda es lo que esperan los pedidos de una medida: cuántos pedidos y
// cuánto, en la unidad de stock.
type Demanda struct {
	Pedidos  int     `json:"pedidos"`
	Cantidad float64 `json:"cantidad"`
}

// DemandaPorMedida es lo que esperan los pedidos de cada medida, en todas
// las sucursales: la reposición lo suma a lo que hay que comprar.
func DemandaPorMedida(ctx context.Context, db Consultor) (map[string]Demanda, error) {
	out := map[string]Demanda{}
	filas, err := db.Query(ctx, `SELECT f.variant_id::text, count(DISTINCT f.order_id)::int,
		  sum((f.cantidad - f.repuesto) * coalesce(oi.stock_por_unidad, 1))::float8
		FROM pedido_faltantes f LEFT JOIN order_items oi ON oi.id = f.order_item_id
		WHERE f.estado = 'abierto' GROUP BY f.variant_id`)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	for filas.Next() {
		var v string
		var d Demanda
		if err := filas.Scan(&v, &d.Pedidos, &d.Cantidad); err != nil {
			return nil, err
		}
		d.Cantidad = ventas.CantidadDeStock(d.Cantidad)
		out[v] = d
	}
	return out, filas.Err()
}

// CondicionEspera es, sobre la fila `o` de orders, si el pedido espera
// mercadería.
const CondicionEspera = `EXISTS (SELECT 1 FROM pedido_faltantes pf WHERE pf.order_id = o.id AND pf.estado = 'abierto')`
