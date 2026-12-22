// Package mayorista es Moldava al por mayor (casos de la cuarta tanda,
// 66–68): las listas mayoristas con su pedido mínimo, el catálogo de Moldava
// que ve el revendedor desde su cuenta, su pedido (que llega al panel
// marcado como mayorista) y el PDF de precios de Moldava con la lista que
// corresponda, para bajarlo o mandarlo.
//
// El revendedor no pasa por la tienda: con la tienda apagada igual pide,
// porque su precio no es público (lo ve solo quien tiene la lista en su
// ficha) y el pedido no se cobra en línea, se arregla con la maderera.
package mayorista

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"mjbj/internal/auth"
	"mjbj/internal/avisos"
	"mjbj/internal/bitacora"
	"mjbj/internal/checkout"
	"mjbj/internal/cola"
	"mjbj/internal/formato"
	"mjbj/internal/jsmath"
	"mjbj/internal/numeracion"
	"mjbj/internal/plataforma"
	"mjbj/internal/reservas"
	"mjbj/internal/sqlc"
	"mjbj/internal/ventas"
)

// Categoria es la de Moldava en el catálogo (lib/catalogo/moldava.ts).
const Categoria = "molduras"

// sucursalDeMoldava es de donde sale Moldava: el aserradero tiene la línea
// completa (lib/sucursales.ts).
const sucursalDeMoldava = "aserradero"

// Servicio es lo mayorista.
type Servicio struct {
	pool  *pgxpool.Pool
	q     *sqlc.Queries
	log   *slog.Logger
	ahora func() time.Time
	// avisos y sitio: mandar la lista por correo (ConCorreo).
	avisos *avisos.Servicio
	sitio  string
}

// Nuevo arma el servicio.
func Nuevo(pool *pgxpool.Pool, log *slog.Logger) *Servicio {
	return &Servicio{pool: pool, q: sqlc.New(pool), log: log, ahora: time.Now}
}

func invalido(campo, msj string) error { return plataforma.Invalido(map[string]string{campo: msj}) }

// Revendedor es un cliente con una lista mayorista.
type Revendedor struct {
	ID        string  `json:"id"`
	Nombre    string  `json:"nombre"`
	Telefono  *string `json:"telefono"`
	Email     *string `json:"email"`
	Ciudad    *string `json:"direccion"`
	ConCuenta bool    `json:"conCuenta"`
}

// Lista es una lista mayorista con quiénes la tienen.
type Lista struct {
	ID           string       `json:"id"`
	Nombre       string       `json:"nombre"`
	Porcentaje   *float64     `json:"porcentaje"`
	PedidoMinimo float64      `json:"pedidoMinimo"`
	Revendedores []Revendedor `json:"revendedores"`
}

// Panel es la pantalla Mayoristas: las listas mayoristas y los clientes que
// todavía no tienen una, para sumarlos.
type Panel struct {
	Listas []Lista `json:"listas"`
	// Pedidos son los últimos pedidos mayoristas.
	Pedidos []PedidoMayorista `json:"pedidos"`
}

// PedidoMayorista es un renglón de los últimos pedidos.
type PedidoMayorista struct {
	ID      string  `json:"id"`
	Numero  string  `json:"numero"`
	Cliente string  `json:"cliente"`
	Total   float64 `json:"total"`
	Estado  string  `json:"estado"`
	Fecha   string  `json:"fecha"`
}

// DelPanel lee la pantalla.
func (s *Servicio) DelPanel(ctx context.Context) (Panel, error) {
	p := Panel{Listas: []Lista{}, Pedidos: []PedidoMayorista{}}
	filas, err := s.pool.Query(ctx, `
		SELECT id::text, name, porcentaje_sobre_general::float8, coalesce(pedido_minimo, 0)::float8
		FROM price_lists WHERE mayorista AND active ORDER BY name`)
	if err != nil {
		return p, err
	}
	listas, err := pgx.CollectRows(filas, func(r pgx.CollectableRow) (Lista, error) {
		var l Lista
		err := r.Scan(&l.ID, &l.Nombre, &l.Porcentaje, &l.PedidoMinimo)
		l.Revendedores = []Revendedor{}
		return l, err
	})
	if err != nil {
		return p, err
	}
	for i := range listas {
		filas, err := s.pool.Query(ctx, `
			SELECT id::text, nombre, telefono, email, direccion, user_id IS NOT NULL
			FROM customers WHERE price_list_id = $1 AND active ORDER BY nombre`, listas[i].ID)
		if err != nil {
			return p, err
		}
		listas[i].Revendedores, err = pgx.CollectRows(filas, func(r pgx.CollectableRow) (Revendedor, error) {
			var c Revendedor
			err := r.Scan(&c.ID, &c.Nombre, &c.Telefono, &c.Email, &c.Ciudad, &c.ConCuenta)
			return c, err
		})
		if err != nil {
			return p, err
		}
	}
	p.Listas = listas
	filas, err = s.pool.Query(ctx, `
		SELECT o.id::text, o.numero, coalesce(c.nombre, o.contacto_nombre, ''), o.total::float8, o.estado::text,
		       to_char(o.created_at AT TIME ZONE 'America/Argentina/Buenos_Aires', 'YYYY-MM-DD')
		FROM orders o LEFT JOIN customers c ON c.id = o.customer_id
		WHERE o.mayorista ORDER BY o.created_at DESC LIMIT 20`)
	if err != nil {
		return p, err
	}
	p.Pedidos, err = pgx.CollectRows(filas, func(r pgx.CollectableRow) (PedidoMayorista, error) {
		var x PedidoMayorista
		err := r.Scan(&x.ID, &x.Numero, &x.Cliente, &x.Total, &x.Estado, &x.Fecha)
		return x, err
	})
	return p, err
}

// FormLista es el alta o el cambio de una lista mayorista.
type FormLista struct {
	Nombre       string
	Porcentaje   *float64
	PedidoMinimo float64
}

var noLetras = regexp.MustCompile(`[^a-z0-9]+`)

func slugDe(nombre string) string {
	r := strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ñ", "n", "ü", "u")
	s := noLetras.ReplaceAllString(r.Replace(strings.ToLower(nombre)), "-")
	return strings.Trim(s, "-")
}

func (f *FormLista) validar() error {
	f.Nombre = strings.TrimSpace(f.Nombre)
	if f.Nombre == "" {
		return invalido("nombre", "Poné un nombre.")
	}
	if len([]rune(f.Nombre)) > 60 {
		return invalido("nombre", "Hasta 60 letras.")
	}
	if f.Porcentaje != nil {
		p := *f.Porcentaje
		if math.IsNaN(p) || p < -50 || p > 100 {
			return invalido("porcentaje", "Entre −50 % y +100 % sobre la general.")
		}
		if p == 0 {
			f.Porcentaje = nil
		}
	}
	if math.IsNaN(f.PedidoMinimo) || f.PedidoMinimo < 0 || f.PedidoMinimo > 1e9 {
		return invalido("pedidoMinimo", "El pedido mínimo no puede ser negativo.")
	}
	return nil
}

// CrearLista da de alta una lista mayorista.
func (s *Servicio) CrearLista(ctx context.Context, ses *auth.Sesion, f FormLista) (string, error) {
	if err := f.validar(); err != nil {
		return "", err
	}
	slug := "mayorista-" + slugDe(f.Nombre)
	var id string
	err := s.pool.QueryRow(ctx, `
		INSERT INTO price_lists (slug, name, mayorista, pedido_minimo, porcentaje_sobre_general)
		VALUES ($1, $2, true, $3::numeric, $4::numeric)
		ON CONFLICT (slug) DO NOTHING RETURNING id::text`,
		slug, f.Nombre, jsmath.Fijo2(f.PedidoMinimo), porcentaje(f.Porcentaje)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", invalido("nombre", "Ya hay una lista con ese nombre.")
	}
	if err != nil {
		return "", err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaCrear, "lista_precios", id, "Creó la lista mayorista "+f.Nombre, nil)
	return id, nil
}

func porcentaje(p *float64) *string {
	if p == nil {
		return nil
	}
	t := jsmath.Fijo2(*p)
	return &t
}

// GuardarLista cambia el nombre, el porcentaje o el pedido mínimo.
func (s *Servicio) GuardarLista(ctx context.Context, ses *auth.Sesion, id string, f FormLista) error {
	if err := f.validar(); err != nil {
		return err
	}
	t, err := s.pool.Exec(ctx, `
		UPDATE price_lists SET name = $2, pedido_minimo = $3::numeric, porcentaje_sobre_general = $4::numeric
		WHERE id = $1 AND mayorista`, id, f.Nombre, jsmath.Fijo2(f.PedidoMinimo), porcentaje(f.Porcentaje))
	if err != nil {
		return err
	}
	if t.RowsAffected() == 0 {
		return plataforma.NuevoProblema(404, "Esa lista no existe o no es mayorista.")
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "lista_precios", id,
		"Cambió la lista mayorista "+f.Nombre+": mínimo "+formato.Precio(f.PedidoMinimo), nil)
	return nil
}

// listaDe es la lista de precios que se usa para un cliente o una lista.
type listaDe struct {
	ID        string
	Nombre    string
	Factor    float64
	GeneralID string
	Minimo    float64
	Mayorista bool
}

const leerLista = `
	SELECT l.id::text, l.name, l.porcentaje_sobre_general, coalesce(l.pedido_minimo, 0)::float8, l.mayorista,
	       (SELECT id::text FROM price_lists WHERE is_default LIMIT 1)
	FROM price_lists l WHERE l.id = $1`

func (s *Servicio) lista(ctx context.Context, id string) (*listaDe, error) {
	var l listaDe
	var pct *jsmath.Num
	var general *string
	err := s.pool.QueryRow(ctx, leerLista, id).Scan(&l.ID, &l.Nombre, &pct, &l.Minimo, &l.Mayorista, &general)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	l.Factor = factor(pct)
	if general != nil {
		l.GeneralID = *general
	} else {
		l.GeneralID = l.ID
	}
	return &l, nil
}

// factor es catalogo.FactorDeLista: el multiplicador de una lista derivada,
// acotado a la mitad y el doble.
func factor(p *jsmath.Num) float64 {
	if p == nil || float64(*p) == 0 {
		return 1
	}
	return min(max(1+float64(*p)/100, 0.5), 2)
}

// Producto es una medida de Moldava con el precio de la lista.
type Producto struct {
	VarianteID string   `json:"varianteId"`
	Sku        string   `json:"sku"`
	Producto   string   `json:"producto"`
	Medida     string   `json:"medida"`
	Rubro      string   `json:"rubro"`
	Unidad     string   `json:"unidad"`
	Imagen     *string  `json:"imagen"`
	Precio     *float64 `json:"precio"`
}

// Los productos de Moldava con el precio de la lista: el propio o el
// general por el factor (como FilasDeMiLista). Sin precio, «a consultar».
const productosDeMoldava = `
SELECT v.id::text, v.sku, p.name, v.label, coalesce(sc.name, c.name), p.unit::text,
       (SELECT url FROM product_images i WHERE i.product_id = p.id ORDER BY i.sort_order LIMIT 1),
       coalesce(pr.price, round((g.price * $1::numeric)::numeric, 2))::float8
FROM product_variants v
JOIN products p ON p.id = v.product_id
JOIN categories c ON c.id = p.category_id
LEFT JOIN subcategories sc ON sc.id = p.subcategory_id
LEFT JOIN price_list_items pr ON pr.variant_id = v.id AND pr.price_list_id = $2::uuid
LEFT JOIN price_list_items g ON g.variant_id = v.id AND g.price_list_id = $3::uuid
WHERE p.active AND v.active AND c.slug = $4
ORDER BY coalesce(sc.sort_order, 0), coalesce(sc.name, ''), p.name, v.sort_order, v.created_at, v.id`

func (s *Servicio) productos(ctx context.Context, l *listaDe) ([]Producto, error) {
	filas, err := s.pool.Query(ctx, productosDeMoldava, jsmath.Num(l.Factor), l.ID, l.GeneralID, Categoria)
	if err != nil {
		return nil, err
	}
	ps, err := pgx.CollectRows(filas, func(r pgx.CollectableRow) (Producto, error) {
		var p Producto
		err := r.Scan(&p.VarianteID, &p.Sku, &p.Producto, &p.Medida, &p.Rubro, &p.Unidad, &p.Imagen, &p.Precio)
		if p.Precio != nil && *p.Precio <= 0 {
			p.Precio = nil
		}
		return p, err
	})
	if ps == nil {
		ps = []Producto{}
	}
	return ps, err
}

// cliente es la ficha del revendedor que pide.
type cliente struct {
	ID        string
	Nombre    string
	Email     *string
	Telefono  *string
	Direccion *string
	ListaID   *string
}

// ErrNoEsMayorista es lo que ve quien entra a /mayorista sin una lista
// mayorista en su ficha.
var ErrNoEsMayorista = plataforma.NuevoProblema(404, "Tu cuenta no tiene precios mayoristas. Escribinos y te damos de alta.")

func (s *Servicio) clienteDeLaSesion(ctx context.Context, ses *auth.Sesion) (*cliente, *listaDe, error) {
	// La cuenta para la que actúa (auth/cuenta.go): la lista mayorista la
	// ve quien puede ver los precios de la cuenta.
	cuenta, err := auth.ClienteDeLaSesion(ctx, s.pool, ses, auth.VerPrecios)
	if err != nil {
		return nil, nil, err
	}
	if cuenta == nil {
		return nil, nil, ErrNoEsMayorista
	}
	var c cliente
	err = s.pool.QueryRow(ctx, `
		SELECT c.id::text, c.nombre, coalesce(c.email, u.email), c.telefono, c.direccion, c.price_list_id::text
		FROM customers c LEFT JOIN "user" u ON u.id = c.user_id
		WHERE c.id = $1 AND c.active`, *cuenta).
		Scan(&c.ID, &c.Nombre, &c.Email, &c.Telefono, &c.Direccion, &c.ListaID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && c.ListaID == nil) {
		return nil, nil, ErrNoEsMayorista
	}
	if err != nil {
		return nil, nil, err
	}
	l, err := s.lista(ctx, *c.ListaID)
	if err != nil {
		return nil, nil, err
	}
	if l == nil || !l.Mayorista {
		return nil, nil, ErrNoEsMayorista
	}
	return &c, l, nil
}

// Catalogo es lo que ve el revendedor.
type Catalogo struct {
	Lista        string     `json:"lista"`
	PedidoMinimo float64    `json:"pedidoMinimo"`
	Cliente      string     `json:"cliente"`
	Direccion    *string    `json:"direccion"`
	Productos    []Producto `json:"productos"`
}

// CatalogoDe es el catálogo de Moldava con los precios del revendedor.
func (s *Servicio) CatalogoDe(ctx context.Context, ses *auth.Sesion) (Catalogo, error) {
	c, l, err := s.clienteDeLaSesion(ctx, ses)
	if err != nil {
		return Catalogo{}, err
	}
	ps, err := s.productos(ctx, l)
	if err != nil {
		return Catalogo{}, err
	}
	return Catalogo{Lista: l.Nombre, PedidoMinimo: l.Minimo, Cliente: c.Nombre, Direccion: c.Direccion, Productos: ps}, nil
}

// Renglon es una medida pedida.
type Renglon struct {
	VarianteID string
	Cantidad   float64
}

// FormPedido es el pedido del revendedor.
type FormPedido struct {
	Renglones []Renglon
	Entrega   string // "envio" (en la gira) o "retiro"
	Direccion string
	Notas     string
}

// Pedido es lo que vuelve al pedir.
type Pedido struct {
	ID     string  `json:"id"`
	Numero string  `json:"numero"`
	Total  float64 `json:"total"`
}

// Pedir arma el pedido mayorista: los precios salen de la lista de la ficha
// (nunca del pedido), el total tiene que llegar al mínimo y la mercadería
// queda reservada, como cualquier pedido.
func (s *Servicio) Pedir(ctx context.Context, ses *auth.Sesion, f FormPedido) (Pedido, error) {
	c, l, err := s.clienteDeLaSesion(ctx, ses)
	if err != nil {
		return Pedido{}, err
	}
	if cuenta, err := auth.CuentaDe(ctx, s.pool, ses); err != nil {
		return Pedido{}, err
	} else if !cuenta.Puede(auth.HacerPedidos) {
		return Pedido{}, auth.ErrSinPermiso
	}
	if len(f.Renglones) == 0 {
		return Pedido{}, invalido("renglones", "Elegí al menos un producto.")
	}
	if len(f.Renglones) > 300 {
		return Pedido{}, invalido("renglones", "Son demasiados renglones para un pedido.")
	}
	f.Direccion, f.Notas = strings.TrimSpace(f.Direccion), strings.TrimSpace(f.Notas)
	if len([]rune(f.Notas)) > 1000 {
		return Pedido{}, invalido("notas", "Hasta 1000 letras.")
	}
	if f.Entrega != "retiro" {
		f.Entrega = "envio"
		if f.Direccion == "" && c.Direccion != nil {
			f.Direccion = strings.TrimSpace(*c.Direccion)
		}
		if f.Direccion == "" {
			return Pedido{}, invalido("direccion", "Decinos a dónde lo llevamos.")
		}
		if len([]rune(f.Direccion)) > 300 {
			return Pedido{}, invalido("direccion", "Hasta 300 letras.")
		}
	}
	ps, err := s.productos(ctx, l)
	if err != nil {
		return Pedido{}, err
	}
	porID := make(map[string]Producto, len(ps))
	for _, p := range ps {
		porID[p.VarianteID] = p
	}
	type linea struct {
		p        Producto
		cantidad float64
	}
	var lineas []linea
	vistos := map[string]bool{}
	var total float64
	for _, r := range f.Renglones {
		p, ok := porID[r.VarianteID]
		if !ok {
			return Pedido{}, invalido("renglones", "Uno de los productos ya no está en el catálogo: actualizá la página.")
		}
		if p.Precio == nil {
			return Pedido{}, invalido("renglones", p.Producto+" "+p.Medida+" no tiene precio: consultanos.")
		}
		if vistos[r.VarianteID] {
			return Pedido{}, invalido("renglones", p.Producto+" está dos veces.")
		}
		vistos[r.VarianteID] = true
		if math.IsNaN(r.Cantidad) || r.Cantidad <= 0 || r.Cantidad > 100000 || r.Cantidad != math.Trunc(r.Cantidad) {
			return Pedido{}, invalido("renglones", "La cantidad de "+p.Producto+" tiene que ser un número entero.")
		}
		lineas = append(lineas, linea{p, r.Cantidad})
		total = jsmath.Redondear2(float64(total + ventas.ACentavos(float64(r.Cantidad**p.Precio))))
	}
	if total < l.Minimo {
		// Lo que falta, redondeado para arriba: «te faltan $ 0» no dice nada.
		falta := math.Max(math.Ceil(float64(l.Minimo-total)), 1)
		return Pedido{}, invalido("renglones", "El pedido mínimo es "+formato.Precio(l.Minimo)+": te faltan "+formato.Precio(falta)+".")
	}

	var out Pedido
	out.Total = total
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		numero, err := numeracion.Pedido(ctx, tx)
		if err != nil {
			return err
		}
		out.Numero = numero
		var direccion *string
		if f.Entrega == "envio" {
			direccion = &f.Direccion
		}
		var notas *string
		if f.Notas != "" {
			notas = &f.Notas
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO orders (numero, customer_id, contacto_nombre, contacto_email, contacto_telefono, branch_id, estado, origen,
			                    tipo_entrega, direccion_entrega, subtotal, total, estado_pago, notas, created_by_user_id, mayorista, persona_user_id)
			VALUES ($1, $2, $3, $4, $5, coalesce((SELECT id FROM branches WHERE slug = $6 AND active), (SELECT id FROM branches WHERE active ORDER BY sort_order LIMIT 1)), 'pendiente', 'tienda',
			        $7::tipo_entrega, $8, $9::numeric, $9::numeric, 'pendiente', $10, $11, true,
			        (SELECT cp.user_id FROM customer_people cp WHERE cp.customer_id = $2::uuid AND cp.user_id = $11::text))
			RETURNING id::text`,
			numero, c.ID, c.Nombre, c.Email, c.Telefono, sucursalDeMoldava, f.Entrega, direccion, jsmath.Fijo2(total),
			notas, ses.UserID).Scan(&out.ID); err != nil {
			return err
		}
		variantes := make([]string, len(lineas))
		conPres := make([]reservas.LineaConPresentacion, len(lineas))
		for i, l := range lineas {
			v := l.p.VarianteID
			variantes[i] = v
			conPres[i] = reservas.LineaConPresentacion{VariantID: &v}
		}
		costos, err := reservas.CostosParaCongelar(ctx, tx, variantes)
		if err != nil {
			return err
		}
		factores, err := reservas.FactoresDeStock(ctx, tx, conPres)
		if errors.Is(err, ventas.ErrSinMedidas) {
			return invalido("renglones", err.Error())
		}
		if err != nil {
			return err
		}
		for i, l := range lineas {
			var costo, alicuota *string
			if k, ok := costos[l.p.VarianteID]; ok {
				costo = reservas.CostoPorUnidadDeVenta(k.CostoUnitario, factores[i].StockPorUnidad)
				a := k.AlicuotaIva
				alicuota = &a
			}
			desc := l.p.Producto
			if l.p.Medida != "" {
				desc += " — " + l.p.Medida
			}
			precio := *l.p.Precio
			if _, err := tx.Exec(ctx, `
				INSERT INTO order_items (order_id, variant_id, descripcion, unidad, cantidad, precio_unitario, subtotal,
				                         stock_por_unidad, costo_unitario, alicuota_iva, orden, precio_lista)
				VALUES ($1, $2, $3, $4, $5::numeric, $6::numeric, $7::numeric, $8::numeric, $9::numeric, $10::numeric, $11, $6::numeric)`,
				out.ID, l.p.VarianteID, desc, l.p.Unidad, jsmath.Fijo2(l.cantidad), jsmath.Fijo2(precio),
				jsmath.Fijo2(ventas.ACentavos(float64(l.cantidad*precio))), jsmath.Texto(factores[i].StockPorUnidad),
				costo, alicuota, i); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO order_status_history (order_id, estado, nota, created_by_user_id) VALUES ($1, 'pendiente', 'Pedido mayorista hecho por el revendedor', $2)`,
			out.ID, ses.UserID); err != nil {
			return err
		}
		if err := reservas.ReservarPedido(ctx, tx, out.ID); err != nil {
			return err
		}
		// El acuse al revendedor y la venta nueva al panel, como la tienda.
		_, err = cola.Encolar(ctx, sqlc.New(tx), checkout.TrabajoPedidoRecibido, map[string]string{"orderId": out.ID}, time.Time{})
		return err
	})
	if err != nil {
		return Pedido{}, err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaCrear, "pedido", out.ID,
		"Pedido mayorista "+out.Numero+" de "+c.Nombre+" por "+formato.Precio(total), nil)
	return out, nil
}
