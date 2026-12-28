package whatsapp

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
)

// La derivación a una persona con un enlace corto (M2S2-139, M2S3-022). El
// wa.me con el texto codificado ocupaba cinco renglones en la burbuja del
// cliente, y llevaba solo el último mensaje: con «persona» se perdía el
// reclamo que había escrito antes. El bot manda
// <sitio>/api/whatsapp/hablar/<token>, que redirige al número humano con
// todo lo que escribió en la última hora.

// nuevoTokenDeDerivacion son 8 bytes al azar en base32: 13 letras.
func nuevoTokenDeDerivacion() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b[:]))
}

// textoDeDerivacion es lo que va escrito en el WhatsApp del número humano.
func textoDeDerivacion(entrantes []string) string {
	var partes []string
	for _, t := range entrantes {
		if t = trimJS(t); t != "" {
			partes = append(partes, t)
		}
	}
	return "Hola, vengo del WhatsApp automático. " + cortarJS(strings.Join(partes, "\n"), 600)
}

// guardarDerivacion deja el token y el texto: los mensajes del cliente de
// la última hora, en orden.
func (s *Servicio) guardarDerivacion(ctx context.Context, convID, token string) error {
	var textos []string
	if err := s.pool.QueryRow(ctx, `
		select coalesce(array_agg(coalesce(nullif(m.datos->>'transcripcion', ''), m.cuerpo, '') order by m.ocurrido_at, m.id), '{}')
		  from whatsapp_mensajes m
		 where m.conversacion_id = $1 and m.direccion = 'entrante' and m.ocurrido_at > $2::timestamptz - interval '1 hour'`, convID, s.ahora()).Scan(&textos); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, `update whatsapp_conversaciones set bot_derivacion_token = $2, bot_derivacion_texto = $3 where id = $1`,
		convID, token, textoDeDerivacion(textos))
	return err
}

// esVistaPrevia: el pedido lo hace WhatsApp o Facebook para armar la vista
// previa del enlace, no el cliente al tocarlo.
func esVistaPrevia(r *http.Request) bool {
	if r.Method == http.MethodHead {
		return true
	}
	ua := strings.ToLower(r.UserAgent())
	return ua == "" || strings.Contains(ua, "whatsapp/") || strings.Contains(ua, "facebookexternalhit") || strings.Contains(ua, "facebot")
}

// Hablar es el enlace de la derivación: lleva al WhatsApp del número humano
// con el texto escrito. Un token que no existe (viejo o inventado) lleva a
// Contacto; sin número humano, al sitio.
func (s *Servicio) Hablar(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	aj, err := s.ajustesBot(ctx)
	if err != nil {
		http.Error(w, "No pudimos abrir el enlace.", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if aj.numeroHumano == "" {
		http.Redirect(w, r, strings.TrimRight(s.cfg.URLBase, "/")+"/", http.StatusFound)
		return
	}
	// El número humano sale solo con un token que existe. Hasta el
	// 22/12/2026 cualquier token —«/hablar/x»— redirigía a él: el número
	// personal de quien atiende quedaba a la vista de cualquiera. Un token
	// viejo o inventado lleva a la página de contacto, que tiene el número
	// público.
	var texto string
	token := cortarJS(r.PathValue("token"), 40)
	err = s.pool.QueryRow(ctx, `select coalesce(bot_derivacion_texto, '') from whatsapp_conversaciones where bot_derivacion_token = $1`,
		token).Scan(&texto)
	if err == nil && !esVistaPrevia(r) {
		// Abrió el enlace: la charla siguió en el número humano. La vista
		// previa que arma WhatsApp (preview_url) no es que lo abrió.
		if _, e := s.pool.Exec(ctx, `update whatsapp_derivaciones set enlace_abierto_at = $2
			 where token = $1 and enlace_abierto_at is null`, token, s.ahora()); e != nil {
			s.log.Warn("whatsapp: no se pudo anotar el enlace abierto", "error", e)
		}
	}
	switch {
	case err == nil && texto != "":
		http.Redirect(w, r, enlaceConTexto(aj.numeroHumano, texto), http.StatusFound)
	case err == nil:
		http.Redirect(w, r, "https://wa.me/"+aj.numeroHumano, http.StatusFound)
	default:
		if !errors.Is(err, pgx.ErrNoRows) {
			s.log.Warn("whatsapp: no se pudo leer la derivación", "error", err)
		}
		http.Redirect(w, r, strings.TrimRight(s.cfg.URLBase, "/")+"/contacto", http.StatusFound)
	}
}
