package contenido

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/jsmath"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// Las reseñas del negocio: las de Google y las que se cargan a mano, que la
// portada muestra (lib/google/resenas.ts del TS).
//
// Desde el 17/12/2026 cada una dice de qué sucursal es: cada local tiene su
// Perfil de Empresa en Google, con sus reseñas. Las que no lo dicen (las de
// antes, o una copiada a mano sin elegir) hablan de la maderera en general.

// Sucursales son las que pueden tener reseñas propias, las mismas del CHECK
// de la migración 00550 y de lib/sucursales.ts.
var Sucursales = []string{"casa-central", "aserradero"}

func esSucursal(s string) bool {
	for _, x := range Sucursales {
		if x == s {
			return true
		}
	}
	return false
}

// ResenaDelNegocio es la que se publica.
type ResenaDelNegocio struct {
	ID        string    `json:"id"`
	Autor     string    `json:"autor"`
	Estrellas int32     `json:"estrellas"`
	Texto     string    `json:"texto"`
	Fecha     time.Time `json:"fecha"`
	Origen    string    `json:"origen"`
	FotoURL   *string   `json:"fotoUrl"`
	Sucursal  *string   `json:"sucursal"`
}

// ResenasDelNegocio son las publicadas, hasta 36.
func (s *Servicio) ResenasDelNegocio(ctx context.Context) ([]ResenaDelNegocio, error) {
	filas, err := s.q.ResenasDelNegocio(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ResenaDelNegocio, len(filas))
	for i, f := range filas {
		out[i] = ResenaDelNegocio{f.ID, f.Autor, f.Estrellas, f.Texto, f.Fecha, string(f.Origen), f.FotoUrl, f.Sucursal}
	}
	return out, nil
}

// ResumenNegocio es el promedio y cuántas hay publicadas, en total y por
// sucursal, y el lugar de Google de cada una para los enlaces del sitio.
type ResumenNegocio struct {
	Promedio   float64           `json:"promedio"`
	Cuantas    int32             `json:"cuantas"`
	Sucursales []ResumenSucursal `json:"sucursales"`
	Lugares    []LugarDeGoogle   `json:"lugares"`
}

// ResumenSucursal es el de un local; solo están los que tienen alguna.
type ResumenSucursal struct {
	Sucursal string  `json:"sucursal"`
	Promedio float64 `json:"promedio"`
	Cuantas  int32   `json:"cuantas"`
}

// LugarDeGoogle es el Place ID de un local. No es secreto: es lo que va en
// el enlace «Dejanos tu reseña».
type LugarDeGoogle struct {
	Sucursal string `json:"sucursal"`
	PlaceID  string `json:"placeId"`
}

// promedioRedondeado es el avg de Postgres con un decimal.
func promedioRedondeado(texto any) (float64, error) {
	var prom jsmath.Num
	if err := prom.Scan(texto); err != nil {
		return 0, err
	}
	return jsmath.Round(float64(prom)*10) / 10, nil
}

// ResumenDelNegocio es nil si no hay ninguna publicada.
func (s *Servicio) ResumenDelNegocio(ctx context.Context) (*ResumenNegocio, error) {
	f, err := s.q.ResumenDelNegocio(ctx)
	if err != nil || f.Cuantas == 0 {
		return nil, err
	}
	prom, err := promedioRedondeado(f.Promedio)
	if err != nil {
		return nil, err
	}
	porSucursal, err := s.q.ResumenPorSucursal(ctx)
	if err != nil {
		return nil, err
	}
	r := &ResumenNegocio{Promedio: prom, Cuantas: f.Cuantas, Sucursales: []ResumenSucursal{}, Lugares: []LugarDeGoogle{}}
	for _, p := range porSucursal {
		pp, err := promedioRedondeado(p.Promedio)
		if err != nil {
			return nil, err
		}
		r.Sucursales = append(r.Sucursales, ResumenSucursal{p.Sucursal, pp, p.Cuantas})
	}
	return r, nil
}

// FormResenaNegocio es el formulario del panel.
type FormResenaNegocio struct {
	ID, Autor, Texto, Fecha string
	// Sucursal vacía es la maderera en general.
	Sucursal  string
	Estrellas int
	Publicada bool
}

// GuardarResenaNegocio crea o edita una reseña cargada a mano.
func (s *Servicio) GuardarResenaNegocio(ctx context.Context, ses *auth.Sesion, f FormResenaNegocio) (bool, error) {
	f.Autor, f.Texto = strings.TrimSpace(f.Autor), strings.TrimSpace(f.Texto)
	largo := utf8.RuneCountInString
	switch {
	case largo(f.Autor) < 2 || largo(f.Autor) > 120:
		return false, plataforma.Invalido(map[string]string{"autor": "Poné quién la escribió."})
	case f.Estrellas < 1 || f.Estrellas > 5:
		return false, plataforma.Invalido(map[string]string{"estrellas": "De una a cinco estrellas."})
	case largo(f.Texto) < 10 || largo(f.Texto) > 1500:
		return false, plataforma.Invalido(map[string]string{"texto": "Copiá el texto de la reseña."})
	case f.Sucursal != "" && !esSucursal(f.Sucursal):
		return false, plataforma.Invalido(map[string]string{"sucursal": "Elegí una de las sucursales."})
	}
	var sucursal *string
	if f.Sucursal != "" {
		sucursal = &f.Sucursal
	}
	// El mediodía de ese día en Buenos Aires: así ninguna zona horaria la
	// corre de fecha.
	fecha := time.Now()
	if d, err := fechaDelFormulario(f.Fecha, 12, 0, 0); err != nil {
		return false, plataforma.Invalido(map[string]string{"fecha": "Revisá la fecha."})
	} else if d != nil {
		fecha = *d
	}
	accion, id := sqlc.AccionAuditoriaEditar, f.ID
	if f.ID == "" {
		nuevo, err := s.q.CrearResenaDelNegocio(ctx, sqlc.CrearResenaDelNegocioParams{
			Autor: f.Autor, Estrellas: int32(f.Estrellas), Texto: f.Texto, Fecha: fecha, Publicada: f.Publicada, Sucursal: sucursal,
		})
		if err != nil {
			return false, err
		}
		accion, id = sqlc.AccionAuditoriaCrear, nuevo
	} else if n, err := s.q.EditarResenaDelNegocio(ctx, sqlc.EditarResenaDelNegocioParams{
		ID: f.ID, Autor: f.Autor, Estrellas: int32(f.Estrellas), Texto: f.Texto, Fecha: fecha, Publicada: f.Publicada,
		Sucursal: sucursal,
	}); err != nil {
		return false, err
	} else if n == 0 {
		return false, plataforma.NuevoProblema(404, "Esa reseña ya no está.")
	}
	sufijo := ""
	if f.Publicada {
		sufijo = " (publicada)"
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, accion, "resena", id, "Reseña del negocio de "+f.Autor+sufijo, nil)
	return f.Publicada, nil
}

// PublicarResenaNegocio la pone o la saca del sitio.
func (s *Servicio) PublicarResenaNegocio(ctx context.Context, ses *auth.Sesion, id string, publicada bool) error {
	n, err := s.q.PublicarResenaDelNegocio(ctx, sqlc.PublicarResenaDelNegocioParams{ID: id, Publicada: publicada})
	if err != nil {
		return err
	}
	if n == 0 {
		return plataforma.NuevoProblema(404, "Esa reseña ya no está.")
	}
	desc := "Sacó del sitio una reseña del negocio"
	if publicada {
		desc = "Publicó una reseña del negocio"
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaCambiarEstado, "resena", id, desc, nil)
	return nil
}

// BorrarResenaNegocio la borra.
func (s *Servicio) BorrarResenaNegocio(ctx context.Context, ses *auth.Sesion, id string) error {
	if _, err := s.q.BorrarResenaDelNegocio(ctx, id); err != nil {
		return err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEliminar, "resena", id, "Borró una reseña del negocio", nil)
	return nil
}

// ConfigGoogle es la clave de Places y el lugar de cada sucursal.
type ConfigGoogle struct {
	Clave string `env:"GOOGLE_PLACES_API_KEY"`
	// El de antes, de cuando había un solo lugar: vale como Casa Central.
	Lugar            string `env:"GOOGLE_PLACE_ID"`
	LugarCasaCentral string `env:"GOOGLE_PLACE_ID_CASA_CENTRAL"`
	LugarAserradero  string `env:"GOOGLE_PLACE_ID_ASERRADERO"`
	// Para las pruebas: otra dirección en vez de la de Google.
	URL string `env:"GOOGLE_PLACES_URL" envDefault:"https://places.googleapis.com/v1/places/"`
}

// Lugares son los de las sucursales que tienen uno, en el orden de
// Sucursales.
func (c ConfigGoogle) Lugares() []LugarDeGoogle {
	out := []LugarDeGoogle{}
	central := strings.TrimSpace(c.LugarCasaCentral)
	if central == "" {
		central = strings.TrimSpace(c.Lugar)
	}
	if central != "" {
		out = append(out, LugarDeGoogle{"casa-central", central})
	}
	if a := strings.TrimSpace(c.LugarAserradero); a != "" {
		out = append(out, LugarDeGoogle{"aserradero", a})
	}
	return out
}

// Sincronizacion es lo que trajo una pasada.
type Sincronizacion struct {
	Traidas int `json:"traidas"`
	Nuevas  int `json:"nuevas"`
}

// ErrGoogle es un problema con Google que se le explica a la persona.
type ErrGoogle struct{ Mensaje string }

func (e *ErrGoogle) Error() string { return e.Mensaje }

// SincronizarGoogle trae las reseñas de cada sucursal (Places API v1) y
// guarda las nuevas sin publicar: alguien las revisa antes de mostrarlas.
// Si un lugar falla, lo que ya se trajo de otro queda guardado.
func (s *Servicio) SincronizarGoogle(ctx context.Context, cfg ConfigGoogle) (Sincronizacion, error) {
	lugares := cfg.Lugares()
	if cfg.Clave == "" || len(lugares) == 0 {
		return Sincronizacion{}, &ErrGoogle{"Faltan GOOGLE_PLACES_API_KEY y el lugar de cada sucursal (GOOGLE_PLACE_ID_CASA_CENTRAL, GOOGLE_PLACE_ID_ASERRADERO). Mientras tanto, las reseñas se cargan a mano."}
	}
	var r Sincronizacion
	for _, l := range lugares {
		if err := s.sincronizarLugar(ctx, cfg, l, &r); err != nil {
			return r, err
		}
	}
	return r, nil
}

func (s *Servicio) sincronizarLugar(ctx context.Context, cfg ConfigGoogle, l LugarDeGoogle, r *Sincronizacion) error {
	nombreLocal := map[string]string{"casa-central": "Casa Central", "aserradero": "el Aserradero"}[l.Sucursal]
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, cfg.URL+url.PathEscape(l.PlaceID), nil)
	req.Header.Set("X-Goog-Api-Key", cfg.Clave)
	req.Header.Set("X-Goog-FieldMask", "reviews")
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return &ErrGoogle{"No se pudo hablar con Google. Probá de nuevo en un rato."}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &ErrGoogle{fmt.Sprintf("Google contestó %d con el lugar de %s. Revisá la clave y el id del lugar.", resp.StatusCode, nombreLocal)}
	}
	var datos struct {
		Reviews []struct {
			Name         string                 `json:"name"`
			Rating       float64                `json:"rating"`
			Text         *struct{ Text string } `json:"text"`
			OriginalText *struct{ Text string } `json:"originalText"`
			PublishTime  string                 `json:"publishTime"`
			Autor        *struct {
				DisplayName string `json:"displayName"`
				PhotoURI    string `json:"photoUri"`
			} `json:"authorAttribution"`
		} `json:"reviews"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&datos); err != nil {
		return &ErrGoogle{"Google devolvió algo que no se entiende."}
	}
	r.Traidas += len(datos.Reviews)
	sucursal := l.Sucursal
	for _, g := range datos.Reviews {
		texto := ""
		if g.OriginalText != nil {
			texto = g.OriginalText.Text
		} else if g.Text != nil {
			texto = g.Text.Text
		}
		texto = strings.TrimSpace(texto)
		if texto == "" || g.Name == "" {
			continue
		}
		autor, foto := "Cliente de Google", (*string)(nil)
		if g.Autor != nil {
			if g.Autor.DisplayName != "" {
				autor = g.Autor.DisplayName
			}
			if g.Autor.PhotoURI != "" {
				foto = &g.Autor.PhotoURI
			}
		}
		estrellas := int32(jsmath.Round(g.Rating))
		if g.Rating == 0 {
			estrellas = 5
		}
		fecha := time.Now()
		if t, err := time.Parse(time.RFC3339, g.PublishTime); err == nil {
			fecha = t
		}
		nombre := g.Name
		_, err := s.q.GuardarResenaDeGoogle(ctx, sqlc.GuardarResenaDeGoogleParams{
			Autor: autor, Estrellas: estrellas, Texto: texto, Fecha: fecha, ExternoID: &nombre, FotoUrl: foto,
			Sucursal: &sucursal,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			// Ya estaba: si se trajo cuando había un solo lugar, ahora
			// sabe de qué local es.
			if err := s.q.SucursalDeResenaDeGoogle(ctx, sqlc.SucursalDeResenaDeGoogleParams{ExternoID: &nombre, Sucursal: &sucursal}); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		r.Nuevas++
	}
	return nil
}
