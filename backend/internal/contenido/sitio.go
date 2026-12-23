package contenido

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bloques"
	"mjbj/internal/email"
	"mjbj/internal/plataforma"
	"mjbj/internal/push"
	"mjbj/internal/sqlc"
	"mjbj/internal/vinode"
	"mjbj/internal/whatsapp"
)

// Lo que queda del sitio público: los documentos técnicos, las lecturas de
// los eventos, los datos del sitemap y el formulario de contacto.
//
// La inscripción a eventos y su panel siguen en TS (lib/eventos): cobran por
// Mercado Pago (tanda 6) y avisan con las plantillas de profesionales (tanda
// 10). Comparten la tabla; quien decide si hay lugar es la transacción del TS.

// --- documentos ---

// DocumentoTecnico es uno de la documentación.
type DocumentoTecnico struct {
	ID                string  `json:"id"`
	Titulo            string  `json:"titulo"`
	Descripcion       *string `json:"descripcion"`
	Categoria         string  `json:"categoria"`
	URL               string  `json:"url"`
	Formato           string  `json:"formato"`
	TamanoBytes       *int32  `json:"tamanoBytes"`
	SoloProfesionales bool    `json:"soloProfesionales"`
}

// esProfesional: la ficha de quien pide es de un profesional activo.
func (s *Servicio) esProfesional(ctx context.Context, ses *auth.Sesion) (bool, error) {
	if ses == nil {
		return false, nil
	}
	// La cuenta para la que actúa (auth/cuenta.go): el empleado del
	// carpintero ve los documentos de profesionales.
	cuenta, err := auth.ClienteDeLaSesion(ctx, s.pool, ses, auth.NadaEnEspecial)
	if err != nil || cuenta == nil {
		return false, err
	}
	return s.q.EsProfesionalAprobado(ctx, *cuenta)
}

// Documentos son los que esta persona puede ver.
//
// Con la ficha técnica apagada (regla ficha_tecnica) no hay ninguno: la
// biblioteca /documentacion no se publica.
func (s *Servicio) Documentos(ctx context.Context, ses *auth.Sesion) ([]DocumentoTecnico, error) {
	if !FichaTecnicaPublicada(ctx, s.pool) {
		return []DocumentoTecnico{}, nil
	}
	pro, err := s.esProfesional(ctx, ses)
	if err != nil {
		return nil, err
	}
	filas, err := s.q.DocumentosVisibles(ctx, pro)
	if err != nil {
		return nil, err
	}
	out := make([]DocumentoTecnico, len(filas))
	for i, f := range filas {
		out[i] = DocumentoTecnico{f.ID, f.Titulo, f.Descripcion, f.Categoria, URLDelDocumento(f.ID), f.Formato, f.TamanoBytes, f.SoloProfesionales}
	}
	return out, nil
}

// --- eventos ---

// EventoPublico es uno publicado. Inscriptos son los que ocupan lugar.
type EventoPublico struct {
	ID                string     `json:"id"`
	Slug              string     `json:"slug"`
	Titulo            string     `json:"titulo"`
	Resumen           *string    `json:"resumen"`
	ImagenURL         *string    `json:"imagenUrl"`
	Lugar             *string    `json:"lugar"`
	Inicia            time.Time  `json:"inicia"`
	Termina           *time.Time `json:"termina"`
	Cupo              int32      `json:"cupo"`
	Precio            float64    `json:"precio"`
	SoloProfesionales bool       `json:"soloProfesionales"`
	Inscriptos        int32      `json:"inscriptos"`
}

// EventosProximos son los publicados que no pasaron. El conteo es para
// mostrar; quien decide si hay lugar es la inscripción, dentro de su
// transacción.
func (s *Servicio) EventosProximos(ctx context.Context) ([]EventoPublico, error) {
	filas, err := s.q.EventosProximos(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]EventoPublico, len(filas))
	for i, f := range filas {
		out[i] = EventoPublico{f.ID, f.Slug, f.Titulo, f.Resumen, f.ImagenUrl, f.Lugar, f.Inicia, f.Termina, f.Cupo,
			float64(f.Precio), f.SoloProfesionales, f.Inscriptos}
	}
	return out, nil
}

// Inscripcion es la de quien mira.
type Inscripcion struct {
	ID     string `json:"id"`
	Estado string `json:"estado"`
}

// FotoDeEvento es una foto de la galería de un evento.
type FotoDeEvento struct {
	URL string  `json:"url"`
	Alt *string `json:"alt"`
}

// EventoConDetalle es la ficha. Fotos y Cronica son lo de un evento que ya
// pasó: la galería completa y el relato armado por bloques.
type EventoConDetalle struct {
	EventoPublico
	Descripcion   *string          `json:"descripcion"`
	Estado        string           `json:"estado"`
	MiInscripcion *Inscripcion     `json:"miInscripcion"`
	YaPaso        bool             `json:"yaPaso"`
	Fotos         []FotoDeEvento   `json:"fotos"`
	Cronica       []bloques.Bloque `json:"cronica"`
}

// EventoPasado es uno de «Así fueron», en /eventos.
type EventoPasado struct {
	ID         string     `json:"id"`
	Slug       string     `json:"slug"`
	Titulo     string     `json:"titulo"`
	Resumen    *string    `json:"resumen"`
	Lugar      *string    `json:"lugar"`
	Inicia     time.Time  `json:"inicia"`
	Termina    *time.Time `json:"termina"`
	ImagenURL  *string    `json:"imagenUrl"`
	Fotos      int32      `json:"fotos"`
	ConCronica bool       `json:"conCronica"`
}

// EventosPasados son los que ya pasaron, del más reciente al más viejo.
func (s *Servicio) EventosPasados(ctx context.Context) ([]EventoPasado, error) {
	filas, err := s.q.EventosPasados(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]EventoPasado, len(filas))
	for i, f := range filas {
		out[i] = EventoPasado{f.ID, f.Slug, f.Titulo, f.Resumen, f.Lugar, f.Inicia, f.Termina, f.ImagenUrl, f.Fotos, f.ConCronica}
	}
	return out, nil
}

// EventoPorSlug es nil si no existe o es un borrador: un borrador no existe
// para el público.
func (s *Servicio) EventoPorSlug(ctx context.Context, ses *auth.Sesion, slug string) (*EventoConDetalle, error) {
	f, err := s.q.EventoPorSlug(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && f.Estado == sqlc.EstadoEventoBorrador) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	e := &EventoConDetalle{
		EventoPublico: EventoPublico{f.ID, f.Slug, f.Titulo, f.Resumen, f.ImagenUrl, f.Lugar, f.Inicia, f.Termina, f.Cupo,
			float64(f.Precio), f.SoloProfesionales, f.Inscriptos},
		Descripcion: f.Descripcion, Estado: string(f.Estado), YaPaso: f.Inicia.Before(time.Now()),
		Fotos: []FotoDeEvento{}, Cronica: []bloques.Bloque{},
	}
	fotos, err := s.q.FotosDelEventoPublico(ctx, f.ID)
	if err != nil {
		return nil, err
	}
	hay := make(map[string]bool, len(fotos))
	for _, ft := range fotos {
		e.Fotos = append(e.Fotos, FotoDeEvento{ft.Url, ft.Alt})
		hay[ft.Url] = true
	}
	// La crónica sin las fotos que se borraron de la galería después de
	// escribirla: el sitio no pide una foto que ya no está.
	e.Cronica = bloques.Limpiar(bloques.Decodificar(f.Cronica), func(u string) bool { return hay[u] })
	if ses != nil {
		mia, err := s.q.MiInscripcion(ctx, sqlc.MiInscripcionParams{EventID: f.ID, UserID: &ses.UserID})
		if err == nil {
			e.MiInscripcion = &Inscripcion{mia.ID, mia.Estado}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}
	return e, nil
}

// --- sitemap ---

// RutaSitemap es una entrada del sitemap.
type RutaSitemap struct {
	Ruta        string    `json:"ruta"`
	Actualizada time.Time `json:"actualizada"`
	Imagenes    []string  `json:"imagenes"`
}

// Sitemap son las rutas de una sección: catalogo, categorias o eventos.
func (s *Servicio) Sitemap(ctx context.Context, seccion string) ([]RutaSitemap, error) {
	var out []RutaSitemap
	switch seccion {
	case "catalogo":
		filas, err := s.q.SitemapCatalogo(ctx)
		if err != nil {
			return nil, err
		}
		for _, f := range filas {
			img := f.Imagenes
			if len(img) > 10 {
				img = img[:10]
			}
			out = append(out, RutaSitemap{"/catalogo/" + f.Slug, f.Actualizada.Time, img})
		}
	case "categorias":
		filas, err := s.q.SitemapCategorias(ctx)
		if err != nil {
			return nil, err
		}
		for _, f := range filas {
			r := RutaSitemap{Ruta: "/catalogo?cat=" + f.Categoria, Actualizada: f.Actualizada.Time, Imagenes: []string{}}
			if f.Rubro != nil {
				r.Ruta += "&rubro=" + *f.Rubro
			}
			if f.Imagen != "" {
				r.Imagenes = []string{f.Imagen}
			}
			out = append(out, r)
		}
	case "eventos":
		filas, err := s.q.SitemapEventos(ctx)
		if err != nil {
			return nil, err
		}
		for _, f := range filas {
			out = append(out, RutaSitemap{"/eventos/" + f.Slug, f.Actualizada.Time, f.Imagenes})
		}
	}
	return out, nil
}

// --- contacto ---

// ConfigContacto es a dónde llegan las consultas y la URL del sitio para el
// pie del correo.
type ConfigContacto struct {
	Casilla     string `env:"EMAIL_CONTACTO" envDefault:"info@mjbj.com.ar"`
	Sitio       string `env:"APP_URL"`
	SitioPublic string `env:"NEXT_PUBLIC_APP_URL"`
}

// URLDelSitio es urlBase() del TS.
func (c ConfigContacto) URLDelSitio() string {
	for _, u := range []string{c.Sitio, c.SitioPublic} {
		if u != "" {
			return strings.TrimSuffix(u, "/")
		}
	}
	return "http://localhost:3000"
}

// Motivos del formulario, en el orden del select.
var Motivos = map[string]string{
	"presupuesto": "Pedido de presupuesto",
	"stock":       "Consulta de stock",
	"envio":       "Envíos y entregas",
	"corte":       "Servicio de corte",
	"profesional": "Cuenta de profesional",
	"llamar":      "Que me llamen",
	"otro":        "Otra consulta",
}

// Consulta es lo que manda alguien desde /contacto.
type Consulta struct {
	Nombre, Email, Telefono, Motivo, Mensaje string
}

// ResultadoConsulta: enviada, simulada (no hay correo conectado: que use
// WhatsApp) o fallida.
type ResultadoConsulta string

// validar sigue el esquema de zod del TS, con los mismos mensajes.
//
// **WhatsApp o correo, alguno de los dos** (hallazgo 47, 18/11/2026). El
// formulario pedía el correo sí o sí y dejaba el WhatsApp como opcional, al
// revés de como escribe la gente de acá: el carpintero contesta por WhatsApp y
// el correo lo tiene para la AFIP. Si están los dos se validan los dos; el
// error de que falten los dos va en `contacto`, que el formulario muestra una
// sola vez debajo del par.
func (c *Consulta) validar() error {
	c.Nombre, c.Email, c.Telefono, c.Mensaje = strings.TrimSpace(c.Nombre), strings.TrimSpace(c.Email),
		strings.TrimSpace(c.Telefono), strings.TrimSpace(c.Mensaje)
	largo := utf8.RuneCountInString
	if n := largo(c.Nombre); n < 3 || n > 120 {
		return plataforma.Invalido(map[string]string{"nombre": "Escribí tu nombre."})
	}
	if c.Email == "" && c.Telefono == "" {
		return plataforma.Invalido(map[string]string{"contacto": "Dejanos un WhatsApp o un correo para contestarte."})
	}
	// El WhatsApp vale si se le puede contestar con un toque: lo decide el
	// mismo normalizador que arma el enlace del correo y la clave del
	// limitador (corrección de T5). Antes se contaban ocho dígitos, y eso
	// rechazaba «590-3118» —un número de acá de siete, que se completa con
	// el 223— y dejaba pasar «12345678», que llegaba sin el botón para
	// contestar mientras a la persona se le decía «te contestamos por
	// WhatsApp». El ejemplo del mensaje no es el número de la casa.
	if c.Telefono != "" && (largo(c.Telefono) > 40 || whatsapp.AWaId(c.Telefono) == "") {
		return plataforma.Invalido(map[string]string{"telefono": "Revisá el WhatsApp: con la característica, como 223 15 123-4567."})
	}
	if c.Email != "" && !plataforma.CorreoValido(c.Email) {
		return plataforma.Invalido(map[string]string{"email": "Revisá el correo: es por donde te contestamos."})
	}
	if _, ok := Motivos[c.Motivo]; !ok {
		return plataforma.Invalido(map[string]string{"motivo": "Elegí el motivo de la consulta."})
	}
	if n := largo(c.Mensaje); n < 10 || n > 2000 {
		return plataforma.Invalido(map[string]string{"mensaje": "Contanos un poco más para poder ayudarte."})
	}
	return nil
}

// ClaveDelLimite es la segunda cuenta del limitador, además de la IP: el
// correo si lo dejó y, si no, los dígitos del teléfono. Sin esto, quien
// manda solo WhatsApp quedaba contado únicamente por IP, y detrás de un
// celular con datos móviles la IP cambia a cada rato.
func (c Consulta) ClaveDelLimite() (nombre, valor string) {
	if c.Email != "" {
		return "correo", c.Email
	}
	// El mismo número escrito de otra forma («0223 15…», «+54 9 223…») tiene
	// que caer en la misma cuenta: si no, alcanza con cambiar los espacios.
	if id := whatsapp.AWaId(c.Telefono); id != "" {
		return "telefono", id
	}
	return "telefono", whatsapp.SoloDigitos(c.Telefono)
}

// enlaceParaContestar es el wa.me de quien escribió, con el saludo ya
// cargado, o "" si el número no se entiende. Es lo que hace que una consulta
// sin correo no se enfríe: quien atiende la casilla la contesta con un toque,
// sin copiar el número a mano.
func enlaceParaContestar(c Consulta) string {
	id := whatsapp.AWaId(c.Telefono)
	if id == "" {
		return ""
	}
	saludo := "Hola " + primerNombre(c.Nombre) + ", te escribimos de la Maderera Juan B. Justo por tu consulta en la web."
	// %20 y no «+»: WhatsApp no siempre lee el «+» como espacio.
	return "https://wa.me/" + id + "?text=" + strings.ReplaceAll(url.QueryEscape(saludo), "+", "%20")
}

// primerNombre es el nombre para el saludo: el de pila de una persona o el
// del negocio entero (whatsapp.NombreDeSaludo).
func primerNombre(nombre string) string {
	if n := whatsapp.NombreDeSaludo(nombre); n != "" {
		return n
	}
	return nombre
}

// recortar son los primeros n caracteres (no bytes), como slice() de JS
// sobre texto sin emojis.
func recortar(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// CorreoDeConsulta es la consulta de /contacto como le llega a la casilla.
// El motivo va en el título y en los datos: como saludo, Envolver lo
// escribía «Hola Pedido de presupuesto,».
func CorreoDeConsulta(sitio string, c Consulta) (asunto, html, texto string) {
	motivo := Motivos[c.Motivo]
	if motivo == "" {
		motivo = Motivos["otro"]
	}
	datos := []email.Bloque{{Etiqueta: "Motivo", Valor: motivo}, {Etiqueta: "Nombre", Valor: c.Nombre}}
	if c.Telefono != "" {
		datos = append(datos, email.Bloque{Etiqueta: "WhatsApp", Valor: c.Telefono})
	}
	if c.Email != "" {
		datos = append(datos, email.Bloque{Etiqueta: "Correo", Valor: c.Email})
	}
	// Con WhatsApp, el botón del correo abre la conversación. Sin correo es
	// la única forma de contestar; con los dos, la más rápida.
	var cta *email.Enlace
	if enlace := enlaceParaContestar(c); enlace != "" {
		cta = &email.Enlace{Texto: "Contestar por WhatsApp", URL: enlace}
	}
	html, texto = email.Envolver(sitio, email.Opciones{
		Titulo:       motivo + " desde el sitio",
		Adelanto:     c.Nombre + ": " + recortar(c.Mensaje, 90),
		ParrafosHTML: []email.HTML{email.HTML(strings.ReplaceAll(email.Escapar(c.Mensaje), "\n", "<br>"))},
		Datos:        datos,
		CTA:          cta,
	})
	return motivo + " — " + c.Nombre, html, texto
}

// EnviarConsulta manda la consulta a la casilla de la maderera, con
// Responder-A de quien escribió si dejó correo y el botón de WhatsApp si dejó
// teléfono, y la anota en notifications_log.
func (s *Servicio) EnviarConsulta(ctx context.Context, envio email.Proveedor, cfg ConfigContacto, c Consulta) (ResultadoConsulta, error) {
	if err := c.validar(); err != nil {
		return "", err
	}
	motivo := Motivos[c.Motivo]
	asunto, html, texto := CorreoDeConsulta(cfg.URLDelSitio(), c)
	// Responder-A es el correo de quien escribió; sin correo queda vacío y el
	// proveedor pone la casilla de respuestas de siempre (email.go).
	r := envio.Enviar(ctx, email.Mensaje{Para: cfg.Casilla, Asunto: asunto, HTML: html, Texto: texto, ResponderA: c.Email})
	estado := ResultadoConsulta("fallida")
	switch {
	case r.Simulado:
		estado = "simulada"
	case r.Enviado:
		estado = "enviada"
	}
	var id, falla *string
	if r.ID != "" {
		id = &r.ID
	}
	if r.Error != "" {
		falla = &r.Error
	}
	if err := s.q.RegistrarConsultaWeb(ctx, sqlc.RegistrarConsultaWebParams{
		Destinatario: cfg.Casilla, Asunto: &asunto, Estado: sqlc.EstadoNotificacion(estado), ProveedorMensajeID: id, Error: falla,
	}); err != nil {
		s.log.Error("no se pudo anotar la consulta", "error", err)
	}
	// Y en la bandeja del panel (casos, 65), con de dónde vino quien
	// escribió (63). Con la consulta guardada, llegó aunque el correo no
	// esté conectado (20/12/2026: sin correo se perdía, y el sitio mandaba
	// todo a WhatsApp). Si no se guardó y el correo tampoco salió, se perdió.
	var numero int
	if err := s.pool.QueryRow(ctx, `
		INSERT INTO consultas_web (tipo, nombre, email, telefono, motivo, mensaje, vino_de)
		VALUES ('contacto', $1, $2, $3, $4, $5, $6) RETURNING numero`,
		c.Nombre, nuloSiVacio(c.Email), nuloSiVacio(c.Telefono), motivo, c.Mensaje, vinode.DelPedido(ctx)).Scan(&numero); err != nil {
		s.log.Error("no se pudo guardar la consulta en la bandeja", "error", err)
		if estado != "enviada" {
			return "fallida", nil
		}
		return estado, nil
	}
	if s.panel != nil {
		s.panel.Avisar(ctx, push.Aviso{
			Titulo:   "Consulta desde el sitio",
			Cuerpo:   c.Nombre + ": " + recortar(c.Mensaje, 90),
			URL:      "/admin/consultas",
			Etiqueta: "consulta-web-" + strconv.Itoa(numero),
			Pantalla: "/admin/consultas",
		})
	}
	if estado == "simulada" {
		// Sin correo conectado, la consulta igual está en el panel.
		estado = "guardada"
	}
	return estado, nil
}

// ConPanel le da al servicio con qué avisar al teléfono del personal.
func (s *Servicio) ConPanel(a Avisador) *Servicio { s.panel = a; return s }

func nuloSiVacio(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}
