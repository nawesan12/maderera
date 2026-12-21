package conexiones

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/avisos"
	"mjbj/internal/bitacora"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// «No me llegó el mail» (casos de la cuarta tanda, 72): los últimos correos
// que salieron a una dirección, con su estado, y el reenvío del mismo
// correo. Los automáticos están en notifications_log; los de las campañas,
// en campana_envios.

// Correo es un correo que salió (o quiso salir) a una dirección.
type Correo struct {
	ID     string    `json:"id"`
	Para   string    `json:"para"`
	Que    string    `json:"que"`
	Asunto *string   `json:"asunto"`
	Fecha  time.Time `json:"fecha"`
	// Estado: enviado, de_prueba, no_salio, reboto, apagado.
	Estado  string  `json:"estado"`
	Detalle *string `json:"detalle"`
	// Reenviable: guardó el correo entero y no lleva un link de acceso.
	Reenviable bool `json:"reenviable"`
	// Campana: es de una campaña (se ve, no se reenvía desde acá).
	Campana bool `json:"campana"`
	// ConLink: lleva un link para entrar; quien no lo recibió lo pide de
	// nuevo.
	ConLink bool `json:"conLink"`
}

// Rebote es la dirección marcada como rebotada.
type Rebote struct {
	Motivo string    `json:"motivo"`
	Desde  time.Time `json:"desde"`
}

// ClienteDelCorreo es la ficha con esa dirección.
type ClienteDelCorreo struct {
	ID     string `json:"id"`
	Nombre string `json:"nombre"`
}

// Correos es lo que muestra la pantalla para una dirección (o los últimos
// de todos, sin dirección).
type Correos struct {
	Direccion string             `json:"direccion"`
	Rebote    *Rebote            `json:"rebote"`
	Clientes  []ClienteDelCorreo `json:"clientes"`
	Correos   []Correo           `json:"correos"`
}

// queDice es cómo se nombra cada aviso en la pantalla.
var queDice = map[string]string{
	"pedido_recibido": "Pedido recibido", "pedido_estado": "Cambio de estado del pedido", "pedido_en_camino": "Pedido en camino",
	"pedido_listo": "Pedido listo", "pago_acreditado": "Pago acreditado", "pago_rechazado": "Pago rechazado",
	"transferencia_rechazada": "Transferencia rechazada", "presupuesto_recibido": "Presupuesto pedido",
	"presupuesto_listo": "Presupuesto", "remito_para_firmar": "Remito para firmar", "remito_firmado": "Remito firmado",
	"recibo_emitido": "Recibo", "factura_emitida": "Factura", "comprobante_renumerado": "Factura renumerada",
	"comprobante_dado_de_baja": "Factura dada de baja", "cheque_rechazado": "Cheque rechazado",
	"enlace_ingreso": "Link para entrar", "verificar_correo": "Confirmar el correo", "profesional_aprobado": "Alta de profesional",
	"invitacion_portal": "Invitación a la cuenta", "clave_personal": "Clave del personal", "lista_moldava": "Lista de Moldava",
	"reporte_catalogo": "Reporte del catálogo", "certificado_arca": "Certificado de ARCA", "resena_pedida": "Pedido de reseña",
	"consulta_web": "Consulta del sitio", "solicitud_profesional": "Pedido de alta de profesional",
	"profesional_rechazado": "Profesional no aprobado", "inscripcion_evento": "Inscripción a un evento",
	"recordatorio_evento": "Recordatorio de un evento",
	// El cambio de estado del pedido va con el estado como evento.
	"pendiente": "Pedido sin preparar", "preparando": "Pedido en preparación", "listo": "Pedido listo",
	"en-camino": "Pedido en camino", "entregado": "Pedido entregado", "cancelado": "Pedido cancelado",
}

func nombreDelAviso(evento string) string {
	if q, ok := queDice[evento]; ok {
		return q
	}
	return strings.ReplaceAll(strings.ToUpper(evento[:1])+evento[1:], "_", " ")
}

var pareceCorreo = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

// DeUnaDireccion son los últimos 30 correos a esa dirección (sin dirección,
// los últimos 30 de todos), lo nuevo arriba.
func (s *Servicio) DeUnaDireccion(ctx context.Context, para string) (Correos, error) {
	para = strings.ToLower(strings.TrimSpace(para))
	out := Correos{Direccion: para, Clientes: []ClienteDelCorreo{}, Correos: []Correo{}}
	if para != "" && (len(para) > 200 || !pareceCorreo.MatchString(para)) {
		return out, plataforma.Invalido(map[string]string{"para": "Escribí un correo, por ejemplo nombre@gmail.com."})
	}
	filtro, args := "", []any{}
	if para != "" {
		filtro, args = " AND lower(destinatario) = $1", []any{para}
	}
	filas, err := s.pool.Query(ctx, `
		SELECT id::text, destinatario, evento, asunto, created_at, estado::text, error, rebotado_at, rebote_motivo,
		       reenvio IS NOT NULL, false
		FROM notifications_log WHERE canal = 'email'`+filtro+`
		UNION ALL
		SELECT e.id::text, e.email, 'campana', c.asunto, coalesce(e.enviado_at, c.created_at), e.estado::text, e.error,
		       NULL::timestamptz, NULL, false, true
		FROM campana_envios e JOIN campanas c ON c.id = e.campana_id
		WHERE e.estado <> 'pendiente'`+strings.ReplaceAll(filtro, "destinatario", "e.email")+`
		ORDER BY 5 DESC LIMIT 30`, args...)
	if err != nil {
		return out, err
	}
	defer filas.Close()
	for filas.Next() {
		var c Correo
		var evento, estado string
		var falla, motivo *string
		var rebotado *time.Time
		if err := filas.Scan(&c.ID, &c.Para, &evento, &c.Asunto, &c.Fecha, &estado, &falla, &rebotado, &motivo, &c.Reenviable, &c.Campana); err != nil {
			return out, err
		}
		c.Que = nombreDelAviso(evento)
		c.ConLink = avisos.LlevaLinkDeAcceso(evento)
		if c.Campana {
			c.Que = "Campaña"
		}
		switch {
		case rebotado != nil:
			c.Estado, c.Detalle = "reboto", motivo
		case estado == "enviada" || estado == "enviado":
			c.Estado = "enviado"
		case estado == "simulada":
			c.Estado = "de_prueba"
		case estado == "omitida" || estado == "omitido":
			c.Estado, c.Detalle = "apagado", falla
		default:
			c.Estado, c.Detalle = "no_salio", falla
		}
		out.Correos = append(out.Correos, c)
	}
	if err := filas.Err(); err != nil {
		return out, err
	}
	filas.Close()
	if para == "" {
		return out, nil
	}
	var r Rebote
	err = s.pool.QueryRow(ctx, `SELECT motivo, created_at FROM correos_rebotados WHERE email = $1`, para).Scan(&r.Motivo, &r.Desde)
	if err == nil {
		out.Rebote = &r
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	cs, err := s.pool.Query(ctx, `SELECT id::text, nombre FROM customers WHERE lower(trim(email)) = $1 AND active ORDER BY nombre LIMIT 5`, para)
	if err != nil {
		return out, err
	}
	out.Clientes, err = pgx.CollectRows(cs, func(r pgx.CollectableRow) (ClienteDelCorreo, error) {
		var c ClienteDelCorreo
		err := r.Scan(&c.ID, &c.Nombre)
		return c, err
	})
	if out.Clientes == nil {
		out.Clientes = []ClienteDelCorreo{}
	}
	return out, err
}

// Reenvio es lo que pasó al reenviar.
type Reenvio struct {
	Estado string `json:"estado"`
	Para   string `json:"para"`
}

// Reenviar vuelve a mandar el mismo correo, a la misma dirección o a la
// corregida. Queda en la bitácora.
func (s *Servicio) Reenviar(ctx context.Context, ses *auth.Sesion, id, para string) (Reenvio, error) {
	para = strings.ToLower(strings.TrimSpace(para))
	if para != "" && (len(para) > 200 || !pareceCorreo.MatchString(para)) {
		return Reenvio{}, plataforma.Invalido(map[string]string{"para": "Escribí un correo, por ejemplo nombre@gmail.com."})
	}
	var destino string
	if err := s.pool.QueryRow(ctx, `SELECT destinatario FROM notifications_log WHERE id = $1 AND canal = 'email'`, id).Scan(&destino); errors.Is(err, pgx.ErrNoRows) {
		return Reenvio{}, plataforma.NuevoProblema(404, "Ese correo no existe.")
	} else if err != nil {
		return Reenvio{}, err
	}
	if para == "" {
		para = destino
	}
	estado, err := s.avisos.Reenviar(ctx, id, para)
	if errors.Is(err, avisos.ErrNoSeReenvia) {
		return Reenvio{}, plataforma.Invalido(map[string]string{"id": "Ese correo no se puede reenviar: lleva un link de acceso o ya pasaron 30 días."})
	}
	if err != nil {
		return Reenvio{}, err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaCrear, "correo", id, "Reenvió un correo a "+para, nil)
	r := Reenvio{Para: para}
	switch estado {
	case sqlc.EstadoNotificacionEnviada:
		r.Estado = "enviado"
	case sqlc.EstadoNotificacionSimulada:
		r.Estado = "de_prueba"
	case sqlc.EstadoNotificacionOmitida:
		r.Estado = "apagado"
	default:
		r.Estado = "no_salio"
	}
	return r, nil
}

// Olvidar los cuerpos guardados de más de 30 días: lo que no se reenvió en
// un mes ya no se reenvía, y los adjuntos no se acumulan.
func (s *Servicio) OlvidarCuerpos(ctx context.Context) (map[string]any, error) {
	t, err := s.pool.Exec(ctx, `UPDATE notifications_log SET reenvio = NULL WHERE reenvio IS NOT NULL AND created_at < now() - interval '30 days'`)
	if err != nil {
		return nil, err
	}
	return map[string]any{"olvidados": t.RowsAffected()}, nil
}
