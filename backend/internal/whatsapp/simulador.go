package whatsapp

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/netip"
	"regexp"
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

// topeSimulador: cuántos pedidos acepta de una clave (la IP, la red /64 de
// una IPv6 o «todos») en la ventana (un minuto si no dice otra).
type topeSimulador struct {
	mu      sync.Mutex
	por     map[string][]time.Time
	limite  int
	ventana time.Duration
}

// maxClavesSimulador: con más claves vivas que esto, una nueva no entra
// (se cierra antes que crecer sin fin).
const maxClavesSimulador = 20000

func (t *topeSimulador) permite(clave string, ahora time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.por == nil {
		t.por = map[string][]time.Time{}
	}
	ventana := t.ventana
	if ventana == 0 {
		ventana = time.Minute
	}
	desde := ahora.Add(-ventana)
	vivos := func(xs []time.Time) []time.Time {
		var quedan []time.Time
		for _, x := range xs {
			if x.After(desde) {
				quedan = append(quedan, x)
			}
		}
		return quedan
	}
	if _, esta := t.por[clave]; !esta && len(t.por) >= 5000 {
		// Muchas claves: se sacan las vencidas, no todas (vaciar el mapa
		// era dejar pasar de nuevo a quien estaba en el tope).
		for k, xs := range t.por {
			if len(vivos(xs)) == 0 {
				delete(t.por, k)
			}
		}
		if len(t.por) >= maxClavesSimulador {
			return false
		}
	}
	quedan := vivos(t.por[clave])
	if len(quedan) >= t.limite {
		t.por[clave] = quedan
		return false
	}
	t.por[clave] = append(quedan, ahora)
	return true
}

// claveDeIP agrupa una IPv6 por su red /64: quien tiene una /64 tiene
// trillones de direcciones, y el tope por IP no lo frenaba.
func claveDeIP(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	a = a.Unmap()
	if a.Is6() {
		if p, err := a.Prefix(64); err == nil {
			return p.String()
		}
	}
	return a.String()
}

var (
	topeDeTurnos = &topeSimulador{limite: 40}
	topeDeAudios = &topeSimulador{limite: 8}
	// topeDeAudiosTotal: entre todos, por hora. Whisper corre en la VPS, y
	// muchas IP distintas lo podían tener ocupado sin parar.
	topeDeAudiosTotal = &topeSimulador{limite: 120, ventana: time.Hour}
	// Whisper tiene dos núcleos: un audio del simulador por vez, para no
	// demorar los de los clientes de verdad.
	unAudioPorVez = make(chan struct{}, 1)
)

// Lo más largo que se transcribe del simulador: 30 s. El navegador corta
// ahí y graba a 32 kbps; el servidor no confía y mira el tamaño (30 s a 128
// kbps, lo más que manda un navegador) y, en Ogg, la duración que dice el
// archivo.
const (
	maxSegundosAudioSimulador = 30
	maxBytesAudioSimulador    = maxSegundosAudioSimulador * 128000 / 8
)

// duracionOgg es lo que dura un Ogg/Opus según la posición del último
// paquete (48 kHz); 0 si no es Ogg o no se puede leer.
func duracionOgg(b []byte) time.Duration {
	k := bytes.LastIndex(b, []byte("OggS"))
	if k < 0 || len(b) < k+14 {
		return 0
	}
	g := int64(binary.LittleEndian.Uint64(b[k+6 : k+14]))
	if g <= 0 {
		return 0
	}
	return time.Duration(g) * time.Second / 48000
}

// audioMuyLargo: pasa de los 30 s (por el tamaño o por lo que dice el Ogg).
func audioMuyLargo(b []byte) bool {
	return len(b) > maxBytesAudioSimulador || duracionOgg(b) > (maxSegundosAudioSimulador+1)*time.Second
}

// reSlugValido es la forma de un slug del catálogo.
var reSlugValido = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,119}$`)

// sanearMemoria: la memoria viaja en el pedido y la escribe el navegador.
// Lo que va a la base (los slugs que se buscan en el catálogo) tiene que
// tener forma de slug, y la ficha solo trae productos activos con la lista
// general (fichaDelBot): un slug inventado no encuentra nada. Los pedidos
// del simulador son solo el de ejemplo.
func sanearMemoria(cp *ConversacionSimulada) {
	limpio := func(p **Presupuestar) {
		if *p != nil && !reSlugValido.MatchString((*p).Slug) {
			*p = nil
		}
	}
	limpio(&cp.Estado.Pendiente)
	limpio(&cp.Estado.Ultimo)
	limpio(&cp.Estado.Visto)
	limpio(&cp.Estado.VistoAntes)
	if len(cp.Estado.Opciones) > 20 {
		cp.Estado.Opciones = cp.Estado.Opciones[:20]
	}
	if cp.Carrito != nil {
		var items []ItemCarritoBot
		for _, i := range cp.Carrito.Items {
			if reSlugValido.MatchString(i.Slug) && len(items) < 30 && i.Cantidad > 0 && i.Cantidad <= TopeDelRenglon(i.Unidad) {
				items = append(items, i)
			}
		}
		cp.Carrito.Items = items
		if cp.Carrito.Ultimo >= len(items) {
			cp.Carrito.Ultimo = 0
		}
	}
	var pedidos []PedidoBot
	for _, p := range cp.Pedidos {
		if p.Numero == "PED-EJEMPLO" && len(pedidos) < 2 {
			p.Token = "ejemplo"
			if len(p.Renglones) > 20 {
				p.Renglones = p.Renglones[:20]
			}
			pedidos = append(pedidos, p)
		}
	}
	cp.Pedidos = pedidos
}

// pedidoAlSimulador es un turno: los mensajes de la ráfaga, con las marcas
// del banco («[imagen] epígrafe», «[audio] lo que dijo», «[sticker]»), lo
// que el bot recordaba y, si se quiere probar otro momento, la hora.
type pedidoAlSimulador struct {
	Mensajes []string        `json:"mensajes"`
	Memoria  json.RawMessage `json:"memoria"`
	// Ahora: «2026-12-24T20:30», hora de acá. Vacío: ahora.
	Ahora string `json:"ahora"`
	// Pedido: el pedido de ejemplo que ya tiene la conversación, para
	// probar lo que pasa después de la venta (pedidoDelSimulador). Vacío:
	// solo el que se arme con «listo».
	Pedido string `json:"pedido"`
}

// pedidoDelSimulador es el pedido de ejemplo en el estado elegido: PED-EJEMPLO,
// dos renglones de muestra, retiro en la primera sucursal (o envío, si va en
// camino). En el simulador no hay pedidos de verdad.
func pedidoDelSimulador(estado string, d DatosBot) (PedidoBot, bool) {
	p := PedidoBot{Numero: "PED-EJEMPLO", Token: "ejemplo", Estado: "pendiente", Pago: "pendiente", Total: 231000, FaltaPagar: 231000,
		Entrega: "retiro", DelBot: true,
		Renglones: []string{"2 × Melamina Blanca 2750 x 1830 — 18mm — " + importe(169000), "1 × MDF 2600 x 1830 — 18mm — " + importe(62000)}}
	if ss := d.sucursales(); len(ss) > 0 {
		p.Sucursal = ss[0].Slug
	}
	pagado := func() { p.Pago, p.FaltaPagar = "pagado", 0 }
	switch estado {
	case "sin-pagar":
	case "en-revision":
		p.EnRevision, p.FaltaPagar = true, 0
	case "preparando", "listo":
		pagado()
		p.Estado = estado
	case "en-camino":
		pagado()
		p.Estado, p.Entrega, p.Sucursal, p.Direccion = "en-camino", "envio", "", "Alem 3200, Mar del Plata"
	case "entregado":
		pagado()
		p.Estado = "entregado"
	default:
		return p, false
	}
	return p, true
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
	if !topeDeTurnos.permite(claveDeIP(plataforma.IPDelCliente(r)), time.Now()) {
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
	sanearMemoria(cp)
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
		EnlaceHumano: enlace, HorasParaPagar: s.cfg.HorasParaPagar}
	if cp.D.NumeroHumano == "" {
		// Sin número cargado el bot dice «te contesta por acá»; para probar
		// el pase con el enlace, uno de ejemplo.
		cp.D.NumeroHumano = "5492230000000"
	}
	if ej, ok := pedidoDelSimulador(p.Pedido, cp.D); ok {
		// El elegido reemplaza al de ejemplo que hubiera.
		cp.Pedidos = []PedidoBot{ej}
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
	if !topeDeAudios.permite(claveDeIP(plataforma.IPDelCliente(r)), time.Now()) {
		escribirJSON(w, http.StatusTooManyRequests, map[string]string{"error": "Muchos audios seguidos: esperá un minuto."})
		return
	}
	if s.cfg.WhisperURL == "" {
		escribirJSON(w, http.StatusOK, map[string]string{"error": "sin-whisper"})
		return
	}
	contenido, err := io.ReadAll(io.LimitReader(r.Body, maxBytesAudioSimulador+1))
	if err != nil || len(contenido) == 0 {
		escribirJSON(w, http.StatusBadRequest, map[string]string{"error": "No llegó el audio."})
		return
	}
	if audioMuyLargo(contenido) {
		escribirJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "El audio es muy largo: hasta 30 segundos."})
		return
	}
	// El tope entre todos se cuenta con lo que va a whisper de verdad.
	if !topeDeAudiosTotal.permite("todos", time.Now()) {
		escribirJSON(w, http.StatusTooManyRequests, map[string]string{"error": "Muchos audios en la última hora: probá más tarde o escribilo."})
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
