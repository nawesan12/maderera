package cortes

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/catalogo"
	"mjbj/internal/formato"
	"mjbj/internal/jsmath"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// NotaDePlacaFallada es el comienzo de la nota del libro de movimientos: la
// cuenta Pérdidas (stock.motivoDePerdida) la suma como rotura.
const NotaDePlacaFallada = "Rotura en el taller"

// PlacaFallada anota que una placa de la casa salió fallada en la máquina
// (casos del aserradero, 13): una veta abierta, un golpe que no se veía, la
// melamina saltada a mitad del corte. El operario no entra a Stock y la
// placa rota no tenía cómo salir del sistema; el corte seguía igual y el
// stock quedaba con una placa de más que nadie encontraba al contar.
//
// Baja una del stock de la sucursal del corte, con su costo y como rotura
// (va a Pérdidas), y lo deja escrito en las notas del corte, que se ven en
// la tarjeta de la cola. El plano no cambia: se baja otra placa y se sigue.
// Puede dejar lo disponible por debajo de lo reservado, como un conteo
// (H218): es lo que hay, y el faltante queda a la vista para reponerlo.
func (s *Servicio) PlacaFallada(ctx context.Context, ses *auth.Sesion, id string) (string, error) {
	if !plataforma.UUIDValido(id) {
		return "", noEncontrado
	}
	var numero, estado, material string
	var variante, sucursal *string
	err := s.pool.QueryRow(ctx, `SELECT numero, estado::text, variant_id::text, material_descripcion,
		coalesce(branch_id, (SELECT id FROM branches WHERE active ORDER BY sort_order LIMIT 1))::text
		FROM cutting_orders WHERE id = $1`, id).Scan(&numero, &estado, &variante, &material, &sucursal)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", noEncontrado
	}
	if err != nil {
		return "", err
	}
	if estado != "en-cola" && estado != "en-proceso" {
		return "", yaCambio(numero, estado)
	}
	if variante == nil {
		return "", error422("La placa la trajo el cliente: no sale del stock. Avisale al mostrador.")
	}
	if sucursal == nil {
		return "", error422("No hay ninguna sucursal activa.")
	}
	var nombreSucursal string
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.BloquearStock(ctx, sqlc.BloquearStockParams{Variante: *variante, Sucursal: *sucursal}); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT name FROM branches WHERE id = $1`, *sucursal).Scan(&nombreSucursal); err != nil {
			return err
		}
		previo := 0.0
		if a, err := q.StockYReservado(ctx, sqlc.StockYReservadoParams{VariantID: *variante, BranchID: *sucursal}); err == nil {
			previo = float64(a.Qty)
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if previo < 1 {
			return error422("Según el sistema no queda ninguna en " + nombreSucursal + ": avisale al depósito para que la cuente.")
		}
		nuevo := jsmath.Round(float64((previo-1)*1000)) / 1000
		if err := q.FijarCantidad(ctx, sqlc.FijarCantidadParams{VariantID: *variante, BranchID: *sucursal, Qty: jsmath.Num(nuevo)}); err != nil {
			return err
		}
		// Como las bajas de Stock: «(antes → después) · detalle», que
		// Pérdidas muestra como el detalle del renglón.
		nota := NotaDePlacaFallada + " (" + formato.Cantidad(previo) + " → " + formato.Cantidad(nuevo) + ") · Placa fallada en " + numero
		// Sin documento: los movimientos con documento «corte» son los de
		// la placa chica, y StockDeLaPlacaChica los suma para saber cuánto
		// ya movió.
		if _, err := tx.Exec(ctx, `INSERT INTO inventory_movements (variant_id, branch_id, type, qty, note, created_by_user_id, costo_unitario)
			VALUES ($1, $2, $3, -1, $4, $5, `+catalogo.CostoDeAjuste("$1")+`)`, *variante, *sucursal, sqlc.MovementTypeEgreso, nota, ses.UserID); err != nil {
			return err
		}
		renglon := "Placa fallada " + horaArgentina(time.Now()) + quienFue(ses)
		_, err := tx.Exec(ctx, `UPDATE cutting_orders SET notas = CASE WHEN coalesce(notas, '') = '' THEN $2 ELSE notas || E'\n' || $2 END,
			updated_at = now() WHERE id = $1`, id, renglon)
		return err
	})
	if err != nil {
		return "", err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "corte", id,
		numero+": placa fallada, una menos de "+material+" en "+nombreSucursal, nil)
	return "Anotada: una placa menos en " + nombreSucursal + ". Bajá otra y seguí.", nil
}

func horaArgentina(t time.Time) string {
	ar, err := time.LoadLocation("America/Argentina/Buenos_Aires")
	if err == nil {
		t = t.In(ar)
	}
	return t.Format("02/01 15:04")
}

func quienFue(ses *auth.Sesion) string {
	if ses == nil || strings.TrimSpace(ses.Nombre) == "" {
		return ""
	}
	return " · " + strings.TrimSpace(ses.Nombre)
}
