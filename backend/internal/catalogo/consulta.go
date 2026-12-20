package catalogo

import "context"

// Los productos «solo consulta» (00750, casos de la dueña 2): se ven en el
// sitio pero sin precio ni compra, como los que se cotizan. Igual que la
// tienda apagada, el precio no sale de la API: escondido en la pantalla
// igual viajaría en el JSON y quedaría en la caché de Next.

// deConsulta son los ids de los productos activos que se consultan. Son
// pocos: la consulta es una sola por pedido y sin filas, nada que limpiar.
func (s *Servicio) deConsulta(ctx context.Context) (map[string]bool, error) {
	filas, err := s.pool.Query(ctx, `SELECT id FROM products WHERE solo_consulta AND active`)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	out := map[string]bool{}
	for filas.Next() {
		var id string
		if err := filas.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, filas.Err()
}

// ConsultaEnListado deja sin precio las tarjetas de los productos que se
// consultan; en la lista de ofertas, directamente no van.
func (s *Servicio) ConsultaEnListado(ctx context.Context, ps []ProductoListado, soloOfertas bool) ([]ProductoListado, error) {
	consulta, err := s.deConsulta(ctx)
	if err != nil || len(consulta) == 0 {
		return ps, err
	}
	out := make([]ProductoListado, 0, len(ps))
	for _, p := range ps {
		if consulta[p.ID] {
			if soloOfertas {
				continue
			}
			SinPrecio(&p)
		}
		out = append(out, p)
	}
	return out, nil
}

// ConsultaEnFicha deja la ficha sin precios si el producto se consulta.
func (s *Servicio) ConsultaEnFicha(ctx context.Context, p *ProductoDetalle) error {
	var consulta bool
	err := s.pool.QueryRow(ctx, `SELECT solo_consulta FROM products WHERE id = $1`, p.ID).Scan(&consulta)
	if err != nil {
		return err
	}
	if consulta {
		FichaSinPrecios(p)
	}
	return nil
}

// ConsultaEnPrecios saca del mapa de precios por medida las de los productos
// que se consultan.
func (s *Servicio) ConsultaEnPrecios(ctx context.Context, m map[string]string) error {
	filas, err := s.pool.Query(ctx, `SELECT v.id FROM product_variants v JOIN products p ON p.id = v.product_id WHERE p.solo_consulta`)
	if err != nil {
		return err
	}
	defer filas.Close()
	for filas.Next() {
		var id string
		if err := filas.Scan(&id); err != nil {
			return err
		}
		delete(m, id)
	}
	return filas.Err()
}
