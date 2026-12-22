package whatsapp

import (
	"context"
	_ "embed"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"mjbj/internal/plataforma"
)

// El simulador del bot (bot.iamnaw.dev, 21/12/2026: «un lugar donde yo pueda
// hablarle al bot para testearlo a fondo mientras activamos el número de
// Meta»). Es el bot de verdad —el mismo Responder, el catálogo, las fichas,
// las sucursales, los cierres y las promos de producción— corrido por la
// conversación simulada: no crea presupuestos, cortes ni pedidos (el
// carrito se arma y, con «listo», sale el texto con un enlace de ejemplo), no avisa a nadie,
// no aparece en la bandeja y no manda nada por WhatsApp. Lo que el bot
// recuerda viaja en cada pedido (lo guarda la página), así que el servidor
// no guarda nada. Sin login (pedido de Nahuel): lo cuida un tope por IP.
//
// Caddy sirve bot.<dominio> reescribiendo todo a /simulador-bot/…; en el
// dominio del sitio esa ruta va a Next y no existe.

//go:embed simulador.html
var paginaSimulador []byte

//go:embed simulador.js
var scriptSimulador []byte

// fuenteDeProduccion es el catálogo de verdad para la conversación simulada.
type fuenteDeProduccion struct {
	ctx   context.Context
	s     *Servicio
	zonas []ZonaBot
}

func (f *fuenteDeProduccion) Buscar(consulta, rubro string) []ProductoBot {
	if f.s.buscar == nil {
		return nil
	}
	ps, err := f.s.buscar(f.ctx, consulta, rubro)
	if err != nil {
		f.s.log.Warn("simulador: no se pudo buscar", "error", err)
	}
	return ps
}

func (f *fuenteDeProduccion) Ficha(slug string) *FichaBot {
	if f.s.ficha == nil {
		return nil
	}
	ficha, err := f.s.ficha(f.ctx, slug)
	if err != nil {
		f.s.log.Warn("simulador: no se pudo leer la ficha", "error", err)
	}
	return ficha
}

func (f *fuenteDeProduccion) Zonas() []ZonaBot {
	if f.zonas == nil {
		f.zonas = f.s.zonasParaBot(f.ctx)
	}
	return f.zonas
}

// topeSimulador: cuántos pedidos por minuto acepta de una IP.
type topeSimulador struct {
	mu     sync.Mutex
	por    map[string][]time.Time
	limite int
}

func (t *topeSimulador) permite(ip string, ahora time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.por == nil {
		t.por = map[string][]time.Time{}
	}
	desde := ahora.Add(-time.Minute)
	var quedan []time.Time
	for _, x := range t.por[ip] {
		if x.After(desde) {
			quedan = append(quedan, x)
		}
	}
	if len(t.por) > 5000 {
		// Muchas IP distintas: se empieza de cero antes que crecer sin fin.
		t.por = map[string][]time.Time{}
	}
	if len(quedan) >= t.limite {
		t.por[ip] = quedan
		return false
	}
	t.por[ip] = append(quedan, ahora)
	return true
}

var (
	topeDeTurnos = &topeSimulador{limite: 40}
	topeDeAudios = &topeSimulador{limite: 8}
	// Whisper tiene dos núcleos: un audio del simulador por vez, para no
	// demorar los de los clientes de verdad.
	unAudioPorVez = make(chan struct{}, 1)
)

// pedidoAlSimulador es un turno: los mensajes de la ráfaga, con las marcas
// del banco («[imagen] epígrafe», «[audio] lo que dijo», «[sticker]»), lo
// que el bot recordaba y, si se quiere probar otro momento, la hora.
type pedidoAlSimulador struct {
	Mensajes []string        `json:"mensajes"`
	Memoria  json.RawMessage `json:"memoria"`
	// Ahora: «2026-12-24T20:30», hora de acá. Vacío: ahora.
	Ahora string `json:"ahora"`
}

type respuestaDelSimulador struct {
	Textos      []string      `json:"textos"`
	Derivo      bool          `json:"derivo"`
	ConEnlace   bool          `json:"conEnlace"`
	Calla       bool          `json:"calla"`
	Motivo      string        `json:"motivo,omitempty"`
	Presupuesto *ItemDelBanco `json:"presupuesto,omitempty"`
	// Carrito es el carrito del bot como quedó (los renglones y el total);
	// Pedido, el pedido que se habría creado con «listo» (acá no se crea).
	Carrito  []string        `json:"carrito,omitempty"`
	Pedido   string          `json:"pedido,omitempty"`
	Entendio []string        `json:"entendio,omitempty"`
	Memoria  json.RawMessage `json:"memoria"`
	Hora     string          `json:"hora"`
	Error    string          `json:"error,omitempty"`
}

func escribirJSON(w http.ResponseWriter, codigo int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(codigo)
	_ = json.NewEncoder(w).Encode(v)
}

// RutasDelSimulador monta el simulador en /simulador-bot/.
func (s *Servicio) RutasDelSimulador(m *http.ServeMux) {
	m.HandleFunc("GET /simulador-bot/{$}", s.paginaDelSimulador)
	m.HandleFunc("GET /simulador-bot/app.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(scriptSimulador)
	})
	m.HandleFunc("GET /simulador-bot/persona", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, "En WhatsApp, este enlace abre el chat con una persona del mostrador, con todo lo que escribió el cliente. En el simulador no abre nada.")
	})
	m.HandleFunc("POST /simulador-bot/turno", s.turnoDelSimulador)
	m.HandleFunc("POST /simulador-bot/audio", s.audioDelSimulador)
}

func (s *Servicio) paginaDelSimulador(w http.ResponseWriter, r *http.Request) {
	c := w.Header()
	c.Set("Content-Type", "text/html; charset=utf-8")
	c.Set("Cache-Control", "no-cache")
	c.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; media-src 'self' blob:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
	c.Set("Permissions-Policy", "microphone=(self), camera=()")
	c.Set("X-Robots-Tag", "noindex, nofollow")
	_, _ = w.Write(paginaSimulador)
}

// horaDelSimulador es la hora pedida («2026-12-24T20:30», de acá) o ahora.
func (s *Servicio) horaDelSimulador(pedida string) time.Time {
	if pedida != "" {
		if t, err := time.ParseInLocation("2006-01-02T15:04", pedida, argentina); err == nil {
			return t
		}
	}
	return s.ahora().In(argentina)
}

func (s *Servicio) turnoDelSimulador(w http.ResponseWriter, r *http.Request) {
	if !topeDeTurnos.permite(plataforma.IPDelCliente(r), time.Now()) {
		escribirJSON(w, http.StatusTooManyRequests, respuestaDelSimulador{Error: "Muchos mensajes seguidos: esperá un minuto."})
		return
	}
	var p pedidoAlSimulador
	if err := json.NewDecoder(io.LimitReader(r.Body, 256<<10)).Decode(&p); err != nil {
		escribirJSON(w, http.StatusBadRequest, respuestaDelSimulador{Error: "No se entendió el pedido."})
		return
	}
	var mensajes []string
	for _, m := range p.Mensajes {
		if m = strings.TrimSpace(m); m != "" && largoJS(m) <= MaxMensaje {
			mensajes = append(mensajes, m)
		}
	}
	if len(mensajes) == 0 || len(mensajes) > 20 {
		escribirJSON(w, http.StatusBadRequest, respuestaDelSimulador{Error: "Escribí un mensaje."})
		return
	}
	ctx := r.Context()
	cp := &ConversacionSimulada{}
	if len(p.Memoria) > 0 && string(p.Memoria) != "null" {
		// Lo que el bot recordaba; si no se entiende, se empieza de cero.
		_ = json.Unmarshal(p.Memoria, cp)
	}
	if len(cp.Dichos) > 30 {
		cp.Dichos = cp.Dichos[len(cp.Dichos)-30:]
	}
	aj, err := s.ajustesBot(ctx)
	if err != nil {
		s.log.Warn("simulador: no se pudieron leer los ajustes del bot", "error", err)
	}
	ahora := s.horaDelSimulador(p.Ahora)
	enlace := "https://" + r.Host + "/persona"
	if r.Host == "" {
		enlace = "/persona"
	}
	cp.Fuente = &fuenteDeProduccion{ctx: ctx, s: s}
	cp.D = DatosBot{Ahora: ahora, Sitio: s.cfg.URLBase, NumeroHumano: aj.numeroHumano, StockVisible: aj.stockVisible,
		Sucursales: s.sucursalesDelBot(ctx), Cupon: aj.cupon, TarifaCorte: s.tarifaDelBot(ctx, aj), Promos: s.promosDelBot(ctx),
		EnlaceHumano: enlace}
	if cp.D.NumeroHumano == "" {
		// Sin número cargado el bot dice «te contesta por acá»; para probar
		// el pase con el enlace, uno de ejemplo.
		cp.D.NumeroHumano = "5492230000000"
	}
	res := cp.turno(mensajes)
	memoria, _ := json.Marshal(cp)
	var carrito []string
	if cp.Carrito.abierto() && (res.tocoCarrito || cp.Carrito.Paso != "") {
		for _, i := range cp.Carrito.Items {
			carrito = append(carrito, i.renglon()+" — "+importe(i.subtotal()))
		}
		carrito = append(carrito, "Total: "+importe(cp.Carrito.Subtotal()))
	}
	pedido := ""
	if res.pedido != nil {
		pedido = "Con WhatsApp de verdad se crea el pedido y sale su enlace para pagar. Acá no se crea nada: el número y el enlace son de ejemplo (total " + importe(res.pedido.Total) + ")."
	}
	escribirJSON(w, http.StatusOK, respuestaDelSimulador{
		Textos: res.textos, Derivo: res.derivo, ConEnlace: res.conEnlace, Calla: res.callaDesde,
		Motivo: strings.TrimSpace(res.motivo), Presupuesto: res.presupuesto, Entendio: res.entendio,
		Carrito: carrito, Pedido: pedido, Memoria: memoria, Hora: ahora.Format("02/01 15:04"),
	})
}

func (s *Servicio) audioDelSimulador(w http.ResponseWriter, r *http.Request) {
	if !topeDeAudios.permite(plataforma.IPDelCliente(r), time.Now()) {
		escribirJSON(w, http.StatusTooManyRequests, map[string]string{"error": "Muchos audios seguidos: esperá un minuto."})
		return
	}
	if s.cfg.WhisperURL == "" {
		escribirJSON(w, http.StatusOK, map[string]string{"error": "sin-whisper"})
		return
	}
	contenido, err := io.ReadAll(io.LimitReader(r.Body, 5<<20+1))
	if err != nil || len(contenido) == 0 {
		escribirJSON(w, http.StatusBadRequest, map[string]string{"error": "No llegó el audio."})
		return
	}
	if len(contenido) > 5<<20 {
		escribirJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "El audio es muy largo: hasta dos minutos."})
		return
	}
	mime := r.Header.Get("Content-Type")
	if mime == "" {
		mime = "audio/webm"
	}
	select {
	case unAudioPorVez <- struct{}{}:
		defer func() { <-unAudioPorVez }()
	case <-r.Context().Done():
		return
	case <-time.After(90 * time.Second):
		escribirJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Whisper está ocupado: probá de nuevo."})
		return
	}
	texto, err := s.transcribir(r.Context(), contenido, mime)
	if err != nil {
		s.log.Warn("simulador: no se pudo transcribir", "error", err)
		escribirJSON(w, http.StatusOK, map[string]string{"error": "sin-whisper"})
		return
	}
	escribirJSON(w, http.StatusOK, map[string]string{"texto": strings.TrimSpace(texto)})
}
