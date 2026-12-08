package contenido

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/avisos"
	"mjbj/internal/bitacora"
	"mjbj/internal/csvexcel"
	"mjbj/internal/email"
	"mjbj/internal/formato"
	"mjbj/internal/plataforma"
	"mjbj/internal/push"
	"mjbj/internal/sqlc"
)

// --- quiénes bajaron el catálogo: el listado y el reporte de los lunes ---
//
// La clienta (8/12/2026): «cada semana, un reporte con toda la gente que
// descargó el catálogo de Moldava», que llegue por correo y que aparezca en
// el panel. Sale los lunes desde las 8 (la tarea `reporte-catalogo` del
// worker) con la semana anterior entera, de lunes a domingo en hora de
// Buenos Aires: el servidor corre en UTC, y el domingo a las 22 de acá ya es
// lunes allá.

// PantallaDelCatalogo es el listado completo en el panel.
const PantallaDelCatalogo = "/admin/catalogo-moldava"

// EntidadDelReporte es como lo anota la bitácora (y la campana lo lleva al
// listado de esa semana).
const EntidadDelReporte = "catalogo_moldava"

// EventoDelReporte es el del correo en notifications_log.
const EventoDelReporte = "reporte_catalogo"

// topeDelListado: el catálogo lo baja gente de a una; mil por pantalla es
// más de lo que se va a mirar, y el CSV lleva el mismo tope.
const topeDelListado = 1000

// topeDelCorreo: una tabla de doscientas filas ya se lee mal en un teléfono;
// las que sobren se ven en el panel.
const topeDelCorreo = 200

// Semana es de un lunes a las 0 (hora de acá) al lunes siguiente, sin
// incluirlo.
type Semana struct{ Desde, Hasta time.Time }

// SemanaAnterior es la semana entera antes de la de `ahora`: el lunes a la
// mañana, la que terminó anoche; si la tarea corre el martes (el worker
// estuvo caído), la misma.
func SemanaAnterior(ahora time.Time) Semana {
	l := ahora.In(argentina)
	desdeLunes := (int(l.Weekday()) + 6) % 7
	lunes := time.Date(l.Year(), l.Month(), l.Day()-desdeLunes, 0, 0, 0, 0, argentina)
	return Semana{Desde: lunes.AddDate(0, 0, -7), Hasta: lunes}
}

// Lunes es el primer día, «2026-12-01»: la clave de la semana.
func (s Semana) Lunes() string { return s.Desde.In(argentina).Format(time.DateOnly) }

// Domingo es el último día, «2026-12-07».
func (s Semana) Domingo() string {
	return s.Hasta.In(argentina).AddDate(0, 0, -1).Format(time.DateOnly)
}

var meses = [...]string{"enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto",
	"septiembre", "octubre", "noviembre", "diciembre"}

var diasCortos = [...]string{"dom", "lun", "mar", "mié", "jue", "vie", "sáb"}

// Legible es «del lunes 1 al domingo 7 de diciembre», o con los dos meses si
// la semana los cruza.
func (s Semana) Legible() string {
	a, b := s.Desde.In(argentina), s.Hasta.In(argentina).AddDate(0, 0, -1)
	primero := "del lunes " + strconv.Itoa(a.Day())
	if a.Month() != b.Month() {
		primero += " de " + meses[a.Month()-1]
	}
	return primero + " al domingo " + strconv.Itoa(b.Day()) + " de " + meses[b.Month()-1]
}

// enlace es el listado del panel con esa semana puesta.
func (s Semana) enlace() string {
	return PantallaDelCatalogo + "?desde=" + url.QueryEscape(s.Lunes()) + "&hasta=" + url.QueryEscape(s.Domingo())
}

// diaYHora es «lun 1/12 14:30», en hora de acá.
func diaYHora(t time.Time) string {
	l := t.In(argentina)
	return diasCortos[l.Weekday()] + " " + strconv.Itoa(l.Day()) + "/" + strconv.Itoa(int(l.Month())) + " " + l.Format("15:04")
}

// RangoDeDias lee los días del filtro del panel (AAAA-MM-DD, los dos
// incluidos) y devuelve el intervalo [desde 0:00, hasta+1 0:00) en hora de
// acá. Sin fechas, los últimos 30 días hasta hoy.
func RangoDeDias(desde, hasta *string, ahora time.Time) (time.Time, time.Time, error) {
	hoy := ahora.In(argentina)
	fin := time.Date(hoy.Year(), hoy.Month(), hoy.Day(), 0, 0, 0, 0, argentina)
	ini := fin.AddDate(0, 0, -29)
	leer := func(v *string, campo string, def time.Time) (time.Time, error) {
		if v == nil || *v == "" {
			return def, nil
		}
		t, err := time.ParseInLocation(time.DateOnly, *v, argentina)
		if err != nil {
			return t, plataforma.Invalido(map[string]string{campo: "Elegí una fecha válida."})
		}
		return t, nil
	}
	ini, err := leer(desde, "desde", ini)
	if err != nil {
		return ini, fin, err
	}
	if fin, err = leer(hasta, "hasta", fin); err != nil {
		return ini, fin, err
	}
	if fin.Before(ini) {
		return ini, fin, plataforma.Invalido(map[string]string{"hasta": "La fecha final es anterior a la inicial."})
	}
	return ini, fin.AddDate(0, 0, 1), nil
}

// PedidosEntre son los que bajaron el catálogo en [desde, hasta), los más
// nuevos primero, hasta `tope`; y cuántos son en total.
func (s *Servicio) PedidosEntre(ctx context.Context, desde, hasta time.Time, tope int) ([]PedidoDelCatalogo, int, error) {
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*)::int FROM pedidos_del_catalogo WHERE created_at >= $1 AND created_at < $2`,
		desde, hasta).Scan(&total); err != nil {
		return nil, 0, err
	}
	filas, err := s.pool.Query(ctx, `SELECT id::text, nombre, telefono, created_at, atendido_at FROM pedidos_del_catalogo
		WHERE created_at >= $1 AND created_at < $2 ORDER BY created_at DESC, id LIMIT $3`, desde, hasta, tope)
	if err != nil {
		return nil, 0, err
	}
	lista, err := pgx.CollectRows(filas, func(f pgx.CollectableRow) (PedidoDelCatalogo, error) {
		var p PedidoDelCatalogo
		err := f.Scan(&p.ID, &p.Nombre, &p.Telefono, &p.CreatedAt, &p.AtendidoAt)
		p.WhatsApp = enlaceParaContestar(Consulta{Nombre: p.Nombre, Telefono: p.Telefono})
		return p, err
	})
	if lista == nil {
		lista = []PedidoDelCatalogo{}
	}
	return lista, total, err
}

// CsvDelCatalogo es el listado para Excel: fecha, hora, nombre, WhatsApp y
// si ya se lo llamó. El nombre y el teléfono los escribió cualquiera en el
// sitio: van por csvexcel.Texto, que les saca lo que Excel tomaría por una
// fórmula.
func CsvDelCatalogo(filas []PedidoDelCatalogo) string {
	salida := make([][]string, 0, len(filas))
	for _, p := range filas {
		creado := p.CreatedAt
		atendido := "No"
		if p.AtendidoAt != nil {
			atendido = "Sí"
		}
		salida = append(salida, []string{
			csvexcel.FechaCsv(&creado), csvexcel.Texto(creado.In(argentina).Format("15:04")),
			csvexcel.Texto(p.Nombre), csvexcel.Texto(telefonoLegible(p.Telefono)), csvexcel.Texto(atendido),
		})
	}
	return csvexcel.ArmarCsv([]string{"Fecha", "Hora", "Nombre", "WhatsApp", "Atendido"}, salida, nil)
}

// Despachador manda el correo y lo deja en notifications_log (avisos.Servicio).
type Despachador interface {
	Despachar(ctx context.Context, d avisos.Despacho)
}

// Avisador avisa al teléfono del personal (push.Avisador).
type Avisador interface {
	Avisar(ctx context.Context, a push.Aviso)
}

// DestinoDelReporte es a dónde va el reporte: el correo a la casilla de la
// maderera (EMAIL_CONTACTO, la misma que recibe el aviso de cada descarga)
// y el aviso al teléfono de quien abre el listado.
type DestinoDelReporte struct {
	Correo   Despachador
	Push     Avisador
	Contacto ConfigContacto
}

// ResultadoDelReporte es lo que la tarea deja en tareas_corridas: la semana
// y cuántos, nunca quiénes (son datos personales).
type ResultadoDelReporte struct {
	Semana      string
	Personas    int
	YaReportada bool
}

// ReportarSemana manda el reporte de la semana anterior a `ahora`: anota en
// la bitácora (la campana del panel), avisa al teléfono si bajó alguien y
// manda el correo con la tabla.
//
// **Una sola vez por semana.** Antes de mandar nada toma la semana en
// reportes_del_catalogo; si ya estaba tomada no hace nada. tareas_corridas ya
// evita la segunda corrida del mismo período, pero reintenta la que quedó
// «corriendo» media hora: si el proceso se murió después del correo, sin
// esta marca salía otro. Preferimos perder un reporte (el listado está en el
// panel) a mandarlo dos veces.
//
// Si nadie lo bajó, el correo sale igual, corto: un reporte semanal que a
// veces no llega no se distingue de uno que se rompió.
func (s *Servicio) ReportarSemana(ctx context.Context, ahora time.Time, d DestinoDelReporte) (ResultadoDelReporte, error) {
	sem := SemanaAnterior(ahora)
	r := ResultadoDelReporte{Semana: sem.Lunes()}
	filas, total, err := s.PedidosEntre(ctx, sem.Desde, sem.Hasta, topeDelCorreo)
	if err != nil {
		return r, err
	}
	r.Personas = total
	tomada, err := s.pool.Exec(ctx, `INSERT INTO reportes_del_catalogo (semana, personas) VALUES ($1::date, $2)
		ON CONFLICT (semana) DO NOTHING`, sem.Lunes(), total)
	if err != nil {
		return r, err
	}
	if tomada.RowsAffected() == 0 {
		r.YaReportada = true
		return r, nil
	}

	resumen := resumenDelReporte(sem, total)
	bitacora.AnotarDelSistema(ctx, s.q, s.log, sqlc.AccionAuditoriaCrear, EntidadDelReporte, sem.Lunes(), resumen)
	if total > 0 && d.Push != nil {
		d.Push.Avisar(ctx, push.Aviso{
			Titulo: tituloDelAviso(total), Cuerpo: "La semana " + sem.Legible() + ". Tocá para ver quiénes.",
			URL: sem.enlace(), Etiqueta: "reporte-catalogo", Pantalla: PantallaDelCatalogo,
		})
	}
	if d.Correo != nil {
		html, texto := CorreoDelReporte(d.Contacto.URLDelSitio(), sem, filas, total)
		for _, para := range s.mailsDelReporte(ctx, d.Contacto.Casilla) {
			d.Correo.Despachar(ctx, avisos.Despacho{
				Evento: EventoDelReporte, Para: para, AsuntoPropio: true,
				Correo: avisos.Correo{Asunto: asuntoDelReporte(total), HTML: html, Texto: texto},
			})
		}
	}
	return r, nil
}

// telefonoLegible es el WhatsApp como lo escribe la gente, «223 555-0483»,
// aunque lo hayan cargado «+54 9 223 555-0483»: formato.Telefono deja como
// vino lo que trae espacios, y en el CSV un «+» adelante salía con el
// apóstrofo contra fórmulas. Lo que no se entiende queda como vino.
func telefonoLegible(t string) string {
	var digitos strings.Builder
	for _, r := range t {
		if r >= '0' && r <= '9' {
			digitos.WriteRune(r)
		}
	}
	if d := digitos.String(); formato.Telefono(d) != d {
		return formato.Telefono(d)
	}
	return t
}

func personas(n int) string { return formato.Cuantos(n, "persona", "personas") }

func tituloDelAviso(n int) string {
	if n == 1 {
		return "1 persona bajó el catálogo de Moldava"
	}
	return personas(n) + " bajaron el catálogo de Moldava"
}

// resumenDelReporte es el renglón de la campana: «3 personas bajaron el
// catálogo de Moldava del lunes 1 al domingo 7 de diciembre».
func resumenDelReporte(sem Semana, n int) string {
	if n == 0 {
		return "Nadie bajó el catálogo de Moldava " + sem.Legible()
	}
	return tituloDelAviso(n) + " " + sem.Legible()
}

func asuntoDelReporte(n int) string {
	switch n {
	case 0:
		return "Catálogo Moldava: nadie lo bajó la semana pasada"
	case 1:
		return "Catálogo Moldava: 1 persona lo bajó la semana pasada"
	}
	return "Catálogo Moldava: " + personas(n) + " lo bajaron la semana pasada"
}

// CorreoDelReporte arma el correo: el resumen, la tabla con nombre, WhatsApp
// y cuándo (de la más vieja a la más nueva, como se lee una semana), el total
// y el botón al listado de esa semana. `filas` viene de PedidosEntre (las más
// nuevas primero, hasta topeDelCorreo); `total` son todas.
func CorreoDelReporte(sitio string, sem Semana, filas []PedidoDelCatalogo, total int) (html, texto string) {
	o := email.Opciones{
		Titulo:   "Quiénes bajaron el catálogo de Moldava",
		Adelanto: resumenDelReporte(sem, total) + ".",
		Parrafos: []string{email.Escapar(resumenDelReporte(sem, total)) + "."},
		CTA:      &email.Enlace{Texto: "Ver el listado en el panel", URL: sitio + sem.enlace()},
	}
	if total > 0 {
		t := &email.Tabla{Columnas: []string{"Nombre", "WhatsApp", "Cuándo"}, Pie: []string{"Total", "", personas(total)}}
		for i := len(filas) - 1; i >= 0; i-- {
			p := filas[i]
			t.Filas = append(t.Filas, []string{p.Nombre, telefonoLegible(p.Telefono), diaYHora(p.CreatedAt)})
		}
		o.Tabla = t
		if total > len(filas) {
			o.Parrafos = append(o.Parrafos, "Acá van las últimas "+strconv.Itoa(len(filas))+"; las otras están en el panel.")
		}
	}
	return email.Envolver(sitio, o)
}

// mailsDelReporte son los que cargó la maderera en «Tienda y contenido»
// (ClaveMailsDelReporte), o su casilla si no cargó ninguno o no se pudo leer.
func (s *Servicio) mailsDelReporte(ctx context.Context, casilla string) []string {
	var v string
	if err := s.pool.QueryRow(ctx, `SELECT valor FROM site_settings WHERE clave = $1`, ClaveMailsDelReporte).Scan(&v); err == nil {
		if mails, ok := MailsDeLaLista(v); ok && len(mails) > 0 {
			return mails
		}
	}
	return []string{casilla}
}
