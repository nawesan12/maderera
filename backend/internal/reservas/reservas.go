// Package reservas es el puente entre vender y el depósito
// (lib/inventario/reservas.ts), más lo que una venta lee del producto dentro
// de su transacción: el factor de stock de cada línea (lib/ventas/factores.ts)
// y el costo que se congela (lib/compras/congelar.ts).
//
// | Momento                 | Físico (qty) | Reservado |
// |-------------------------|--------------|-----------|
// | Se confirma el pedido   | no cambia    | sube      |
// | Sale la mercadería      | baja         | baja      |
// | Se cancela el pedido    | no cambia    | baja      |
//
// Disponible = qty − reservado. Todo cambio toma el candado del stock de la
// variante en la sucursal (hashtext(variante || sucursal), el de
// lib/inventario/locks.ts) y corre en la transacción de quien llama.
//
// **Los candados se toman todos juntos y en orden** (variante, después
// sucursal) antes de tocar nada, con BloquearEnOrden: es el mismo orden de
// la venta del mostrador y del checkout. Tomarlos de a uno en el orden de
// los renglones trababa una cancelación o un remito contra una venta con las
// mismas variantes al revés (40P01). Los candados son reentrantes dentro de
// la transacción: volver a pedir uno que ya se tiene no espera.
//
// Lo usan el mostrador, los pedidos y las entregas (tanda 5), y lo va a usar
// el checkout (tanda 6).
package reservas

import (
	"context"
	"errors"
	"math"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"mjbj/internal/jsmath"
	"mjbj/internal/ventas"
)

// Tx es lo que necesitan: una transacción de pgx.
type Tx = pgx.Tx

// Bloquear toma el candado del stock de una variante en una sucursal.
func Bloquear(ctx context.Context, tx Tx, variante, sucursal string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1::text || $2::text))`, variante, sucursal)
	return err
}

// Stock es una variante en una sucursal: lo que nombra un candado.
type Stock struct{ Variante, Sucursal string }

// BloquearEnOrden toma los candados de todos esos stocks, sin repetir y
// ordenados por variante y sucursal.
func BloquearEnOrden(ctx context.Context, tx Tx, stocks []Stock) error {
	vistos := map[Stock]bool{}
	var orden []Stock
	for _, s := range stocks {
		if !vistos[s] {
			vistos[s] = true
			orden = append(orden, s)
		}
	}
	sort.Slice(orden, func(i, j int) bool {
		if orden[i].Variante != orden[j].Variante {
			return orden[i].Variante < orden[j].Variante
		}
		return orden[i].Sucursal < orden[j].Sucursal
	})
	for _, s := range orden {
		if err := Bloquear(ctx, tx, s.Variante, s.Sucursal); err != nil {
			return err
		}
	}
	return nil
}

func num(v float64) string { return jsmath.Texto(v) }

// SucursalDeSalida es de dónde sale la mercadería de un pedido: la de sus
// reservas activas (ahí se apartó), si no la del pedido, y si tampoco, la
// primera activa (la misma regla con que ReservarPedido reserva un envío sin
// sucursal). Antes el remito de un pedido sin sucursal no sacaba nada
// mientras la reserva quedaba activa en la primera sucursal.
func SucursalDeSalida(ctx context.Context, tx Tx, pedido string, sucursal *string) (string, bool, error) {
	var suc string
	err := tx.QueryRow(ctx, `
		SELECT branch_id FROM stock_reservations WHERE order_id = $1 AND estado = 'activa'
		ORDER BY created_at LIMIT 1`, pedido).Scan(&suc)
	if err == nil {
		return suc, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", false, err
	}
	return sucursalDelPedido(ctx, tx, sucursal)
}

// sucursalDelPedido: la del pedido, o la primera activa (un envío no tiene).
func sucursalDelPedido(ctx context.Context, tx Tx, sucursal *string) (string, bool, error) {
	if sucursal != nil {
		return *sucursal, true, nil
	}
	var id string
	err := tx.QueryRow(ctx, `SELECT id FROM branches WHERE active = true ORDER BY sort_order LIMIT 1`).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	return id, err == nil, err
}

// moverReservado suma delta al reservado (nunca por debajo de cero).
func moverReservado(ctx context.Context, tx Tx, variante, sucursal string, delta float64) error {
	if err := Bloquear(ctx, tx, variante, sucursal); err != nil {
		return err
	}
	// Con el doceavo, como el físico: tres tercios apartados son una placa.
	var actual jsmath.Num
	err := tx.QueryRow(ctx, `SELECT reservado FROM inventory WHERE variant_id = $1 AND branch_id = $2`, variante, sucursal).Scan(&actual)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		UPDATE inventory SET reservado = greatest($3::numeric, 0), updated_at = now()
		WHERE variant_id = $1 AND branch_id = $2`, variante, sucursal, num(ventas.StockTrasMover(actual.F(), ventas.CantidadDeStock(delta))))
	return err
}

// MoverFisico suma delta al físico de una medida en una sucursal (crea la
// fila si no está) y devuelve lo que se movió de verdad, que es lo que va al
// movimiento: con una fracción de placa el stock se asienta en el doceavo
// (ventas.StockTrasMover) y un tercio puede mover 0,334. Quien llama ya tomó
// el candado del stock.
func MoverFisico(ctx context.Context, tx Tx, variante, sucursal string, delta float64) (float64, error) {
	var actual jsmath.Num
	err := tx.QueryRow(ctx, `SELECT qty FROM inventory WHERE variant_id = $1 AND branch_id = $2`, variante, sucursal).Scan(&actual)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return 0, err
	}
	movido := ventas.CantidadDeStock(ventas.StockTrasMover(actual.F(), delta) - actual.F())
	_, err = tx.Exec(ctx, `
		INSERT INTO inventory (variant_id, branch_id, qty) VALUES ($1, $2, $3::numeric)
		ON CONFLICT (variant_id, branch_id) DO UPDATE SET qty = inventory.qty + excluded.qty, updated_at = now()`,
		variante, sucursal, num(movido))
	return movido, err
}

// ReservarPedido reserva la mercadería de un pedido. Idempotente: si ya
// tiene reservas activas, no hace nada.
func ReservarPedido(ctx context.Context, tx Tx, pedido string) error {
	var hay bool
	if err := tx.QueryRow(ctx, `SELECT exists(SELECT 1 FROM stock_reservations WHERE order_id = $1 AND estado = 'activa')`, pedido).Scan(&hay); err != nil {
		return err
	}
	if hay {
		return nil
	}
	var suc *string
	err := tx.QueryRow(ctx, `SELECT branch_id FROM orders WHERE id = $1`, pedido).Scan(&suc)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	sucursal, ok, err := sucursalDelPedido(ctx, tx, suc)
	if err != nil || !ok {
		return err
	}
	filas, err := tx.Query(ctx, `SELECT id, variant_id, cantidad, stock_por_unidad FROM order_items WHERE order_id = $1`, pedido)
	if err != nil {
		return err
	}
	type linea struct {
		id       string
		variante *string
		cantidad jsmath.Num
		factor   jsmath.Num
	}
	var lineas []linea
	for filas.Next() {
		var l linea
		if err := filas.Scan(&l.id, &l.variante, &l.cantidad, &l.factor); err != nil {
			filas.Close()
			return err
		}
		lineas = append(lineas, l)
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return err
	}
	var stocks []Stock
	for _, l := range lineas {
		if l.variante != nil {
			stocks = append(stocks, Stock{*l.variante, sucursal})
		}
	}
	if err := BloquearEnOrden(ctx, tx, stocks); err != nil {
		return err
	}
	for _, l := range lineas {
		if l.variante == nil {
			continue
		}
		cantidad := ventas.UnidadesDeStock(l.cantidad.F(), l.factor.F())
		if !(cantidad > 0) {
			continue
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO stock_reservations (order_id, order_item_id, variant_id, branch_id, cantidad)
			VALUES ($1, $2, $3, $4, $5::numeric)`, pedido, l.id, *l.variante, sucursal, num(cantidad)); err != nil {
			return err
		}
		if err := moverReservado(ctx, tx, *l.variante, sucursal, cantidad); err != nil {
			return err
		}
	}
	return nil
}

// LiberarReservas libera lo reservado de un pedido, sin tocar el físico.
func LiberarReservas(ctx context.Context, tx Tx, pedido string) error {
	filas, err := tx.Query(ctx, `
		SELECT id, variant_id, branch_id, cantidad FROM stock_reservations
		WHERE order_id = $1 AND estado = 'activa'
		ORDER BY variant_id, branch_id`, pedido)
	if err != nil {
		return err
	}
	type reserva struct {
		id, variante, sucursal string
		cantidad               jsmath.Num
	}
	var activas []reserva
	for filas.Next() {
		var r reserva
		if err := filas.Scan(&r.id, &r.variante, &r.sucursal, &r.cantidad); err != nil {
			filas.Close()
			return err
		}
		activas = append(activas, r)
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return err
	}
	stocks := make([]Stock, len(activas))
	for i, r := range activas {
		stocks[i] = Stock{r.variante, r.sucursal}
	}
	if err := BloquearEnOrden(ctx, tx, stocks); err != nil {
		return err
	}
	ids := make([]string, 0, len(activas))
	for _, r := range activas {
		if err := moverReservado(ctx, tx, r.variante, r.sucursal, -r.cantidad.F()); err != nil {
			return err
		}
		ids = append(ids, r.id)
	}
	if len(ids) > 0 {
		_, err := tx.Exec(ctx, `UPDATE stock_reservations SET estado = 'liberada', resuelto_at = now() WHERE id = ANY($1::uuid[])`, ids)
		return err
	}
	return nil
}

// ReducirReserva baja hasta `cantidad` (en unidades de stock) lo apartado
// para un renglón del pedido, sin tocar el físico: la devolución de algo que
// sigue en acopio no vuelve al galpón porque nunca salió. Devuelve cuánto
// bajó; lo que falte salió de verdad y vuelve al físico. El que llama ya
// tomó los candados de esos stocks (BloquearEnOrden).
//
// Devuelve también cuánto bajó de cada sucursal: lo que no vuelve al stock
// (la placa que se rompió en el galpón) se da de baja del físico de la
// sucursal donde estaba apartada.
func ReducirReserva(ctx context.Context, tx Tx, orderItemID string, cantidad float64) (float64, []Bajada, error) {
	filas, err := tx.Query(ctx, `SELECT id, variant_id, branch_id, cantidad FROM stock_reservations
		WHERE order_item_id = $1 AND estado = 'activa' ORDER BY created_at FOR UPDATE`, orderItemID)
	if err != nil {
		return 0, nil, err
	}
	type reserva struct {
		id, variante, sucursal string
		cantidad               jsmath.Num
	}
	var activas []reserva
	for filas.Next() {
		var r reserva
		if err := filas.Scan(&r.id, &r.variante, &r.sucursal, &r.cantidad); err != nil {
			filas.Close()
			return 0, nil, err
		}
		activas = append(activas, r)
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return 0, nil, err
	}
	bajo := 0.0
	var bajadas []Bajada
	for _, r := range activas {
		falta := ventas.CantidadDeStock(cantidad - bajo)
		if falta <= 0 {
			break
		}
		quita := math.Min(falta, r.cantidad.F())
		if r.cantidad.F()-quita < 0.0005 {
			_, err = tx.Exec(ctx, `UPDATE stock_reservations SET estado = 'liberada', resuelto_at = now() WHERE id = $1`, r.id)
		} else {
			_, err = tx.Exec(ctx, `UPDATE stock_reservations SET cantidad = cantidad - $2::numeric WHERE id = $1`, r.id, num(quita))
		}
		if err != nil {
			return 0, nil, err
		}
		if err := moverReservado(ctx, tx, r.variante, r.sucursal, -quita); err != nil {
			return 0, nil, err
		}
		bajo = ventas.CantidadDeStock(bajo + quita)
		bajadas = append(bajadas, Bajada{Stock: Stock{Variante: r.variante, Sucursal: r.sucursal}, Cantidad: quita})
	}
	return bajo, bajadas, nil
}

// ReducirUnaReserva baja `quita` de una reserva activa (la libera si no
// queda nada) y del reservado de su stock. Quien llama ya tiene la fila de
// la reserva y el candado del stock.
func ReducirUnaReserva(ctx context.Context, tx Tx, id, variante, sucursal string, cantidad, quita float64) error {
	var err error
	if cantidad-quita < 0.0005 {
		_, err = tx.Exec(ctx, `UPDATE stock_reservations SET estado = 'liberada', resuelto_at = now() WHERE id = $1`, id)
	} else {
		_, err = tx.Exec(ctx, `UPDATE stock_reservations SET cantidad = cantidad - $2::numeric WHERE id = $1`, id, num(quita))
	}
	if err != nil {
		return err
	}
	return moverReservado(ctx, tx, variante, sucursal, -quita)
}

// Bajada es cuánto bajó la reserva de un stock.
type Bajada struct {
	Stock
	Cantidad float64
}

// ReservasDelRenglon son los stocks (variante y sucursal) de las reservas
// activas de un renglón: los candados que toma ReducirReserva.
func ReservasDelRenglon(ctx context.Context, tx Tx, orderItemID string) ([]Stock, error) {
	filas, err := tx.Query(ctx, `SELECT variant_id, branch_id FROM stock_reservations WHERE order_item_id = $1 AND estado = 'activa'`, orderItemID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	var out []Stock
	for filas.Next() {
		var s Stock
		if err := filas.Scan(&s.Variante, &s.Sucursal); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, filas.Err()
}

// SalidaDeMercaderia es un renglón que sale con un remito. Completa dice
// que con este retiro el renglón queda entregado entero.
type SalidaDeMercaderia struct {
	OrderItemID string
	Cantidad    float64
	Completa    bool
}

// Salida es lo que sale con un remito. BranchID es de dónde sale lo que no
// tiene reserva (ver SucursalDeSalida); lo reservado sale de la sucursal
// donde se reservó.
type Salida struct {
	OrderID      string
	BranchID     string
	NumeroRemito string
	Lineas       []SalidaDeMercaderia
	UsuarioID    *string
}

// SalidaPorEntrega saca mercadería del depósito: baja el físico (puede quedar
// negativo), deja el movimiento «venta» y consume la reserva del renglón.
//
// **Arreglado**: la salida era de la sucursal del pedido aunque la reserva
// estuviera en otra (un envío sin sucursal reserva en la primera activa, y
// su remito no sacaba nada), y los candados se tomaban en el orden del
// formulario. Y en el retiro que completa el renglón se consume toda la
// reserva que quede: en m² la suma de las salidas redondeadas a tres
// decimales puede no llegar a lo reservado, y ese resto quedaba activo.
func SalidaPorEntrega(ctx context.Context, tx Tx, s Salida) error {
	type renglon struct {
		item, variante, sucursal string
		cantidad                 float64
		completa                 bool
	}
	var rs []renglon
	var stocks []Stock
	for _, l := range s.Lineas {
		var variante *string
		var factor jsmath.Num
		err := tx.QueryRow(ctx, `SELECT variant_id, stock_por_unidad FROM order_items WHERE id = $1`, l.OrderItemID).Scan(&variante, &factor)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		if variante == nil {
			continue
		}
		cantidad := ventas.UnidadesDeStock(l.Cantidad, factor.F())
		if !(cantidad > 0) {
			continue
		}
		r := renglon{item: l.OrderItemID, variante: *variante, sucursal: s.BranchID, cantidad: cantidad, completa: l.Completa}
		var rsuc string
		err = tx.QueryRow(ctx, `
			SELECT branch_id FROM stock_reservations
			WHERE order_item_id = $1 AND estado = 'activa' ORDER BY created_at LIMIT 1`, l.OrderItemID).Scan(&rsuc)
		if err == nil {
			r.sucursal = rsuc
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if r.sucursal == "" {
			continue
		}
		rs = append(rs, r)
		stocks = append(stocks, Stock{r.variante, r.sucursal})
	}
	if err := BloquearEnOrden(ctx, tx, stocks); err != nil {
		return err
	}
	for _, r := range rs {
		movido, err := MoverFisico(ctx, tx, r.variante, r.sucursal, -r.cantidad)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO inventory_movements (variant_id, branch_id, type, qty, note, created_by_user_id)
			VALUES ($1, $2, 'venta', $3::numeric, $4, $5)`, r.variante, r.sucursal, num(movido), "Remito "+s.NumeroRemito, s.UsuarioID); err != nil {
			return err
		}
		// La reserva se lee de nuevo acá, ya con el candado: dos líneas del
		// mismo renglón consumen una después de la otra.
		var rid, rsuc string
		var rcant jsmath.Num
		err = tx.QueryRow(ctx, `
			SELECT id, branch_id, cantidad FROM stock_reservations
			WHERE order_item_id = $1 AND estado = 'activa' ORDER BY created_at LIMIT 1`, r.item).Scan(&rid, &rsuc, &rcant)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		consumido := r.cantidad
		if rcant.F() < consumido || r.completa {
			consumido = rcant.F()
		}
		if err := moverReservado(ctx, tx, r.variante, rsuc, -consumido); err != nil {
			return err
		}
		if consumido >= rcant.F() {
			_, err = tx.Exec(ctx, `UPDATE stock_reservations SET estado = 'consumida', resuelto_at = now() WHERE id = $1`, rid)
		} else {
			_, err = tx.Exec(ctx, `UPDATE stock_reservations SET cantidad = $2::numeric WHERE id = $1`, rid, num(ventas.CantidadDeStock(rcant.F()-consumido)))
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// LineaDevuelta es lo que vuelve al galpón, y a qué sucursal.
type LineaDevuelta struct {
	VariantID string
	BranchID  string
	Cantidad  float64
}

// DevolverAlStock sube el físico con un movimiento «devolucion» (la
// anulación de un remito). No vuelve a reservar: eso es VolverAReservar.
func DevolverAlStock(ctx context.Context, tx Tx, numeroRemito string, usuario *string, lineas []LineaDevuelta) error {
	stocks := make([]Stock, len(lineas))
	for i, l := range lineas {
		stocks[i] = Stock{l.VariantID, l.BranchID}
	}
	if err := BloquearEnOrden(ctx, tx, stocks); err != nil {
		return err
	}
	for _, l := range lineas {
		if !(l.Cantidad > 0) {
			continue
		}
		movido, err := MoverFisico(ctx, tx, l.VariantID, l.BranchID, l.Cantidad)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO inventory_movements (variant_id, branch_id, type, qty, note, created_by_user_id)
			VALUES ($1, $2, 'devolucion', $3::numeric, $4, $5)`, l.VariantID, l.BranchID, num(movido), "Anulación del remito "+numeroRemito, usuario); err != nil {
			return err
		}
	}
	return nil
}

// ReservaDeVuelta es lo que vuelve a apartarse para un renglón.
type ReservaDeVuelta struct {
	OrderID, OrderItemID, VariantID, BranchID string
	Cantidad                                  float64
}

// VolverAReservar aparta otra vez lo que volvió al galpón con la anulación
// del remito de un pedido vivo: la mercadería sigue siendo del cliente y
// sigue en acopio. Se suma a la reserva activa del renglón en esa sucursal
// si hay una; si no, nace otra.
func VolverAReservar(ctx context.Context, tx Tx, rs []ReservaDeVuelta) error {
	stocks := make([]Stock, len(rs))
	for i, r := range rs {
		stocks[i] = Stock{r.VariantID, r.BranchID}
	}
	if err := BloquearEnOrden(ctx, tx, stocks); err != nil {
		return err
	}
	for _, r := range rs {
		cantidad := ventas.CantidadDeStock(r.Cantidad)
		if !(cantidad > 0) {
			continue
		}
		tag, err := tx.Exec(ctx, `
			UPDATE stock_reservations SET cantidad = cantidad + $3::numeric
			WHERE id = (SELECT id FROM stock_reservations
			            WHERE order_item_id = $1 AND branch_id = $2 AND estado = 'activa' ORDER BY created_at LIMIT 1)`,
			r.OrderItemID, r.BranchID, num(cantidad))
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			if _, err := tx.Exec(ctx, `
				INSERT INTO stock_reservations (order_id, order_item_id, variant_id, branch_id, cantidad)
				VALUES ($1, $2, $3, $4, $5::numeric)`, r.OrderID, r.OrderItemID, r.VariantID, r.BranchID, num(cantidad)); err != nil {
				return err
			}
		}
		if err := moverReservado(ctx, tx, r.VariantID, r.BranchID, cantidad); err != nil {
			return err
		}
	}
	return nil
}

// RecalcularReservado rehace inventory.reservado desde las reservas activas.
// Devuelve cuántas filas estaban distintas.
func RecalcularReservado(ctx context.Context, db interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}) (int64, error) {
	tag, err := db.Exec(ctx, `
		with reales as (
		  select variant_id, branch_id, sum(cantidad) as total
		  from stock_reservations where estado = 'activa'
		  group by variant_id, branch_id
		)
		update inventory i set reservado = coalesce(r.total, 0), updated_at = now()
		from (select id, variant_id, branch_id from inventory) src
		left join reales r on r.variant_id = src.variant_id and r.branch_id = src.branch_id
		where i.id = src.id and i.reservado is distinct from coalesce(r.total, 0)`)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// --- lib/ventas/factores.ts ---

// LineaConPresentacion es lo mínimo de una línea para su factor.
type LineaConPresentacion struct {
	VariantID    *string
	Presentacion *string
}

// FactorDeLinea es la presentación validada y cuánto stock mueve cada unidad.
type FactorDeLinea struct {
	Presentacion   *string
	StockPorUnidad float64
}

// FactoresDeStock lee del producto (no del navegador) cuánto descuenta cada
// línea: una fracción que la placa no vende (una media sobre una placa
// entera, un tercio de un fenólico) se descarta.
func FactoresDeStock(ctx context.Context, tx Tx, lineas []LineaConPresentacion) ([]FactorDeLinea, error) {
	ids := map[string]bool{}
	var lista []string
	for _, l := range lineas {
		if l.VariantID != nil && !ids[*l.VariantID] {
			ids[*l.VariantID] = true
			lista = append(lista, *l.VariantID)
		}
	}
	porVariante := map[string]ventas.ProductoQueSeVende{}
	if len(lista) > 0 {
		filas, err := tx.Query(ctx, `
			SELECT v.id, v.largo_mm, v.ancho_mm, p.unit, p.forma_de_venta, p.precio_media_pct, p.fracciones
			FROM product_variants v JOIN products p ON p.id = v.product_id
			WHERE v.id = ANY($1::uuid[])`, lista)
		if err != nil {
			return nil, err
		}
		for filas.Next() {
			var id string
			var p ventas.ProductoQueSeVende
			var pct jsmath.Num
			if err := filas.Scan(&id, &p.LargoMm, &p.AnchoMm, &p.Unit, &p.FormaDeVenta, &pct, &p.Fracciones); err != nil {
				filas.Close()
				return nil, err
			}
			p.PrecioMediaPct = float64(pct)
			porVariante[id] = p
		}
		filas.Close()
		if err := filas.Err(); err != nil {
			return nil, err
		}
	}
	out := make([]FactorDeLinea, len(lineas))
	for i, l := range lineas {
		var p ventas.ProductoQueSeVende
		ok := false
		if l.VariantID != nil {
			p, ok = porVariante[*l.VariantID]
		}
		if !ok {
			out[i] = FactorDeLinea{StockPorUnidad: 1}
			continue
		}
		var pres *string
		if ventas.PresentacionValida(p, l.Presentacion) {
			x := *l.Presentacion
			pres = &x
		}
		f, err := ventas.FactorDeStock(p, pres)
		if err != nil {
			return nil, err
		}
		out[i] = FactorDeLinea{Presentacion: pres, StockPorUnidad: f}
	}
	return out, nil
}

// --- lib/compras/congelar.ts ---

// CostoCongelado es el costo promedio (nil: no se sabe) y la alícuota.
type CostoCongelado struct {
	CostoUnitario *string // el numeric tal cual, como lo leía drizzle
	AlicuotaIva   string
}

// CostosParaCongelar trae el costo y la alícuota de cada variante, en una
// sola consulta.
func CostosParaCongelar(ctx context.Context, tx Tx, variantes []string) (map[string]CostoCongelado, error) {
	mapa := map[string]CostoCongelado{}
	vistos := map[string]bool{}
	var unicos []string
	for _, v := range variantes {
		if !vistos[v] {
			vistos[v] = true
			unicos = append(unicos, v)
		}
	}
	if len(unicos) == 0 {
		return mapa, nil
	}
	filas, err := tx.Query(ctx, `
		SELECT v.id, p.alicuota_iva::text, c.costo_promedio::text
		FROM product_variants v JOIN products p ON p.id = v.product_id
		LEFT JOIN variant_costs c ON c.variant_id = v.id
		WHERE v.id = ANY($1::uuid[])`, unicos)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	for filas.Next() {
		var id string
		var c CostoCongelado
		if err := filas.Scan(&id, &c.AlicuotaIva, &c.CostoUnitario); err != nil {
			return nil, err
		}
		mapa[id] = c
	}
	return mapa, filas.Err()
}

// CostoPorUnidadDeVenta es el costo por unidad de stock × el factor, a 4
// decimales (toFixed(4)); nil si no se sabe.
func CostoPorUnidadDeVenta(costo *string, stockPorUnidad float64) *string {
	if costo == nil {
		return nil
	}
	s := jsmath.ToFixed(float64(jsmath.Numero(*costo)*stockPorUnidad), 4)
	return &s
}

// PlacaARevisar es un renglón que se vende: lo que mira RevisarPlacas.
type PlacaARevisar struct {
	VariantID    *string
	Cantidad     float64
	Presentacion *string
	Descripcion  string
}

// RevisarPlacas es ventas.RevisarPlaca con el producto leído de la base (no
// del navegador): la placa entera va por unidad y un pedazo, en una fracción
// que el producto tiene. El primer aviso, o "" si todo entra.
func RevisarPlacas(ctx context.Context, db interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}, lineas []PlacaARevisar) (string, error) {
	var ids []string
	for _, l := range lineas {
		if l.VariantID != nil {
			ids = append(ids, *l.VariantID)
		}
	}
	if len(ids) == 0 {
		return "", nil
	}
	filas, err := db.Query(ctx, `
		SELECT v.id::text, p.unit::text, p.forma_de_venta::text, p.fracciones
		FROM product_variants v JOIN products p ON p.id = v.product_id
		WHERE v.id::text = ANY($1::text[])`, ids)
	if err != nil {
		return "", err
	}
	productos := map[string]ventas.ProductoQueSeVende{}
	for filas.Next() {
		var id string
		var p ventas.ProductoQueSeVende
		if err := filas.Scan(&id, &p.Unit, &p.FormaDeVenta, &p.Fracciones); err != nil {
			filas.Close()
			return "", err
		}
		productos[id] = p
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return "", err
	}
	for _, l := range lineas {
		if l.VariantID == nil {
			continue
		}
		if p, ok := productos[*l.VariantID]; ok {
			if m := ventas.RevisarPlaca(p, l.Cantidad, l.Presentacion, l.Descripcion); m != "" {
				return m, nil
			}
		}
	}
	return "", nil
}
