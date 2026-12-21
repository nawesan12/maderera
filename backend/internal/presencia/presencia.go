// Package presencia es el sitio visto desde el panel (casos de la cuarta
// tanda, K: 63 a 65): cuánta gente entra y qué mira, qué busca y no
// encuentra, las consultas que llegan desde el sitio y de dónde vienen
// (los links con origen, `?o=instagram`).
//
// **Se cuenta, no se rastrea.** El sitio manda un aviso chico después de
// cargar cada página y acá se suma uno a la fila del día: no se guarda la
// IP, ni el navegador, ni nada que identifique a nadie, y no hay cookies
// de terceros. La IP se mira solo en memoria, para que un mismo aparato no
// infle los números (ver `freno`), y se olvida al minuto.
package presencia

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"mjbj/internal/plataforma"
	"mjbj/internal/vinode"
	"mjbj/internal/whatsapp"
)

// Servicio guarda los números del sitio y las consultas.
type Servicio struct {
	pool  *pgxpool.Pool
	log   *slog.Logger
	freno *freno
	ahora func() time.Time
}

// Nuevo arma el servicio.
func Nuevo(pool *pgxpool.Pool, log *slog.Logger) *Servicio {
	return &Servicio{pool: pool, log: log, freno: nuevoFreno(120), ahora: time.Now}
}

// Visita es lo que manda el sitio por cada página vista.
type Visita struct {
	Ruta       string
	Nueva      bool
	Origen     string
	Busqueda   string
	Resultados *int
}

// Los que se anuncian como robots, vistas previas o programas: no son gente.
var robot = regexp.MustCompile(`(?i)bot|crawl|spider|slurp|preview|facebookexternalhit|whatsapp|telegram|headless|lighthouse|pagespeed|curl|wget|python|go-http|node-fetch|axios|java/|okhttp|scrapy|httpclient`)

// rutaValida: una dirección del sitio público, sin la consulta.
var rutaValida = regexp.MustCompile(`^/[a-z0-9/_\-.%]{0,119}$`)

// Lo que no es del sitio público no se cuenta.
var privadas = []string{"/admin", "/mostrador", "/taller", "/atencion", "/api", "/mi-cuenta", "/firmar", "/entrar", "/pedido/", "/corte/c/"}

// EsRobot dice si el navegador se anuncia como robot o programa.
func EsRobot(agente string) bool {
	return strings.TrimSpace(agente) == "" || robot.MatchString(agente)
}

// LimpiarRuta deja la ruta como se cuenta, o "" si no se cuenta.
func LimpiarRuta(ruta string) string {
	if i := strings.IndexAny(ruta, "?#"); i >= 0 {
		ruta = ruta[:i]
	}
	ruta = strings.ToLower(ruta)
	if len(ruta) > 1 {
		ruta = strings.TrimSuffix(ruta, "/")
	}
	if !rutaValida.MatchString(ruta) {
		return ""
	}
	for _, p := range privadas {
		if ruta == strings.TrimSuffix(p, "/") || strings.HasPrefix(ruta, p) || strings.HasPrefix(ruta, p+"/") {
			return ""
		}
	}
	return ruta
}

// LimpiarBusqueda deja lo buscado como se cuenta: minúsculas, sin espacios
// de más, hasta 80 caracteres. Un correo o un teléfono no se guardan: no
// son algo que se busque en un catálogo, y no tienen por qué quedar.
func LimpiarBusqueda(b string) string {
	b = strings.Join(strings.Fields(strings.ToLower(b)), " ")
	if utf8.RuneCountInString(b) > 80 {
		b = string([]rune(b)[:80])
	}
	if strings.Contains(b, "@") || soloNumeros.MatchString(b) {
		return ""
	}
	return b
}

var soloNumeros = regexp.MustCompile(`^[\d\s+()-]{7,}$`)

// Anotar suma la página vista. Nunca falla para afuera: un número que no
// se suma no puede molestar a quien navega.
func (s *Servicio) Anotar(ctx context.Context, ip, agente string, v Visita) {
	if EsRobot(agente) || !s.freno.permitido(ip, s.ahora()) {
		return
	}
	ruta := LimpiarRuta(v.Ruta)
	if ruta == "" {
		return
	}
	nueva := 0
	if v.Nueva {
		nueva = 1
	}
	lote := &pgx.Batch{}
	lote.Queue(`INSERT INTO visitas_por_dia (dia, visitas, paginas) VALUES (`+hoy+`, $1, 1)
		ON CONFLICT (dia) DO UPDATE SET visitas = visitas_por_dia.visitas + $1, paginas = visitas_por_dia.paginas + 1`, nueva)
	lote.Queue(`INSERT INTO paginas_por_dia (dia, ruta, vistas) VALUES (`+hoy+`, $1, 1)
		ON CONFLICT (dia, ruta) DO UPDATE SET vistas = paginas_por_dia.vistas + 1`, ruta)
	// El origen cuenta una vez, con la primera página de la visita.
	if o := vinode.Limpiar(v.Origen); o != "" && v.Nueva {
		lote.Queue(`INSERT INTO origenes_por_dia (dia, origen, visitas) VALUES (`+hoy+`, $1, 1)
			ON CONFLICT (dia, origen) DO UPDATE SET visitas = origenes_por_dia.visitas + 1`, o)
	}
	if b := LimpiarBusqueda(v.Busqueda); b != "" && v.Resultados != nil {
		sin := 0
		if *v.Resultados == 0 {
			sin = 1
		}
		lote.Queue(`INSERT INTO busquedas_por_dia (dia, termino, veces, sin_resultado) VALUES (`+hoy+`, $1, 1, $2)
			ON CONFLICT (dia, termino) DO UPDATE SET veces = busquedas_por_dia.veces + 1,
			  sin_resultado = busquedas_por_dia.sin_resultado + $2`, b, sin)
	}
	if err := s.pool.SendBatch(ctx, lote).Close(); err != nil {
		s.log.Warn("no se pudo contar la visita", "error", err)
	}
}

// hoy es el día argentino.
const hoy = `(now() AT TIME ZONE 'America/Argentina/Buenos_Aires')::date`

// freno cuenta pedidos por IP en memoria, por minuto: más de `tope` por
// minuto de un mismo lado no es una persona leyendo.
type freno struct {
	mu      sync.Mutex
	tope    int
	minuto  int64
	cuentas map[string]int
}

func nuevoFreno(tope int) *freno { return &freno{tope: tope, cuentas: map[string]int{}} }

func (f *freno) permitido(ip string, ahora time.Time) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if m := ahora.Unix() / 60; m != f.minuto {
		f.minuto, f.cuentas = m, map[string]int{}
	}
	f.cuentas[ip]++
	return f.cuentas[ip] <= f.tope
}

/* -------------------------------------------------------------------------- */
/* Las consultas del sitio                                                    */
/* -------------------------------------------------------------------------- */

// Conseguir es «Pedinos que lo consigamos»: lo que buscó y no encontró, y
// cómo contestarle.
type Conseguir struct {
	Nombre, Telefono, Email, Busqueda, Mensaje string
}

// Validar sigue el criterio del formulario de Contacto: WhatsApp o correo,
// alguno de los dos.
func (c *Conseguir) Validar() error {
	c.Nombre, c.Telefono, c.Email = strings.TrimSpace(c.Nombre), strings.TrimSpace(c.Telefono), strings.TrimSpace(c.Email)
	c.Busqueda, c.Mensaje = strings.TrimSpace(c.Busqueda), strings.TrimSpace(c.Mensaje)
	largo := utf8.RuneCountInString
	if n := largo(c.Nombre); n < 2 || n > 120 {
		return plataforma.Invalido(map[string]string{"nombre": "Escribí tu nombre."})
	}
	if n := largo(c.Busqueda); n < 2 || n > 120 {
		return plataforma.Invalido(map[string]string{"busqueda": "Contanos qué buscás."})
	}
	if c.Telefono == "" && c.Email == "" {
		return plataforma.Invalido(map[string]string{"contacto": "Dejanos un WhatsApp o un correo para avisarte."})
	}
	if c.Telefono != "" && (largo(c.Telefono) > 40 || whatsapp.AWaId(c.Telefono) == "") {
		return plataforma.Invalido(map[string]string{"telefono": "Revisá el WhatsApp: con la característica, como 223 15 123-4567."})
	}
	if c.Email != "" && !plataforma.CorreoValido(c.Email) {
		return plataforma.Invalido(map[string]string{"email": "Revisá el correo."})
	}
	if largo(c.Mensaje) > 2000 {
		return plataforma.Invalido(map[string]string{"mensaje": "Es muy largo: resumilo un poco."})
	}
	return nil
}

func nulo(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// PedirConseguir anota la consulta (con de dónde vino) y devuelve su número.
func (s *Servicio) PedirConseguir(ctx context.Context, c Conseguir) (int, error) {
	if err := c.Validar(); err != nil {
		return 0, err
	}
	mensaje := c.Mensaje
	if mensaje == "" {
		mensaje = "Busqué «" + c.Busqueda + "» en el sitio y no lo encontré."
	}
	var numero int
	err := s.pool.QueryRow(ctx, `
		INSERT INTO consultas_web (tipo, nombre, email, telefono, busqueda, mensaje, vino_de)
		VALUES ('conseguir', $1, $2, $3, $4, $5, $6) RETURNING numero`,
		c.Nombre, nulo(c.Email), nulo(c.Telefono), c.Busqueda, mensaje, vinode.DelPedido(ctx)).Scan(&numero)
	return numero, err
}

// ConsultaWeb es una fila de la bandeja.
type ConsultaWeb struct {
	ID          string     `json:"id"`
	Numero      int        `json:"numero"`
	Tipo        string     `json:"tipo"`
	Nombre      string     `json:"nombre"`
	Email       *string    `json:"email"`
	Telefono    *string    `json:"telefono"`
	Motivo      *string    `json:"motivo"`
	Busqueda    *string    `json:"busqueda"`
	Mensaje     string     `json:"mensaje"`
	VinoDe      *string    `json:"vinoDe"`
	Estado      string     `json:"estado"`
	CreatedAt   time.Time  `json:"createdAt"`
	AtendidaAt  *time.Time `json:"atendidaAt"`
	AtendidaPor *string    `json:"atendidaPor"`
	WhatsApp    *string    `json:"whatsapp"`
}

const columnasDeConsulta = `c.id::text, c.numero, c.tipo, c.nombre, c.email, c.telefono, c.motivo, c.busqueda, c.mensaje,
	c.vino_de, c.estado, c.created_at, c.atendida_at, u.name`

func escanearConsulta(f pgx.Row) (ConsultaWeb, error) {
	var c ConsultaWeb
	err := f.Scan(&c.ID, &c.Numero, &c.Tipo, &c.Nombre, &c.Email, &c.Telefono, &c.Motivo, &c.Busqueda, &c.Mensaje,
		&c.VinoDe, &c.Estado, &c.CreatedAt, &c.AtendidaAt, &c.AtendidaPor)
	if err != nil {
		return c, err
	}
	c.WhatsApp = enlaceParaContestar(c)
	return c, nil
}

// enlaceParaContestar es el wa.me con el saludo ya escrito, como el del
// correo de Contacto: contestar es un toque.
func enlaceParaContestar(c ConsultaWeb) *string {
	if c.Telefono == nil {
		return nil
	}
	id := whatsapp.AWaId(*c.Telefono)
	if id == "" {
		return nil
	}
	nombre := whatsapp.NombreDeSaludo(c.Nombre)
	if nombre == "" {
		nombre = c.Nombre
	}
	saludo := "Hola " + nombre + ", te escribimos de la Maderera Juan B. Justo por tu consulta en la web."
	if c.Tipo == "conseguir" && c.Busqueda != nil {
		saludo = "Hola " + nombre + ", te escribimos de la Maderera Juan B. Justo por lo que buscabas en la web: «" + *c.Busqueda + "»."
	}
	u := "https://wa.me/" + id + "?text=" + strings.ReplaceAll(url.QueryEscape(saludo), "+", "%20")
	return &u
}

// Consultas son las de un estado ("todas" o vacío: las de los últimos 90
// días), la más nueva primero, y cuántas hay sin contestar.
func (s *Servicio) Consultas(ctx context.Context, estado string) ([]ConsultaWeb, int, error) {
	filtro := "c.estado = $1"
	if estado == "" || estado == "todas" {
		estado, filtro = "", "($1 = '' AND c.created_at > now() - interval '90 days')"
	}
	filas, err := s.pool.Query(ctx, `SELECT `+columnasDeConsulta+`
		FROM consultas_web c LEFT JOIN "user" u ON u.id = c.atendida_por
		WHERE `+filtro+` ORDER BY c.created_at DESC LIMIT 200`, estado)
	if err != nil {
		return nil, 0, err
	}
	defer filas.Close()
	out := []ConsultaWeb{}
	for filas.Next() {
		c, err := escanearConsulta(filas)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, c)
	}
	if err := filas.Err(); err != nil {
		return nil, 0, err
	}
	var nuevas int
	err = s.pool.QueryRow(ctx, `SELECT count(*)::int FROM consultas_web WHERE estado = 'nueva'`).Scan(&nuevas)
	return out, nuevas, err
}

// ErrNoExiste es la consulta que no está.
var ErrNoExiste = errors.New("no existe")

// Marcar cambia el estado; «nueva» la vuelve a la bandeja.
func (s *Servicio) Marcar(ctx context.Context, id, estado, usuario string) (ConsultaWeb, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE consultas_web SET estado = $2,
		  atendida_at = CASE WHEN $2 = 'nueva' THEN NULL ELSE now() END,
		  atendida_por = CASE WHEN $2 = 'nueva' THEN NULL ELSE $3 END
		WHERE id = $1`, id, estado, usuario)
	if err != nil {
		return ConsultaWeb{}, err
	}
	if tag.RowsAffected() == 0 {
		return ConsultaWeb{}, ErrNoExiste
	}
	return escanearConsulta(s.pool.QueryRow(ctx, `SELECT `+columnasDeConsulta+`
		FROM consultas_web c LEFT JOIN "user" u ON u.id = c.atendida_por WHERE c.id = $1`, id))
}

/* -------------------------------------------------------------------------- */
/* El tablero                                                                  */
/* -------------------------------------------------------------------------- */

// DiaDeVisitas es una barra del gráfico.
type DiaDeVisitas struct {
	Dia     string `json:"dia"`
	Visitas int    `json:"visitas"`
	Paginas int    `json:"paginas"`
}

// PaginaVista es una de las más vistas.
type PaginaVista struct {
	Ruta   string `json:"ruta"`
	Vistas int    `json:"vistas"`
}

// Busqueda es lo que se buscó en el período.
type Busqueda struct {
	Termino      string `json:"termino"`
	Veces        int    `json:"veces"`
	SinResultado int    `json:"sinResultado"`
	Ultima       string `json:"ultima"`
}

// OrigenDeVisitas son las visitas que llegaron por un link con origen.
type OrigenDeVisitas struct {
	Origen  string `json:"origen"`
	Visitas int    `json:"visitas"`
}

// Tablero es la pantalla «Visitas del sitio».
type Tablero struct {
	Dias         int               `json:"dias"`
	Visitas      int               `json:"visitas"`
	Paginas      int               `json:"paginas"`
	PorDia       []DiaDeVisitas    `json:"porDia"`
	MasVistas    []PaginaVista     `json:"masVistas"`
	SinResultado []Busqueda        `json:"sinResultado"`
	Buscadas     []Busqueda        `json:"buscadas"`
	Origenes     []OrigenDeVisitas `json:"origenes"`
}

// desdeHace es el primer día del período de `dias` días que termina hoy.
const desdeHace = `(` + hoy + ` - ($1::int - 1))`

// Tablero arma los números de los últimos `dias` días (hoy incluido).
func (s *Servicio) Tablero(ctx context.Context, dias int) (Tablero, error) {
	if dias < 1 || dias > 365 {
		dias = 30
	}
	t := Tablero{Dias: dias, PorDia: []DiaDeVisitas{}, MasVistas: []PaginaVista{}, SinResultado: []Busqueda{}, Buscadas: []Busqueda{}, Origenes: []OrigenDeVisitas{}}
	filas, err := s.pool.Query(ctx, `
		SELECT to_char(d, 'YYYY-MM-DD'), coalesce(v.visitas, 0), coalesce(v.paginas, 0)
		FROM generate_series(`+desdeHace+`, `+hoy+`, interval '1 day') d
		LEFT JOIN visitas_por_dia v ON v.dia = d::date ORDER BY d`, dias)
	if err != nil {
		return t, err
	}
	for filas.Next() {
		var d DiaDeVisitas
		if err := filas.Scan(&d.Dia, &d.Visitas, &d.Paginas); err != nil {
			filas.Close()
			return t, err
		}
		t.Visitas += d.Visitas
		t.Paginas += d.Paginas
		t.PorDia = append(t.PorDia, d)
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return t, err
	}

	filas, err = s.pool.Query(ctx, `SELECT ruta, sum(vistas)::int FROM paginas_por_dia
		WHERE dia >= `+desdeHace+` GROUP BY ruta ORDER BY 2 DESC, 1 LIMIT 15`, dias)
	if err != nil {
		return t, err
	}
	for filas.Next() {
		var p PaginaVista
		if err := filas.Scan(&p.Ruta, &p.Vistas); err != nil {
			filas.Close()
			return t, err
		}
		t.MasVistas = append(t.MasVistas, p)
	}
	filas.Close()

	busquedas := func(orden, condicion string, tope int) ([]Busqueda, error) {
		filas, err := s.pool.Query(ctx, `SELECT termino, sum(veces)::int, sum(sin_resultado)::int, to_char(max(dia), 'YYYY-MM-DD')
			FROM busquedas_por_dia WHERE dia >= `+desdeHace+` GROUP BY termino `+condicion+`
			ORDER BY `+orden+` LIMIT `+strconv.Itoa(tope), dias)
		if err != nil {
			return nil, err
		}
		defer filas.Close()
		out := []Busqueda{}
		for filas.Next() {
			var b Busqueda
			if err := filas.Scan(&b.Termino, &b.Veces, &b.SinResultado, &b.Ultima); err != nil {
				return nil, err
			}
			out = append(out, b)
		}
		return out, filas.Err()
	}
	if t.SinResultado, err = busquedas("sum(sin_resultado) DESC, max(dia) DESC, termino", "HAVING sum(sin_resultado) > 0", 30); err != nil {
		return t, err
	}
	if t.Buscadas, err = busquedas("sum(veces) DESC, termino", "", 15); err != nil {
		return t, err
	}

	filas, err = s.pool.Query(ctx, `SELECT origen, sum(visitas)::int FROM origenes_por_dia
		WHERE dia >= `+desdeHace+` GROUP BY origen ORDER BY 2 DESC, 1`, dias)
	if err != nil {
		return t, err
	}
	defer filas.Close()
	for filas.Next() {
		var o OrigenDeVisitas
		if err := filas.Scan(&o.Origen, &o.Visitas); err != nil {
			return t, err
		}
		t.Origenes = append(t.Origenes, o)
	}
	return t, filas.Err()
}

// FilaDeOrigen es un renglón de «De dónde vienen» en Reportes.
type FilaDeOrigen struct {
	Origen       string  `json:"origen"`
	Visitas      int     `json:"visitas"`
	Consultas    int     `json:"consultas"`
	Presupuestos int     `json:"presupuestos"`
	Pedidos      int     `json:"pedidos"`
	Vendido      float64 `json:"vendido"`
}

// PorOrigen suma, entre dos días argentinos (incluidos), las visitas que
// llegaron por cada link, y lo que esas personas hicieron después en el
// sitio: consultas, presupuestos y compras de la tienda (sin las
// canceladas). «directo» es lo que llegó sin link con origen; sus visitas
// no se cuentan (son casi todas, y no dicen nada).
func (s *Servicio) PorOrigen(ctx context.Context, desde, hasta time.Time) ([]FilaDeOrigen, error) {
	filas, err := s.pool.Query(ctx, `
		WITH rango AS (SELECT $1::date AS desde, $2::date AS hasta),
		dia AS (SELECT 'America/Argentina/Buenos_Aires' AS zona),
		v AS (SELECT origen, sum(visitas)::int n FROM origenes_por_dia, rango WHERE dia BETWEEN desde AND hasta GROUP BY 1),
		c AS (SELECT coalesce(vino_de, 'directo') origen, count(*)::int n FROM consultas_web, rango, dia
		      WHERE (created_at AT TIME ZONE zona)::date BETWEEN desde AND hasta GROUP BY 1),
		q AS (SELECT coalesce(vino_de, 'directo') origen, count(*)::int n FROM quotes, rango, dia
		      WHERE origen::text IN ('sitio', 'calculadora', 'express')
		        AND (created_at AT TIME ZONE zona)::date BETWEEN desde AND hasta GROUP BY 1),
		o AS (SELECT coalesce(vino_de, 'directo') origen, count(*)::int n, coalesce(sum(total), 0)::float8 total FROM orders, rango, dia
		      WHERE origen = 'tienda' AND estado <> 'cancelado'
		        AND (created_at AT TIME ZONE zona)::date BETWEEN desde AND hasta GROUP BY 1),
		todos AS (SELECT origen FROM v UNION SELECT origen FROM c UNION SELECT origen FROM q UNION SELECT origen FROM o)
		SELECT t.origen, coalesce(v.n, 0), coalesce(c.n, 0), coalesce(q.n, 0), coalesce(o.n, 0), coalesce(o.total, 0)
		FROM todos t LEFT JOIN v USING (origen) LEFT JOIN c USING (origen) LEFT JOIN q USING (origen) LEFT JOIN o USING (origen)
		ORDER BY t.origen = 'directo', coalesce(o.total, 0) DESC, coalesce(v.n, 0) DESC, t.origen`,
		desde.Format("2006-01-02"), hasta.Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	out := []FilaDeOrigen{}
	for filas.Next() {
		var f FilaDeOrigen
		if err := filas.Scan(&f.Origen, &f.Visitas, &f.Consultas, &f.Presupuestos, &f.Pedidos, &f.Vendido); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, filas.Err()
}

/* -------------------------------------------------------------------------- */
/* La letra del panel                                                          */
/* -------------------------------------------------------------------------- */

// Letra es el tamaño de letra del panel de esa persona.
func (s *Servicio) Letra(ctx context.Context, usuario string) (string, error) {
	var t string
	err := s.pool.QueryRow(ctx, `SELECT tamano_letra FROM "user" WHERE id = $1`, usuario).Scan(&t)
	if errors.Is(err, pgx.ErrNoRows) {
		return "normal", nil
	}
	return t, err
}

// CambiarLetra la guarda.
func (s *Servicio) CambiarLetra(ctx context.Context, usuario, tamano string) error {
	_, err := s.pool.Exec(ctx, `UPDATE "user" SET tamano_letra = $2 WHERE id = $1`, usuario, tamano)
	return err
}
