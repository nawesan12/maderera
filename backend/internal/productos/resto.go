package productos

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
	"mjbj/internal/subidas"
)

// --- rubros ---

// RubroDeCategoria es un rubro en la pantalla de rubros, con cuántos
// productos lo tienen asignado y cuántos lo nombran como texto sin tenerlo
// (lo que queda por enganchar de cuando el rubro era texto libre).
type RubroDeCategoria struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Slug      string `json:"slug"`
	Active    bool   `json:"active"`
	Productos int32  `json:"productos"`
	Inactivos int32  `json:"inactivos"`
	Sueltos   int32  `json:"sueltos"`
}

// CategoriaConRubros agrupa los rubros. El slug es para llevar a sus
// productos con un toque (`/admin/productos?cat=`).
type CategoriaConRubros struct {
	ID     string             `json:"id"`
	Slug   string             `json:"slug"`
	Name   string             `json:"name"`
	Rubros []RubroDeCategoria `json:"rubros"`
	// Productos son todos los de la categoría (también los ocultos) y
	// SinRubro, los que no tienen subcategoría: sumando las filas no se
	// llega al total, y la cabecera mentía.
	Productos int32 `json:"productos"`
	SinRubro  int32 `json:"sinRubro"`
}

// RubrosPorCategoria es rubrosPorCategoria.
func (s *Servicio) RubrosPorCategoria(ctx context.Context) ([]CategoriaConRubros, error) {
	cats, err := s.q.CategoriasOrdenadas(ctx)
	if err != nil {
		return nil, err
	}
	rubros, err := s.q.RubrosAdmin(ctx)
	if err != nil {
		return nil, err
	}
	conteos, err := s.q.ConteoPorRubro(ctx)
	if err != nil {
		return nil, err
	}
	sueltos, err := s.q.SueltosPorTexto(ctx)
	if err != nil {
		return nil, err
	}
	porRubro, apagados := map[string]int32{}, map[string]int32{}
	for _, c := range conteos {
		if c.SubcategoryID != nil {
			porRubro[*c.SubcategoryID] = c.Cuantos
			apagados[*c.SubcategoryID] = c.Inactivos
		}
	}
	totales, sinRubro := map[string]int32{}, map[string]int32{}
	filas, err := s.pool.Query(ctx, `SELECT category_id, count(*)::int, (count(*) FILTER (WHERE subcategory_id IS NULL))::int
		FROM products GROUP BY category_id`)
	if err != nil {
		return nil, err
	}
	for filas.Next() {
		var id string
		var n, sin int32
		if err := filas.Scan(&id, &n, &sin); err != nil {
			filas.Close()
			return nil, err
		}
		totales[id], sinRubro[id] = n, sin
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return nil, err
	}
	porTexto := map[string]int32{}
	for _, x := range sueltos {
		porTexto[x.CategoryID+":"+x.Texto] = x.Cuantos
	}
	out := make([]CategoriaConRubros, 0, len(cats))
	for _, c := range cats {
		g := CategoriaConRubros{ID: c.ID, Slug: c.Slug, Name: c.Name, Rubros: []RubroDeCategoria{},
			Productos: totales[c.ID], SinRubro: sinRubro[c.ID]}
		for _, r := range rubros {
			if r.CategoryID == c.ID {
				g.Rubros = append(g.Rubros, RubroDeCategoria{r.ID, r.Name, r.Slug, r.Active, porRubro[r.ID], apagados[r.ID],
					porTexto[c.ID+":"+strings.ToLower(quitarTildes(r.Name))]})
			}
		}
		out = append(out, g)
	}
	return out, nil
}

// CrearRubro agrega uno al final de su categoría y devuelve su id: quien lo
// crea desde un desplegable (la ficha del producto) lo deja elegido.
func (s *Servicio) CrearRubro(ctx context.Context, ses *auth.Sesion, categoria, nombre string) (string, error) {
	nombre = strings.TrimSpace(nombre)
	switch {
	case !plataforma.UUIDValido(categoria):
		return "", plataforma.Invalido(map[string]string{"categoryId": "Elegí una categoría."})
	case plataforma.LargoJS(nombre) < 2:
		return "", plataforma.Invalido(map[string]string{"name": "El nombre es muy corto."})
	case plataforma.LargoJS(nombre) > 80:
		return "", plataforma.Invalido(map[string]string{"name": demasiadoLargo(80)})
	}
	slug := GenerarSlug(nombre)
	if slug == "" {
		return "", plataforma.Invalido(map[string]string{"name": "Ese nombre no deja armar una dirección web."})
	}
	if _, err := s.q.RubroExiste(ctx, sqlc.RubroExisteParams{CategoryID: categoria, Slug: slug}); err == nil {
		return "", plataforma.Invalido(map[string]string{"name": "Esa categoría ya tiene una subcategoría con ese nombre."})
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	// Renombrada, una vieja conserva su slug: «Fenolicos» rebautizada
	// «Placas fenólicas» sigue ocupando `fenolicos`, así que además del slug
	// se mira el nombre.
	if _, err := s.q.NombreDeRubroRepetido(ctx, sqlc.NombreDeRubroRepetidoParams{Categoria: categoria, ID: "00000000-0000-0000-0000-000000000000", Nombre: nombre}); err == nil {
		return "", plataforma.Invalido(map[string]string{"name": "Esa categoría ya tiene una subcategoría con ese nombre."})
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	orden, err := s.q.SiguienteOrdenDeRubro(ctx, categoria)
	if err != nil {
		return "", err
	}
	id, err := s.q.CrearRubro(ctx, sqlc.CrearRubroParams{CategoryID: categoria, Slug: slug, Name: nombre, SortOrder: orden})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23503" {
		return "", plataforma.Invalido(map[string]string{"categoryId": "Esa categoría ya no existe."})
	}
	if err != nil {
		return "", err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaCrear, "producto", id, `Creó la subcategoría "`+nombre+`"`, nil)
	return id, nil
}

// ActivarRubro lo da de baja o lo reactiva.
func (s *Servicio) ActivarRubro(ctx context.Context, ses *auth.Sesion, id string, activo bool) error {
	nombre, err := s.q.CambiarRubroActivo(ctx, sqlc.CambiarRubroActivoParams{ID: id, Active: activo})
	if errors.Is(err, pgx.ErrNoRows) {
		return plataforma.NuevoProblema(404, "Ese rubro no existe.")
	}
	if err != nil {
		return err
	}
	accion, verbo := sqlc.AccionAuditoriaEliminar, "Apagó"
	if activo {
		accion, verbo = sqlc.AccionAuditoriaEditar, "Prendió"
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, accion, "producto", id, verbo+` la subcategoría "`+nombre+`"`, nil)
	return nil
}

// Enganchar les asigna el rubro a los productos de su categoría que lo
// nombran como texto y no tienen rubro. Devuelve el mensaje para la pantalla.
func (s *Servicio) Enganchar(ctx context.Context, id string) (string, error) {
	r, err := s.q.RubroPorID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", plataforma.NuevoProblema(404, "Ese rubro no existe.")
	}
	if err != nil {
		return "", err
	}
	n, err := s.q.EngancharPorTexto(ctx, sqlc.EngancharPorTextoParams{Rubro: &r.ID, Categoria: r.CategoryID, Nombre: r.Name})
	if err != nil {
		return "", err
	}
	if n == 0 {
		return `No quedaba ningún producto suelto que dijera "` + r.Name + `".`, nil
	}
	plural := "s"
	if n == 1 {
		plural = ""
	}
	return strconv.FormatInt(n, 10) + " producto" + plural + " enganchado" + plural + ` a "` + r.Name + `".`, nil
}

// --- sugeridos ---

// Sugerido es uno cargado.
type Sugerido struct {
	ID               string  `json:"id"`
	RelatedProductID string  `json:"relatedProductId"`
	Nombre           string  `json:"nombre"`
	Categoria        string  `json:"categoria"`
	Imagen           *string `json:"imagen"`
	Activo           bool    `json:"activo"`
	Tipo             string  `json:"tipo"`
	Orden            int32   `json:"orden"`
}

// Sugeridos de un producto, por tipo y orden.
func (s *Servicio) Sugeridos(ctx context.Context, id string) ([]Sugerido, error) {
	filas, err := s.q.SugeridosDelProducto(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]Sugerido, len(filas))
	for i, f := range filas {
		cat := "Sin categoría"
		if f.Categoria != nil {
			cat = *f.Categoria
		}
		out[i] = Sugerido{f.ID, f.RelatedProductID, f.Nombre, cat, nulo(f.Imagen), f.Activo, string(f.Tipo), f.Orden}
	}
	return out, nil
}

// AgregarSugerido lo suma al final de su tipo. Devuelve el mensaje.
func (s *Servicio) AgregarSugerido(ctx context.Context, ses *auth.Sesion, producto, sugerido, tipo string) (string, error) {
	if !plataforma.UUIDValido(sugerido) || (tipo != "complementario" && tipo != "similar") {
		return "", plataforma.Invalido(map[string]string{"relatedProductId": "Elegí un producto de la lista."})
	}
	if producto == sugerido {
		return "", plataforma.Invalido(map[string]string{"relatedProductId": "Un producto no puede sugerirse a sí mismo."})
	}
	nombre, err := s.q.NombreDeProducto(ctx, sugerido)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", plataforma.Invalido(map[string]string{"relatedProductId": "Ese producto ya no existe."})
	}
	if err != nil {
		return "", err
	}
	t := sqlc.TipoRelacionProducto(tipo)
	ultimo, err := s.q.UltimoOrdenSugerido(ctx, sqlc.UltimoOrdenSugeridoParams{ProductID: producto, Tipo: t})
	if err != nil {
		return "", err
	}
	_, err = s.q.AgregarSugerido(ctx, sqlc.AgregarSugeridoParams{ProductID: producto, RelatedProductID: sugerido, Tipo: t, Orden: ultimo + 1})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", plataforma.Invalido(map[string]string{"relatedProductId": nombre + " ya estaba en la lista."})
	}
	if err != nil {
		return "", err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "producto", producto, "Agregó "+nombre+" como "+tipo, nil)
	return nombre + " quedó como " + tipo + ".", nil
}

// QuitarSugerido saca una relación.
func (s *Servicio) QuitarSugerido(ctx context.Context, ses *auth.Sesion, producto, relacion string) error {
	n, err := s.q.QuitarSugerido(ctx, sqlc.QuitarSugeridoParams{ID: relacion, ProductID: producto})
	if err != nil {
		return err
	}
	if n == 0 {
		return plataforma.NuevoProblema(404, "Esa relación ya no estaba.")
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "producto", producto, "Quitó un producto sugerido", nil)
	return nil
}

// --- imágenes ---

// SubirImagen la guarda y la suma al final de la galería.
func (s *Servicio) SubirImagen(ctx context.Context, producto string, datos []byte, tipo string) (id, url string, err error) {
	if len(datos) == 0 {
		return "", "", plataforma.Invalido(map[string]string{"archivo": "Elegí una imagen."})
	}
	if _, err := s.q.NombreDeProducto(ctx, producto); errors.Is(err, pgx.ErrNoRows) {
		return "", "", plataforma.NuevoProblema(404, "Falta el producto.")
	} else if err != nil {
		return "", "", err
	}
	url, err = s.disco.GuardarImagen(datos, tipo, "producto")
	var e *subidas.ErrSubida
	if errors.As(err, &e) {
		return "", "", plataforma.Invalido(map[string]string{"archivo": e.Mensaje})
	}
	if err != nil {
		return "", "", err
	}
	orden, err := s.q.SiguienteOrdenDeImagen(ctx, producto)
	if err == nil {
		id, err = s.q.CrearImagen(ctx, sqlc.CrearImagenParams{ProductID: producto, Url: url, SortOrder: orden})
	}
	if err != nil {
		_ = s.disco.Borrar(url)
		return "", "", err
	}
	return id, url, nil
}

// VidaDeFotoSacada es cuánto se puede recuperar una foto sacada del
// producto: después la limpieza la borra con su archivo.
const VidaDeFotoSacada = 30 * 24 * time.Hour

// BorrarImagen la saca de la galería (casos, 40): la fila pasa a
// fotos_sacadas (00840) y el archivo queda en el disco, así se recupera con
// «Deshacer» o desde «Fotos sacadas» durante VidaDeFotoSacada. Antes se
// borraba del disco en el acto y sin bitácora. Devuelve el producto.
func (s *Servicio) BorrarImagen(ctx context.Context, ses *auth.Sesion, id string) (string, error) {
	var producto, nombre string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `WITH sale AS (DELETE FROM product_images WHERE id = $1 RETURNING *)
			INSERT INTO fotos_sacadas (id, product_id, url, alt, sort_order, origen_biblioteca, variant_id, sacada_por)
			SELECT id, product_id, url, alt, sort_order, origen_biblioteca, variant_id, $2 FROM sale
			RETURNING product_id, (SELECT name FROM products WHERE id = fotos_sacadas.product_id)`, id, ses.UserID).Scan(&producto, &nombre)
		if errors.Is(err, pgx.ErrNoRows) {
			return plataforma.NuevoProblema(404, "Esa imagen ya no está.")
		}
		if err != nil {
			return err
		}
		// Si era de la biblioteca de fotos, queda descartada: no vuelve al
		// crear la medida otra vez ni con `mjbj fotos adjuntar` (00186).
		_, err = tx.Exec(ctx, `INSERT INTO fotos_biblioteca_descartadas (product_id, origen)
			SELECT product_id, origen_biblioteca FROM fotos_sacadas WHERE id = $1 AND origen_biblioteca IS NOT NULL
			ON CONFLICT DO NOTHING`, id)
		return err
	})
	if err != nil {
		return "", err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEliminar, "producto", producto, "Sacó una foto de "+nombre, map[string]string{"foto": id})
	return producto, nil
}

// FotoSacada es una foto que se sacó y todavía se puede recuperar.
type FotoSacada struct {
	ID       string    `json:"id"`
	URL      string    `json:"url"`
	SacadaAt time.Time `json:"sacadaAt"`
}

// RecuperarImagen vuelve a poner una foto sacada, al final de la galería
// (o donde estaba, si no se movió nada), atada a su variante si sigue.
func (s *Servicio) RecuperarImagen(ctx context.Context, ses *auth.Sesion, id string) (string, error) {
	var producto, nombre string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `WITH vuelve AS (DELETE FROM fotos_sacadas WHERE id = $1 RETURNING *)
			INSERT INTO product_images (id, product_id, url, alt, sort_order, origen_biblioteca, variant_id)
			SELECT v.id, v.product_id, v.url, v.alt, v.sort_order,
			       CASE WHEN EXISTS (SELECT 1 FROM product_images i WHERE i.product_id = v.product_id AND i.origen_biblioteca = v.origen_biblioteca)
			            THEN NULL ELSE v.origen_biblioteca END,
			       v.variant_id
			FROM vuelve v
			RETURNING product_id, (SELECT name FROM products WHERE id = product_images.product_id)`, id).Scan(&producto, &nombre)
		if errors.Is(err, pgx.ErrNoRows) {
			return plataforma.NuevoProblema(404, "Esa foto ya no se puede recuperar.")
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM fotos_biblioteca_descartadas d USING product_images i
			WHERE i.id = $1 AND d.product_id = i.product_id AND d.origen = i.origen_biblioteca`, id)
		return err
	})
	if err != nil {
		return "", err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "producto", producto, "Recuperó una foto de "+nombre, map[string]string{"foto": id})
	return producto, nil
}

// LimpiarFotosSacadas borra, con su archivo, las fotos sacadas hace más de
// vida. Devuelve cuántas.
func (s *Servicio) LimpiarFotosSacadas(ctx context.Context, vida time.Duration) (int, error) {
	filas, err := s.pool.Query(ctx, `DELETE FROM fotos_sacadas WHERE sacada_at < now() - make_interval(secs => $1)
		RETURNING url, EXISTS (SELECT 1 FROM product_images i WHERE i.url = fotos_sacadas.url)`, vida.Seconds())
	if err != nil {
		return 0, err
	}
	defer filas.Close()
	n := 0
	for filas.Next() {
		var url string
		var enUso bool
		if err := filas.Scan(&url, &enUso); err != nil {
			return n, err
		}
		n++
		// La misma foto puede estar en otro producto (la biblioteca).
		if enUso {
			continue
		}
		if err := s.disco.Borrar(url); err != nil {
			s.log.Warn("no se pudo borrar la foto sacada del disco", "url", url, "error", err)
		}
	}
	return n, filas.Err()
}

// HacerPrincipal la pone primera y corre las demás, en una transacción.
func (s *Servicio) HacerPrincipal(ctx context.Context, id string) (string, error) {
	img, err := s.q.ImagenPorID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", plataforma.NuevoProblema(404, "Esa imagen ya no está.")
	}
	if err != nil {
		return "", err
	}
	return img.ProductID, pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		todas, err := q.ImagenesDelProducto(ctx, img.ProductID)
		if err != nil {
			return err
		}
		orden := []string{id}
		for _, i := range todas {
			if i.ID != id {
				orden = append(orden, i.ID)
			}
		}
		for pos, iid := range orden {
			if err := q.OrdenarImagen(ctx, sqlc.OrdenarImagenParams{ID: iid, ProductID: img.ProductID, SortOrder: int32(pos)}); err != nil {
				return err
			}
		}
		return nil
	})
}

// MoverImagen corre una foto un lugar antes (hacia = -1) o después (+1) en
// la galería (casos de la dueña, 6: elegir el orden desde el teléfono). La
// primera es la principal.
func (s *Servicio) MoverImagen(ctx context.Context, id string, hacia int) (string, error) {
	if hacia != -1 && hacia != 1 {
		return "", plataforma.Invalido(map[string]string{"hacia": "Se mueve un lugar: antes o después."})
	}
	img, err := s.q.ImagenPorID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", plataforma.NuevoProblema(404, "Esa imagen ya no está.")
	}
	if err != nil {
		return "", err
	}
	return img.ProductID, pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		// Una a la vez por producto: dos toques rápidos no se pisan.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM products WHERE id = $1 FOR UPDATE`, img.ProductID); err != nil {
			return err
		}
		todas, err := q.ImagenesDelProducto(ctx, img.ProductID)
		if err != nil {
			return err
		}
		orden := make([]string, len(todas))
		donde := -1
		for i, x := range todas {
			orden[i] = x.ID
			if x.ID == id {
				donde = i
			}
		}
		otro := donde + hacia
		if donde < 0 || otro < 0 || otro >= len(orden) {
			return nil
		}
		orden[donde], orden[otro] = orden[otro], orden[donde]
		for pos, iid := range orden {
			if err := q.OrdenarImagen(ctx, sqlc.OrdenarImagenParams{ID: iid, ProductID: img.ProductID, SortOrder: int32(pos)}); err != nil {
				return err
			}
		}
		return nil
	})
}

// nombreDeCategoria valida el nombre como el de un rubro.
func nombreDeCategoria(nombre string) (string, error) {
	nombre = strings.TrimSpace(nombre)
	switch {
	case plataforma.LargoJS(nombre) < 2:
		return "", plataforma.Invalido(map[string]string{"name": "El nombre es muy corto."})
	case plataforma.LargoJS(nombre) > 80:
		return "", plataforma.Invalido(map[string]string{"name": demasiadoLargo(80)})
	}
	return nombre, nil
}

// CrearCategoria da de alta una categoría del catálogo. Antes solo las creaba
// la migración: si faltaba «Herrajes», no había cómo agregarla a mano.
func (s *Servicio) CrearCategoria(ctx context.Context, ses *auth.Sesion, nombre string) error {
	nombre, err := nombreDeCategoria(nombre)
	if err != nil {
		return err
	}
	slug := GenerarSlug(nombre)
	if slug == "" {
		return plataforma.Invalido(map[string]string{"name": "Ese nombre no deja armar una dirección web."})
	}
	var id string
	err = s.pool.QueryRow(ctx, `INSERT INTO categories (slug, name, sort_order)
		VALUES ($1, $2, (SELECT coalesce(max(sort_order), 0) + 1 FROM categories))
		ON CONFLICT (slug) DO NOTHING RETURNING id`, slug, nombre).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return plataforma.Invalido(map[string]string{"name": "Ya hay una categoría con ese nombre."})
	}
	if err != nil {
		return err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaCrear, "producto", id, `Creó la categoría "`+nombre+`"`, nil)
	return nil
}

// CambiarFotoDeCategoria reemplaza la foto de la categoría: la de su
// recuadro en la portada y la del menú Categorías, que leen la misma
// columna. La anterior se borra si era una subida; las de `/sitio/` son del
// repositorio y quedan.
func (s *Servicio) CambiarFotoDeCategoria(ctx context.Context, ses *auth.Sesion, id string, datos []byte, tipo string) (string, error) {
	if len(datos) == 0 {
		return "", plataforma.Invalido(map[string]string{"archivo": "Elegí una imagen."})
	}
	var nombre string
	var anterior *string
	err := s.pool.QueryRow(ctx, `SELECT name, image FROM categories WHERE id = $1`, id).Scan(&nombre, &anterior)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", plataforma.NuevoProblema(http.StatusNotFound, "No se encontró la categoría.")
	}
	if err != nil {
		return "", err
	}
	url, err := s.disco.GuardarImagen(datos, tipo, "categoria")
	var e *subidas.ErrSubida
	if errors.As(err, &e) {
		return "", plataforma.Invalido(map[string]string{"archivo": e.Mensaje})
	}
	if err != nil {
		return "", err
	}
	if _, err := s.pool.Exec(ctx, `UPDATE categories SET image = $2, updated_at = now() WHERE id = $1`, id, url); err != nil {
		_ = s.disco.Borrar(url)
		return "", err
	}
	if anterior != nil && *anterior != url {
		if err := s.disco.Borrar(*anterior); err != nil {
			s.log.Warn("no se pudo borrar la foto anterior de la categoría", "url", *anterior, "error", err)
		}
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "producto", id, `Cambió la foto de la categoría "`+nombre+`"`, nil)
	return url, nil
}

// RenombrarCategoria cambia el nombre que se ve, no la dirección web.
func (s *Servicio) RenombrarCategoria(ctx context.Context, ses *auth.Sesion, id, nombre string) error {
	nombre, err := nombreDeCategoria(nombre)
	if err != nil {
		return err
	}
	var anterior string
	err = s.pool.QueryRow(ctx, `UPDATE categories c SET name = $2, updated_at = now()
		FROM (SELECT name FROM categories WHERE id = $1) a WHERE c.id = $1 RETURNING a.name`, id, nombre).Scan(&anterior)
	if errors.Is(err, pgx.ErrNoRows) {
		return plataforma.NuevoProblema(http.StatusNotFound, "No se encontró la categoría.")
	}
	if err != nil {
		return err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "producto", id, `Renombró la categoría "`+anterior+`" a "`+nombre+`"`, nil)
	return nil
}
