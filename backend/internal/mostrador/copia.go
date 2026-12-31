package mostrador

import (
	"context"
	"mjbj/internal/atributos"
	"strings"
	"time"

	"mjbj/internal/jsmath"
	"mjbj/internal/ventas"
)

// La copia local del mostrador para trabajar sin internet
// (lib/dal/admin/mostrador-offline.ts): variantes, precios de las listas
// alcanzables, stock y padrón de clientes, completos o desde un momento.

// margen hacia atrás del generadoAt: una fila escrita mientras corría la
// consulta no puede caer en el hueco entre dos deltas.
const margen = 5 * time.Second

// FechaJS es Date.prototype.toISOString: UTC con milisegundos.
func FechaJS(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

// LeerDesde es el ?desde= de un delta: nil (todo) si no vino o no es una fecha.
func LeerDesde(crudo string) *time.Time {
	if crudo == "" {
		return nil
	}
	for _, f := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02T15:04:05.000", "2006-01-02"} {
		var t time.Time
		var err error
		if f == time.RFC3339Nano {
			t, err = time.Parse(f, crudo)
		} else if f == "2006-01-02" {
			t, err = time.Parse(f, crudo) // solo la fecha: UTC, como new Date("AAAA-MM-DD")
		} else {
			t, err = time.ParseInLocation(f, crudo, time.UTC) // Next corre en UTC
		}
		if err == nil {
			t = t.Truncate(time.Millisecond)
			return &t
		}
	}
	return nil
}

// VarianteDeLaCopia es una variante de la copia.
type VarianteDeLaCopia struct {
	VariantID      string  `json:"variantId"`
	Sku            string  `json:"sku"`
	Producto       string  `json:"producto"`
	Medida         string  `json:"medida"`
	Unidad         string  `json:"unidad"`
	Marca          *string `json:"marca"`
	Categoria      string  `json:"categoria"`
	SortOrder      int     `json:"sortOrder"`
	LargoMm        *int    `json:"largoMm"`
	AnchoMm        *int    `json:"anchoMm"`
	FormaDeVenta   string  `json:"formaDeVenta"`
	PrecioMediaPct float64 `json:"precioMediaPct"`
	// Fracciones: las que vende además de la entera, para ofrecerlas sin
	// conexión igual que con ella.
	Fracciones []string `json:"fracciones,omitempty"`
	Busqueda   string   `json:"busqueda"`
	// CodigoBarras: el lector escribe el número entero y la copia local
	// lo encuentra sin servidor (casos de la cuarta tanda, 76).
	CodigoBarras *string `json:"codigoBarras,omitempty"`
}

// PrecioDeLaCopia es un precio de una lista.
type PrecioDeLaCopia struct {
	PriceListID string  `json:"priceListId"`
	VariantID   string  `json:"variantId"`
	Precio      float64 `json:"precio"`
	// PrecioAnterior y OfertaHasta son los de una oferta vigente, para
	// tachar el de antes también con la copia local (M2S2-030): el buscador
	// saca el precio de la copia aunque haya conexión, y sin esto la oferta
	// no se veía en el mostrador.
	PrecioAnterior *float64 `json:"precioAnterior,omitempty"`
	OfertaHasta    *string  `json:"ofertaHasta,omitempty"`
}

// StockDeLaCopia es lo que hay de una variante en una sucursal.
type StockDeLaCopia struct {
	BranchID  string  `json:"branchId"`
	VariantID string  `json:"variantId"`
	Qty       float64 `json:"qty"`
}

// ListaDeLaCopia es una lista alcanzable.
type ListaDeLaCopia struct {
	ID        string `json:"id"`
	Nombre    string `json:"nombre"`
	EsGeneral bool   `json:"esGeneral"`
}

// CopiaDelMostrador es la respuesta de GET /api/mostrador/catalogo.
type CopiaDelMostrador struct {
	Variantes  []VarianteDeLaCopia `json:"variantes"`
	Precios    []PrecioDeLaCopia   `json:"precios"`
	Stock      []StockDeLaCopia    `json:"stock"`
	Listas     []ListaDeLaCopia    `json:"listas"`
	Bajas      []string            `json:"bajas"`
	GeneradoAt string              `json:"generadoAt"`
}

func unir(partes ...*string) string {
	var xs []string
	for _, p := range partes {
		if p != nil && *p != "" {
			xs = append(xs, *p)
		}
	}
	return strings.Join(xs, " ")
}

// Copia es copiaDelMostrador.
func (s *Servicio) Copia(ctx context.Context, desde *time.Time) (CopiaDelMostrador, error) {
	generado := s.ahora().Add(-margen)
	c := CopiaDelMostrador{Variantes: []VarianteDeLaCopia{}, Precios: []PrecioDeLaCopia{}, Stock: []StockDeLaCopia{}, Listas: []ListaDeLaCopia{}, Bajas: []string{}, GeneradoAt: FechaJS(generado)}

	// Con `desde`, «lo que cambió» se busca por los índices de updated_at
	// (00168) de cada tabla por separado y se junta: un OR entre las dos
	// tablas del JOIN no puede usar ninguno y recorría las variantes enteras
	// en cada caja, cada diez minutos, aunque no hubiera cambiado nada. Y son
	// dos consultas y no una con «$1 IS NULL OR …»: el plan genérico de una
	// sentencia preparada no sabe si $1 es nulo y no usa el índice.
	cambiadas := "true"
	var args []any
	if desde != nil {
		cambiadas = `v.id IN (SELECT id FROM product_variants WHERE updated_at > $1
		  UNION SELECT pv.id FROM product_variants pv JOIN products pp ON pp.id = pv.product_id WHERE pp.updated_at > $1)`
		args = append(args, *desde)
	}
	filas, err := s.pool.Query(ctx, `
		SELECT v.id, v.sku, p.name, v.label, p.unit::text, p.brand, c.name, v.sort_order, v.largo_mm, v.ancho_mm,
		       p.forma_de_venta::text, p.precio_media_pct, p.fracciones,
		       coalesce(v.espesor_exacto_mm, v.espesor_mm)::float8, v.material, v.color, v.terminacion, v.calidad, v.valor_libre,
		       nullif(btrim(v.codigo_barras), '')
		FROM product_variants v JOIN products p ON p.id = v.product_id JOIN categories c ON c.id = p.category_id
		WHERE v.active = true AND p.active = true AND `+cambiadas+`
		ORDER BY v.sort_order`, args...)
	if err != nil {
		return c, err
	}
	for filas.Next() {
		var v VarianteDeLaCopia
		var pct jsmath.Num
		var at atributos.Valores
		var material, color, terminacion, calidad, libre *string
		if err := filas.Scan(&v.VariantID, &v.Sku, &v.Producto, &v.Medida, &v.Unidad, &v.Marca, &v.Categoria, &v.SortOrder,
			&v.LargoMm, &v.AnchoMm, &v.FormaDeVenta, &pct, &v.Fracciones, &at.EspesorMm, &material, &color, &terminacion, &calidad, &libre, &v.CodigoBarras); err != nil {
			filas.Close()
			return c, err
		}
		v.PrecioMediaPct = pct.F()
		at.Material, at.Color, at.Terminacion, at.Calidad, at.Libre = sinNulo(material), sinNulo(color), sinNulo(terminacion), sinNulo(calidad), sinNulo(libre)
		// Con los atributos (00490): «melamina 18 blanca» la encuentra
		// aunque la etiqueta no diga el color.
		buscable := atributos.Buscable(at)
		v.Busqueda = ventas.Normalizar(unir(&v.Producto, &v.Medida, &v.Sku, v.Marca, &v.Categoria, &buscable))
		c.Variantes = append(c.Variantes, v)
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return c, err
	}

	if desde != nil {
		filas, err := s.pool.Query(ctx, `
			SELECT v.id FROM product_variants v JOIN products p ON p.id = v.product_id
			WHERE (v.active = false OR p.active = false) AND `+cambiadas, args...)
		if err != nil {
			return c, err
		}
		for filas.Next() {
			var id string
			if err := filas.Scan(&id); err != nil {
				filas.Close()
				return c, err
			}
			c.Bajas = append(c.Bajas, id)
		}
		filas.Close()
		if err := filas.Err(); err != nil {
			return c, err
		}
	}

	filas, err = s.pool.Query(ctx, `
		SELECT DISTINCT l.id, l.name, l.is_default FROM price_lists l LEFT JOIN customers c ON c.price_list_id = l.id
		WHERE l.active = true AND (l.is_default = true OR c.id IS NOT NULL)`)
	if err != nil {
		return c, err
	}
	var ids []string
	for filas.Next() {
		var l ListaDeLaCopia
		if err := filas.Scan(&l.ID, &l.Nombre, &l.EsGeneral); err != nil {
			filas.Close()
			return c, err
		}
		c.Listas = append(c.Listas, l)
		ids = append(ids, l.ID)
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return c, err
	}

	if len(ids) > 0 {
		cambiados := ""
		args := []any{ids}
		if desde != nil {
			cambiados = " AND updated_at > $2"
			args = append(args, *desde)
		}
		filas, err := s.pool.Query(ctx, `
			SELECT price_list_id, variant_id, price,
			       CASE WHEN oferta_hasta > now() THEN precio_anterior END, CASE WHEN oferta_hasta > now() THEN oferta_hasta END
			FROM price_list_items
			WHERE price_list_id = ANY($1::uuid[])`+cambiados, args...)
		if err != nil {
			return c, err
		}
		for filas.Next() {
			var p PrecioDeLaCopia
			var precio jsmath.Num
			var anterior *jsmath.Num
			var hasta *time.Time
			if err := filas.Scan(&p.PriceListID, &p.VariantID, &precio, &anterior, &hasta); err != nil {
				filas.Close()
				return c, err
			}
			p.Precio = precio.F()
			if anterior != nil && hasta != nil {
				a := anterior.F()
				h := FechaJS(*hasta)
				p.PrecioAnterior, p.OfertaHasta = &a, &h
			}
			c.Precios = append(c.Precios, p)
		}
		filas.Close()
		if err := filas.Err(); err != nil {
			return c, err
		}
	}

	// Lo disponible (físico − reservado), como en el buscador en línea
	// (H023). Una reserva nueva o liberada no toca inventory.updated_at: el
	// delta también trae las variantes cuyas reservas cambiaron.
	stockCambiado := ""
	if desde != nil {
		stockCambiado = ` AND (i.updated_at > $1 OR EXISTS (SELECT 1 FROM stock_reservations r WHERE r.variant_id = i.variant_id
		  AND r.branch_id = i.branch_id AND (r.created_at > $1 OR r.resuelto_at > $1)))`
	}
	filas, err = s.pool.Query(ctx, `
		SELECT i.branch_id, i.variant_id,
		       -- El reservado de inventory, el mismo que Stock y el buscador.
		       greatest(i.qty - coalesce(i.reservado, 0), 0)
		FROM inventory i JOIN branches b ON b.id = i.branch_id
		WHERE b.active = true`+stockCambiado, args...)
	if err != nil {
		return c, err
	}
	defer filas.Close()
	for filas.Next() {
		var x StockDeLaCopia
		var qty jsmath.Num
		if err := filas.Scan(&x.BranchID, &x.VariantID, &qty); err != nil {
			return c, err
		}
		x.Qty = qty.F()
		c.Stock = append(c.Stock, x)
	}
	return c, filas.Err()
}

// ClienteDeLaCopia es un cliente del padrón local.
type ClienteDeLaCopia struct {
	ID            string  `json:"id"`
	Nombre        string  `json:"nombre"`
	RazonSocial   *string `json:"razonSocial"`
	Cuit          *string `json:"cuit"`
	CondicionIva  string  `json:"condicionIva"`
	PriceListID   *string `json:"priceListId"`
	Estado        string  `json:"estado"`
	LimiteCredito float64 `json:"limiteCredito"`
	// Sin conexión la pantalla no deja elegir cuenta corriente para la
	// cuenta bloqueada ni sin límite: la cola rechaza la bloqueada cuando
	// la mercadería ya salió (revisión del carril F).
	CuentaBloqueada bool   `json:"cuentaBloqueada"`
	Busqueda        string `json:"busqueda"`
}

// PadronDelMostrador es la respuesta de GET /api/mostrador/clientes.
type PadronDelMostrador struct {
	Clientes   []ClienteDeLaCopia `json:"clientes"`
	GeneradoAt string             `json:"generadoAt"`
}

// Padron es clientesDelMostrador.
func (s *Servicio) Padron(ctx context.Context, desde *time.Time) (PadronDelMostrador, error) {
	p := PadronDelMostrador{Clientes: []ClienteDeLaCopia{}, GeneradoAt: FechaJS(s.ahora().Add(-margen))}
	cambiados := ""
	var args []any
	if desde != nil {
		cambiados = " AND updated_at > $1"
		args = append(args, *desde)
	}
	filas, err := s.pool.Query(ctx, `
		SELECT id, nombre, razon_social, cuit, condicion_iva::text, price_list_id, estado::text, limite_credito, cuenta_bloqueada
		FROM customers WHERE active = true`+cambiados+`
		ORDER BY nombre`, args...)
	if err != nil {
		return p, err
	}
	defer filas.Close()
	for filas.Next() {
		var c ClienteDeLaCopia
		var lim jsmath.Num
		if err := filas.Scan(&c.ID, &c.Nombre, &c.RazonSocial, &c.Cuit, &c.CondicionIva, &c.PriceListID, &c.Estado, &lim, &c.CuentaBloqueada); err != nil {
			return p, err
		}
		c.LimiteCredito = lim.F()
		c.Busqueda = ventas.Normalizar(unir(&c.Nombre, c.RazonSocial, c.Cuit))
		p.Clientes = append(p.Clientes, c)
	}
	return p, filas.Err()
}

func sinNulo(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
