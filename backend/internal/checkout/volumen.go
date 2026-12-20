package checkout

import (
	"context"
	"net/http"
	"sort"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/api/checkoutapi"
	"mjbj/internal/plataforma"
)

// El descuento por volumen en la ficha (17/12/2026).
//
// El profesional solo se enteraba de su descuento por cantidad en el
// carrito, después de agregar. La ficha le dice desde cuántas unidades corre
// y cuánto es («−5 % llevando 10 o más»), con las mismas escalas y la misma
// regla que aplica el carrito (DescuentoPorVolumen): por eso se calcula acá
// y no en la pantalla.

// TramoDeVolumen es un escalón del descuento de una medida: desde cuánto
// corre y cuánto es.
type TramoDeVolumen struct {
	Desde      float64 `json:"desde"`
	Porcentaje float64 `json:"porcentaje"`
}

// TramosDeVolumen son los escalones que le tocan a una medida, de menor a
// mayor cantidad: en cada «desde» de las escalas que le aplican se mira qué
// porcentaje daría el carrito, y queda un tramo cada vez que cambia. Así la
// escala de la medida le gana a la de su categoría y la de la categoría a
// la de todo el catálogo, como en el carrito.
func TramosDeVolumen(escalas []EscalaDeVolumen, variante, categoria *string) []TramoDeVolumen {
	desdes := []float64{}
	vistos := map[float64]bool{}
	for _, e := range escalas {
		// Sin mirar la cantidad: si le aplicaría llevando lo suficiente.
		if !(e.Porcentaje > 0) || !aplica(e, ContextoDescuento{VariantID: variante, CategoryID: categoria, Cantidad: e.DesdeCantidad}) {
			continue
		}
		if !vistos[e.DesdeCantidad] {
			vistos[e.DesdeCantidad] = true
			desdes = append(desdes, e.DesdeCantidad)
		}
	}
	sort.Float64s(desdes)
	tramos := []TramoDeVolumen{}
	anterior := 0.0
	for _, d := range desdes {
		p := DescuentoPorVolumen(escalas, ContextoDescuento{VariantID: variante, CategoryID: categoria, Cantidad: d})
		if p > 0 && p != anterior {
			tramos = append(tramos, TramoDeVolumen{Desde: d, Porcentaje: p})
		}
		anterior = p
	}
	return tramos
}

// EscalasPorVariante son los tramos de cada medida para una lista, solo de
// las que tienen alguno. Vacío si la lista no tiene escalas.
func (s *Servicio) EscalasPorVariante(ctx context.Context, lista string) (map[string][]TramoDeVolumen, error) {
	out := map[string][]TramoDeVolumen{}
	filas, err := s.pool.Query(ctx, `
		SELECT id, variant_id, category_id, desde_cantidad::float8, porcentaje::float8
		FROM volume_discounts WHERE price_list_id = $1 AND activo`, lista)
	if err != nil {
		return nil, err
	}
	escalas, err := pgx.CollectRows(filas, func(r pgx.CollectableRow) (EscalaDeVolumen, error) {
		var e EscalaDeVolumen
		return e, r.Scan(&e.ID, &e.VariantID, &e.CategoryID, &e.DesdeCantidad, &e.Porcentaje)
	})
	if err != nil || len(escalas) == 0 {
		return out, err
	}
	var variantes, categorias []string
	todas := false
	for _, e := range escalas {
		switch {
		case e.VariantID != nil && *e.VariantID != "":
			variantes = append(variantes, *e.VariantID)
		case e.CategoryID != nil && *e.CategoryID != "":
			categorias = append(categorias, *e.CategoryID)
		default:
			todas = true
		}
	}
	filas, err = s.pool.Query(ctx, `
		SELECT v.id::text, p.category_id::text FROM product_variants v JOIN products p ON p.id = v.product_id
		WHERE v.active AND p.active AND ($3 OR v.id::text = ANY($1) OR p.category_id::text = ANY($2))`, variantes, categorias, todas)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	for filas.Next() {
		var v string
		var c *string
		if err := filas.Scan(&v, &c); err != nil {
			return nil, err
		}
		if t := TramosDeVolumen(escalas, &v, c); len(t) > 0 {
			out[v] = t
		}
	}
	return out, filas.Err()
}

func (o respuesta) VisitEscalasPorVarianteResponse(w http.ResponseWriter) error { return o.escribir(w) }

// EscalasPorVariante (GET /api/v1/interno/escalas-de-volumen): solo el
// servidor de Next, con la lista de la sesión que mira la ficha.
func (a *API) EscalasPorVariante(ctx context.Context, r checkoutapi.EscalasPorVarianteRequestObject) (checkoutapi.EscalasPorVarianteResponseObject, error) {
	if !a.interna.EsInterno(plataforma.PedidoDe(ctx)) {
		return nil, plataforma.NuevoProblema(http.StatusForbidden, "Solo el servidor.")
	}
	if !plataforma.UUIDValido(r.Params.Lista) {
		return respuesta{codigo: http.StatusOK, v: map[string][]TramoDeVolumen{}}, nil
	}
	m, err := a.s.EscalasPorVariante(ctx, r.Params.Lista)
	if err != nil {
		return nil, err
	}
	return respuesta{codigo: http.StatusOK, v: m}, nil
}
