package reportes

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/csvexcel"
	"mjbj/internal/jsmath"
)

// Los números para crecer (casos de la dueña, tercera tanda, H): qué se vende
// y qué está quieto, qué clientes dejaron de comprar y cómo vende cada
// sucursal al lado de la otra. Salen de los mismos hechos de venta que
// Reportes (hechosDeVenta y renglonesVendidos), así lo más vendido de los
// últimos 90 días es exactamente el «Por producto» de Reportes con ese
// período, y cada sucursal suma lo mismo que el «Por sucursal».

// DiasQuieto es desde cuándo un producto sin ventas cuenta como quieto.
const DiasQuieto = 90

// ProductoVendido es un renglón del ranking de lo más vendido.
type ProductoVendido struct {
	VariantID string  `json:"variantId"`
	ProductID *string `json:"productId"`
	Producto  string  `json:"producto"`
	Medida    *string `json:"medida"`
	Unidades  float64 `json:"unidades"`
	Total     float64 `json:"total"`
}

// ProductoQuieto es una medida con stock que no se vendió en DiasQuieto días.
type ProductoQuieto struct {
	VariantID string  `json:"variantId"`
	ProductID string  `json:"productId"`
	Producto  string  `json:"producto"`
	Medida    string  `json:"medida"`
	Sku       string  `json:"sku"`
	Stock     float64 `json:"stock"`
	// Valor es el stock al costo promedio, sin IVA: la plata parada. Cero si
	// no tiene costo (SinCosto).
	Valor       float64    `json:"valor"`
	SinCosto    bool       `json:"sinCosto"`
	UltimaVenta *time.Time `json:"ultimaVenta"`
	// Precio es el de la lista general (texto, como en Precios), con la
	// oferta vigente si tiene: para ponerlo en oferta desde la lista.
	Precio         string     `json:"precio"`
	PrecioAnterior *string    `json:"precioAnterior"`
	OfertaHasta    *time.Time `json:"ofertaHasta"`
}

// ProductosQueSeMueven es lo de /admin/reportes/productos.
type ProductosQueSeMueven struct {
	MasVendidos []ProductoVendido `json:"masVendidos"`
	Quietos     []ProductoQuieto  `json:"quietos"`
	// Los totales de lo quieto, de todas las medidas (la lista trae hasta 60).
	// ListaGeneral es el id de la lista general (la de las ofertas).
	ListaGeneral    *string `json:"listaGeneral"`
	CantidadQuietos int     `json:"cantidadQuietos"`
	ValorQuieto     float64 `json:"valorQuieto"`
	QuietosSinCosto int     `json:"quietosSinCosto"`
}

// tramoQuieto es el período de los últimos DiasQuieto días: el «Últimos 90
// días» de Reportes.
func (s *Servicio) tramoQuieto() Periodo { return ResolverPeriodo("trimestre", s.ahora()) }

// ProductosQueSeMueven arma el ranking de lo más vendido y la lista de lo
// quieto de una sucursal (su id; vacío o «todas», las dos).
func (s *Servicio) ProductosQueSeMueven(ctx context.Context, sucursal string) (ProductosQueSeMueven, error) {
	out := ProductosQueSeMueven{MasVendidos: []ProductoVendido{}, Quietos: []ProductoQuieto{}}
	where, args := condiciones(s.tramoQuieto(), Filtros{Sucursal: sucursal})

	// Lo más vendido: la misma fila que el corte «Por producto» (una por
	// medida), con el producto para llegar a su ficha.
	rs, err := s.lectura.Query(ctx, `
		SELECT coalesce(v.id::text, p.id::text, oi.descripcion), p.id::text, coalesce(p.name, oi.descripcion), v.label,
		       sum(oi.cantidad), sum(oi.subtotal)
		FROM `+renglonesDelPeriodo(where)+`
		LEFT JOIN product_variants v ON v.id = oi.variant_id
		LEFT JOIN products p ON p.id = v.product_id
		WHERE `+where+` GROUP BY 1, 2, 3, 4 HAVING sum(oi.subtotal) > 0.005
		ORDER BY sum(oi.subtotal) DESC LIMIT 15`, args...)
	if err != nil {
		return out, err
	}
	for rs.Next() {
		var f ProductoVendido
		var unidades, total jsmath.Num
		if err := rs.Scan(&f.VariantID, &f.ProductID, &f.Producto, &f.Medida, &unidades, &total); err != nil {
			rs.Close()
			return out, err
		}
		f.Unidades, f.Total = unidades.F(), total.F()
		out.MasVendidos = append(out.MasVendidos, f)
	}
	rs.Close()
	if err := rs.Err(); err != nil {
		return out, err
	}

	// Lo que se vendió en el tramo (en esa sucursal), para dejarlo afuera.
	var vendidas []string
	if err := s.lectura.QueryRow(ctx, `SELECT coalesce(array_agg(DISTINCT oi.variant_id::text), '{}')
		FROM `+renglonesDelPeriodo(where)+` WHERE `+where+` AND oi.variant_id IS NOT NULL AND NOT oi.devuelto`, args...).Scan(&vendidas); err != nil {
		return out, err
	}

	if err := s.lectura.QueryRow(ctx, `SELECT id::text FROM price_lists WHERE is_default LIMIT 1`).Scan(&out.ListaGeneral); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}

	// Lo quieto: medidas activas con stock en la sucursal, sin ventas en el
	// tramo, dadas de alta antes de que empezara (una medida nueva no tuvo
	// tiempo de venderse).
	desde := *s.tramoQuieto().Desde
	stock := `sum(i.qty)`
	unaSucursal := sucursal != "" && sucursal != "todas"
	q := `
		SELECT v.id::text, p.id::text, p.name, v.label, v.sku, ` + stock + `,
		       (SELECT vc.costo_promedio FROM variant_costs vc WHERE vc.variant_id = v.id),
		       (SELECT max(o.vendido_at) FROM order_items oi JOIN orders o ON o.id = oi.order_id
		         WHERE oi.variant_id = v.id AND o.vendido_at IS NOT NULL AND o.estado <> 'cancelado'` +
		map[bool]string{true: ` AND o.branch_id::text = $3`, false: ``}[unaSucursal] + `),
		       coalesce(g.price::text, '0'), CASE WHEN g.oferta_hasta > now() THEN g.precio_anterior::text END,
		       CASE WHEN g.oferta_hasta > now() AND g.precio_anterior IS NOT NULL THEN g.oferta_hasta END
		FROM product_variants v
		JOIN products p ON p.id = v.product_id
		JOIN inventory i ON i.variant_id = v.id
		LEFT JOIN price_list_items g ON g.variant_id = v.id AND g.price_list_id = (SELECT id FROM price_lists WHERE is_default LIMIT 1)
		WHERE v.active AND p.active AND v.created_at < $1 AND NOT (v.id::text = ANY($2::text[]))` +
		map[bool]string{true: ` AND i.branch_id::text = $3`, false: ``}[unaSucursal] + `
		GROUP BY v.id, p.id, p.name, v.label, v.sku, g.price, g.precio_anterior, g.oferta_hasta
		HAVING ` + stock + ` > 0`
	qargs := []any{desde, vendidas}
	if unaSucursal {
		qargs = append(qargs, sucursal)
	}
	rs, err = s.lectura.Query(ctx, q, qargs...)
	if err != nil {
		return out, err
	}
	defer rs.Close()
	todos := []ProductoQuieto{}
	for rs.Next() {
		var f ProductoQuieto
		var cantidad jsmath.Num
		var costo *jsmath.Num
		if err := rs.Scan(&f.VariantID, &f.ProductID, &f.Producto, &f.Medida, &f.Sku, &cantidad, &costo, &f.UltimaVenta,
			&f.Precio, &f.PrecioAnterior, &f.OfertaHasta); err != nil {
			return out, err
		}
		f.Stock = cantidad.F()
		if costo != nil && costo.F() > 0 {
			f.Valor = jsmath.Redondear2(float64(f.Stock * costo.F()))
		} else {
			f.SinCosto = true
			out.QuietosSinCosto++
		}
		out.ValorQuieto = float64(out.ValorQuieto + f.Valor)
		todos = append(todos, f)
	}
	if err := rs.Err(); err != nil {
		return out, err
	}
	out.ValorQuieto = jsmath.Redondear2(out.ValorQuieto)
	out.CantidadQuietos = len(todos)
	ordenarQuietos(todos)
	if len(todos) > 60 {
		todos = todos[:60]
	}
	out.Quietos = todos
	return out, nil
}

// ordenarQuietos: primero la plata más grande; sin costo, por stock, al final.
func ordenarQuietos(l []ProductoQuieto) {
	menos := func(a, b ProductoQuieto) bool {
		if a.SinCosto != b.SinCosto {
			return !a.SinCosto
		}
		if a.Valor != b.Valor {
			return a.Valor > b.Valor
		}
		if a.Stock != b.Stock {
			return a.Stock > b.Stock
		}
		return a.Producto+a.Medida < b.Producto+b.Medida
	}
	for i := 1; i < len(l); i++ {
		for j := i; j > 0 && menos(l[j], l[j-1]); j-- {
			l[j], l[j-1] = l[j-1], l[j]
		}
	}
}

/* ------------------------- los que dejaron de comprar ------------------------- */

// ClienteDormido es un cliente frecuente que hace mucho que no compra.
type ClienteDormido struct {
	ID       string    `json:"id"`
	Nombre   string    `json:"nombre"`
	Telefono *string   `json:"telefono"`
	Email    *string   `json:"email"`
	Tipo     string    `json:"tipo"`
	Rubro    *string   `json:"rubro"`
	Ultima   time.Time `json:"ultima"`
	// DiasSinComprar, en días enteros hasta hoy.
	DiasSinComprar int `json:"diasSinComprar"`
	// Compras es cuántas hizo en el año anterior a la última.
	Compras int `json:"compras"`
	// PorMes es lo que gastaba por mes (con IVA) en ese año: lo comprado
	// dividido los meses entre la primera y la última compra.
	PorMes float64 `json:"porMes"`
	// UltimoTotal es lo que gastó en la última compra.
	UltimoTotal float64 `json:"ultimoTotal"`
}

// ComprasParaSerFrecuente es desde cuántas compras en un año un cliente es
// de los que vuelven.
const ComprasParaSerFrecuente = 3

// LeerDiasSinComprar: 60, 90 o 180; lo demás, 90.
func LeerDiasSinComprar(v int) int {
	if v == 60 || v == 90 || v == 180 {
		return v
	}
	return 90
}

// ClientesDormidos son los clientes que compraban seguido (al menos
// ComprasParaSerFrecuente veces en el año anterior a su última compra) y no
// compran hace más de `dias` días, de lo que más gastaba a lo que menos.
func (s *Servicio) ClientesDormidos(ctx context.Context, dias int) ([]ClienteDormido, error) {
	dias = LeerDiasSinComprar(dias)
	ahora := s.ahora()
	rs, err := s.lectura.Query(ctx, `
		WITH h AS (SELECT o.customer_id, o.fecha, o.monto, o.operaciones
		           FROM `+hechosDeVenta+` o WHERE o.customer_id IS NOT NULL),
		     u AS (SELECT customer_id, max(fecha) AS ultima FROM h WHERE operaciones = 1 GROUP BY customer_id)
		SELECT c.id::text, coalesce(nullif(c.razon_social, ''), c.nombre), c.telefono, c.email, c.tipo::text, c.rubro, u.ultima,
		       count(*) FILTER (WHERE h.operaciones = 1)::int,
		       coalesce(sum(h.monto), 0), min(h.fecha) FILTER (WHERE h.operaciones = 1),
		       (SELECT sum(h2.monto) FROM h h2 WHERE h2.customer_id = c.id AND h2.fecha = u.ultima)
		FROM u JOIN customers c ON c.id = u.customer_id
		JOIN h ON h.customer_id = u.customer_id AND h.fecha > u.ultima - interval '365 days' AND h.fecha <= u.ultima
		WHERE u.ultima < $1 AND c.active AND c.estado <> 'inactivo' AND c.anonimizado_at IS NULL
		GROUP BY c.id, c.razon_social, c.nombre, c.telefono, c.email, c.tipo, c.rubro, u.ultima
		HAVING count(*) FILTER (WHERE h.operaciones = 1) >= $2`,
		ahora.Add(-time.Duration(dias)*24*time.Hour), ComprasParaSerFrecuente)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	out := []ClienteDormido{}
	for rs.Next() {
		var c ClienteDormido
		var gastado jsmath.Num
		var ultimo *jsmath.Num
		var primera time.Time
		if err := rs.Scan(&c.ID, &c.Nombre, &c.Telefono, &c.Email, &c.Tipo, &c.Rubro, &c.Ultima, &c.Compras, &gastado, &primera, &ultimo); err != nil {
			return nil, err
		}
		c.DiasSinComprar = int(ahora.Sub(c.Ultima).Hours() / 24)
		c.PorMes = GastoPorMes(gastado.F(), primera, c.Ultima)
		if ultimo != nil {
			c.UltimoTotal = ultimo.F()
		}
		out = append(out, c)
	}
	if err := rs.Err(); err != nil {
		return nil, err
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].PorMes > out[j-1].PorMes; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out, nil
}

// GastoPorMes reparte lo gastado entre los meses de la primera a la última
// compra (al menos uno): quien compró diez veces en cuatro meses gastaba eso
// en cuatro meses, no en doce.
func GastoPorMes(gastado float64, primera, ultima time.Time) float64 {
	meses := math.Max(1, math.Ceil(ultima.Sub(primera).Hours()/24/30.4375))
	return jsmath.Redondear2(gastado / meses)
}

/* ------------------------- las sucursales lado a lado ------------------------- */

// SucursalComparada es una columna de la comparación.
type SucursalComparada struct {
	ID          string  `json:"id"`
	Nombre      string  `json:"nombre"`
	Total       float64 `json:"total"`
	Operaciones float64 `json:"operaciones"`
	// Ticket es Total / Operaciones (0 sin operaciones).
	Ticket    float64 `json:"ticket"`
	NetoVenta float64 `json:"netoVenta"`
	// Margen es NetoCosteado − Costo; nil si nada tiene costo.
	Margen       *float64          `json:"margen"`
	NetoCosteado float64           `json:"netoCosteado"`
	Participa    float64           `json:"participa"`
	Fuertes      []ProductoVendido `json:"fuertes"`
}

// ComparacionDeSucursales es lo de /admin/reportes/sucursales.
type ComparacionDeSucursales struct {
	Periodo    string              `json:"periodo"`
	Sucursales []SucursalComparada `json:"sucursales"`
}

// CompararSucursales pone las sucursales una al lado de la otra en el mismo
// período: lo vendido, las operaciones, el ticket promedio, el margen y sus
// cinco productos más fuertes. Los totales son las filas de «Por sucursal»
// de Reportes con el mismo período y los mismos filtros (el contador, solo lo
// facturado entero).
func (s *Servicio) CompararSucursales(ctx context.Context, p Periodo, f Filtros) (ComparacionDeSucursales, error) {
	out := ComparacionDeSucursales{Periodo: p.Etiqueta, Sucursales: []SucursalComparada{}}
	f.Sucursal = ""
	where, args := condiciones(p, f)
	filas, err := s.filasDelCorte(ctx, "sucursal", where, args)
	if err != nil {
		return out, err
	}
	porID := map[string]FilaDeReporte{}
	suma := 0.0
	for _, x := range filas {
		porID[x.Clave] = x
		suma = float64(suma + x.Total)
	}
	// Todas las sucursales, también la que no vendió, en el orden de siempre.
	rs, err := s.lectura.Query(ctx, `SELECT id::text, name FROM branches WHERE active ORDER BY sort_order, name`)
	if err != nil {
		return out, err
	}
	type suc struct{ id, nombre string }
	var sucursales []suc
	for rs.Next() {
		var x suc
		if err := rs.Scan(&x.id, &x.nombre); err != nil {
			rs.Close()
			return out, err
		}
		sucursales = append(sucursales, x)
	}
	rs.Close()
	if err := rs.Err(); err != nil {
		return out, err
	}
	if x, ok := porID["sin-sucursal"]; ok && (math.Abs(x.Total) >= 0.005 || x.Cantidad != 0) {
		sucursales = append(sucursales, suc{"sin-sucursal", "Sin sucursal"})
	}
	for _, b := range sucursales {
		x := porID[b.id]
		c := SucursalComparada{ID: b.id, Nombre: b.nombre, Total: x.Total, Operaciones: x.Cantidad, NetoVenta: x.NetoVenta,
			NetoCosteado: x.NetoCosteado, Fuertes: []ProductoVendido{}}
		if x.Cantidad > 0 {
			c.Ticket = jsmath.Redondear2(x.Total / x.Cantidad)
		}
		if x.Costo != nil {
			m := float64(x.NetoCosteado - *x.Costo)
			c.Margen = &m
		}
		if suma > 0 {
			c.Participa = float64(x.Total*100) / suma
		}
		if b.id != "sin-sucursal" {
			ff := f
			ff.Sucursal = b.id
			w, a := condiciones(p, ff)
			fuertes, err := s.filasDelCorte(ctx, "producto", w, a)
			if err != nil {
				return out, err
			}
			for _, r := range fuertes {
				if len(c.Fuertes) == 5 {
					break
				}
				if r.Total <= 0.005 {
					continue
				}
				c.Fuertes = append(c.Fuertes, ProductoVendido{VariantID: r.Clave, Producto: r.Etiqueta, Medida: r.Detalle,
					Unidades: r.Cantidad, Total: r.Total})
			}
		}
		out.Sucursales = append(out.Sucursales, c)
	}
	return out, nil
}

// CsvComparacionDeSucursales es la comparación para Excel: una columna por
// sucursal, como en la pantalla, y debajo los cinco productos fuertes de
// cada una.
func CsvComparacionDeSucursales(c ComparacionDeSucursales) string {
	numero := func(v float64) string { return csvexcel.NumeroCsv(v, 2) }
	tx := csvexcel.Texto
	fila := func(etiqueta string, valor func(SucursalComparada) string) string {
		celdas := []string{tx(etiqueta)}
		for _, s := range c.Sucursales {
			celdas = append(celdas, valor(s))
		}
		return strings.Join(celdas, ";")
	}
	lineas := []string{fila(c.Periodo, func(s SucursalComparada) string { return tx(s.Nombre) }),
		fila("Vendido con IVA", func(s SucursalComparada) string { return numero(s.Total) }),
		fila("Operaciones", func(s SucursalComparada) string { return csvexcel.EnteroCsv(s.Operaciones) }),
		fila("Ticket promedio", func(s SucursalComparada) string { return numero(s.Ticket) }),
		fila("Vendido sin IVA", func(s SucursalComparada) string { return numero(s.NetoVenta) }),
		fila("Margen", func(s SucursalComparada) string {
			if s.Margen == nil {
				return ""
			}
			return numero(*s.Margen)
		}),
		fila("Participación %", func(s SucursalComparada) string { return numero(s.Participa) }),
	}
	for i := 0; i < 5; i++ {
		lineas = append(lineas, fila("Producto fuerte "+string(rune('1'+i)), func(s SucursalComparada) string {
			if i >= len(s.Fuertes) {
				return ""
			}
			f := s.Fuertes[i]
			nombre := f.Producto
			if f.Medida != nil && *f.Medida != "" {
				nombre += " · " + *f.Medida
			}
			return tx(nombre + " (" + csvexcel.NumeroCsv(f.Total, 2) + ")")
		}))
	}
	return "\ufeff" + strings.Join(lineas, "\r\n") + "\r\n"
}
