package productos

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// Lo que se le hace a un rubro (la clienta les dice «subcategorías») además
// de crearlo y apagarlo: cambiarle el nombre, ordenarlo, pasarlo a otra
// categoría y borrarlo (pedido del 8/12/2026, «subcategorías editables en
// todos lados, más fácil»). Antes un rubro mal escrito o en la categoría
// equivocada no tenía arreglo desde el panel: se apagaba y se creaba otro, y
// los productos quedaban colgados del viejo.

var errRubroInexistente = plataforma.NuevoProblema(http.StatusNotFound, "Esa subcategoría ya no existe.")

// rubroParaCambiar lo lee y lo bloquea dentro de la transacción.
func rubroParaCambiar(ctx context.Context, q *sqlc.Queries, id string) (sqlc.RubroParaCambiarRow, error) {
	if !plataforma.UUIDValido(id) {
		return sqlc.RubroParaCambiarRow{}, errRubroInexistente
	}
	r, err := q.RubroParaCambiar(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, errRubroInexistente
	}
	return r, err
}

// RenombrarRubro cambia el nombre que se ve, como RenombrarCategoria: el slug
// queda, porque es la dirección del filtro en el sitio (`?rubro=`) y puede
// estar en un enlace compartido o en Google.
func (s *Servicio) RenombrarRubro(ctx context.Context, ses *auth.Sesion, id, nombre string) error {
	nombre, err := nombreDeCategoria(nombre)
	if err != nil {
		return err
	}
	var anterior string
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		r, err := rubroParaCambiar(ctx, q, id)
		if err != nil {
			return err
		}
		anterior = r.Name
		if _, err := q.NombreDeRubroRepetido(ctx, sqlc.NombreDeRubroRepetidoParams{Categoria: r.CategoryID, ID: id, Nombre: nombre}); err == nil {
			return plataforma.Invalido(map[string]string{"name": "Esa categoría ya tiene una subcategoría con ese nombre."})
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err := q.RenombrarRubro(ctx, sqlc.RenombrarRubroParams{ID: id, Name: nombre}); err != nil {
			return err
		}
		return q.TextoDelRubroEnProductos(ctx, sqlc.TextoDelRubroEnProductosParams{Nombre: nombre, Rubro: &id})
	})
	if err != nil || anterior == nombre {
		return err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "producto", id, `Renombró la subcategoría "`+anterior+`" a "`+nombre+`"`, nil)
	return nil
}

// OrdenarRubros deja los rubros de la categoría en el orden de `ids`, que es
// el orden de los filtros del sitio. La lista tiene que traerlos a todos: si
// alguien sumó o borró uno mientras se arrastraba, se pide recargar en vez de
// dejar dos con el mismo lugar.
func (s *Servicio) OrdenarRubros(ctx context.Context, ses *auth.Sesion, categoria string, ids []string) error {
	if !plataforma.UUIDValido(categoria) {
		return plataforma.NuevoProblema(http.StatusNotFound, "No se encontró la categoría.")
	}
	var nombre string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		var err error
		nombre, err = q.NombreDeCategoria(ctx, categoria)
		if errors.Is(err, pgx.ErrNoRows) {
			return plataforma.NuevoProblema(http.StatusNotFound, "No se encontró la categoría.")
		}
		if err != nil {
			return err
		}
		actuales, err := q.RubrosDeCategoriaParaOrdenar(ctx, categoria)
		if err != nil {
			return err
		}
		if !mismosElementos(actuales, ids) {
			return plataforma.NuevoProblema(http.StatusConflict, "Las subcategorías cambiaron mientras las ordenabas. Recargá la pantalla y probá de nuevo.")
		}
		for pos, id := range ids {
			if err := q.OrdenarRubro(ctx, sqlc.OrdenarRubroParams{ID: id, SortOrder: int32(pos)}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "producto", categoria, `Reordenó las subcategorías de "`+nombre+`"`, nil)
	return nil
}

// mismosElementos dice si las dos listas tienen los mismos ids, sin repetir.
func mismosElementos(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	vistos := make(map[string]bool, len(a))
	for _, x := range a {
		vistos[x] = true
	}
	for _, x := range b {
		if !vistos[x] {
			return false
		}
		delete(vistos, x)
	}
	return true
}

// MoverRubro lo pasa a otra categoría con todos sus productos, al final de
// las de allá. Un producto no puede quedar en una categoría y con el rubro de
// otra: el sitio filtra por los dos a la vez y no aparecería en ninguna.
func (s *Servicio) MoverRubro(ctx context.Context, ses *auth.Sesion, id, destino string) (string, error) {
	if !plataforma.UUIDValido(destino) {
		return "", plataforma.Invalido(map[string]string{"categoryId": "Elegí una categoría."})
	}
	var r sqlc.RubroParaCambiarRow
	var haciaNombre string
	var n int64
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		var err error
		if r, err = rubroParaCambiar(ctx, q, id); err != nil {
			return err
		}
		if r.CategoryID == destino {
			return plataforma.Invalido(map[string]string{"categoryId": "Ya está en esa categoría."})
		}
		haciaNombre, err = q.NombreDeCategoria(ctx, destino)
		if errors.Is(err, pgx.ErrNoRows) {
			return plataforma.Invalido(map[string]string{"categoryId": "Esa categoría ya no existe."})
		}
		if err != nil {
			return err
		}
		// El slug es único dentro de la categoría: si allá ya hay uno con la
		// misma dirección, son el mismo rubro y no se pueden tener los dos.
		if _, err := q.RubroExiste(ctx, sqlc.RubroExisteParams{CategoryID: destino, Slug: r.Slug}); err == nil {
			return plataforma.Invalido(map[string]string{"categoryId": haciaNombre + ` ya tiene una subcategoría "` + r.Name + `". Borrá esta pasando sus productos a esa.`})
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		orden, err := q.SiguienteOrdenDeRubro(ctx, destino)
		if err != nil {
			return err
		}
		if err := q.CambiarCategoriaDeRubro(ctx, sqlc.CambiarCategoriaDeRubroParams{ID: id, CategoryID: destino, SortOrder: orden}); err != nil {
			return err
		}
		n, err = q.CambiarCategoriaDeProductosDelRubro(ctx, sqlc.CambiarCategoriaDeProductosDelRubroParams{Categoria: destino, Rubro: &id})
		return err
	})
	if err != nil {
		return "", err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "producto", id,
		`Pasó la subcategoría "`+r.Name+`" de "`+r.Categoria+`" a "`+haciaNombre+`"`+conProductos(n), nil)
	return `"` + r.Name + `" quedó en ` + haciaNombre + conProductos(n) + ".", nil
}

// conProductos es « con 3 productos», o nada si no tenía.
func conProductos(n int64) string {
	switch n {
	case 0:
		return ""
	case 1:
		return " con su producto"
	}
	return " con sus " + strconv.FormatInt(n, 10) + " productos"
}

// BorrarRubro lo borra. Con productos adentro hace falta decir a qué rubro
// pasan (`destino`): borrarlo así nomás los dejaba sueltos, sin rubro, y en el
// sitio desaparecían del filtro sin que nadie se enterara.
func (s *Servicio) BorrarRubro(ctx context.Context, ses *auth.Sesion, id, destino string) (string, error) {
	var r sqlc.RubroParaCambiarRow
	var a sqlc.RubroParaCambiarRow
	var n int64
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		var err error
		if r, err = rubroParaCambiar(ctx, q, id); err != nil {
			return err
		}
		cuantos, err := q.ProductosDelRubro(ctx, &id)
		if err != nil {
			return err
		}
		if cuantos > 0 {
			if destino == "" {
				return plataforma.NuevoProblema(http.StatusConflict,
					`"`+r.Name+`" tiene `+plural(int64(cuantos), "producto")+`: pasalos a otra subcategoría antes de borrarla.`)
			}
			if destino == id {
				return plataforma.Invalido(map[string]string{"destino": "Elegí otra subcategoría."})
			}
			if a, err = rubroParaCambiar(ctx, q, destino); errors.Is(err, errRubroInexistente) {
				return plataforma.Invalido(map[string]string{"destino": "Esa subcategoría ya no existe."})
			} else if err != nil {
				return err
			}
			if n, err = q.PasarProductosDeRubro(ctx, sqlc.PasarProductosDeRubroParams{
				Destino: &a.ID, Categoria: a.CategoryID, Nombre: a.Name, Rubro: &id,
			}); err != nil {
				return err
			}
		}
		return q.BorrarRubro(ctx, id)
	})
	if err != nil {
		return "", err
	}
	texto := `Borró la subcategoría "` + r.Name + `" de "` + r.Categoria + `"`
	mensaje := `"` + r.Name + `" ya no está.`
	if n > 0 {
		hacia := `"` + a.Name + `"`
		if a.CategoryID != r.CategoryID {
			hacia += " de " + a.Categoria
		}
		texto += " y pasó " + plural(n, "producto") + " a " + hacia
		mensaje = `"` + r.Name + `" ya no está: ` + plural(n, "producto") + " pasaron a " + hacia + "."
		if n == 1 {
			mensaje = `"` + r.Name + `" ya no está: su producto pasó a ` + hacia + "."
		}
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEliminar, "producto", id, texto, nil)
	return mensaje, nil
}

// plural es «1 producto» o «3 productos».
func plural(n int64, palabra string) string {
	if n == 1 {
		return "1 " + palabra
	}
	return strconv.FormatInt(n, 10) + " " + palabra + "s"
}
