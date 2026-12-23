// Package avisos son los avisos automáticos por correo y su panel: lo que
// hacía despacharEmail de lib/notificaciones/avisos.ts (mandar, respetar el
// aviso apagado y el asunto editado, y dejarlo en notifications_log), el
// reintento de la cola (`email.reintento`), la pantalla /admin/avisos y los
// avisos al teléfono del panel (suscribir, borrar, probar).
//
// Las tres reglas del TS no cambian: un aviso nunca frena la operación, todo
// queda en notifications_log, y `simulada` no es `enviada`.
//
// Todos los avisos por correo salen de acá (internal/notificaciones y
// profesionales los arman); el despacharEmail del TS ya no existe.
package avisos

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"mjbj/internal/cola"
	"mjbj/internal/email"
	"mjbj/internal/sqlc"
)

// TipoReintento es el trabajo de la cola de un correo que rebotó
// temporalmente.
const TipoReintento = "email.reintento"

// Servicio manda y registra.
type Servicio struct {
	pool      *pgxpool.Pool
	q         *sqlc.Queries
	envio     email.Proveedor
	remitente string
	log       *slog.Logger
	ahora     func() time.Time
}

// Nuevo arma el servicio. El remitente es EMAIL_REMITENTE (lo que se
// muestra en el panel).
func Nuevo(pool *pgxpool.Pool, envio email.Proveedor, remitente string, log *slog.Logger) *Servicio {
	return &Servicio{pool: pool, q: sqlc.New(pool), envio: envio, remitente: remitente, log: log, ahora: time.Now}
}

// Envio es el proveedor de correo.
func (s *Servicio) Envio() email.Proveedor { return s.envio }

// Correo es un aviso armado.
type Correo struct{ Asunto, HTML, Texto string }

// Despacho es un aviso a mandar.
type Despacho struct {
	Evento      string
	Para        string
	Correo      Correo
	EntidadTipo string
	EntidadID   string
	// Adjuntos: el PDF del recibo o del comprobante. Si el correo rebota
	// temporalmente, viajan con el reintento.
	Adjuntos []email.Adjunto
	// AsuntoPropio deja el asunto del correo aunque /admin/avisos tenga uno
	// editado para el evento: lo usan las variantes que el asunto configurado
	// no describe. El de «cheque_rechazado» dice que lo rechazó el banco, y al
	// cliente de un cheque no aceptado le llegaba «Un cheque tuyo fue
	// rechazado» (M2S4-017); el envío llevaba el asunto «listo para retirar»
	// (M2S1-074).
	AsuntoPropio bool
	// Referencia es el número de lo que se avisa (el pedido, el recibo, el
	// comprobante): va al final del asunto de /admin/avisos. Sin ella, todos
	// los pedidos de un cliente llegaban como «Recibimos tu pedido» —Gmail
	// los junta en una sola conversación— y las facturas, «Tu comprobante».
	Referencia string
}

// AsuntoConReferencia es «Recibimos tu pedido · PED-1207»: el asunto de
// /admin/avisos con el número de lo que se avisa, si no lo trae ya.
func AsuntoConReferencia(asunto, referencia string) string {
	if referencia == "" || strings.Contains(asunto, referencia) {
		return asunto
	}
	return asunto + " · " + referencia
}

// Reintento es la carga de `email.reintento` (ReintentoDeEmail del TS).
type Reintento struct {
	Evento      string          `json:"evento"`
	Para        string          `json:"para"`
	Asunto      string          `json:"asunto"`
	HTML        string          `json:"html"`
	Texto       string          `json:"texto"`
	Adjuntos    []AdjuntoBase64 `json:"adjuntos,omitempty"`
	EntidadTipo *string         `json:"entidadTipo"`
	EntidadID   *string         `json:"entidadId"`
}

// AdjuntoBase64 es un adjunto del reintento.
type AdjuntoBase64 struct {
	Nombre string `json:"nombre"`
	Tipo   string `json:"tipo"`
	Base64 string `json:"base64"`
}

func nulo(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// conLinkDeAcceso son los eventos cuyo correo lleva un link de entrar.
// LlevaLinkDeAcceso dice si el correo del evento lleva un link para entrar
// (no se guarda ni se reenvía).
func LlevaLinkDeAcceso(evento string) bool { return conLinkDeAcceso[evento] }

var conLinkDeAcceso = map[string]bool{"enlace_ingreso": true, "verificar_correo": true, "profesional_aprobado": true, "invitacion_portal": true, "clave_personal": true,
	// La invitación a una persona de la cuenta de un cliente (portal/personas.go).
	"invitacion_cuenta": true}

// Despachar manda un correo y lo registra. No falla nunca: un aviso que no
// sale queda anotado y la operación que lo originó sigue.
//
// Sin fila de configuración el aviso se manda (los eventos nacen
// encendidos); apagado, queda «omitida»; con asunto editado, sale con ese.
// Un rechazo temporal (el tope de Hostinger) va a la cola a los 2 minutos.
func (s *Servicio) Despachar(ctx context.Context, d Despacho) { s.despachar(ctx, d) }

// despachar es Despachar con el resultado: lo que quedó anotado.
func (s *Servicio) despachar(ctx context.Context, d Despacho) sqlc.EstadoNotificacion {
	if d.Para == "" {
		return sqlc.EstadoNotificacionOmitida
	}
	var asuntoConfig string
	var activo bool
	err := s.pool.QueryRow(ctx, `select asunto, activo from email_avisos where evento = $1 limit 1`, d.Evento).Scan(&asuntoConfig, &activo)
	hayConfig := err == nil
	if err != nil && err != pgx.ErrNoRows {
		s.log.Error("avisos: leyendo la configuración", "evento", d.Evento, "error", err)
		return sqlc.EstadoNotificacionFallida
	}
	asunto := d.Correo.Asunto
	if hayConfig && !activo {
		s.registrar(ctx, d.Evento, d.Para, asunto, d.EntidadTipo, d.EntidadID, sqlc.EstadoNotificacionOmitida, "", "El aviso está apagado en /admin/avisos.")
		return sqlc.EstadoNotificacionOmitida
	}
	if hayConfig && asuntoConfig != "" && !d.AsuntoPropio {
		asunto = AsuntoConReferencia(asuntoConfig, d.Referencia)
	}
	r := s.envio.Enviar(ctx, email.Mensaje{Para: d.Para, Asunto: asunto, HTML: d.Correo.HTML, Texto: d.Correo.Texto, Adjuntos: d.Adjuntos})
	// Los correos con un link de acceso no se guardan para reintentar: la
	// cola los guardaría en claro en la base, que guarda solo el hash del
	// token. Quien no lo recibió lo pide de nuevo.
	if !r.Enviado && r.Temporal && conLinkDeAcceso[d.Evento] {
		s.registrar(ctx, d.Evento, d.Para, asunto, d.EntidadTipo, d.EntidadID, sqlc.EstadoNotificacionFallida, "", "Rechazo temporal; lleva un link de acceso y no se reintenta: "+r.Error)
		return sqlc.EstadoNotificacionFallida
	}
	carga := Reintento{Evento: d.Evento, Para: d.Para, Asunto: asunto, HTML: d.Correo.HTML, Texto: d.Correo.Texto,
		EntidadTipo: nulo(d.EntidadTipo), EntidadID: nulo(d.EntidadID)}
	for _, a := range d.Adjuntos {
		carga.Adjuntos = append(carga.Adjuntos, AdjuntoBase64{Nombre: a.Nombre, Tipo: a.Tipo, Base64: base64.StdEncoding.EncodeToString(a.Contenido)})
	}
	if !r.Enviado && r.Temporal {
		s.registrar(ctx, d.Evento, d.Para, asunto, d.EntidadTipo, d.EntidadID, sqlc.EstadoNotificacionFallida, "", "Rechazo temporal, se reintenta: "+r.Error)
		if _, err := cola.Encolar(ctx, s.q, TipoReintento, carga, s.ahora().Add(2*time.Minute)); err != nil {
			s.log.Error("avisos: no se pudo encolar el reintento", "evento", d.Evento, "error", err)
		}
		return sqlc.EstadoNotificacionFallida
	}
	estado := estadoDe(r)
	s.registrarConCuerpo(ctx, carga, estado, r.ID, r.Error)
	return estado
}

func estadoDe(r email.Resultado) sqlc.EstadoNotificacion {
	switch {
	case r.Simulado:
		return sqlc.EstadoNotificacionSimulada
	case r.Enviado:
		return sqlc.EstadoNotificacionEnviada
	}
	return sqlc.EstadoNotificacionFallida
}

func (s *Servicio) registrar(ctx context.Context, evento, para, asunto, entidadTipo, entidadID string, estado sqlc.EstadoNotificacion, idProveedor, falla string) {
	s.registrarConCuerpo(ctx, Reintento{Evento: evento, Para: para, Asunto: asunto, EntidadTipo: nulo(entidadTipo), EntidadID: nulo(entidadID)},
		estado, idProveedor, falla)
}

// registrarConCuerpo anota el envío y, si se puede reenviar, el correo
// entero (casos de la cuarta tanda, 72: «no me llegó el mail»). Los que
// llevan un link de acceso nunca: el token iría en claro a la base. Un
// rechazo definitivo de la dirección queda marcado como rebote.
func (s *Servicio) registrarConCuerpo(ctx context.Context, c Reintento, estado sqlc.EstadoNotificacion, idProveedor, falla string) {
	var cuerpo []byte
	if c.HTML != "" && !conLinkDeAcceso[c.Evento] {
		cuerpo, _ = json.Marshal(c)
	}
	tipo, id := "", ""
	if c.EntidadTipo != nil {
		tipo = *c.EntidadTipo
	}
	if c.EntidadID != nil {
		id = *c.EntidadID
	}
	var motivo *string
	if estado == sqlc.EstadoNotificacionFallida && EsRebote(falla) {
		motivo = &falla
	}
	if _, err := s.pool.Exec(ctx, `insert into notifications_log
		(canal, evento, destinatario, asunto, entidad_tipo, entidad_id, estado, proveedor_mensaje_id, error, reenvio, rebotado_at, rebote_motivo)
		values ('email', $1, $2, $3, $4, $5::uuid, $6, $7, $8, $9, case when $10::text is null then null else now() end, $10)`,
		c.Evento, c.Para, nulo(c.Asunto), nulo(tipo), nulo(id), estado, nulo(idProveedor), nulo(falla), cuerpo, motivo); err != nil {
		s.log.Error("avisos: no se pudo registrar", "evento", c.Evento, "error", err)
	}
	switch {
	case motivo != nil:
		s.MarcarRebote(ctx, c.Para, *motivo, "")
	case estado == sqlc.EstadoNotificacionEnviada:
		// Salió bien a esa dirección: si estaba marcada como rebotada, ya no.
		if _, err := s.pool.Exec(ctx, `delete from correos_rebotados where email = lower(trim($1))`, c.Para); err != nil {
			s.log.Error("avisos: no se pudo desmarcar el rebote", "error", err)
		}
	}
}

// rebote reconoce el rechazo definitivo de la dirección en la respuesta del
// servidor: el código SMTP 5xx (550 «no existe») o el extendido 5.x.x.
var rebote = regexp.MustCompile(`(^|\D)5\d\d(\D|$)|(^|\D)5\.\d{1,3}\.\d{1,3}`)

// EsRebote dice si el error de un envío es un rechazo definitivo.
func EsRebote(falla string) bool { return falla != "" && rebote.MatchString(falla) }

// MarcarRebote deja la dirección como rebotada (la ficha lo muestra, las
// campañas no le escriben) y marca el correo que rebotó: el del id del
// proveedor si se sabe, o el último que salió a esa dirección.
func (s *Servicio) MarcarRebote(ctx context.Context, para, motivo, idProveedor string) {
	para = strings.ToLower(strings.TrimSpace(para))
	if para == "" {
		return
	}
	if len([]rune(motivo)) > 500 {
		motivo = string([]rune(motivo)[:500])
	}
	if _, err := s.pool.Exec(ctx, `insert into correos_rebotados (email, motivo) values ($1, $2)
		on conflict (email) do update set motivo = excluded.motivo, created_at = now()`, para, motivo); err != nil {
		s.log.Error("avisos: no se pudo marcar el rebote", "error", err)
		return
	}
	if _, err := s.pool.Exec(ctx, `update notifications_log set rebotado_at = coalesce(rebotado_at, now()), rebote_motivo = $2
		where id = coalesce(
		  (select id from notifications_log where $3 <> '' and trim(both '<> ' from proveedor_mensaje_id) = $3 limit 1),
		  (select id from notifications_log where canal = 'email' and lower(destinatario) = $1 and estado in ('enviada', 'fallida')
		   order by created_at desc limit 1))`, para, motivo, idProveedor); err != nil {
		s.log.Error("avisos: no se pudo marcar el correo rebotado", "error", err)
	}
}

// Reenviar vuelve a mandar un correo anotado, tal cual salió (asunto, cuerpo
// y adjuntos), a la misma dirección o a otra. Devuelve cómo quedó.
func (s *Servicio) Reenviar(ctx context.Context, id, para string) (sqlc.EstadoNotificacion, error) {
	var crudo []byte
	err := s.pool.QueryRow(ctx, `select reenvio from notifications_log where id = $1 and canal = 'email'`, id).Scan(&crudo)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && len(crudo) == 0) {
		return "", ErrNoSeReenvia
	}
	if err != nil {
		return "", err
	}
	var c Reintento
	if err := json.Unmarshal(crudo, &c); err != nil {
		return "", err
	}
	if p := strings.TrimSpace(para); p != "" {
		c.Para = p
	}
	d := Despacho{Evento: c.Evento, Para: c.Para, Correo: Correo{Asunto: c.Asunto, HTML: c.HTML, Texto: c.Texto}, AsuntoPropio: true}
	if c.EntidadTipo != nil {
		d.EntidadTipo = *c.EntidadTipo
	}
	if c.EntidadID != nil {
		d.EntidadID = *c.EntidadID
	}
	for _, a := range c.Adjuntos {
		b, err := base64.StdEncoding.DecodeString(a.Base64)
		if err != nil {
			return "", err
		}
		d.Adjuntos = append(d.Adjuntos, email.Adjunto{Nombre: a.Nombre, Contenido: b, Tipo: a.Tipo})
	}
	return s.despachar(ctx, d), nil
}

// ErrNoSeReenvia: el correo no guardó su cuerpo (lleva un link de acceso,
// es de antes o pasaron los 30 días).
var ErrNoSeReenvia = errors.New("ese correo no se puede reenviar")

// ManejadorReintento es `email.reintento`: si vuelve a rebotar
// temporalmente, falla y la cola espera más; si el rechazo es definitivo,
// queda registrado y no se insiste.
func (s *Servicio) ManejadorReintento() cola.Manejador {
	return func(ctx context.Context, crudo json.RawMessage) error {
		var c Reintento
		if err := json.Unmarshal(crudo, &c); err != nil {
			return fmt.Errorf("la carga del reintento no se entiende: %w", err)
		}
		m := email.Mensaje{Para: c.Para, Asunto: c.Asunto, HTML: c.HTML, Texto: c.Texto}
		for _, a := range c.Adjuntos {
			b, err := base64.StdEncoding.DecodeString(a.Base64)
			if err != nil {
				return fmt.Errorf("el adjunto %s no se entiende: %w", a.Nombre, err)
			}
			m.Adjuntos = append(m.Adjuntos, email.Adjunto{Nombre: a.Nombre, Contenido: b, Tipo: a.Tipo})
		}
		r := s.envio.Enviar(ctx, m)
		if !r.Enviado && r.Temporal {
			if r.Error == "" {
				return fmt.Errorf("Rechazo temporal.")
			}
			return fmt.Errorf("%s", r.Error)
		}
		s.registrarConCuerpo(ctx, c, estadoDe(r), r.ID, r.Error)
		return nil
	}
}
