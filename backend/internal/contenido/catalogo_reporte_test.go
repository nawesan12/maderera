package contenido

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"mjbj/internal/avisos"
	"mjbj/internal/push"
)

// enArgentina arma una hora de acá (el servidor corre en UTC).
func enArgentina(anio int, mes time.Month, dia, hora, min, seg int) time.Time {
	return time.Date(anio, mes, dia, hora, min, seg, 0, argentina)
}

// La semana del reporte es la anterior entera, de lunes a domingo en hora de
// Buenos Aires: el domingo a las 23:30 de acá ya es lunes en UTC y todavía
// no terminó la semana; el martes (el worker estuvo caído) reporta la misma
// que el lunes; y una semana puede cruzar el año.
func TestSemanaAnterior(t *testing.T) {
	casos := []struct {
		nombre         string
		ahora          time.Time
		lunes, domingo string
		legible        string
		desdeUTC       string
	}{
		{"lunes a las 8", enArgentina(2026, 12, 7, 8, 0, 0), "2026-11-30", "2026-12-06", "del lunes 30 de noviembre al domingo 6 de diciembre", "2026-11-30T03:00:00Z"},
		{"lunes 02:30 UTC es domingo acá", time.Date(2026, 12, 7, 2, 30, 0, 0, time.UTC), "2026-11-23", "2026-11-29", "del lunes 23 al domingo 29 de noviembre", "2026-11-23T03:00:00Z"},
		{"martes, con el worker atrasado", enArgentina(2026, 12, 8, 15, 0, 0), "2026-11-30", "2026-12-06", "del lunes 30 de noviembre al domingo 6 de diciembre", "2026-11-30T03:00:00Z"},
		{"domingo a última hora", enArgentina(2026, 12, 6, 23, 59, 59), "2026-11-23", "2026-11-29", "del lunes 23 al domingo 29 de noviembre", "2026-11-23T03:00:00Z"},
		{"cruza el año", enArgentina(2027, 1, 4, 8, 0, 0), "2026-12-28", "2027-01-03", "del lunes 28 de diciembre al domingo 3 de enero", "2026-12-28T03:00:00Z"},
	}
	for _, c := range casos {
		s := SemanaAnterior(c.ahora)
		if s.Lunes() != c.lunes || s.Domingo() != c.domingo || s.Legible() != c.legible {
			t.Errorf("%s: %s a %s, %q", c.nombre, s.Lunes(), s.Domingo(), s.Legible())
		}
		if got := s.Desde.UTC().Format(time.RFC3339); got != c.desdeUTC {
			t.Errorf("%s: arranca %s, quería %s", c.nombre, got, c.desdeUTC)
		}
		if s.Hasta.Sub(s.Desde) != 7*24*time.Hour {
			t.Errorf("%s: la semana dura %s", c.nombre, s.Hasta.Sub(s.Desde))
		}
	}
}

type pushFalso struct{ avisos []push.Aviso }

func (p *pushFalso) Avisar(_ context.Context, a push.Aviso) { p.avisos = append(p.avisos, a) }

func cargarPedido(t *testing.T, e *entorno, nombre, telefono string, cuando time.Time) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO pedidos_del_catalogo (nombre, telefono, created_at) VALUES ($1, $2, $3)`,
		nombre, telefono, cuando); err != nil {
		t.Fatal(err)
	}
}

func contar(t *testing.T, e *entorno, consulta string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), consulta, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// El reporte de los lunes (la clienta, 8/12/2026): entra justo la semana de
// lunes 0:00 a domingo 23:59:59 de acá, va a la casilla de la maderera con
// la tabla y el total, deja el renglón en la campana y el aviso al
// teléfono. Si la tarea corre otra vez la misma semana, no manda nada más.
func TestReporteDelCatalogo(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	s := Nuevo(e.pool, nil, silencio)
	// Sin mails cargados, todo va a la casilla. La 00590 siembra el Gmail de
	// la maderera; acá se prueba el caso de la lista vacía.
	sinMailsDelReporte(t, e)
	cargarPedido(t, e, "Antes Del Lunes", "2235550001", enArgentina(2026, 11, 29, 23, 59, 59))
	cargarPedido(t, e, "Lunes Temprano", "2235550002", enArgentina(2026, 11, 30, 0, 0, 0))
	cargarPedido(t, e, "Domingo De Noche", "+54 9 223 555-0003", enArgentina(2026, 12, 6, 23, 59, 59))
	cargarPedido(t, e, "Ya Es Lunes", "2235550004", enArgentina(2026, 12, 7, 0, 0, 0))

	pushes := &pushFalso{}
	destino := DestinoDelReporte{
		Correo:   avisos.Nuevo(e.pool, e.correo, "MJBJ <info@prueba.test>", silencio),
		Push:     pushes,
		Contacto: ConfigContacto{Casilla: "info@prueba.test", Sitio: "https://mjbj.com.ar"},
	}
	lunes := enArgentina(2026, 12, 7, 8, 0, 0)
	r, err := s.ReportarSemana(ctx, lunes, destino)
	if err != nil || r.Semana != "2026-11-30" || r.Personas != 2 || r.YaReportada {
		t.Fatalf("reporte: %+v %v", r, err)
	}
	if len(e.correo.Enviados) != 1 {
		t.Fatalf("correos: %d", len(e.correo.Enviados))
	}
	m := e.correo.Enviados[0]
	if m.Para != "info@prueba.test" || m.Asunto != "Catálogo Moldava: 2 personas lo bajaron la semana pasada" {
		t.Errorf("correo: %s / %s", m.Para, m.Asunto)
	}
	for _, quiere := range []string{"Lunes Temprano", "Domingo De Noche", "223 555-0002", "223 555-0003", "lun 30/11 00:00", "dom 6/12 23:59", "2 personas",
		"del lunes 30 de noviembre al domingo 6 de diciembre", "https://mjbj.com.ar/admin/catalogo-moldava?desde=2026-11-30&hasta=2026-12-06"} {
		if !strings.Contains(m.HTML, quiere) {
			t.Errorf("el correo no dice %q", quiere)
		}
	}
	for _, no := range []string{"Antes Del Lunes", "Ya Es Lunes"} {
		if strings.Contains(m.HTML, no) || strings.Contains(m.Texto, no) {
			t.Errorf("el correo trae a %q, que es de otra semana", no)
		}
	}
	// La más vieja primero, como se lee una semana; y el texto plano tiene
	// la misma tabla.
	if strings.Index(m.HTML, "Lunes Temprano") > strings.Index(m.HTML, "Domingo De Noche") {
		t.Error("la tabla no va en orden")
	}
	if !strings.Contains(m.Texto, "- Lunes Temprano · 223 555-0002 · lun 30/11 00:00") || !strings.Contains(m.Texto, "Total: 2 personas") {
		t.Errorf("texto:\n%s", m.Texto)
	}
	if n := contar(t, e, `SELECT count(*)::int FROM audit_log WHERE entidad = 'catalogo_moldava' AND entidad_id = '2026-11-30'
		AND usuario_nombre = 'Sistema' AND usuario_id IS NULL
		AND descripcion = '2 personas bajaron el catálogo de Moldava del lunes 30 de noviembre al domingo 6 de diciembre'`); n != 1 {
		t.Errorf("la campana: %d renglones", n)
	}
	if len(pushes.avisos) != 1 || pushes.avisos[0].Pantalla != PantallaDelCatalogo ||
		pushes.avisos[0].URL != "/admin/catalogo-moldava?desde=2026-11-30&hasta=2026-12-06" {
		t.Errorf("push: %+v", pushes.avisos)
	}
	if n := contar(t, e, `SELECT count(*)::int FROM notifications_log WHERE evento = 'reporte_catalogo' AND estado = 'enviada'`); n != 1 {
		t.Errorf("notifications_log: %d", n)
	}

	// Otra corrida la misma semana (el martes, o un reintento): nada nuevo.
	r, err = s.ReportarSemana(ctx, lunes.Add(26*time.Hour), destino)
	if err != nil || !r.YaReportada {
		t.Fatalf("segunda corrida: %+v %v", r, err)
	}
	if len(e.correo.Enviados) != 1 || len(pushes.avisos) != 1 {
		t.Errorf("la segunda corrida mandó algo: %d correos, %d avisos", len(e.correo.Enviados), len(pushes.avisos))
	}
	if n := contar(t, e, `SELECT count(*)::int FROM audit_log WHERE entidad = 'catalogo_moldava'`); n != 1 {
		t.Errorf("la campana repitió: %d renglones", n)
	}

	// Una semana sin nadie: el correo sale igual, corto, sin tabla y sin
	// aviso al teléfono.
	r, err = s.ReportarSemana(ctx, enArgentina(2026, 11, 23, 9, 0, 0), destino)
	if err != nil || r.Personas != 0 || r.YaReportada {
		t.Fatalf("semana vacía: %+v %v", r, err)
	}
	vacio := e.correo.Enviados[len(e.correo.Enviados)-1]
	if len(e.correo.Enviados) != 2 || vacio.Asunto != "Catálogo Moldava: nadie lo bajó la semana pasada" ||
		!strings.Contains(vacio.Texto, "Nadie bajó el catálogo de Moldava del lunes 16 al domingo 22 de noviembre.") || strings.Contains(vacio.Texto, "Total") {
		t.Errorf("semana vacía: %s\n%s", vacio.Asunto, vacio.Texto)
	}
	if len(pushes.avisos) != 1 {
		t.Errorf("avisó al teléfono sin nadie: %+v", pushes.avisos)
	}
}

// El listado del panel: filtra por días de acá (los dos incluidos), lo ven
// el admin y el vendedor y no el depósito, y el CSV le saca a un nombre lo
// que Excel tomaría por fórmula.
func TestListadoDelCatalogo(t *testing.T) {
	e := armar(t)
	cargarPedido(t, e, "Lunes Temprano", "2235550002", enArgentina(2026, 11, 30, 0, 0, 0))
	cargarPedido(t, e, "=HYPERLINK(\"x\")", "2235550003", enArgentina(2026, 12, 6, 23, 59, 59))
	cargarPedido(t, e, "Ya Es Lunes", "2235550004", enArgentina(2026, 12, 7, 0, 0, 0))
	u := e.srv.URL + "/api/v1/admin/catalogo-moldava"

	if c, _ := pedir(t, e.cliente(t, "deposito@prueba.test", "deposito"), "GET", u, nil); c != 403 {
		t.Errorf("el depósito: %d", c)
	}
	if c, _ := pedir(t, e.cliente(t, "cliente@prueba.test", "cliente"), "GET", u+"/csv", nil); c != 403 {
		t.Errorf("un cliente: %d", c)
	}
	adm := e.cliente(t, "admin@prueba.test", "admin")
	c, b := pedir(t, adm, "GET", u+"?desde=2026-11-30&hasta=2026-12-06", nil)
	var v struct {
		Filas        []PedidoDelCatalogo
		Total        int
		Desde, Hasta string
	}
	if c != 200 || json.Unmarshal(b, &v) != nil || v.Total != 2 || len(v.Filas) != 2 || v.Filas[0].Nombre != "=HYPERLINK(\"x\")" ||
		v.Desde != "2026-11-30" || v.Hasta != "2026-12-06" {
		t.Fatalf("listado: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "GET", u+"?desde=2026-12-07&hasta=2026-11-30", nil); c != 422 {
		t.Errorf("al revés: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "GET", u+"?desde=2026-02-30", nil); c != 422 {
		t.Errorf("fecha imposible: %d %s", c, b)
	}
	c, b = pedir(t, adm, "GET", u+"/csv?desde=2026-11-30&hasta=2026-12-06", nil)
	csv := string(b)
	bom := string(rune(0xFEFF))
	if c != 200 || !strings.HasPrefix(csv, bom+"\"Fecha\";\"Hora\";\"Nombre\";\"WhatsApp\";\"Atendido\"") ||
		!strings.Contains(csv, `30/11/2026;"00:00";"Lunes Temprano";"223 555-0002";"No"`) ||
		!strings.Contains(csv, `"'=HYPERLINK(""x"")"`) || strings.Contains(csv, "Ya Es Lunes") {
		t.Errorf("csv: %d\n%s", c, csv)
	}
	if n := contar(t, e, `SELECT count(*)::int FROM audit_log WHERE entidad = 'catalogo_moldava' AND accion = 'exportar'`); n != 1 {
		t.Errorf("la exportación no quedó en la bitácora: %d", n)
	}
	if c, b := pedir(t, adm, "GET", u+"/csv?formato=xlsx", nil); c != 200 || !strings.HasPrefix(string(b), "PK") {
		t.Errorf("xlsx: %d", c)
	}
}
