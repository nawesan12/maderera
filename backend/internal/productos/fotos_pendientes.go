package productos

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/api/productosapi"
	"mjbj/internal/plataforma"
	"mjbj/internal/subidas"
)

// Las fotos del alta (la clienta, 8/12/2026: «la foto se tiene que poder
// cargar en el momento»). La galería necesitaba el id del producto; ahora la
// foto se sube apenas se elige a `fotos_pendientes` (migración 00491) y pasa
// a `product_images` en la misma transacción que crea el producto. Lo que
// nadie reclama lo borra LimpiarFotosPendientes, con su archivo.

// VidaDeFotoPendiente es cuánto espera una foto sin producto: un alta larga
// cabe de sobra, y una cancelada no ocupa disco para siempre.
const VidaDeFotoPendiente = 24 * time.Hour

// FotoDelAlta es una foto pendiente que el alta reclama: su id y la posición
// de la variante a la que va (-1, o nil: del producto).
type FotoDelAlta struct {
	ID       string `json:"id"`
	Variante *int   `json:"variante"`
}

// SubirFotoPendiente guarda la foto sin producto y devuelve su id y su URL.
func (s *Servicio) SubirFotoPendiente(ctx context.Context, usuario string, datos []byte, tipo string) (id, url string, err error) {
	if len(datos) == 0 {
		return "", "", plataforma.Invalido(map[string]string{"archivo": "Elegí una imagen."})
	}
	url, err = s.disco.GuardarImagen(datos, tipo, "producto")
	var e *subidas.ErrSubida
	if errors.As(err, &e) {
		return "", "", plataforma.Invalido(map[string]string{"archivo": e.Mensaje})
	}
	if err != nil {
		return "", "", err
	}
	var quien *string
	if usuario != "" {
		quien = &usuario
	}
	if err := s.pool.QueryRow(ctx, `INSERT INTO fotos_pendientes (url, subida_por) VALUES ($1, $2) RETURNING id::text`, url, quien).Scan(&id); err != nil {
		_ = s.disco.Borrar(url)
		return "", "", err
	}
	return id, url, nil
}

// BorrarFotoPendiente la saca antes de guardar (la quitaron, o cancelaron el
// alta). Si ya no estaba, no es error: la pudo haber reclamado el alta o la
// limpieza.
func (s *Servicio) BorrarFotoPendiente(ctx context.Context, id string) error {
	var url string
	err := s.pool.QueryRow(ctx, `DELETE FROM fotos_pendientes WHERE id = $1 RETURNING url`, id).Scan(&url)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := s.disco.Borrar(url); err != nil {
		s.log.Warn("no se pudo borrar la foto pendiente del disco", "url", url, "error", err)
	}
	return nil
}

// reclamarFotos pasa las fotos pendientes al producto recién creado, en el
// orden en que vinieron: la primera es la principal. `variantes` son los ids
// de las variantes ya creadas, por posición. Una foto que ya no está (se
// limpió, o la reclamó otra pestaña) se saltea: el producto se crea igual.
func reclamarFotos(ctx context.Context, tx pgx.Tx, producto string, fotos []FotoDelAlta, variantes []string) error {
	orden := 0
	for _, f := range fotos {
		var url string
		err := tx.QueryRow(ctx, `DELETE FROM fotos_pendientes WHERE id = $1 RETURNING url`, f.ID).Scan(&url)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		var variante *string
		if f.Variante != nil && *f.Variante >= 0 && *f.Variante < len(variantes) {
			variante = &variantes[*f.Variante]
		}
		if _, err := tx.Exec(ctx, `INSERT INTO product_images (product_id, url, sort_order, variant_id) VALUES ($1, $2, $3, $4)`,
			producto, url, orden, variante); err != nil {
			return err
		}
		orden++
	}
	return nil
}

// LimpiarFotosPendientes borra las que nadie reclamó, con su archivo. La
// corre el worker cada hora.
func (s *Servicio) LimpiarFotosPendientes(ctx context.Context, vida time.Duration) (int, error) {
	filas, err := s.pool.Query(ctx, `DELETE FROM fotos_pendientes WHERE created_at < now() - make_interval(secs => $1) RETURNING url`,
		vida.Seconds())
	if err != nil {
		return 0, err
	}
	urls, err := pgx.CollectRows(filas, pgx.RowTo[string])
	if err != nil {
		return 0, err
	}
	for _, u := range urls {
		if s.disco == nil {
			break
		}
		if err := s.disco.Borrar(u); err != nil {
			s.log.Warn("no se pudo borrar la foto pendiente del disco", "url", u, "error", err)
		}
	}
	return len(urls), nil
}

// FotoDeVariante ata la foto a una variante de su mismo producto, o la suelta.
func (s *Servicio) FotoDeVariante(ctx context.Context, imagen string, variante *string) (string, error) {
	img, err := s.q.ImagenPorID(ctx, imagen)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", plataforma.NuevoProblema(http.StatusNotFound, "Esa imagen ya no está.")
	}
	if err != nil {
		return "", err
	}
	if variante != nil {
		if !plataforma.UUIDValido(*variante) {
			return "", plataforma.Invalido(map[string]string{"varianteId": "Esa variante no es de este producto."})
		}
		var es bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM product_variants WHERE id = $1 AND product_id = $2)`,
			*variante, img.ProductID).Scan(&es); err != nil {
			return "", err
		}
		if !es {
			return "", plataforma.Invalido(map[string]string{"varianteId": "Esa variante no es de este producto."})
		}
	}
	_, err = s.pool.Exec(ctx, `UPDATE product_images SET variant_id = $2 WHERE id = $1`, imagen, variante)
	return img.ProductID, err
}

func (o respuesta) VisitSubirFotoPendienteResponse(w http.ResponseWriter) error { return o.escribir(w) }
func (o respuesta) VisitBorrarFotoPendienteResponse(w http.ResponseWriter) error {
	return o.escribir(w)
}
func (o respuesta) VisitFotoDeVarianteResponse(w http.ResponseWriter) error { return o.escribir(w) }

func (a *API) SubirFotoPendiente(ctx context.Context, r productosapi.SubirFotoPendienteRequestObject) (productosapi.SubirFotoPendienteResponseObject, error) {
	ses, err := gestion(ctx)
	if err != nil {
		return nil, err
	}
	datos, tipo, err := leerArchivo(r.Body)
	if err != nil {
		return nil, err
	}
	id, url, err := a.s.SubirFotoPendiente(ctx, ses.UserID, datos, tipo)
	if err != nil {
		return nil, err
	}
	return creado(map[string]string{"id": id, "url": url}), nil
}

func (a *API) BorrarFotoPendiente(ctx context.Context, r productosapi.BorrarFotoPendienteRequestObject) (productosapi.BorrarFotoPendienteResponseObject, error) {
	if _, err := gestion(ctx); err != nil {
		return nil, err
	}
	return listo(), a.s.BorrarFotoPendiente(ctx, r.Id.String())
}

func (a *API) FotoDeVariante(ctx context.Context, r productosapi.FotoDeVarianteRequestObject) (productosapi.FotoDeVarianteResponseObject, error) {
	if _, err := gestion(ctx); err != nil {
		return nil, err
	}
	p, err := a.s.FotoDeVariante(ctx, r.Id.String(), r.Body.VarianteId)
	if err != nil {
		return nil, err
	}
	return ok(map[string]string{"productId": p}), nil
}
