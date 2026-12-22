package reportes

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// La pantalla /admin/sistema (mes simulado, M2S2-061): el aviso de un trabajo
// automático que agotó los intentos llevaba a una dirección que no existía.
// Muestra lo que falló de la cola, con su error, y la última corrida de cada
// tarea del worker; un trabajo fallido se puede volver a intentar.

// TrabajoDelSistema es un trabajo de la cola que falló o que sigue
// reintentando con error.
type TrabajoDelSistema struct {
	ID          string     `json:"id"`
	Tipo        string     `json:"tipo"`
	Estado      string     `json:"estado"`
	Intentos    int32      `json:"intentos"`
	MaxIntentos int32      `json:"maxIntentos"`
	UltimoError *string    `json:"ultimoError"`
	CreatedAt   time.Time  `json:"createdAt"`
	TerminadoAt *time.Time `json:"terminadoAt"`
}

// TareaDelSistema es la última corrida de una tarea periódica.
type TareaDelSistema struct {
	Tarea       string     `json:"tarea"`
	Periodo     string     `json:"periodo"`
	Estado      string     `json:"estado"`
	Error       *string    `json:"error"`
	IniciadaAt  time.Time  `json:"iniciadaAt"`
	TerminadaAt *time.Time `json:"terminadaAt"`
}

// ServicioDelSistema es una tarjeta: cómo está un servicio según la vigía
// del worker (internal/vigia, servicios_del_sistema).
type ServicioDelSistema struct {
	Clave        string     `json:"clave"`
	Nombre       string     `json:"nombre"`
	Estado       string     `json:"estado"`
	Titulo       string     `json:"titulo"`
	Detalle      string     `json:"detalle"`
	QueHacer     string     `json:"queHacer"`
	Href         string     `json:"href"`
	Desde        time.Time  `json:"desde"`
	UltimoBienAt *time.Time `json:"ultimoBienAt"`
	ChequeadoAt  time.Time  `json:"chequeadoAt"`
	AvisadoAt    *time.Time `json:"avisadoAt"`
}

// EstadoDelSistema es lo que muestra la pantalla.
type EstadoDelSistema struct {
	Servicios  []ServicioDelSistema `json:"servicios"`
	Trabajos   []TrabajoDelSistema  `json:"trabajos"`
	Tareas     []TareaDelSistema    `json:"tareas"`
	Pendientes int                  `json:"pendientes"`
}

// OrdenDeLosServicios es el de vigia.Orden (reportes no puede importar
// vigia: vigia llega hasta acá por sus dependencias).
var OrdenDeLosServicios = []string{"whatsapp", "correo", "arca", "mercadopago", "respaldos", "disco", "cola", "base", "https", "dominio",
	"whisper", "reloj", "despliegue"}

// Sistema lee los trabajos fallidos (o con error y todavía reintentando) de
// los últimos 30 días, los 50 más nuevos, y la última corrida de cada tarea.
func (s *Servicio) Sistema(ctx context.Context) (EstadoDelSistema, error) {
	out := EstadoDelSistema{Servicios: []ServicioDelSistema{}, Trabajos: []TrabajoDelSistema{}, Tareas: []TareaDelSistema{}}
	rs, err := s.pool.Query(ctx, `
		SELECT clave, nombre, estado, titulo, detalle, que_hacer, href, desde, ultimo_bien_at, chequeado_at, avisado_at
		FROM servicios_del_sistema ORDER BY array_position($1::text[], clave), clave`, OrdenDeLosServicios)
	if err != nil {
		return out, err
	}
	if out.Servicios, err = pgx.CollectRows(rs, pgx.RowToStructByPos[ServicioDelSistema]); err != nil {
		return out, err
	}
	rs, err = s.pool.Query(ctx, `
		SELECT id, tipo, estado::text, intentos, max_intentos, ultimo_error, created_at, terminado_at
		FROM trabajos
		WHERE (estado = 'fallido' OR (estado IN ('pendiente', 'procesando') AND ultimo_error IS NOT NULL))
		  AND created_at >= now() - interval '30 days'
		ORDER BY created_at DESC LIMIT 50`)
	if err != nil {
		return out, err
	}
	if out.Trabajos, err = pgx.CollectRows(rs, pgx.RowToStructByPos[TrabajoDelSistema]); err != nil {
		return out, err
	}
	for i := range out.Trabajos {
		if e := out.Trabajos[i].UltimoError; e != nil {
			x := ErrorLegible(*e)
			out.Trabajos[i].UltimoError = &x
		}
	}
	// Una tarea que corrió bien pero no pudo hacer lo suyo (las reseñas de
	// Google sin la clave) es «aviso», con el motivo: decía «Bien» con
	// resenasError guardado (recorrido, M4-121).
	rs, err = s.pool.Query(ctx, `
		SELECT DISTINCT ON (tarea) tarea, periodo,
		  CASE WHEN estado = 'ok' AND coalesce(resultado->>'aviso', resultado->>'resenasError') IS NOT NULL THEN 'aviso' ELSE estado::text END,
		  coalesce(error, resultado->>'aviso', resultado->>'resenasError'), iniciada_at, terminada_at
		FROM tareas_corridas ORDER BY tarea, iniciada_at DESC`)
	if err != nil {
		return out, err
	}
	if out.Tareas, err = pgx.CollectRows(rs, pgx.RowToStructByPos[TareaDelSistema]); err != nil {
		return out, err
	}
	err = s.pool.QueryRow(ctx, `SELECT count(*)::int FROM trabajos WHERE estado = 'pendiente'`).Scan(&out.Pendientes)
	return out, err
}

// ReintentarTrabajo vuelve a poner en la cola un trabajo fallido, con los
// intentos en cero. Devuelve falso si no existe o no estaba fallido.
func (s *Servicio) ReintentarTrabajo(ctx context.Context, id string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE trabajos SET estado = 'pendiente', intentos = 0, proximo_intento_at = now(),
		tomado_hasta = NULL, terminado_at = NULL WHERE id = $1 AND estado = 'fallido'`, id)
	return tag.RowsAffected() == 1, err
}

var nextContesto = regexp.MustCompile(`^Next contestó (\d+):\s*`)

// ErrorLegible es el error guardado como lo dice hoy revalidar.Manejador:
// los trabajos que fallaron con el worker de antes decían «Next contestó
// 404:» sin nada después de los dos puntos (mes 23).
func ErrorLegible(e string) string {
	m := nextContesto.FindStringSubmatchIndex(e)
	if m == nil {
		return e
	}
	codigo, resto := e[m[2]:m[3]], strings.TrimSpace(e[m[1]:])
	if resto == "" {
		return "El sitio contestó " + codigo + "."
	}
	return "El sitio contestó " + codigo + ": " + resto
}
