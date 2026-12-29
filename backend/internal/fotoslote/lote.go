package fotoslote

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/plataforma"
	"mjbj/internal/productos"
	"mjbj/internal/revalidar"
	"mjbj/internal/roles"
	"mjbj/internal/sqlc"
	"mjbj/internal/subidas"
)

// Pantalla es la del panel que decide quién carga fotos: la misma que sube
// una foto desde la ficha del producto.
const Pantalla = "/admin/productos"

// Los topes de un lote.
const (
	TopeLote     = 200
	VenceLote    = time.Hour
	Concurrencia = 3  // pocas a la vez: la VPS atiende el mostrador al mismo tiempo
	Muestras     = 10 // las miniaturas que se devuelven para controlar
)

// Los modos de cada foto.
const (
	Sumar      = "sumar"      // se agrega al final de la galería
	Principal  = "principal"  // se agrega y pasa a ser la primera
	Reemplazar = "reemplazar" // pasa a ser la primera y la principal de antes se saca (se puede recuperar 30 días)
)

// Pedido es una foto para cargar: de un link o de bytes (un ZIP, el
// formulario del celular). Sin Producto, se reparte por el código que lleve
// el nombre del archivo.
type Pedido struct {
	Producto string `json:"producto"`
	URL      string `json:"url,omitempty"`
	Modo     string `json:"modo,omitempty"`
	Nombre   string `json:"nombre,omitempty"`
	Datos    []byte `json:"-"`
}

// Item es cómo quedó cada pedido en la vista previa.
type Item struct {
	N              int    `json:"n"`
	Origen         string `json:"origen"`
	Producto       string `json:"producto,omitempty"`
	ProductoID     string `json:"productoId,omitempty"`
	ProductoNombre string `json:"productoNombre,omitempty"`
	Codigo         string `json:"codigo,omitempty"`
	Modo           string `json:"modo"`
	Lista          bool   `json:"lista"`
	Motivo         string `json:"motivo,omitempty"`
	FotosActuales  int    `json:"fotosActuales"`
	Reemplaza      bool   `json:"reemplaza"`
	Ancho          int    `json:"ancho,omitempty"`
	Alto           int    `json:"alto,omitempty"`
	KB             int    `json:"kb,omitempty"`
	Archivo        string `json:"archivo,omitempty"`
	// Miniatura no se guarda: va en la respuesta de la vista previa.
	Miniatura []byte `json:"-"`
}

// Lote es la vista previa de una carga.
type Lote struct {
	ID    string    `json:"loteId"`
	Vence time.Time `json:"vence"`
	Items []Item    `json:"items"`
}

// Resumen cuenta el lote.
func (l Lote) Resumen() map[string]int {
	r := map[string]int{"total": len(l.Items)}
	for _, it := range l.Items {
		switch {
		case !it.Lista:
			r["fallaron"]++
		case it.Reemplaza:
			r["listas"]++
			r["reemplazan"]++
		default:
			r["listas"]++
		}
	}
	return r
}

// Servicio arma y aplica los lotes.
type Servicio struct {
	pool    *pgxpool.Pool
	q       *sqlc.Queries
	disco   *subidas.Disco
	privada string
	prod    *productos.Servicio
	bajador *Bajador
	log     *slog.Logger
	ahora   func() time.Time
}

// Nuevo arma el servicio. `privada` es CARPETA_PRIVADA: ahí esperan las
// fotos preparadas hasta el «confirmar».
func Nuevo(pool *pgxpool.Pool, disco *subidas.Disco, privada string, log *slog.Logger) *Servicio {
	return &Servicio{pool: pool, q: sqlc.New(pool), disco: disco, privada: privada, prod: productos.Nuevo(pool, disco, log),
		bajador: NuevoBajador(nil), log: log, ahora: func() time.Time { return time.Now().UTC() }}
}

// ConBajador cambia el bajador (las pruebas).
func (s *Servicio) ConBajador(b *Bajador) *Servicio { s.bajador = b; return s }

// Bajador es el que usa el servicio (para listar una carpeta de Drive con
// la misma protección).
func (s *Servicio) Bajador() *Bajador { return s.bajador }

// Permitido dice si la sesión carga fotos.
func Permitido(ses *auth.Sesion) bool { return ses.Tiene(roles.QuienEntra(Pantalla)...) }

func exigir(ses *auth.Sesion) error {
	if !Permitido(ses) {
		return plataforma.NuevoProblema(403, "Tu puesto no carga fotos de productos.")
	}
	return nil
}

// --- encontrar el producto ---

// Producto es a qué producto va una foto.
type Producto struct {
	ID, Nombre, Codigo string
	Fotos              int
}

// Buscar encuentra un producto por su id, el id de una medida, el código
// (SKU) de una medida o el slug. Nil si no hay.
func (s *Servicio) Buscar(ctx context.Context, ref string) (*Producto, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, nil
	}
	var p Producto
	err := s.pool.QueryRow(ctx, `
		SELECT p.id::text, p.name, coalesce((SELECT v.sku FROM product_variants v WHERE v.product_id = p.id AND
		         (upper(trim(v.sku)) = upper($1) OR v.id::text = $1) LIMIT 1),
		         (SELECT v.sku FROM product_variants v WHERE v.product_id = p.id ORDER BY v.sort_order, v.sku LIMIT 1), ''),
		       (SELECT count(*) FROM product_images i WHERE i.product_id = p.id)
		FROM products p
		WHERE p.id::text = $1 OR p.slug = $1
		   OR p.id = (SELECT v.product_id FROM product_variants v WHERE upper(trim(v.sku)) = upper($1) OR v.id::text = $1
		              ORDER BY v.active DESC LIMIT 1)
		ORDER BY (p.id::text = $1) DESC LIMIT 1`, ref).Scan(&p.ID, &p.Nombre, &p.Codigo, &p.Fotos)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &p, err
}

// Codigos son todos los códigos de las medidas, en mayúsculas, con su
// producto: para repartir por el nombre del archivo.
func (s *Servicio) Codigos(ctx context.Context) (map[string]string, error) {
	filas, err := s.pool.Query(ctx, `SELECT upper(trim(sku)), product_id::text FROM product_variants WHERE trim(sku) <> ''`)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	out := map[string]string{}
	for filas.Next() {
		var c, p string
		if err := filas.Scan(&c, &p); err != nil {
			return nil, err
		}
		out[c] = p
	}
	return out, filas.Err()
}

var (
	reExtension = regexp.MustCompile(`\.[A-Za-z0-9]{2,5}$`)
	reCopia     = regexp.MustCompile(`(?:[ _-]+\d{1,2}|\s*\(\d{1,2}\))$`)
	reSeparador = regexp.MustCompile(`[\s_.,;()\[\]]+`)
)

// CodigoEnElNombre busca el código de un producto en el nombre de un
// archivo: «FEN18.jpg», «FEN18-2.jpg», «FEN18 (1).webp», «Fenolico_FEN18
// frente.png». Primero el nombre entero, después sin el número de copia,
// después cada pedazo, y por último el código más largo que aparezca entre
// separadores. Vacío si no hay ninguno.
func CodigoEnElNombre(nombre string, codigos map[string]string) string {
	base := strings.ToUpper(strings.TrimSpace(reExtension.ReplaceAllString(path.Base(nombre), "")))
	if base == "" {
		return ""
	}
	for _, c := range []string{base, reCopia.ReplaceAllString(base, "")} {
		if _, ok := codigos[c]; ok {
			return c
		}
	}
	partes := reSeparador.Split(base, -1)
	for _, p := range partes {
		for _, c := range []string{p, reCopia.ReplaceAllString(p, "")} {
			if _, ok := codigos[c]; ok && c != "" {
				return c
			}
		}
	}
	// El más largo primero: «FEN18» no tiene que ganarle a «FEN18-ESP».
	var largos []string
	for c := range codigos {
		if len(c) >= 3 && strings.Contains(base, c) {
			largos = append(largos, c)
		}
	}
	sort.Slice(largos, func(i, j int) bool {
		return len(largos[i]) > len(largos[j]) || (len(largos[i]) == len(largos[j]) && largos[i] < largos[j])
	})
	for _, c := range largos {
		i := strings.Index(base, c)
		antes := i == 0 || !alfanumerico(base[i-1])
		despues := i+len(c) == len(base) || !alfanumerico(base[i+len(c)])
		if antes && despues {
			return c
		}
	}
	return ""
}

func alfanumerico(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

// --- la vista previa ---

func nuevoID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

func (s *Servicio) carpeta(id string) string { return filepath.Join(s.privada, "lotes", id) }

// Preparar baja, revisa y prepara las fotos sin tocar el catálogo, y guarda
// el lote para el «confirmar». `conexion` es la conexión de Claude que lo
// pidió (solo ella lo confirma), vacía si viene del panel.
func (s *Servicio) Preparar(ctx context.Context, ses *auth.Sesion, conexion, origen string, pedidos []Pedido) (Lote, error) {
	if err := exigir(ses); err != nil {
		return Lote{}, err
	}
	if len(pedidos) == 0 {
		return Lote{}, motivo("No hay fotos para cargar.")
	}
	if len(pedidos) > TopeLote {
		return Lote{}, motivo("Son %d fotos: el tope por lote es %d. Partilo en varios.", len(pedidos), TopeLote)
	}
	var codigos map[string]string
	for _, p := range pedidos {
		if strings.TrimSpace(p.Producto) == "" {
			c, err := s.Codigos(ctx)
			if err != nil {
				return Lote{}, err
			}
			codigos = c
			break
		}
	}
	l := Lote{ID: nuevoID(), Vence: s.ahora().Add(VenceLote), Items: make([]Item, len(pedidos))}
	if err := os.MkdirAll(s.carpeta(l.ID), 0o700); err != nil {
		return Lote{}, err
	}
	var mu sync.Mutex
	turnos := make(chan struct{}, Concurrencia)
	var wg sync.WaitGroup
	for i, p := range pedidos {
		wg.Add(1)
		turnos <- struct{}{}
		go func(i int, p Pedido) {
			defer func() { <-turnos; wg.Done() }()
			it := s.prepararUno(ctx, l.ID, i, p, codigos)
			mu.Lock()
			l.Items[i] = it
			mu.Unlock()
		}(i, p)
	}
	wg.Wait()
	// Reemplazar dos veces el mismo producto en un lote: la segunda suma.
	vistos := map[string]bool{}
	muestras := 0
	for i := range l.Items {
		it := &l.Items[i]
		if !it.Lista {
			continue
		}
		if it.Modo == Reemplazar {
			if vistos[it.ProductoID] {
				it.Modo, it.Reemplaza = Principal, false
			}
			vistos[it.ProductoID] = true
		}
		if muestras < Muestras {
			if b, err := os.ReadFile(filepath.Join(s.carpeta(l.ID), it.Archivo)); err == nil {
				if m, err := Miniatura(b); err == nil {
					it.Miniatura = m
					muestras++
				}
			}
		}
	}
	var con *string
	if conexion != "" {
		con = &conexion
	}
	crudo, _ := json.Marshal(l.Items)
	if _, err := s.pool.Exec(ctx, `INSERT INTO fotos_lotes (id, user_id, conexion_id, origen, items, vence_at) VALUES ($1, $2, $3, $4, $5, $6)`,
		l.ID, ses.UserID, con, origen, crudo, l.Vence); err != nil {
		_ = os.RemoveAll(s.carpeta(l.ID))
		return Lote{}, err
	}
	return l, nil
}

func (s *Servicio) prepararUno(ctx context.Context, lote string, i int, p Pedido, codigos map[string]string) Item {
	it := Item{N: i + 1, Origen: p.URL, Producto: strings.TrimSpace(p.Producto), Modo: p.Modo}
	if it.Origen == "" {
		it.Origen = p.Nombre
	}
	switch it.Modo {
	case Sumar, Principal, Reemplazar:
	case "":
		it.Modo = Sumar
	default:
		it.Motivo = "El modo es sumar, principal o reemplazar."
		return it
	}
	ref := it.Producto
	if ref == "" {
		nombre := p.Nombre
		if nombre == "" {
			if u, err := url.Parse(p.URL); err == nil {
				nombre = path.Base(u.Path)
			}
		}
		ref = CodigoEnElNombre(nombre, codigos)
		if ref == "" {
			it.Motivo = "El nombre «" + nombre + "» no lleva el código de ningún producto."
			return it
		}
		it.Producto = ref
	}
	prod, err := s.Buscar(ctx, ref)
	if err != nil {
		it.Motivo = "No se pudo buscar el producto."
		s.log.Error("fotos: buscar el producto", "error", err)
		return it
	}
	if prod == nil {
		it.Motivo = "No hay ningún producto con el código o id «" + ref + "»."
		return it
	}
	it.ProductoID, it.ProductoNombre, it.Codigo, it.FotosActuales = prod.ID, prod.Nombre, prod.Codigo, prod.Fotos
	it.Reemplaza = it.Modo == Reemplazar && prod.Fotos > 0
	datos := p.Datos
	if datos == nil {
		if strings.TrimSpace(p.URL) == "" {
			it.Motivo = "Falta el link de la foto."
			return it
		}
		links, err := s.bajador.Resolver(ctx, p.URL, 1)
		if err == nil {
			datos, _, err = s.bajador.Bajar(ctx, links[0], TopeFoto, TiempoPorUno)
		}
		if err != nil {
			it.Motivo = mensaje(err)
			return it
		}
	}
	foto, err := Preparar(datos)
	if err != nil {
		it.Motivo = mensaje(err)
		return it
	}
	it.Archivo = strconv.Itoa(i+1) + ".jpg"
	if err := os.WriteFile(filepath.Join(s.carpeta(lote), it.Archivo), foto.Datos, 0o600); err != nil {
		it.Motivo = "No se pudo guardar la foto preparada."
		return it
	}
	it.Lista, it.Ancho, it.Alto, it.KB = true, foto.Ancho, foto.Alto, len(foto.Datos)/1024
	return it
}

func mensaje(err error) string {
	var e *ErrBajar
	if errors.As(err, &e) {
		return e.Motivo
	}
	return "No se pudo."
}

// --- aplicar ---

// Resultado es lo que hizo el «confirmar».
type Resultado struct {
	Cargadas     int      `json:"cargadas"`
	Reemplazos   int      `json:"reemplazos"`
	Productos    int      `json:"productos"`
	NoSePudieron []string `json:"noSePudieron"`
}

var ErrLoteVencido = motivo("Ese lote venció (dura una hora), ya se aplicó o es de otra persona o conexión. Armá uno nuevo.")

// Aplicar carga en el catálogo todo lo que quedó listo, con una sola
// confirmación: sube cada foto como lo hace la ficha del producto, la pone
// primera si se pidió, saca la principal de antes al reemplazar (queda en
// «Fotos sacadas», se recupera 30 días), revalida el catálogo y deja una
// línea en la bitácora por lote. Una vez sola.
func (s *Servicio) Aplicar(ctx context.Context, ses *auth.Sesion, conexion, id string) (Resultado, error) {
	r := Resultado{NoSePudieron: []string{}}
	if err := exigir(ses); err != nil {
		return r, err
	}
	if !plataforma.UUIDValido(id) {
		return r, motivo("Ese loteId no es válido.")
	}
	var crudo []byte
	err := s.pool.QueryRow(ctx, `UPDATE fotos_lotes SET aplicado_at = now()
		WHERE id = $1 AND user_id = $2 AND coalesce(conexion_id::text, '') = $3 AND aplicado_at IS NULL AND vence_at > now()
		RETURNING items`, id, ses.UserID, conexion).Scan(&crudo)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, ErrLoteVencido
	}
	if err != nil {
		return r, err
	}
	var items []Item
	if err := json.Unmarshal(crudo, &items); err != nil {
		return r, err
	}
	// La principal de antes de cada producto que se reemplaza, leída antes de
	// subir nada (las del lote no se sacan entre ellas).
	anterior := map[string]string{}
	for _, it := range items {
		if it.Lista && it.Modo == Reemplazar {
			var img string
			if err := s.pool.QueryRow(ctx, `SELECT id::text FROM product_images WHERE product_id = $1 ORDER BY sort_order, created_at LIMIT 1`,
				it.ProductoID).Scan(&img); err == nil {
				anterior[it.ProductoID] = img
			}
		}
	}
	tocados := map[string]bool{}
	for _, it := range items {
		if !it.Lista {
			continue
		}
		datos, err := os.ReadFile(filepath.Join(s.carpeta(id), it.Archivo))
		if err == nil {
			err = s.aplicarUna(ctx, ses, it.ProductoID, it.Modo, datos, anterior)
		}
		if err != nil {
			r.NoSePudieron = append(r.NoSePudieron, fmt.Sprintf("%d. %s: %s", it.N, it.ProductoNombre, motivoDe(err)))
			continue
		}
		r.Cargadas++
		if it.Modo == Reemplazar && anterior[it.ProductoID] != "" {
			r.Reemplazos++
		}
		tocados[it.ProductoID] = true
	}
	r.Productos = len(tocados)
	_ = os.RemoveAll(s.carpeta(id))
	s.despues(ctx, ses, fmt.Sprintf("Cargó %d fotos en %d productos", r.Cargadas, r.Productos), id, r)
	return r, nil
}

func (s *Servicio) aplicarUna(ctx context.Context, ses *auth.Sesion, producto, modo string, datos []byte, anterior map[string]string) error {
	img, _, err := s.prod.SubirImagen(ctx, producto, datos, "image/jpeg")
	if err != nil {
		return err
	}
	if modo == Principal || modo == Reemplazar {
		if _, err := s.prod.HacerPrincipal(ctx, img); err != nil {
			return err
		}
	}
	if modo == Reemplazar {
		if vieja := anterior[producto]; vieja != "" {
			if _, err := s.prod.BorrarImagen(ctx, ses, vieja); err != nil {
				s.log.Warn("fotos: no se pudo sacar la principal de antes", "imagen", vieja, "error", err)
			}
		}
	}
	return nil
}

func motivoDe(err error) string {
	var p *plataforma.Problema
	if errors.As(err, &p) {
		if p.Detalle != "" {
			return p.Detalle
		}
		for _, m := range p.Errores {
			return m
		}
		return p.Titulo
	}
	return mensaje(err)
}

// despues revalida el catálogo (la portada, la ficha, el buscador) y anota
// la carga en la bitácora.
func (s *Servicio) despues(ctx context.Context, ses *auth.Sesion, desc, id string, detalle any) {
	ctx = context.WithoutCancel(ctx)
	if err := revalidar.Encolar(ctx, s.q, revalidar.Aviso{Etiquetas: []string{"catalogo"}, Rutas: []string{"/admin/productos"}}); err != nil {
		s.log.Warn("fotos: no se pudo revalidar el catálogo", "error", err)
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaImportar, "fotos", id, desc, detalle)
}

// Archivo es una foto preparada de un lote (la miniatura de la pantalla).
func (s *Servicio) FotoDelLote(id, archivo string) ([]byte, error) {
	if !plataforma.UUIDValido(id) || !regexp.MustCompile(`^\d{1,3}\.jpg$`).MatchString(archivo) {
		return nil, os.ErrNotExist
	}
	return os.ReadFile(filepath.Join(s.carpeta(id), archivo))
}

// Limpiar borra los lotes vencidos con sus archivos y los links para subir
// vencidos. Va en la limpieza diaria del worker.
func (s *Servicio) Limpiar(ctx context.Context) (int, error) {
	filas, err := s.pool.Query(ctx, `DELETE FROM fotos_lotes WHERE vence_at < now() - interval '1 hour' OR aplicado_at < now() - interval '1 day' RETURNING id::text`)
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(filas, pgx.RowTo[string])
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		_ = os.RemoveAll(s.carpeta(id))
	}
	_, err = s.pool.Exec(ctx, `DELETE FROM fotos_enlaces WHERE vence_at < now() - interval '7 days'`)
	return len(ids), err
}

// --- lo que falta ---

// SinFoto es un producto sin ninguna foto.
type SinFoto struct {
	ID       string  `json:"id"`
	Codigo   string  `json:"codigo"`
	Nombre   string  `json:"nombre"`
	Rubro    string  `json:"rubro"`
	Subrubro *string `json:"subrubro"`
	Marca    *string `json:"marca"`
	Medidas  string  `json:"medidas"`
	Codigos  string  `json:"codigos"`
}

// ProductosSinFoto son los productos activos sin ninguna foto, de a
// páginas, con lo que hace falta para buscarle una: código, nombre, rubro,
// marca y medidas.
func (s *Servicio) ProductosSinFoto(ctx context.Context, buscar, rubro string, pagina, porPagina int) ([]SinFoto, int, error) {
	if porPagina <= 0 || porPagina > 200 {
		porPagina = 50
	}
	if pagina < 1 {
		pagina = 1
	}
	var total int
	filtro := `p.active AND NOT EXISTS (SELECT 1 FROM product_images i WHERE i.product_id = p.id)
		AND ($1 = '' OR f_unaccent(p.name) ILIKE '%' || f_unaccent($1) || '%' OR EXISTS (SELECT 1 FROM product_variants v WHERE v.product_id = p.id AND v.sku ILIKE $1 || '%'))
		AND ($2 = '' OR f_unaccent(c.name) ILIKE '%' || f_unaccent($2) || '%' OR c.slug = $2)`
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM products p JOIN categories c ON c.id = p.category_id WHERE `+filtro, buscar, rubro).Scan(&total); err != nil {
		return nil, 0, err
	}
	filas, err := s.pool.Query(ctx, `SELECT p.id::text,
		  coalesce((SELECT v.sku FROM product_variants v WHERE v.product_id = p.id ORDER BY v.active DESC, v.sort_order, v.sku LIMIT 1), ''),
		  p.name, c.name, p.subcategory, p.brand,
		  coalesce((SELECT string_agg(v.label, ', ' ORDER BY v.sort_order, v.sku) FROM product_variants v WHERE v.product_id = p.id AND v.active), ''),
		  coalesce((SELECT string_agg(v.sku, ', ' ORDER BY v.sort_order, v.sku) FROM product_variants v WHERE v.product_id = p.id AND v.active), '')
		FROM products p JOIN categories c ON c.id = p.category_id
		WHERE `+filtro+` ORDER BY c.name, p.name LIMIT $3 OFFSET $4`, buscar, rubro, porPagina, (pagina-1)*porPagina)
	if err != nil {
		return nil, 0, err
	}
	out, err := pgx.CollectRows(filas, func(r pgx.CollectableRow) (SinFoto, error) {
		var f SinFoto
		return f, r.Scan(&f.ID, &f.Codigo, &f.Nombre, &f.Rubro, &f.Subrubro, &f.Marca, &f.Medidas, &f.Codigos)
	})
	return out, total, err
}

// FotoPrincipal es la miniatura de la foto principal de un producto, o nil.
func (s *Servicio) FotoPrincipal(ctx context.Context, producto string) []byte {
	var u string
	if err := s.pool.QueryRow(ctx, `SELECT url FROM product_images WHERE product_id::text = $1 ORDER BY sort_order, created_at LIMIT 1`,
		producto).Scan(&u); err != nil {
		return nil
	}
	datos, _ := s.disco.LeerGuardado(u)
	if datos == nil {
		return nil
	}
	m, err := Miniatura(datos)
	if err != nil {
		return nil
	}
	return m
}
