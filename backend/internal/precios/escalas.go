package precios

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/jsmath"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// Los descuentos por cantidad de una lista (volume_discounts): «desde 10
// unidades de Placas, 5 %». La tienda los aplica al carrito de quien compra
// con esa lista (internal/checkout, DescuentoPorVolumen), pero no había
// pantalla para cargarlos: solo se podían escribir en la base (panel sin
// objeciones, 17/12/2026). Acá van los de toda la lista o de una categoría;
// los de una medida sola siguen funcionando si existen y se ven en la lista.

// Escala es un descuento por cantidad, con los nombres para la pantalla.
type Escala struct {
	ID        string  `json:"id"`
	ListaID   string  `json:"listaId"`
	Categoria *string `json:"categoria"`
	Medida    *string `json:"medida"`
	Desde     float64 `json:"desde"`
	Porcent   float64 `json:"porcentaje"`
}

// Escalas son los descuentos por cantidad activos, por lista.
func (s *Servicio) Escalas(ctx context.Context) ([]Escala, error) {
	rs, err := s.pool.Query(ctx, `
		SELECT v.id::text, v.price_list_id::text, c.name, p.name || coalesce(' · ' || pv.label, ''),
		       v.desde_cantidad::float8, v.porcentaje::float8
		FROM volume_discounts v
		LEFT JOIN categories c ON c.id = v.category_id
		LEFT JOIN product_variants pv ON pv.id = v.variant_id
		LEFT JOIN products p ON p.id = pv.product_id
		WHERE v.activo
		ORDER BY v.price_list_id, c.name NULLS FIRST, v.desde_cantidad`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rs, func(r pgx.CollectableRow) (Escala, error) {
		var e Escala
		return e, r.Scan(&e.ID, &e.ListaID, &e.Categoria, &e.Medida, &e.Desde, &e.Porcent)
	})
}

// numeroDeFormulario lee «10», «10,5» o «10.5».
func numeroDeFormulario(v string) (float64, bool) {
	n, err := strconv.ParseFloat(strings.Replace(strings.TrimSpace(v), ",", ".", 1), 64)
	return n, err == nil
}

// CrearEscala suma un descuento por cantidad a una lista (no a la general,
// que es la de todos: ahí sería un precio más bajo para cualquiera).
func (s *Servicio) CrearEscala(ctx context.Context, ses *auth.Sesion, listaID string, categoriaID *string, desde, porcentaje string) (string, error) {
	errs := map[string]string{}
	d, ok := numeroDeFormulario(desde)
	if !ok || d < 1 || d > 100000 {
		errs["desde"] = "Poné desde cuántas unidades, por ejemplo 10."
	}
	p, ok := numeroDeFormulario(porcentaje)
	if !ok || p <= 0 || p > 50 {
		errs["porcentaje"] = "El descuento va de 0,5 a 50 %."
	}
	if len(errs) > 0 {
		return "", plataforma.Invalido(errs)
	}
	l, err := s.q.ListaPorIDDelPanel(ctx, listaID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", plataforma.NuevoProblema(404, "Esa lista no existe.")
	}
	if err != nil {
		return "", err
	}
	if l.IsDefault {
		return "", plataforma.Invalido(map[string]string{"listaId": "La lista general es la de todos: el descuento por cantidad va en otra lista."})
	}
	if categoriaID != nil && *categoriaID == "" {
		categoriaID = nil
	}
	nombre := "todo el catálogo"
	if categoriaID != nil {
		if err := s.pool.QueryRow(ctx, `SELECT name FROM categories WHERE id::text = $1`, *categoriaID).Scan(&nombre); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return "", plataforma.Invalido(map[string]string{"categoriaId": "Esa categoría ya no existe."})
			}
			return "", err
		}
	}
	var id string
	if err := s.pool.QueryRow(ctx, `INSERT INTO volume_discounts (price_list_id, category_id, desde_cantidad, porcentaje)
		VALUES ($1::uuid, $2::uuid, $3::numeric, $4::numeric) RETURNING id::text`, listaID, categoriaID, jsmath.Fijo2(d), jsmath.Fijo2(p)).Scan(&id); err != nil {
		return "", err
	}
	desc := l.Name + ": " + jsmath.Texto(p) + "% desde " + jsmath.Texto(d) + " unidades de " + nombre
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaCrear, "lista_precios", listaID, "Descuento por cantidad · "+desc, nil)
	return "Descuento guardado: " + jsmath.Texto(p) + " % desde " + jsmath.Texto(d) + " unidades.", nil
}

// BorrarEscala saca un descuento por cantidad.
func (s *Servicio) BorrarEscala(ctx context.Context, ses *auth.Sesion, id string) (string, error) {
	var lista string
	err := s.pool.QueryRow(ctx, `DELETE FROM volume_discounts WHERE id::text = $1 RETURNING price_list_id::text`, id).Scan(&lista)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", plataforma.NuevoProblema(404, "Ese descuento ya no está.")
	}
	if err != nil {
		return "", err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEliminar, "lista_precios", lista, "Borró un descuento por cantidad", nil)
	return "Descuento borrado.", nil
}
