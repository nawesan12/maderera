package productos

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"mjbj/internal/atributos"
	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/faltantes"
	"mjbj/internal/formato"
	"mjbj/internal/fotos"
	"mjbj/internal/jsmath"
	"mjbj/internal/listado"
	"mjbj/internal/plataforma"
	"mjbj/internal/precios"
	"mjbj/internal/reservas"
	"mjbj/internal/roles"
	"mjbj/internal/sqlc"
	"mjbj/internal/subidas"
)

// Servicio es la gestión de productos.
type Servicio struct {
	fotos *fotos.Biblioteca
	pool  *pgxpool.Pool
	q     *sqlc.Queries
	disco *subidas.Disco
	log   *slog.Logger
}

// Nuevo arma el servicio.
func Nuevo(pool *pgxpool.Pool, disco *subidas.Disco, log *slog.Logger) *Servicio {
	return &Servicio{pool: pool, q: sqlc.New(pool), disco: disco, log: log}
}

// ConFotos le da la biblioteca de fotos por código: una medida nueva con un
// código de la biblioteca se lleva su foto.
func (s *Servicio) ConFotos(b *fotos.Biblioteca) *Servicio {
	s.fotos = b
	return s
}

// --- el listado ---

// ProductoAdmin es una fila del listado del panel.
type ProductoAdmin struct {
	ID           string  `json:"id"`
	Slug         string  `json:"slug"`
	Name         string  `json:"name"`
	CategoryName string  `json:"categoryName"`
	Brand        *string `json:"brand"`
	Unit         string  `json:"unit"`
	Featured     bool    `json:"featured"`
	Active       bool    `json:"active"`
	Variantes    int     `json:"variantes"`
	StockTotal   float64 `json:"stockTotal"`
	Imagen       *string `json:"imagen"`
	// El precio más bajo de la lista general, para el «desde»: String(n).
	PrecioDesde *string `json:"precioDesde"`
	SinFoto     bool    `json:"sinFoto"`
}

// ConteosDeProductos son los totales de cada estado con los mismos filtros,
// para los botones de arriba de la lista.
type ConteosDeProductos struct {
	Todos     int `json:"todos"`
	SinFoto   int `json:"sinFoto"`
	SinPrecio int `json:"sinPrecio"`
	SinStock  int `json:"sinStock"`
	Ocultos   int `json:"ocultos"`
}

// ListaDeProductos es una página del listado, con el total del filtro.
type ListaDeProductos struct {
	Filas   []ProductoAdmin    `json:"filas"`
	Total   int                `json:"total"`
	Conteos ConteosDeProductos `json:"conteos"`
}

// PorPaginaProductos: múltiplo de 2, 3 y 4, las columnas de la grilla.
const PorPaginaProductos = 36

// Las expresiones de cada estado, sobre `p`. Sin foto, sin precio y sin
// stock miran solo lo publicado: lo oculto ya tiene su propio botón y no
// tiene sentido apurarse a completarlo.
const (
	conFoto   = `EXISTS (SELECT 1 FROM product_images i WHERE i.product_id = p.id)`
	conPrecio = `EXISTS (SELECT 1 FROM product_variants v
		JOIN price_list_items pli ON pli.variant_id = v.id
		JOIN price_lists pl ON pl.id = pli.price_list_id AND pl.is_default
		WHERE v.product_id = p.id AND pli.price > 0)`
	// Las sucursales activas, como la pantalla de Stock: si no, «sin stock»
	// contaba distinto en una y otra.
	stockDelProducto = `coalesce((SELECT sum(i.qty) FROM product_variants v JOIN inventory i ON i.variant_id = v.id JOIN branches b ON b.id = i.branch_id AND b.active WHERE v.product_id = p.id), 0)`
)

var estadosDeProducto = map[string]string{
	"sin-foto":   "p.active AND NOT " + conFoto,
	"sin-precio": "p.active AND NOT " + conPrecio,
	"sin-stock":  "p.active AND " + stockDelProducto + " = 0",
	"ocultos":    "NOT p.active",
}

// Listar es listarProductosAdmin, de a páginas: todos (también los dados de
// baja), los últimos tocados primero. La búsqueda es por palabra (todas
// tienen que aparecer) en nombre, marca, rubro, categoría o el código de
// alguna de sus medidas, sin tildes: «FEN18» no encontraba nada en
// Productos (recorrido del 31/12, buscando lo recién cargado por el
// conector).
func (s *Servicio) Listar(ctx context.Context, f listado.Filtros) (ListaDeProductos, error) {
	out := ListaDeProductos{Filas: []ProductoAdmin{}}
	var c listado.Consulta
	c.Comunes(f, "")
	c.Busqueda(f.Busqueda, []string{"p.name", "p.brand", "p.subcategory", "c.name",
		"(SELECT string_agg(v.sku, ' ') FROM product_variants v WHERE v.product_id = p.id)"})
	desde := ` FROM products p JOIN categories c ON c.id = p.category_id `
	conteo := `SELECT count(*)`
	for _, e := range []string{"sin-foto", "sin-precio", "sin-stock", "ocultos"} {
		conteo += `, count(*) FILTER (WHERE ` + estadosDeProducto[e] + `)`
	}
	k := &out.Conteos
	if err := s.pool.QueryRow(ctx, conteo+desde+c.Donde(), c.Args()...).Scan(&k.Todos, &k.SinFoto, &k.SinPrecio, &k.SinStock, &k.Ocultos); err != nil {
		return out, err
	}
	out.Total = map[string]int{"sin-foto": k.SinFoto, "sin-precio": k.SinPrecio, "sin-stock": k.SinStock, "ocultos": k.Ocultos}[f.Estado]
	if cond, ok := estadosDeProducto[f.Estado]; ok {
		c.Y(cond)
	} else {
		out.Total = k.Todos
	}
	limite, salto := f.Pagina(PorPaginaProductos)
	filas, err := s.pool.Query(ctx, `
		SELECT p.id, p.slug, p.name, c.name, p.brand, p.unit::text, p.featured, p.active,
		  (SELECT count(*) FROM product_variants v WHERE v.product_id = p.id)::int,
		  `+stockDelProducto+`::float8,
		  (SELECT i.url FROM product_images i WHERE i.product_id = p.id ORDER BY i.sort_order LIMIT 1),
		  (SELECT min(pli.price) FROM product_variants v
		     JOIN price_list_items pli ON pli.variant_id = v.id
		     JOIN price_lists pl ON pl.id = pli.price_list_id AND pl.is_default
		   WHERE v.product_id = p.id AND pli.price > 0)::float8
		`+desde+c.Donde()+`
		ORDER BY p.updated_at DESC, p.id
		LIMIT `+c.Arg(limite)+` OFFSET `+c.Arg(salto), c.Args()...)
	if err != nil {
		return out, err
	}
	out.Filas, err = pgx.CollectRows(filas, func(r pgx.CollectableRow) (ProductoAdmin, error) {
		var p ProductoAdmin
		var precio *float64
		err := r.Scan(&p.ID, &p.Slug, &p.Name, &p.CategoryName, &p.Brand, &p.Unit, &p.Featured, &p.Active,
			&p.Variantes, &p.StockTotal, &p.Imagen, &precio)
		if precio != nil {
			t := jsmath.Texto(*precio)
			p.PrecioDesde = &t
		}
		p.SinFoto = p.Imagen == nil
		return p, err
	})
	if out.Filas == nil {
		out.Filas = []ProductoAdmin{}
	}
	return out, err
}

// Marcas son las marcas cargadas, una vez cada una aunque cambie la
// mayúscula, para el filtro de los listados.
func (s *Servicio) Marcas(ctx context.Context) ([]string, error) {
	filas, err := s.pool.Query(ctx, `
		SELECT min(trim(brand)) FROM products
		WHERE brand IS NOT NULL AND trim(brand) <> ''
		GROUP BY lower(trim(brand)) ORDER BY lower(trim(brand))`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(filas, pgx.RowTo[string])
}

// --- la ficha ---

// Ficha es obtenerProductoAdmin: el producto con las formas de drizzle, su
// galería y sus medidas con los precios de las dos listas y el stock de las
// dos sucursales.
type Ficha struct {
	ID          string  `json:"id"`
	Slug        string  `json:"slug"`
	Name        string  `json:"name"`
	CategoryID  string  `json:"categoryId"`
	Subcategory *string `json:"subcategory"`
	Description string  `json:"description"`
	Brand       *string `json:"brand"`
	Unit        string  `json:"unit"`
	Featured    bool    `json:"featured"`
	Active      bool    `json:"active"`
	// SoloConsulta: a la vista en el sitio, sin precio ni compra (00750).
	SoloConsulta          bool      `json:"soloConsulta"`
	CreatedAt             time.Time `json:"createdAt"`
	UpdatedAt             time.Time `json:"updatedAt"`
	AlicuotaIva           string    `json:"alicuotaIva"`
	APedido               bool      `json:"aPedido"`
	SubcategoryID         *string   `json:"subcategoryId"`
	RecargoElaboracionPct *string   `json:"recargoElaboracionPct"`
	Imputacion            *string   `json:"imputacion"`
	Usos                  *string   `json:"usos"`
	Cuidados              *string   `json:"cuidados"`
	FormaDeVenta          string    `json:"formaDeVenta"`
	PrecioMediaPct        float64   `json:"precioMediaPct"`
	Fracciones            []string  `json:"fracciones"`
	// Atributos son los que eligió o, si no eligió, los deducidos (00490).
	Atributos     []string          `json:"atributos"`
	AtributoLibre *string           `json:"atributoLibre"`
	Imagen        string            `json:"imagen"`
	Galeria       []ImagenDeGaleria `json:"galeria"`
	Variantes     []VarianteDeFicha `json:"variantes"`
	// DadasDeBaja son las medidas que se sacaron de la ficha: no se borran
	// (tienen ventas y stock) y se pueden volver a poner (casos, 40).
	DadasDeBaja []MedidaDeBaja `json:"dadasDeBaja"`
	// FotosSacadas son las que se pueden recuperar (00840).
	FotosSacadas []FotoSacada      `json:"fotosSacadas"`
	Sucursales   []SucursalDeFicha `json:"sucursales"`
}

// MedidaDeBaja es una medida sacada de la ficha.
type MedidaDeBaja struct {
	ID    string `json:"id"`
	SKU   string `json:"sku"`
	Label string `json:"label"`
}

// ImagenDeGaleria es una foto del producto.
type ImagenDeGaleria struct {
	ID  string  `json:"id"`
	URL string  `json:"url"`
	Alt *string `json:"alt"`
	// VarianteID es la variante a la que va atada (la galería del sitio
	// pasa a esta foto al elegirla), o nil.
	VarianteID *string `json:"varianteId"`
}

// VarianteDeFicha es una medida en la ficha.
type VarianteDeFicha struct {
	ID                string   `json:"id"`
	SKU               string   `json:"sku"`
	Label             string   `json:"label"`
	LargoMm           *int32   `json:"largoMm"`
	AnchoMm           *int32   `json:"anchoMm"`
	EspesorMm         *float64 `json:"espesorMm"`
	Material          string   `json:"material"`
	Color             string   `json:"color"`
	Terminacion       string   `json:"terminacion"`
	Calidad           string   `json:"calidad"`
	ValorLibre        string   `json:"valorLibre"`
	CodigoBarras      string   `json:"codigoBarras"`
	PrecioGeneral     string   `json:"precioGeneral"`
	PrecioProfesional string   `json:"precioProfesional"`
	// Stocks: uno por sucursal activa, en el orden de Ficha.Sucursales.
	Stocks []StockDeFicha `json:"stocks"`
}

// StockDeFicha es el stock de una medida en una sucursal.
type StockDeFicha struct {
	Sucursal string  `json:"sucursal"`
	Stock    float64 `json:"stock"`
	Minimo   float64 `json:"minimo"`
	// Reservado es lo vendido sin retirar: el encabezado de la ficha suma
	// el disponible, como Stock (decía 36 con 33 para vender).
	Reservado float64 `json:"reservado"`
}

// StockEn es el de la sucursal con ese id, o cero.
func (v VarianteDeFicha) StockEn(sucursal string) StockDeFicha {
	for _, st := range v.Stocks {
		if st.Sucursal == sucursal {
			return st
		}
	}
	return StockDeFicha{Sucursal: sucursal}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// SucursalDeFicha es una sucursal activa: una columna de stock en la ficha.
type SucursalDeFicha struct {
	ID     string `json:"id"`
	Slug   string `json:"slug"`
	Nombre string `json:"nombre"`
}

// listasYSucursales: la general, la profesional (por slug) y las sucursales
// de la base. Eran dos sucursales escritas acá; una tercera no aparecía en la
// ficha y su stock no se podía cargar.
type listasYSucursales struct {
	general, profesional *string
	sucursales           []sqlc.SucursalesDeLaFichaRow
}

// activas son las sucursales que muestra la ficha, por orden.
func (l listasYSucursales) activas() []SucursalDeFicha {
	out := []SucursalDeFicha{}
	for _, b := range l.sucursales {
		if b.Active {
			out = append(out, SucursalDeFicha{b.ID, b.Slug, b.Name})
		}
	}
	return out
}

// sucursal busca la de un stock: por id, o por slug en el formato viejo.
func (l listasYSucursales) sucursal(st StockDeSucursal) *string {
	for i, b := range l.sucursales {
		// Solo en una activa: en una dada de baja el stock quedaría donde la
		// grilla no lo muestra ni el total lo suma.
		if !b.Active {
			continue
		}
		if st.Sucursal != "" && b.ID == st.Sucursal || st.Sucursal == "" && b.Slug == st.Slug {
			return &l.sucursales[i].ID
		}
	}
	return nil
}

func (s *Servicio) listasYSucursales(ctx context.Context, q *sqlc.Queries) (listasYSucursales, error) {
	var r listasYSucursales
	listas, err := q.ListasDePrecios(ctx)
	if err != nil {
		return r, err
	}
	for _, l := range listas {
		if l.IsDefault && r.general == nil {
			r.general = &l.ID
		}
		if l.Slug == "profesional" && r.profesional == nil {
			r.profesional = &l.ID
		}
	}
	r.sucursales, err = q.SucursalesDeLaFicha(ctx)
	return r, err
}

// ErrNoExiste es un producto que no está.
var ErrNoExiste = errors.New("el producto no existe")

// Ficha devuelve el producto para editarlo.
func (s *Servicio) Ficha(ctx context.Context, id string) (*Ficha, error) {
	p, err := s.q.ProductoPorID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoExiste
	}
	if err != nil {
		return nil, err
	}
	f := &Ficha{
		ID: p.ID, Slug: p.Slug, Name: p.Name, CategoryID: p.CategoryID, Subcategory: p.Subcategory,
		Description: p.Description, Brand: p.Brand, Unit: p.Unit, Featured: p.Featured, Active: p.Active,
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt, AlicuotaIva: p.AlicuotaIva, APedido: p.APedido,
		SubcategoryID: p.SubcategoryID, Imputacion: p.Imputacion, FormaDeVenta: p.FormaDeVenta,
		PrecioMediaPct: float64(p.PrecioMediaPct), Galeria: []ImagenDeGaleria{}, Variantes: []VarianteDeFicha{}, DadasDeBaja: []MedidaDeBaja{}, FotosSacadas: []FotoSacada{},
	}
	if p.RecargoElaboracionPct != nil {
		t := strconv.FormatFloat(float64(*p.RecargoElaboracionPct), 'f', 2, 64)
		f.RecargoElaboracionPct = &t
	}
	if err := s.pool.QueryRow(ctx, `SELECT usos, cuidados, fracciones, atributos, atributo_libre, solo_consulta FROM products WHERE id = $1`, id).Scan(&f.Usos, &f.Cuidados, &f.Fracciones, &f.Atributos, &f.AtributoLibre, &f.SoloConsulta); err != nil {
		return nil, err
	}
	imgs, err := s.q.ImagenesDelProducto(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, i := range imgs {
		f.Galeria = append(f.Galeria, ImagenDeGaleria{i.ID, i.Url, i.Alt, i.VariantID})
	}
	if len(imgs) > 0 {
		f.Imagen = imgs[0].Url
	}
	sacadas, err := s.pool.Query(ctx, `SELECT id, url, sacada_at FROM fotos_sacadas WHERE product_id = $1
		AND sacada_at >= now() - make_interval(secs => $2) ORDER BY sacada_at DESC`, id, VidaDeFotoSacada.Seconds())
	if err != nil {
		return nil, err
	}
	for sacadas.Next() {
		var x FotoSacada
		if err := sacadas.Scan(&x.ID, &x.URL, &x.SacadaAt); err != nil {
			sacadas.Close()
			return nil, err
		}
		f.FotosSacadas = append(f.FotosSacadas, x)
	}
	sacadas.Close()
	if err := sacadas.Err(); err != nil {
		return nil, err
	}
	vs, err := s.q.VariantesDelProducto(ctx, id)
	if err != nil {
		return nil, err
	}
	ls, err := s.listasYSucursales(ctx, s.q)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(vs))
	for i, v := range vs {
		ids[i] = v.ID
	}
	precios, err := s.q.PreciosDeVariantes(ctx, ids)
	if err != nil {
		return nil, err
	}
	stock, err := s.q.StockDeVariantes(ctx, ids)
	if err != nil {
		return nil, err
	}
	precio := func(v string, lista *string) string {
		for _, p := range precios {
			if lista != nil && p.VariantID == v && p.PriceListID == *lista {
				return p.Price
			}
		}
		return "0"
	}
	cantidad := func(v string, suc *string, cual string) float64 {
		for _, st := range stock {
			if suc != nil && st.VariantID == v && st.BranchID == *suc {
				switch cual {
				case "minimo":
					return float64(st.MinQty)
				case "reservado":
					return float64(st.Reservado)
				}
				return float64(st.Qty)
			}
		}
		return 0
	}
	f.Sucursales = ls.activas()
	stocks := func(v string) []StockDeFicha {
		out := make([]StockDeFicha, len(f.Sucursales))
		for i, b := range f.Sucursales {
			out[i] = StockDeFicha{Sucursal: b.ID, Stock: cantidad(v, &b.ID, "stock"), Minimo: cantidad(v, &b.ID, "minimo"),
				Reservado: cantidad(v, &b.ID, "reservado")}
		}
		return out
	}
	var valores []atributos.Valores
	for _, v := range vs {
		// La medida sacada no vuelve al formulario: antes reaparecía y el
		// próximo «Guardar» la volvía a poner sin que nadie lo pidiera.
		if !v.Active {
			f.DadasDeBaja = append(f.DadasDeBaja, MedidaDeBaja{ID: v.ID, SKU: v.Sku, Label: v.Label})
			continue
		}
		x := VarianteDeFicha{
			ID: v.ID, SKU: v.Sku, Label: v.Label, LargoMm: v.LargoMm, AnchoMm: v.AnchoMm, EspesorMm: EspesorDe(v.EspesorExactoMm, v.EspesorMm),
			Material: deref(v.Material), Color: deref(v.Color), Terminacion: deref(v.Terminacion), Calidad: deref(v.Calidad),
			ValorLibre: deref(v.ValorLibre), CodigoBarras: deref(v.CodigoBarras), PrecioGeneral: precio(v.ID, ls.general),
			PrecioProfesional: precio(v.ID, ls.profesional), Stocks: stocks(v.ID),
		}
		f.Variantes = append(f.Variantes, x)
		if v.Active {
			valores = append(valores, ValoresDeFicha(x))
		}
	}
	if len(f.Atributos) == 0 {
		f.Atributos = atributos.Deducir(f.Unit, valores)
	}
	return f, nil
}

// EspesorDe es el espesor con decimales (00490) o, si no está, el entero.
func EspesorDe(exacto *jsmath.Num, entero *int32) *float64 {
	switch {
	case exacto != nil:
		e := exacto.F()
		return &e
	case entero != nil:
		e := float64(*entero)
		return &e
	}
	return nil
}

// ValoresDeFicha son los atributos de una variante de la ficha.
func ValoresDeFicha(v VarianteDeFicha) atributos.Valores {
	return atributos.Valores{LargoMm: v.LargoMm, AnchoMm: v.AnchoMm, EspesorMm: v.EspesorMm, Material: v.Material,
		Color: v.Color, Terminacion: v.Terminacion, Calidad: v.Calidad, Libre: v.ValorLibre}
}

// --- guardar la ficha ---

func nulo(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func mm(v *float64) *int32 {
	if v == nil {
		return nil
	}
	n := int32(math.Round(*v))
	return &n
}

// StockNuevo es el físico que deja la ficha, leído con el candado tomado.
//
// **Arreglado** (auditoría del 30/10): la ficha pisaba el físico con el
// número que traía, aunque fuera el de hace diez minutos: una venta hecha
// mientras tanto se perdía al guardar un cambio de precio, y un campo vacío
// ponía el físico en 0. Ahora:
//   - campo vacío: el físico no se toca;
//   - con lo que la pantalla vio al abrir: si no cambió, no se toca; si
//     cambió, se aplica la diferencia (10 → 12 son dos más, aunque entre
//     tanto se hayan vendido tres);
//   - sin lo visto (un alta, o quien no lo manda): el valor tal cual, como
//     siempre.
func StockNuevo(anterior float64, cantidad, visto *float64) float64 {
	switch {
	case cantidad == nil:
		return anterior
	case visto == nil:
		return *cantidad
	case *cantidad == *visto:
		return anterior
	default:
		return jsmath.Round(float64(anterior+(*cantidad-*visto))*1000) / 1000
	}
}

func valor(v *float64) float64 {
	if v == nil {
		return 0
	}
	return *v
}

// slugLibre: si el slug ya lo tiene otro producto, al editar es un error y
// al crear se le busca un sufijo (-2 … -10), como el TS.
func (s *Servicio) slugLibre(ctx context.Context, p Producto) (string, error) {
	choque, err := s.q.SlugOcupado(ctx, p.Slug)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && choque == p.ID) {
		return p.Slug, nil
	}
	if err != nil {
		return "", err
	}
	if p.ID != "" {
		return "", &ErrorDeCampo{"Ya hay otro producto con ese nombre en la misma dirección web.", "name"}
	}
	for sufijo := 2; sufijo <= 10; sufijo++ {
		candidato := p.Slug + "-" + strconv.Itoa(sufijo)
		if _, err := s.q.SlugOcupado(ctx, candidato); errors.Is(err, pgx.ErrNoRows) {
			return candidato, nil
		} else if err != nil {
			return "", err
		}
	}
	return "", &ErrorDeCampo{"Ya hay demasiados productos con ese mismo nombre. Revisá si no está duplicado.", "name"}
}

// Guardar crea o edita la ficha entera en una transacción: el producto, sus
// medidas (las que no vinieron se desactivan, no se borran: tienen ventas),
// los precios de las dos listas y el stock de las dos sucursales, con un
// movimiento de ajuste por cada cantidad que cambió.
//
// El stock se toca con el candado de lib/inventario/locks.ts (el TS de la
// ficha no lo tomaba: una venta y una edición podían pisarse).
func (s *Servicio) Guardar(ctx context.Context, ses *auth.Sesion, f FormProducto) (string, error) {
	// La huella del alta con clave: lo que llegó, sin la clave.
	var clave, huella string
	if f.ID == "" && plataforma.UUIDValido(f.Clave) {
		sin := f
		sin.Clave = ""
		crudo, err := json.Marshal(sin)
		if err != nil {
			return "", err
		}
		clave, huella = f.Clave, plataforma.Huella(string(crudo))
	}
	p, e := Validar(f)
	if e != nil {
		return "", e
	}
	slug, err := s.slugLibre(ctx, p)
	if err != nil {
		return "", err
	}
	p.Slug = slug
	forma := p.FormaDeVenta
	if p.Unit != "placa" {
		forma = "entera"
	}
	var recargo *jsmath.Num
	if p.RecargoElaboracionPct != nil && *p.RecargoElaboracionPct > 0 {
		r := jsmath.Num(*p.RecargoElaboracionPct)
		recargo = &r
	}
	id := p.ID
	var nuevas []fotos.Medida
	var preciosCambiados, bajas []string
	repetido := false
	err = plataforma.EnTransaccion(ctx, s.pool, func(tx pgx.Tx) error {
		// Un reintento (40P01, 55P03) arranca de cero: el primer intento pudo
		// asignar el id del producto nuevo, que se deshizo con su
		// transacción. Con ese id, el reintento editaba un producto que no
		// existe y fallaba con 23503.
		id, repetido = p.ID, false
		nuevas, preciosCambiados, bajas = nil, nil, nil
		q := s.q.WithTx(tx)
		if clave != "" {
			if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1::text))`, "producto:"+clave); err != nil {
				return err
			}
			var nombre string
			var marca *string
			err := tx.QueryRow(ctx, `SELECT id, name, huella FROM products WHERE clave = $1`, clave).Scan(&id, &nombre, &marca)
			if err == nil {
				if marca != nil && *marca != huella {
					return plataforma.NuevoProblema(http.StatusConflict, "Ese producto ya se creó como «"+nombre+"» con otros datos. Revisalo en Productos antes de cargar otro.")
				}
				repetido = true
				return nil
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		ls, err := s.listasYSucursales(ctx, q)
		if err != nil {
			return err
		}
		if id != "" {
			err = q.EditarProducto(ctx, sqlc.EditarProductoParams{
				ID: id, Name: p.Name, Slug: p.Slug, CategoryID: p.CategoryID, Subcategory: p.Subcategory,
				SubcategoryID: p.SubcategoryID, Description: p.Description, Brand: p.Brand, Unit: sqlc.UnitOfSale(p.Unit),
				FormaDeVenta: sqlc.FormaDeVenta(forma), PrecioMediaPct: jsmath.Num(p.PrecioMediaPct),
				AlicuotaIva: jsmath.Num(jsmath.Numero(p.AlicuotaIva)), Imputacion: p.Imputacion,
				RecargoElaboracionPct: recargo, Featured: p.Featured, APedido: p.APedido, Active: p.Active,
			})
		} else {
			id, err = q.CrearProducto(ctx, sqlc.CrearProductoParams{
				Name: p.Name, Slug: p.Slug, CategoryID: p.CategoryID, Subcategory: p.Subcategory,
				SubcategoryID: p.SubcategoryID, Description: p.Description, Brand: p.Brand, Unit: sqlc.UnitOfSale(p.Unit),
				FormaDeVenta: sqlc.FormaDeVenta(forma), PrecioMediaPct: jsmath.Num(p.PrecioMediaPct),
				AlicuotaIva: jsmath.Num(jsmath.Numero(p.AlicuotaIva)), Imputacion: p.Imputacion,
				RecargoElaboracionPct: recargo, Featured: p.Featured, APedido: p.APedido, Active: p.Active,
			})
			if err == nil && clave != "" {
				_, err = tx.Exec(ctx, `UPDATE products SET clave = $2, huella = $3 WHERE id = $1`, id, clave, huella)
			}
			if err == nil && p.Imagen != "" {
				err = q.AgregarImagenInicial(ctx, sqlc.AgregarImagenInicialParams{ProductID: id, Url: p.Imagen, Alt: &p.Name})
			}
		}
		if err != nil {
			return err
		}
		// Fuera de sqlc a propósito: son dos columnas de texto que solo
		// escribe esta pantalla (migración 00095).
		// Las fracciones (00479), igual: solo las escribe esta pantalla.
		fracciones := p.Fracciones
		if fracciones == nil || forma != "entera_o_media" {
			fracciones = []string{}
		}
		// Los atributos de las variantes (00490), igual.
		if _, err := tx.Exec(ctx, `UPDATE products SET usos = $2, cuidados = $3, fracciones = $4, atributos = $5, atributo_libre = $6 WHERE id = $1`,
			id, p.Usos, p.Cuidados, fracciones, p.Atributos, p.AtributoLibre); err != nil {
			return err
		}
		existentes, err := q.IDsDeVariantes(ctx, id)
		if err != nil {
			return err
		}
		var enviados, desactivar []string
		for _, v := range p.Variantes {
			if v.ID != "" {
				enviados = append(enviados, v.ID)
			}
		}
		for _, e := range existentes {
			if !slices.Contains(enviados, e) {
				desactivar = append(desactivar, e)
			}
		}
		if len(desactivar) > 0 {
			// Las que estaban a la venta y salen ahora, para la bitácora.
			filas, err := tx.Query(ctx, `SELECT sku, label FROM product_variants WHERE id = ANY($1::uuid[]) AND active ORDER BY sort_order`, desactivar)
			if err != nil {
				return err
			}
			for filas.Next() {
				var sku, label string
				if err := filas.Scan(&sku, &label); err != nil {
					filas.Close()
					return err
				}
				bajas = append(bajas, strings.TrimSpace(label+" ("+sku+")"))
			}
			filas.Close()
			if err := q.DesactivarVariantes(ctx, desactivar); err != nil {
				return err
			}
		}
		creadas := make([]string, len(p.Variantes))
		for orden, v := range p.Variantes {
			vid := v.ID
			if vid != "" {
				err = q.EditarVariante(ctx, sqlc.EditarVarianteParams{
					ID: vid, ProductID: id, Sku: v.SKU, Label: v.Label, LargoMm: mm(v.LargoMm), AnchoMm: mm(v.AnchoMm),
					EspesorMm: mm(v.EspesorMm), Material: nulo(v.Material), Color: nulo(v.Color),
					Terminacion: nulo(v.Terminacion), Calidad: nulo(v.Calidad), SortOrder: int32(orden),
				})
			} else {
				vid, err = q.CrearVariante(ctx, sqlc.CrearVarianteParams{
					ProductID: id, Sku: v.SKU, Label: v.Label, LargoMm: mm(v.LargoMm), AnchoMm: mm(v.AnchoMm),
					EspesorMm: mm(v.EspesorMm), Material: nulo(v.Material), Color: nulo(v.Color),
					Terminacion: nulo(v.Terminacion), Calidad: nulo(v.Calidad), SortOrder: int32(orden),
				})
				if err == nil {
					nuevas = append(nuevas, fotos.Medida{ProductoID: id, Codigo: v.SKU})
				}
			}
			if err != nil {
				// El código ya es de una medida de otro producto: se dice de
				// cuál, en vez de un error sin explicación.
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "product_variants_sku_idx" {
					var duenio string
					var deBaja bool
					_ = s.pool.QueryRow(ctx, `SELECT p.name, NOT v.active FROM product_variants v JOIN products p ON p.id = v.product_id
						WHERE lower(v.sku) = lower($1) LIMIT 1`, v.SKU).Scan(&duenio, &deBaja)
					msj := "El código " + v.SKU + " ya es de otra medida."
					switch {
					case deBaja && duenio == p.Name:
						// La que se sacó sin querer: se vuelve a poner, no
						// se carga de nuevo (casos, 40).
						msj = "El código " + v.SKU + " es de una medida que se sacó: volvé a ponerla desde «Medidas sacadas», abajo."
					case deBaja && duenio != "":
						msj = "El código " + v.SKU + " es de una medida sacada de " + duenio + "."
					case duenio != "":
						msj = "El código " + v.SKU + " ya es de " + duenio + "."
					}
					return &ErrorDeCampo{msj, "variantes." + strconv.Itoa(orden) + ".sku"}
				}
				return err
			}
			creadas[orden] = vid
			// El código de barras, fuera de sqlc como usos y cuidados: lo
			// escribe esta pantalla y el importador (migración 00100). El
			// valor libre y el espesor con decimales (00490), igual: el
			// disparador deja espesor_mm en su redondeo.
			var espesor *jsmath.Num
			if v.EspesorMm != nil {
				e := jsmath.Num(*v.EspesorMm)
				espesor = &e
			}
			if _, err := tx.Exec(ctx, `UPDATE product_variants SET codigo_barras = $2, valor_libre = $3, espesor_exacto_mm = $4 WHERE id = $1`,
				vid, nulo(v.CodigoBarras), nulo(v.ValorLibre), espesor); err != nil {
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) && pgErr.Code == "23505" {
					return &ErrorDeCampo{"El código de barras " + v.CodigoBarras + " ya es de otra medida.",
						"variantes." + strconv.Itoa(orden) + ".codigoBarras"}
				}
				return err
			}
			for _, lp := range []struct {
				lista  *string
				precio string
				nombre string
				visto  *float64
			}{{ls.general, v.PrecioGeneral, "general", v.PrecioGeneralVisto}, {ls.profesional, v.PrecioProfesional, "profesional", v.PrecioProfesionalVisto}} {
				if lp.lista == nil {
					continue
				}
				// El precio que no se tocó en la ficha no se escribe (casos
				// sin señal y a la vez, 10): la ficha abierta a las diez
				// pisaba con el precio viejo el aumento que alguien hizo desde
				// Precios a las diez y cuarto, sin que nadie se enterara, al
				// guardar un cambio en la descripción. Y al vendedor, que no
				// cambia precios, ese mismo guardado le decía «El precio de
				// una medida que ya existe lo cambia administración».
				if lp.visto != nil && math.Abs(jsmath.Numero(lp.precio)-*lp.visto) <= 0.005 {
					continue
				}
				// El precio que cambia queda en la bitácora con el de antes y el
				// nuevo, como en el ajuste masivo (mes simulado, M2S1-047): la
				// edición de un precio salía «Editó el producto», sin montos.
				var antes *string
				_ = tx.QueryRow(ctx, `SELECT price::text FROM price_list_items WHERE price_list_id = $1 AND variant_id = $2`, *lp.lista, vid).Scan(&antes)
				nuevo := jsmath.Numero(lp.precio)
				previo := 0.0
				if antes != nil {
					previo = jsmath.Numero(*antes)
				}
				// El precio de una medida que ya tenía lo cambia quien entra a
				// Precios (el admin). El vendedor da de alta productos con su
				// precio, pero cambiaba la lista desde la ficha (manual, 28/11).
				if antes != nil && math.Abs(nuevo-previo) > 0.005 && !ses.Tiene(roles.QuienEntra("/admin/precios")...) {
					return &ErrorDeCampo{"El precio de una medida que ya existe lo cambia administración.",
						"variantes." + strconv.Itoa(orden) + ".precioGeneral"}
				}
				// Un cero de más o de menos se pregunta antes (casos, 39).
				if antes != nil && !f.ConfirmarPrecios && precios.CambioEnorme(previo, nuevo) {
					aviso := precios.AvisoDeCambioEnorme(previo, nuevo)
					return plataforma.Invalido(map[string]string{
						"variantes." + strconv.Itoa(orden) + ".precio" + strings.ToUpper(lp.nombre[:1]) + lp.nombre[1:]: aviso,
						precios.CampoConfirmar: aviso,
					})
				}
				if (nuevo > 0 || previo > 0) && math.Abs(nuevo-previo) > 0.005 {
					cual := v.SKU
					if cual == "" {
						cual = v.Label
					}
					texto := "Precio " + lp.nombre + " de " + cual + ": " + formato.Importe(max(previo, 0)) + " → " + formato.Importe(max(nuevo, 0))
					preciosCambiados = append(preciosCambiados, texto)
				}
				// Sin precio profesional propio, la medida sigue el porcentaje
				// de la lista sobre la general. Guardar un 0 le ganaba al
				// porcentaje y el profesional veía la medida a $0.
				//
				// Y sin precio general, la medida queda sin precio en vez de a
				// $0: con la lista en 0, vender a $0 no se medía como bajo la
				// lista (comité final, M11 y decisión 4; la tabla de Precios ya
				// lo rechaza, la ficha guardaba el «0» del campo vacío).
				if jsmath.Numero(lp.precio) <= 0 {
					if err := q.QuitarPrecio(ctx, sqlc.QuitarPrecioParams{PriceListID: *lp.lista, VariantID: vid}); err != nil {
						return err
					}
					continue
				}
				if err := q.GuardarPrecio(ctx, sqlc.GuardarPrecioParams{PriceListID: *lp.lista, VariantID: vid, Price: lp.precio}); err != nil {
					return err
				}
				// En el historial de Precios, como el cambio hecho en la tabla:
				// la dueña lo ve en «Últimos cambios» y lo puede volver atrás
				// (casos, 39). Desde la ficha no quedaba.
				if math.Abs(nuevo-previo) > 0.005 {
					desde := "Desde la ficha del producto"
					if err := q.AnotarPrecio(ctx, sqlc.AnotarPrecioParams{VariantID: vid, PriceListID: *lp.lista, Origen: sqlc.PriceChangeSourceManual,
						Motivo: &desde, CreatedByUserID: &ses.UserID, Anterior: antes, Nuevo: lp.precio}); err != nil {
						return err
					}
				}
			}
			for _, x := range v.Stocks {
				st := struct {
					suc             *string
					cantidad, visto *float64
					minimo          float64
				}{ls.sucursal(x), x.Stock, x.Visto, valor(x.Minimo)}
				if st.suc == nil {
					// Por id, una sucursal que no está es un error de quien
					// manda; por slug (formato viejo), se saltea como antes.
					if x.Sucursal != "" {
						return &ErrorDeCampo{"No se encontró la sucursal.", x.CampoSucursal}
					}
					continue
				}
				if err := q.BloquearStock(ctx, sqlc.BloquearStockParams{Variante: vid, Sucursal: *st.suc}); err != nil {
					return err
				}
				anterior := 0.0
				if a, err := q.StockDe(ctx, sqlc.StockDeParams{VariantID: vid, BranchID: *st.suc}); err == nil {
					anterior = float64(a)
				} else if !errors.Is(err, pgx.ErrNoRows) {
					return err
				}
				nuevo := StockNuevo(anterior, st.cantidad, st.visto)
				if err := q.FijarStock(ctx, sqlc.FijarStockParams{VariantID: vid, BranchID: *st.suc,
					Qty: jsmath.Num(nuevo), MinQty: jsmath.Num(st.minimo)}); err != nil {
					return err
				}
				if nuevo != anterior {
					nota := "Ajuste manual desde la ficha del producto (" + formato.Cantidad(anterior) + " → " + formato.Cantidad(nuevo) + ")"
					if err := q.RegistrarMovimiento(ctx, sqlc.RegistrarMovimientoParams{
						VariantID: vid, BranchID: *st.suc, Type: sqlc.MovementTypeAjuste,
						Qty: jsmath.Num(jsmath.Round(float64(nuevo-anterior)*1000) / 1000), Note: &nota, CreatedByUserID: &ses.UserID,
					}); err != nil {
						return err
					}
				}
				// Lo que se carga es primero de los pedidos que lo esperan
				// (faltantes), el más viejo primero.
				if nuevo > anterior {
					if _, err := faltantes.Reponer(ctx, tx, []reservas.Stock{{Variante: vid, Sucursal: *st.suc}}, &ses.UserID,
						"la carga del stock en la ficha del producto"); err != nil {
						return err
					}
				}
			}
		}
		// Las fotos que se subieron antes de guardar: solo en el alta (al
		// editar, la galería sube directo al producto).
		if p.ID == "" && len(p.Fotos) > 0 {
			return reclamarFotos(ctx, tx, id, p.Fotos, creadas)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if repetido {
		return id, nil
	}
	// Las fotos de la biblioteca de las medidas nuevas: después del commit y
	// antes de contestar (la ficha que se vuelve a armar ya las muestra).
	// Solo al crear la medida: guardar de nuevo no devuelve una foto que la
	// clienta borró.
	for _, m := range nuevas {
		s.fotos.Adjuntar(ctx, s.pool, m)
	}
	for _, texto := range preciosCambiados {
		bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "precio", p.ID, texto+" · "+p.Name, nil)
	}
	for _, medida := range bajas {
		bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEliminar, "producto", id, "Sacó la medida "+medida+" de "+p.Name, nil)
	}
	accion, verbo, entidad := sqlc.AccionAuditoriaCrear, "Cargó", ""
	if p.ID != "" {
		accion, verbo, entidad = sqlc.AccionAuditoriaEditar, "Editó", p.ID
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, accion, "producto", entidad, verbo+" el producto "+p.Name, nil)
	return id, nil
}

// VolverAPonerMedida devuelve a la ficha una medida que se sacó (casos, 40):
// con su código, su precio y su stock, que nunca se borraron.
func (s *Servicio) VolverAPonerMedida(ctx context.Context, ses *auth.Sesion, producto, variante string) (string, error) {
	var sku, label, nombre string
	err := s.pool.QueryRow(ctx, `UPDATE product_variants v SET active = true, updated_at = now() FROM products p
		WHERE v.id = $1 AND v.product_id = $2 AND p.id = v.product_id AND NOT v.active
		RETURNING v.sku, v.label, p.name`, variante, producto).Scan(&sku, &label, &nombre)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", plataforma.Invalido(map[string]string{"variante": "Esa medida ya está en la ficha."})
	}
	if err != nil {
		return "", err
	}
	medida := strings.TrimSpace(label + " (" + sku + ")")
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "producto", producto, "Volvió a poner la medida "+medida+" de "+nombre, nil)
	return "Volvió " + medida + ", con su precio y su stock.", nil
}

// Activar lo publica o lo da de baja.
func (s *Servicio) Activar(ctx context.Context, ses *auth.Sesion, id string, activo bool) error {
	nombre, err := s.q.CambiarActivo(ctx, sqlc.CambiarActivoParams{ID: id, Active: activo})
	if errors.Is(err, pgx.ErrNoRows) {
		nombre = "un producto"
	} else if err != nil {
		return err
	}
	accion, verbo := sqlc.AccionAuditoriaEliminar, "Dio de baja"
	if activo {
		accion, verbo = sqlc.AccionAuditoriaEditar, "Publicó"
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, accion, "producto", id, verbo+" "+nombre, nil)
	return nil
}

// Cómo aparece un producto en el sitio (casos de la dueña, 2): se vende, se
// ve pero se consulta (sin precio ni compra) u oculto (fuera del sitio y del
// mostrador, como el «Activo» apagado de siempre).
const (
	EnElSitioVende    = "vende"
	EnElSitioConsulta = "consulta"
	EnElSitioOculto   = "oculto"
)

// CambiarEnElSitio pone el producto en uno de los tres modos y lo anota.
func (s *Servicio) CambiarEnElSitio(ctx context.Context, ses *auth.Sesion, id, modo string) error {
	var activo, consulta bool
	var verbo string
	switch modo {
	case EnElSitioVende:
		activo, verbo = true, "Puso a la venta en el sitio"
	case EnElSitioConsulta:
		activo, consulta, verbo = true, true, "Dejó para consultar (sin precio ni compra en el sitio)"
	case EnElSitioOculto:
		verbo = "Ocultó del sitio y del mostrador"
	default:
		return plataforma.Invalido(map[string]string{"modo": "Elegí cómo sale en el sitio."})
	}
	var nombre string
	err := s.pool.QueryRow(ctx, `UPDATE products SET active = $2, solo_consulta = $3, updated_at = now()
		WHERE id = $1 RETURNING name`, id, activo, consulta).Scan(&nombre)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNoExiste
	}
	if err != nil {
		return err
	}
	accion := sqlc.AccionAuditoriaEditar
	if !activo {
		accion = sqlc.AccionAuditoriaEliminar
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, accion, "producto", id, verbo+": "+nombre, map[string]any{"enElSitio": modo})
	return nil
}

// --- el umbral de los candidatos a baja ---

// MesesPorOmision es el umbral si nadie lo cambió o lo guardado es basura.
const MesesPorOmision = 12

// MesesSinVender es mesesSinVenderDelSistema: un entero de 1 a 60.
func (s *Servicio) MesesSinVender(ctx context.Context) (int, error) {
	v, err := s.q.MesesSinVender(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return MesesPorOmision, nil
	}
	if err != nil {
		return 0, err
	}
	n := jsmath.Numero(v)
	if n != math.Trunc(n) || n < 1 || n > 60 {
		return MesesPorOmision, nil
	}
	return int(n), nil
}

// GuardarMesesSinVender cambia el umbral (solo el admin).
func (s *Servicio) GuardarMesesSinVender(ctx context.Context, ses *auth.Sesion, meses int) (string, error) {
	if meses < 1 || meses > 60 {
		return "", plataforma.Invalido(map[string]string{"meses": "Poné un número de meses entre 1 y 60."})
	}
	if err := s.q.GuardarMesesSinVender(ctx, strconv.Itoa(meses)); err != nil {
		return "", err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "producto", "",
		"Cambió el umbral de candidatos a baja a "+Meses(meses)+" sin ventas", nil)
	return "Ahora se señalan los que no se venden hace " + Meses(meses) + ".", nil
}

// Meses es «1 mes» o «12 meses» (mes simulado, M2S3-060 y M2S3-064).
func Meses(n int) string {
	if n == 1 {
		return "1 mes"
	}
	return strconv.Itoa(n) + " meses"
}

// Candidato es un producto que quizá haya que dar de baja.
type Candidato struct {
	ID                 string   `json:"id"`
	Nombre             string   `json:"nombre"`
	Slug               string   `json:"slug"`
	Categoria          string   `json:"categoria"`
	DiasSinVender      *int     `json:"diasSinVender"`
	Stock              float64  `json:"stock"`
	VariantesSinPrecio int32    `json:"variantesSinPrecio"`
	Variantes          int32    `json:"variantes"`
	Motivos            []string `json:"motivos"`
}

// Candidatos es candidatosDeBajaDelSistema: **no da de baja nada**, arma la
// lista y alguien decide. Tres motivos: sin ventas en el umbral (o nunca, si
// está cargado hace más que eso), sin stock disponible, o ninguna medida con
// precio. Primero los que juntan más motivos.
func (s *Servicio) Candidatos(ctx context.Context, meses int, ahora time.Time) ([]Candidato, error) {
	// setMonth(getMonth() - n) de JS, en la hora del servidor (UTC).
	corte := ahora.UTC().AddDate(0, -meses, 0)
	filas, err := s.q.CandidatosDeBaja(ctx)
	if err != nil {
		return nil, err
	}
	out := []Candidato{}
	// Cuántos motivos de verdad tiene cada uno, para ordenar: el chip
	// informativo de «Nunca se vendió» no suma.
	peso := map[string]int{}
	for _, f := range filas {
		// Lo hecho a medida no es candidato: no tiene stock ni precio por
		// naturaleza y se vende de vez en cuando; con el umbral en 1 la
		// escalera a medida volvía por «Nunca se vendió» (M2S4-033, mes 23).
		if f.APedido {
			continue
		}
		c := Candidato{ID: f.ID, Nombre: f.Nombre, Slug: f.Slug, Categoria: f.Categoria, Stock: f.Stock,
			Variantes: f.Variantes, VariantesSinPrecio: f.VariantesSinPrecio, Motivos: []string{}}
		// Lo que entró hace poco no es un candidato aunque no se haya vendido:
		// la referencia es la última venta, la última compra recibida o el
		// alta, la más nueva. Contando desde siempre, la mercadería recibida
		// esa semana salía «Nunca se vendió» con 200 en stock (M2S1-124).
		referencia := f.Creado
		if f.UltimaCompra.Valid && f.UltimaCompra.Time.After(referencia) {
			referencia = f.UltimaCompra.Time
		}
		if f.UltimaVenta.Valid {
			d := int(math.Floor(float64(ahora.Sub(f.UltimaVenta.Time).Milliseconds()) / 86_400_000))
			c.DiasSinVender = &d
			if f.UltimaVenta.Time.Before(corte) && referencia.Before(corte) {
				c.Motivos = append(c.Motivos, "Sin ventas hace "+Meses(int(math.Floor(float64(d)/30))))
			}
		} else if referencia.Before(corte) {
			c.Motivos = append(c.Motivos, "Nunca se vendió")
		}
		if c.Stock <= 0 {
			c.Motivos = append(c.Motivos, "Sin stock en ninguna sucursal")
		}
		if c.Variantes > 0 && c.VariantesSinPrecio == c.Variantes {
			c.Motivos = append(c.Motivos, "Ninguna medida tiene precio")
		}
		// «Nunca se vendió» se dice con cualquier umbral: con 12 meses no salía
		// y con 1 sí, siendo el mismo producto (M2S4-033). Pero no de lo que se
		// compró dentro del umbral: la escalera recibida hoy salía «Nunca se
		// vendió» el mismo día en que entró (M4-015).
		peso[c.ID] = len(c.Motivos)
		compradoHacePoco := f.UltimaCompra.Valid && !f.UltimaCompra.Time.Before(corte)
		if len(c.Motivos) > 0 && !f.UltimaVenta.Valid && !compradoHacePoco && !slices.Contains(c.Motivos, "Nunca se vendió") {
			c.Motivos = append([]string{"Nunca se vendió"}, c.Motivos...)
		}
		if len(c.Motivos) > 0 {
			out = append(out, c)
		}
	}
	slices.SortStableFunc(out, func(a, b Candidato) int { return peso[b.ID] - peso[a.ID] })
	return out, nil
}
