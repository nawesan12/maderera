package whatsapp

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"mjbj/internal/asistente"
)

// El registro de las derivaciones (whatsapp_derivaciones, 01240): cada vez
// que el bot pasa una conversación a una persona queda una fila con el
// porqué y qué pasó después. La conversación guarda solo su estado de ahora,
// y resolverla o devolverla al bot lo borraba: «¿qué hizo el bot hoy?» no
// podía contar las derivaciones ni decir por qué, y una derivada que se
// resolvió sin escribirle contaba como del bot (la tarde de la dueña,
// tarea 10).

// Por dónde sigue la charla que el bot pasó a una persona.
const (
	// viaPanel: el bot le dijo que le contestan por acá (o no pudo contestar).
	viaPanel = "panel"
	// viaEnlace: le mandó el enlace al número humano.
	viaEnlace = "enlace"
)

// derivacionDelBot es una derivación por registrar.
type derivacionDelBot struct {
	convID string
	// motivo es lo que queda en bot_motivo y muestra la bandeja.
	motivo string
	// razon es la frase corta con la que se agrupa; vacía, sale del motivo.
	razon string
	via   string
	// token es el del enlace corto, con viaEnlace.
	token string
	// noSalio: la respuesta del bot no llegó y ya no se reintenta. Si el
	// turno ya la había derivado (y nadie la tomó), es la misma derivación:
	// sigue por la bandeja, porque el enlace no le llegó.
	noSalio bool
}

// pasarAPersona es la única que deriva: deja la conversación derivada (el
// bot calla hasta que se la devuelvan) y anota la derivación, en una sola
// sentencia. No cambia lo que el bot contesta: eso ya salió.
func (s *Servicio) pasarAPersona(ctx context.Context, d derivacionDelBot) error {
	razon := d.razon
	if razon == "" {
		razon = razonDelMotivo(d.motivo)
	}
	if razon == "" {
		razon = razonOtra
	}
	via := d.via
	if via != viaEnlace {
		via = viaPanel
	}
	_, err := s.pool.Exec(ctx, `
		with conv as (
			update whatsapp_conversaciones set bot_estado = 'derivada', bot_derivada_at = now(), bot_fallos = 0, bot_pendiente = null,
			       bot_motivo = nullif($2, '')
			 where id = $1 returning id
		), previa as (
			update whatsapp_derivaciones set via = 'panel', token = null
			 where $7 and id = (select x.id from whatsapp_derivaciones x where x.conversacion_id = $1
			                      and x.terminada_at is null and x.tomada_at is null order by x.at desc limit 1)
			returning id
		)
		insert into whatsapp_derivaciones (conversacion_id, at, motivo, razon, via, token)
		select id, $3, nullif($2, ''), $4, $5, nullif($6, '') from conv where not exists (select 1 from previa)`,
		d.convID, d.motivo, s.ahora(), cortarJS(razon, 120), via, d.token, d.noSalio)
	return err
}

// Cómo la tomó una persona.
const (
	tomadaPanel    = "panel"
	tomadaTelefono = "telefono"
	tomadaAtiendo  = "atiendo"
	tomadaAsignada = "asignada"
)

// Cómo terminó.
const (
	terminadaResuelta = "resuelta"
	terminadaBot      = "bot"
)

// ejecutor es el pool o una transacción.
type ejecutor interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

// tomarDerivaciones anota que una persona tomó lo que el bot derivó y nadie
// había tomado: escribió desde el panel o el teléfono, «Atiendo yo», o se la
// asignaron. userID puede ser nil (el teléfono no dice quién).
func tomarDerivaciones(ctx context.Context, q ejecutor, convID string, userID *string, como string, at time.Time) error {
	_, err := q.Exec(ctx, `update whatsapp_derivaciones set tomada_at = $3, tomada_por_user_id = $2, tomada_como = $4
		 where conversacion_id = $1 and terminada_at is null and tomada_at is null and at <= $3`, convID, userID, at, como)
	return err
}

// terminarDerivaciones cierra las derivaciones abiertas: la resolvieron o se
// la devolvieron al bot.
func terminarDerivaciones(ctx context.Context, q ejecutor, convID, como string, at time.Time) error {
	_, err := q.Exec(ctx, `update whatsapp_derivaciones set terminada_at = $2, terminada_como = $3
		 where conversacion_id = $1 and terminada_at is null`, convID, at, como)
	return err
}

// Las razones que no salen del motivo.
const (
	razonPersona   = "pidió hablar con una persona"
	razonNoEntendi = "el bot no encontró lo que buscaba"
	razonArchivo   = "mandó un archivo"
	razonOtra      = "una consulta que el bot no resuelve"
)

// razonDelMotivo es la frase corta del porqué, para agrupar en el resumen y
// para la ficha («El bot la pasó a una persona a las 15:20: pidió un
// descuento»). Vacía si no hay motivo. El orden importa: un reclamo por un
// pedido es un reclamo.
func razonDelMotivo(motivo string) string {
	m := strings.ToLower(trimJS(motivo))
	tiene := func(xs ...string) bool {
		for _, x := range xs {
			if strings.Contains(m, x) {
				return true
			}
		}
		return false
	}
	switch {
	case m == "":
		return ""
	case tiene("reclamo"):
		return "hizo un reclamo"
	case tiene("tope de whatsapp"):
		return "se llegó al tope de WhatsApp del mes"
	case tiene("demasiadas veces"):
		return "el bot contestó demasiadas veces seguidas"
	case tiene("no pudo contestar"):
		return "el bot no pudo contestar"
	case tiene("cupón", "cupon", "descuento", "mejor precio"):
		return "pidió un descuento"
	case tiene("cancelar"):
		return "quiere cancelar un pedido"
	case tiene("cambio en su pedido"):
		return "pidió un cambio en su pedido"
	case tiene("repetir un pedido"):
		return "quiere repetir un pedido"
	case tiene("factura salió mal"):
		return "dice que la factura salió mal"
	case strings.HasPrefix(m, "factura"):
		return "pidió factura con sus datos"
	case tiene("mandó un archivo"):
		return razonArchivo
	case tiene("su cuenta"):
		return "preguntó por su cuenta"
	case tiene("su pedido", "pedido de otra persona"):
		return "preguntó por su pedido"
	case tiene("cbu"):
		return "pidió los datos para transferir"
	case tiene("carrito"):
		return "quería comprar y el bot no pudo armar el pedido"
	case tiene("tope del bot", "tope del carrito"):
		return "pidió más de lo que arma el bot"
	case tiene("llegan a"):
		return "preguntó si llegamos con el envío"
	case tiene("presupuesto de", "sin precio", "no se cotizó", "no quedó clara", "se vende", "también pidió"):
		return "pidió un presupuesto que el bot no cotizó"
	}
	return razonOtra
}

// DerivacionDeLaConversacion es una derivación, para la ficha de la bandeja.
type DerivacionDeLaConversacion struct {
	At     time.Time `json:"at"`
	Razon  string    `json:"razon"`
	Via    string    `json:"via"`
	Motivo *string   `json:"motivo"`
	// EnlaceAbiertoAt: tocó el enlace al número humano.
	EnlaceAbiertoAt *time.Time `json:"enlaceAbiertoAt"`
	TomadaAt        *time.Time `json:"tomadaAt"`
	// TomadaPor es el nombre de quien la tomó (nil desde el teléfono).
	TomadaPor     *string    `json:"tomadaPor"`
	TomadaComo    *string    `json:"tomadaComo"`
	TerminadaAt   *time.Time `json:"terminadaAt"`
	TerminadaComo *string    `json:"terminadaComo"`
}

// derivacionesDe son las últimas cinco derivaciones de la conversación, la
// más nueva primero.
func (s *Servicio) derivacionesDe(ctx context.Context, convID string) ([]DerivacionDeLaConversacion, error) {
	filas, err := s.pool.Query(ctx, `
		select d.at, d.razon, d.via, d.motivo, d.enlace_abierto_at, d.tomada_at, nullif(btrim(u.name), ''), d.tomada_como,
		       d.terminada_at, d.terminada_como
		  from whatsapp_derivaciones d left join "user" u on u.id = d.tomada_por_user_id
		 where d.conversacion_id = $1
		 order by d.at desc, d.created_at desc
		 limit 5`, convID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	out := []DerivacionDeLaConversacion{}
	for filas.Next() {
		var d DerivacionDeLaConversacion
		if err := filas.Scan(&d.At, &d.Razon, &d.Via, &d.Motivo, &d.EnlaceAbiertoAt, &d.TomadaAt, &d.TomadaPor, &d.TomadaComo,
			&d.TerminadaAt, &d.TerminadaComo); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, filas.Err()
}

// razonDelTurno es el porqué de una derivación del turno: el motivo, y si no
// hay, lo que pasó (pidió una persona, mandó un archivo, el bot no encontró
// lo que buscaba).
func razonDelTurno(motivo string, rs []RespuestaBot, archivos bool) string {
	if r := razonDelMotivo(motivo); r != "" {
		return r
	}
	for _, r := range rs {
		if r.Derivar && r.Entendio == asistente.Persona {
			return razonPersona
		}
	}
	if archivos {
		return razonArchivo
	}
	for _, r := range rs {
		if r.NoEntendio {
			return razonNoEntendi
		}
	}
	return razonOtra
}
