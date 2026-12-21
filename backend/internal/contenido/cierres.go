package contenido

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
	"mjbj/internal/sucursales"
)

// Los cierres del local (00752, casos de la dueña 5): «cerramos por
// vacaciones del 24 al 2». Se cargan en un solo lugar; el sitio los anuncia
// arriba una semana antes y mientras duran, Sucursales los muestra y el bot
// de WhatsApp los dice (internal/whatsapp, sucursalesDelBot). Pasado el
// último día dejan de verse solos: la portada se vuelve a armar cada hora
// (la tarea «vencer-portada»), y lo que decide es la fecha de hoy acá.

// DiasDeAnticipo es cuánto antes el sitio avisa que se va a cerrar.
const DiasDeAnticipo = 7

// Cierre es un período en que un local (o los dos) no abre.
type Cierre struct {
	ID string `json:"id"`
	// Desde y Hasta son días de acá, «2026-12-24», los dos cerrados.
	Desde string `json:"desde"`
	Hasta string `json:"hasta"`
	// Vuelta es el día siguiente a Hasta: «volvemos el…».
	Vuelta string `json:"vuelta"`
	// Sucursal es el slug, o nil si cierran las dos.
	Sucursal       *string `json:"sucursal"`
	SucursalNombre *string `json:"sucursalNombre"`
	Motivo         string  `json:"motivo"`
	// Fase: «antes» (se avisa), «durante» (cerrado hoy) o «pasado».
	Fase string `json:"fase"`
	// CierraA es el horario reducido, «13:00»: esos días se abre pero se
	// cierra a esa hora (casos, quinta tanda, 83). Nil es cerrado entero.
	CierraA *string `json:"cierraA"`
}

// FormCierre es lo que se carga desde el panel.
type FormCierre struct {
	Desde, Hasta string
	Sucursal     *string
	Motivo       string
	// CierraA, «13» o «13:30»; vacío es cerrado el día entero.
	CierraA string
}

var reHora = regexp.MustCompile(`^(\d{1,2})(?::(\d{2}))?$`)

// leerHora: «13» o «13:30» → «13:00», «13:30». Solo de 8 a 22.
func leerHora(t string) (string, bool) {
	g := reHora.FindStringSubmatch(strings.TrimSpace(strings.Replace(t, ".", ":", 1)))
	if g == nil {
		return "", false
	}
	h, _ := strconv.Atoi(g[1])
	m := 0
	if g[2] != "" {
		m, _ = strconv.Atoi(g[2])
	}
	if h < 8 || h > 22 || m > 59 {
		return "", false
	}
	return fmt.Sprintf("%02d:%02d", h, m), true
}

const diaISO = "2006-01-02"

// hoyAca es la fecha de hoy en Buenos Aires, a medianoche.
func hoyAca(ahora time.Time) time.Time {
	t := ahora.In(argentina)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, argentina)
}

func faseDe(desde, hasta, hoy time.Time) string {
	switch {
	case hoy.After(hasta):
		return "pasado"
	case !hoy.Before(desde):
		return "durante"
	}
	return "antes"
}

func nombreDeSucursal(slug *string) *string {
	if slug == nil {
		return nil
	}
	for _, s := range sucursales.Publicadas {
		if s.Slug == *slug {
			n := s.Nombre
			return &n
		}
	}
	return nil
}

// cierres lee los que terminan desde `desdeHasta` en adelante.
func (s *Servicio) cierres(ctx context.Context, ahora time.Time, terminanDesde time.Time) ([]Cierre, error) {
	filas, err := s.pool.Query(ctx, `SELECT id, desde, hasta, sucursal, motivo, to_char(cierra_a, 'HH24:MI') FROM cierres_del_local
		WHERE hasta >= $1::date ORDER BY desde, created_at`, terminanDesde.Format(diaISO))
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	hoy := hoyAca(ahora)
	out := []Cierre{}
	for filas.Next() {
		var c Cierre
		var desde, hasta time.Time
		if err := filas.Scan(&c.ID, &desde, &hasta, &c.Sucursal, &c.Motivo, &c.CierraA); err != nil {
			return nil, err
		}
		d := time.Date(desde.Year(), desde.Month(), desde.Day(), 0, 0, 0, 0, argentina)
		h := time.Date(hasta.Year(), hasta.Month(), hasta.Day(), 0, 0, 0, 0, argentina)
		c.Desde, c.Hasta, c.Vuelta = d.Format(diaISO), h.Format(diaISO), h.AddDate(0, 0, 1).Format(diaISO)
		c.Fase = faseDe(d, h, hoy)
		c.SucursalNombre = nombreDeSucursal(c.Sucursal)
		out = append(out, c)
	}
	return out, filas.Err()
}

// CierresParaAvisar son los que el sitio anuncia hoy: los que están
// corriendo y los que empiezan dentro de DiasDeAnticipo días.
func (s *Servicio) CierresParaAvisar(ctx context.Context, ahora time.Time) ([]Cierre, error) {
	hoy := hoyAca(ahora)
	todos, err := s.cierres(ctx, ahora, hoy)
	if err != nil {
		return nil, err
	}
	limite := hoy.AddDate(0, 0, DiasDeAnticipo)
	out := []Cierre{}
	for _, c := range todos {
		d, _ := time.ParseInLocation(diaISO, c.Desde, argentina)
		if c.Fase == "durante" || (c.Fase == "antes" && !d.After(limite)) {
			out = append(out, c)
		}
	}
	return out, nil
}

// CierresDelPanel son los que no terminaron y los del último mes.
func (s *Servicio) CierresDelPanel(ctx context.Context, ahora time.Time) ([]Cierre, error) {
	return s.cierres(ctx, ahora, hoyAca(ahora).AddDate(0, -1, 0))
}

// CrearCierre valida y guarda el período, y lo anota en la bitácora.
func (s *Servicio) CrearCierre(ctx context.Context, ses *auth.Sesion, f FormCierre, ahora time.Time) (string, error) {
	desde, err1 := time.ParseInLocation(diaISO, strings.TrimSpace(f.Desde), argentina)
	hasta, err2 := time.ParseInLocation(diaISO, strings.TrimSpace(f.Hasta), argentina)
	switch {
	case err1 != nil:
		return "", plataforma.Invalido(map[string]string{"desde": "Elegí desde qué día cierran."})
	case err2 != nil:
		return "", plataforma.Invalido(map[string]string{"hasta": "Elegí hasta qué día."})
	case hasta.Before(desde):
		return "", plataforma.Invalido(map[string]string{"hasta": "Termina antes de empezar: revisá las fechas."})
	case hasta.Before(hoyAca(ahora)):
		return "", plataforma.Invalido(map[string]string{"hasta": "Ese período ya pasó."})
	case hasta.Sub(desde) > 92*24*time.Hour:
		return "", plataforma.Invalido(map[string]string{"hasta": "Son más de tres meses: revisá las fechas."})
	}
	if f.Sucursal != nil && (*f.Sucursal == "" || *f.Sucursal == "todas") {
		f.Sucursal = nil
	}
	if f.Sucursal != nil && nombreDeSucursal(f.Sucursal) == nil {
		return "", plataforma.Invalido(map[string]string{"sucursal": "Esa sucursal no existe."})
	}
	f.Motivo = strings.TrimSpace(f.Motivo)
	if utf8.RuneCountInString(f.Motivo) > 80 {
		return "", plataforma.Invalido(map[string]string{"motivo": "El motivo va en pocas palabras."})
	}
	var cierraA *string
	if strings.TrimSpace(f.CierraA) != "" {
		h, ok := leerHora(f.CierraA)
		if !ok {
			return "", plataforma.Invalido(map[string]string{"cierraA": "La hora va así: 13 o 13:30, entre las 8 y las 22."})
		}
		cierraA = &h
	}
	var id string
	if err := s.pool.QueryRow(ctx, `INSERT INTO cierres_del_local (desde, hasta, sucursal, motivo, creado_por, cierra_a)
		VALUES ($1::date, $2::date, $3, $4, $5, $6::time) RETURNING id`,
		desde.Format(diaISO), hasta.Format(diaISO), f.Sucursal, f.Motivo, quien(ses), cierraA).Scan(&id); err != nil {
		return "", err
	}
	que := "Cierre "
	if cierraA != nil {
		que = "Horario hasta las " + *cierraA + " "
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaCrear, "cierre_local", id,
		que+describirCierre(desde, hasta, f.Sucursal, f.Motivo), map[string]any{"desde": f.Desde, "hasta": f.Hasta, "sucursal": f.Sucursal, "motivo": f.Motivo, "cierraA": cierraA})
	return id, nil
}

// BorrarCierre lo saca (se cargó mal, o al final se abre).
func (s *Servicio) BorrarCierre(ctx context.Context, ses *auth.Sesion, id string) error {
	var desde, hasta time.Time
	var suc *string
	var motivo string
	err := s.pool.QueryRow(ctx, `DELETE FROM cierres_del_local WHERE id = $1 RETURNING desde, hasta, sucursal, motivo`, id).
		Scan(&desde, &hasta, &suc, &motivo)
	if errors.Is(err, pgx.ErrNoRows) {
		return plataforma.NuevoProblema(404, "Ese cierre ya no está.")
	}
	if err != nil {
		return err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEliminar, "cierre_local", id,
		"Cierre borrado: "+describirCierre(desde, hasta, suc, motivo), nil)
	return nil
}

func quien(ses *auth.Sesion) *string {
	if ses == nil || ses.UserID == "" {
		return nil
	}
	id := ses.UserID
	return &id
}

// describirCierre: «del 24/12 al 02/01, Aserradero, por vacaciones».
func describirCierre(desde, hasta time.Time, suc *string, motivo string) string {
	t := "del " + desde.Format("02/01") + " al " + hasta.Format("02/01")
	if desde.Equal(hasta) {
		t = "el " + desde.Format("02/01")
	}
	if n := nombreDeSucursal(suc); n != nil {
		t += ", " + *n
	}
	if motivo != "" {
		t += ", " + motivo
	}
	return t
}
