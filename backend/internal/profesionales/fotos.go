package profesionales

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/bloques"
	"mjbj/internal/plataforma"
	"mjbj/internal/subidas"
)

// Las fotos y la crónica de un evento (pedido de la clienta, 8/12/2026: «que
// los eventos que ya pasaron se muestren igual, para que la gente vea la
// experiencia que hubo»). La galería es como la de un producto: la primera
// foto es la portada. La crónica es un texto por bloques (internal/bloques)
// que solo puede usar fotos de la galería del evento.

// ConDisco le da al servicio dónde guardar las fotos.
func (s *Servicio) ConDisco(d *subidas.Disco) *Servicio {
	s.disco = d
	return s
}

// FotoEvento es una foto de la galería, para el panel.
type FotoEvento struct {
	ID    string  `json:"id"`
	URL   string  `json:"url"`
	Alt   *string `json:"alt"`
	Orden int     `json:"orden"`
}

const maxAltFoto = 200

func noEncontrado(m string) error { return plataforma.NuevoProblema(http.StatusNotFound, m) }

// FotosDeEvento son las de la galería, en orden.
func (s *Servicio) FotosDeEvento(ctx context.Context, eventID string) ([]FotoEvento, error) {
	filas, err := s.pool.Query(ctx, `select id, url, alt, orden from event_photos where event_id = $1 order by orden, created_at`, eventID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	out := []FotoEvento{}
	for filas.Next() {
		var f FotoEvento
		if err := filas.Scan(&f.ID, &f.URL, &f.Alt, &f.Orden); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, filas.Err()
}

// SubirFoto la guarda en el disco y la suma al final de la galería.
func (s *Servicio) SubirFoto(ctx context.Context, eventID string, datos []byte, tipo string) (FotoEvento, error) {
	var f FotoEvento
	if len(datos) == 0 {
		return f, plataforma.Invalido(map[string]string{"archivo": "Elegí una imagen."})
	}
	var existe bool
	if err := s.pool.QueryRow(ctx, `select exists(select 1 from events where id = $1)`, eventID).Scan(&existe); err != nil {
		return f, err
	}
	if !existe {
		return f, noEncontrado("No encontramos ese evento. Recargá la pantalla.")
	}
	if s.disco == nil {
		return f, errors.New("profesionales: falta el disco de subidas")
	}
	url, err := s.disco.GuardarImagen(datos, tipo, "evento")
	var e *subidas.ErrSubida
	if errors.As(err, &e) {
		return f, plataforma.Invalido(map[string]string{"archivo": e.Mensaje})
	}
	if err != nil {
		return f, err
	}
	err = s.pool.QueryRow(ctx, `insert into event_photos (event_id, url, orden)
		values ($1, $2, (select coalesce(max(orden) + 1, 0) from event_photos where event_id = $1))
		returning id, url, alt, orden`, eventID, url).Scan(&f.ID, &f.URL, &f.Alt, &f.Orden)
	if err != nil {
		_ = s.disco.Borrar(url)
		return f, err
	}
	s.tocarEvento(ctx, eventID)
	return f, nil
}

// BorrarFoto la saca de la galería y del disco. Devuelve el evento. La
// crónica que la usaba no se toca: al leerla se saltea (bloques.Limpiar).
func (s *Servicio) BorrarFoto(ctx context.Context, id string) (string, error) {
	var eventID, url string
	err := s.pool.QueryRow(ctx, `delete from event_photos where id = $1 returning event_id, url`, id).Scan(&eventID, &url)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", noEncontrado("Esa foto ya no está.")
	}
	if err != nil {
		return "", err
	}
	if s.disco != nil {
		if err := s.disco.Borrar(url); err != nil {
			s.log.Warn("no se pudo borrar la foto del evento del disco", "url", url, "error", err)
		}
	}
	s.tocarEvento(ctx, eventID)
	return eventID, nil
}

// DescribirFoto le pone (o le saca) la descripción: la lee el lector de
// pantalla y es el epígrafe en la vista grande.
func (s *Servicio) DescribirFoto(ctx context.Context, id, alt string) (string, error) {
	alt = strings.Join(strings.Fields(alt), " ")
	if plataforma.LargoJS(alt) > maxAltFoto {
		return "", plataforma.Invalido(map[string]string{"alt": "La descripción tiene 200 caracteres como máximo."})
	}
	var valor *string
	if alt != "" {
		valor = &alt
	}
	var eventID string
	err := s.pool.QueryRow(ctx, `update event_photos set alt = $2 where id = $1 returning event_id`, id, valor).Scan(&eventID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", noEncontrado("Esa foto ya no está.")
	}
	if err != nil {
		return "", err
	}
	s.tocarEvento(ctx, eventID)
	return eventID, nil
}

// OrdenarFotos deja la galería en el orden dado: la primera es la portada.
// Tienen que venir todas y solo las del evento; si otra pestaña subió o
// borró una en el medio, se pide recargar en vez de dejar un orden a medias.
func (s *Servicio) OrdenarFotos(ctx context.Context, eventID string, ids []string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// El mismo candado del evento que la inscripción: dos pestañas que
		// ordenan a la vez no se pisan a medias.
		if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtext($1))`, eventID); err != nil {
			return err
		}
		var actuales []string
		if err := tx.QueryRow(ctx, `select coalesce(array_agg(id::text), '{}') from event_photos where event_id = $1`, eventID).Scan(&actuales); err != nil {
			return err
		}
		hay := make(map[string]bool, len(actuales))
		for _, id := range actuales {
			hay[id] = true
		}
		vistos := map[string]bool{}
		for _, id := range ids {
			if !hay[id] || vistos[id] {
				return invalido("Las fotos cambiaron mientras las ordenabas. Recargá la pantalla.")
			}
			vistos[id] = true
		}
		if len(ids) != len(actuales) {
			return invalido("Las fotos cambiaron mientras las ordenabas. Recargá la pantalla.")
		}
		for pos, id := range ids {
			if _, err := tx.Exec(ctx, `update event_photos set orden = $2 where id = $1`, id, pos); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `update events set updated_at = now() where id = $1`, eventID)
		return err
	})
}

// tocarEvento mueve updated_at: el sitemap lo usa como fecha de la ficha.
func (s *Servicio) tocarEvento(ctx context.Context, eventID string) {
	if _, err := s.pool.Exec(ctx, `update events set updated_at = now() where id = $1`, eventID); err != nil {
		s.log.Warn("eventos: no se pudo marcar el cambio", "id", eventID, "error", err)
	}
}

// Cronica es la del panel: el borrador que se está escribiendo y la que ve
// el sitio.
type Cronica struct {
	Borrador    []bloques.Bloque `json:"borrador"`
	Publicada   []bloques.Bloque `json:"publicada"`
	Actualizada *time.Time       `json:"actualizada"`
	// SinPublicar: el borrador tiene cambios que el sitio todavía no ve.
	SinPublicar bool `json:"sinPublicar"`
}

// CronicaDeEvento lee la crónica. Sin borrador, el borrador es la publicada.
func (s *Servicio) CronicaDeEvento(ctx context.Context, eventID string) (Cronica, error) {
	var borrador, publicada []byte
	var c Cronica
	err := s.pool.QueryRow(ctx, `select cronica_borrador, cronica, cronica_actualizada from events where id = $1`, eventID).
		Scan(&borrador, &publicada, &c.Actualizada)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, noEncontrado("No encontramos ese evento. Recargá la pantalla.")
	}
	if err != nil {
		return c, err
	}
	c.Publicada = bloques.Decodificar(publicada)
	c.Borrador = c.Publicada
	if borrador != nil {
		c.Borrador = bloques.Decodificar(borrador)
	}
	a, _ := json.Marshal(c.Borrador)
	b, _ := json.Marshal(c.Publicada)
	c.SinPublicar = string(a) != string(b)
	return c, nil
}

// GuardarCronica valida los bloques contra la galería del evento y los
// guarda como borrador; con publicar, además pasan a ser los del sitio.
// Devuelve lo guardado, ya limpio (el video por su id, los enlaces
// completos), para que el editor quede igual a lo que se guardó.
func (s *Servicio) GuardarCronica(ctx context.Context, eventID string, crudo json.RawMessage, publicar bool) (Cronica, error) {
	fotos, err := s.FotosDeEvento(ctx, eventID)
	if err != nil {
		return Cronica{}, err
	}
	hay := make(map[string]bool, len(fotos))
	for _, f := range fotos {
		hay[f.URL] = true
	}
	bs, err := bloques.Leer(crudo, func(u string) bool { return hay[u] })
	if err != nil {
		return Cronica{}, err
	}
	datos, err := json.Marshal(bs)
	if err != nil {
		return Cronica{}, err
	}
	consulta := `update events set cronica_borrador = $2 where id = $1`
	if publicar {
		consulta = `update events set cronica_borrador = $2, cronica = $2, cronica_actualizada = now(), updated_at = now() where id = $1`
	}
	tag, err := s.pool.Exec(ctx, consulta, eventID, datos)
	if err != nil {
		return Cronica{}, err
	}
	if tag.RowsAffected() == 0 {
		return Cronica{}, noEncontrado("No encontramos ese evento. Recargá la pantalla.")
	}
	return s.CronicaDeEvento(ctx, eventID)
}
