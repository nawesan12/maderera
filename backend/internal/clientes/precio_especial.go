package clientes

import (
	"context"
	"errors"
	"math"
	"strings"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/fichas"
	"mjbj/internal/jsmath"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// «A este cliente grande le hago un precio especial» (casos de la dueña, 12).
//
// Asignar una lista ya se podía, desde «Editar datos»; un porcentaje propio
// obligaba a crear una lista en Precios y volver a la ficha. Ahora, desde la
// ficha, el precio de un cliente es la general, una de las listas, o «X %
// menos que la general».
//
// **El porcentaje es una lista derivada, no un descuento nuevo.** Cada
// cliente con porcentaje propio tiene su lista (slug «cliente-<id>»), que
// deriva de la general como cualquier otra (porcentaje_sobre_general): el
// mostrador, los presupuestos, los cortes y el portal ya calculan con esas
// listas, con la misma regla de contado, y no hubo que tocar ninguna cuenta
// de precios. Las pantallas de Precios no las muestran entre las listas.

// PrefijoListaDeCliente es el slug de las listas de un solo cliente.
const PrefijoListaDeCliente = "cliente-"

// TopeDelPrecioEspecial: lo mismo que acepta una lista derivada
// (catalogo.FactorDeLista no baja de la mitad).
const TopeDelPrecioEspecial = 50

// PrecioEspecial deja al cliente con la lista general (lista vacía y sin
// porcentaje), con una lista (su id) o con un porcentaje de descuento sobre
// la general. Solo el admin; queda en la bitácora.
func (s *Servicio) PrecioEspecial(ctx context.Context, ses *auth.Sesion, cliente string, lista *string, porcentaje *float64) (string, error) {
	if !plataforma.UUIDValido(cliente) {
		return "", plataforma.NuevoProblema(404, "Esa ficha ya no está.")
	}
	if err := fichas.EnUso(ctx, s.pool, &cliente); err != nil {
		return "", err
	}
	if porcentaje != nil {
		p := *porcentaje
		if !(p > 0) || p > TopeDelPrecioEspecial || math.Abs(p*100-math.Round(p*100)) > 1e-6 {
			return "", mal("porcentaje", "El descuento va de 0,01 a 50 %.")
		}
	}
	if lista != nil && *lista != "" && !plataforma.UUIDValido(*lista) {
		return "", mal("lista", "Esa lista no existe.")
	}
	var mensaje, nota string
	err := plataforma.EnTransaccion(ctx, s.pool, func(tx pgx.Tx) error {
		var nombre string
		err := tx.QueryRow(ctx, `SELECT nombre FROM customers WHERE id = $1 FOR UPDATE`, cliente).Scan(&nombre)
		if errors.Is(err, pgx.ErrNoRows) {
			return plataforma.NuevoProblema(404, "Esa ficha ya no está.")
		}
		if err != nil {
			return err
		}
		var destino *string
		switch {
		case porcentaje != nil:
			pct := jsmath.Texto(-*porcentaje)
			var id string
			if err := tx.QueryRow(ctx, `
				INSERT INTO price_lists (slug, name, is_default, active, porcentaje_sobre_general)
				VALUES ($1, $2, false, true, $3::text::numeric)
				ON CONFLICT (slug) DO UPDATE SET name = excluded.name, active = true, porcentaje_sobre_general = excluded.porcentaje_sobre_general
				RETURNING id`, PrefijoListaDeCliente+cliente, "Precio de "+nombre, pct).Scan(&id); err != nil {
				return err
			}
			destino = &id
			texto := strings.Replace(jsmath.Texto(*porcentaje), ".", ",", 1) + " %"
			mensaje = "Listo: " + nombre + " paga " + texto + " menos que la general."
			nota = "Le puso a " + nombre + " un precio especial: " + texto + " menos que la general"
		case lista != nil && *lista != "":
			var nombreLista, slug string
			var general bool
			err := tx.QueryRow(ctx, `SELECT name, slug, is_default FROM price_lists WHERE id = $1 AND active`, *lista).Scan(&nombreLista, &slug, &general)
			if errors.Is(err, pgx.ErrNoRows) {
				return mal("lista", "Esa lista no existe.")
			}
			if err != nil {
				return err
			}
			if strings.HasPrefix(slug, PrefijoListaDeCliente) && slug != PrefijoListaDeCliente+cliente {
				return mal("lista", "Esa lista es de otro cliente.")
			}
			if !general {
				destino = lista
			}
			mensaje = "Listo: " + nombre + " compra con la " + strings.ToLower(nombreLista[:1]) + nombreLista[1:] + "."
			nota = "Le asignó a " + nombre + " la " + nombreLista
		default:
			mensaje = "Listo: " + nombre + " compra con la lista general."
			nota = "Le sacó a " + nombre + " el precio especial: compra con la lista general"
		}
		_, err = tx.Exec(ctx, `UPDATE customers SET price_list_id = $2, updated_at = now() WHERE id = $1`, cliente, destino)
		return err
	})
	if err != nil {
		return "", err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "cliente", cliente, nota, nil)
	return mensaje, nil
}
