package cortes

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/catalogo"
	"mjbj/internal/formato"
	"mjbj/internal/jsmath"
	"mjbj/internal/push"
	"mjbj/internal/sqlc"
)

// El seguimiento de un corte pedido en /corte (casos, 29): el mismo enlace
// que viajó por WhatsApp (/corte/c/<token>) dice en qué está —recibido,
// cotizado, en el taller, listo— y deja aceptar la cotización. La etapa sale
// de la consulta mientras nadie la pasó a corte, y de las órdenes de corte
// después.

// Etapas del seguimiento, en orden.
const (
	EtapaRecibido  = "recibido"
	EtapaCotizado  = "cotizado"
	EtapaAceptado  = "aceptado"
	EtapaEnTaller  = "taller"
	EtapaListo     = "listo"
	EtapaRetirado  = "retirado"
	EtapaCancelado = "cancelado"
)

// SeguimientoDeConsulta es lo que ve quien tiene el enlace.
type SeguimientoDeConsulta struct {
	Etapa      string     `json:"etapa"`
	Cotizacion *float64   `json:"cotizacion"`
	CotizadoAt *time.Time `json:"cotizadoAt"`
	AceptadoAt *time.Time `json:"aceptadoAt"`
	// RetiraEl: el día que se le dijo, si ya está en el taller.
	RetiraEl *string `json:"retiraEl"`
	// Numero: el de la orden de corte (la primera), para nombrarlo.
	Numero *string `json:"numero"`
}

// ConAvisos le da con qué avisarle al panel (una cotización aceptada).
func (s *Servicio) ConAvisos(p *push.Avisador) *Servicio {
	s.push = p
	return s
}

// SeguimientoDe arma la etapa de la consulta.
func (s *Servicio) SeguimientoDe(ctx context.Context, token string) (*SeguimientoDeConsulta, error) {
	var seg SeguimientoDeConsulta
	var total *jsmath.Num
	var id string
	err := s.pool.QueryRow(ctx, `SELECT id, cotizado_total, cotizado_at, aceptado_at FROM consultas_corte WHERE token = $1`, token).
		Scan(&id, &total, &seg.CotizadoAt, &seg.AceptadoAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrConsultaNoExiste
	}
	if err != nil {
		return nil, err
	}
	if total != nil {
		t := total.F()
		seg.Cotizacion = &t
	}
	// Las órdenes de corte de todas sus placas (las vigentes: una anulada
	// para corregirla apunta a la nueva).
	filas, err := s.pool.Query(ctx, `
		SELECT co.id::text, co.estado::text, co.numero, to_char(co.retira_el, 'YYYY-MM-DD')
		FROM cutting_orders co
		WHERE co.id IN (SELECT cutting_order_id FROM consultas_corte WHERE id = $1
		                UNION SELECT cutting_order_id FROM consultas_corte_grupos WHERE consulta_id = $1)
		ORDER BY co.created_at`, id)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	var estados, enCola []string
	for filas.Next() {
		var corteID, estado, numero string
		var retira *string
		if err := filas.Scan(&corteID, &estado, &numero, &retira); err != nil {
			return nil, err
		}
		if estado == string(sqlc.EstadoCorteCancelado) {
			continue
		}
		if estado == string(sqlc.EstadoCorteEnCola) || estado == string(sqlc.EstadoCorteEnProceso) {
			enCola = append(enCola, corteID)
		}
		estados = append(estados, estado)
		if seg.Numero == nil {
			n := numero
			seg.Numero = &n
		}
		if retira != nil && seg.RetiraEl == nil {
			seg.RetiraEl = retira
		}
	}
	if err := filas.Err(); err != nil {
		return nil, err
	}
	filas.Close()
	// Sin un día dicho, el que estima la cola (casos de la dueña, 18): el
	// de la placa que sale última.
	if seg.RetiraEl == nil && len(enCola) > 0 {
		lugares, err := s.LugarEnLaCola(ctx, enCola, time.Now())
		if err != nil {
			return nil, err
		}
		for _, l := range lugares {
			if l.SaleAprox != nil && (seg.RetiraEl == nil || *l.SaleAprox > *seg.RetiraEl) {
				seg.RetiraEl = l.SaleAprox
			}
		}
	}
	seg.Etapa = etapaDe(estados, seg.Cotizacion != nil, seg.AceptadoAt != nil)
	return &seg, nil
}

// etapaDe: sin orden de corte, lo de la consulta; con órdenes, la más
// atrasada de ellas (el pedido está listo cuando están todas).
func etapaDe(estados []string, cotizado, aceptado bool) string {
	if len(estados) == 0 {
		switch {
		case aceptado:
			return EtapaAceptado
		case cotizado:
			return EtapaCotizado
		}
		return EtapaRecibido
	}
	listos, retirados := 0, 0
	for _, e := range estados {
		switch e {
		case string(sqlc.EstadoCorteTerminado):
			listos++
		case string(sqlc.EstadoCorteRetirado):
			retirados++
		}
	}
	switch {
	case retirados == len(estados):
		return EtapaRetirado
	case listos+retirados == len(estados):
		return EtapaListo
	}
	return EtapaEnTaller
}

// totalDeConsulta es el total del presupuesto del corte con la lista dada:
// el mismo cálculo del PDF.
func (s *Servicio) totalDeConsulta(ctx context.Context, l catalogo.Lista, c *ConsultaDeCorte) (float64, error) {
	total := 0.0
	for _, g := range c.Grupos {
		datos := DatosDeCompra{Piezas: g.Piezas, PlacaLargo: g.PlacaLargoMm, PlacaAncho: g.PlacaAnchoMm, AnchoSierra: c.AnchoSierraMm}
		if g.VariantID != nil {
			placa, err := s.placa(ctx, l, *g.VariantID)
			if err != nil {
				return 0, err
			}
			if placa != nil {
				datos.PlacaLargo, datos.PlacaAncho = placa.LargoMm, placa.AnchoMm
				datos.Fracciones, datos.PctMedia = placa.Fracciones, placa.PrecioMediaPct
				datos.PrecioPorPlaca, datos.PrecioPorPasada, datos.PrecioPorMetroCanto = placa.Precio, placa.PrecioPorPasada, placa.PrecioPorMetroCanto
			}
		}
		_, compra := ArmarCompra(datos)
		total = redondear(total + compra.Total)
	}
	return total, nil
}

// Cotizar le pone el precio al corte: el que se pasa, o el del presupuesto
// con la lista general si no viene ninguno. Se puede volver a cotizar
// mientras el cliente no aceptó.
func (s *Servicio) Cotizar(ctx context.Context, ses *auth.Sesion, token string, total *float64) (float64, error) {
	c, err := s.Consulta(ctx, token)
	if errors.Is(err, ErrConsultaNoExiste) {
		return 0, error422("Ese corte ya no está.")
	}
	if err != nil {
		return 0, err
	}
	monto := 0.0
	if total != nil {
		monto = *total
	} else {
		l, err := s.cat.General(ctx)
		if err != nil {
			return 0, err
		}
		if monto, err = s.totalDeConsulta(ctx, l, c); err != nil {
			return 0, err
		}
	}
	if monto <= 0 || monto > 1e10 {
		return 0, error422("Poné el precio del corte.")
	}
	tag, err := s.pool.Exec(ctx, `UPDATE consultas_corte SET cotizado_total = $2::numeric, cotizado_at = now(), cotizado_por = $3
		WHERE token = $1 AND aceptado_at IS NULL`, token, jsmath.Fijo2(monto), ses.UserID)
	if err != nil {
		return 0, err
	}
	if tag.RowsAffected() == 0 {
		return 0, error422("El cliente ya aceptó esta cotización.")
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "consulta_corte", token,
		"Cotizó el corte "+codigoDeConsulta(token)+" en "+formato.Moneda(monto), nil)
	return monto, nil
}

// Aceptar es el cliente que acepta la cotización desde el enlace: el token
// es lo que autoriza. Al panel le llega el aviso para pasarlo a corte.
func (s *Servicio) Aceptar(ctx context.Context, token string) (string, error) {
	var total jsmath.Num
	var material string
	err := s.pool.QueryRow(ctx, `UPDATE consultas_corte SET aceptado_at = now()
		WHERE token = $1 AND cotizado_total IS NOT NULL AND aceptado_at IS NULL AND cutting_order_id IS NULL
		RETURNING cotizado_total, material`, token).Scan(&total, &material)
	if errors.Is(err, pgx.ErrNoRows) {
		seg, e := s.SeguimientoDe(ctx, token)
		if errors.Is(e, ErrConsultaNoExiste) {
			return "", noEncontrado
		}
		if e != nil {
			return "", e
		}
		if seg.AceptadoAt != nil || seg.Etapa != EtapaRecibido {
			return "Ya lo tenemos aceptado.", nil
		}
		return "", error422("Todavía no tiene precio: te avisamos apenas lo cotizamos.")
	}
	if err != nil {
		return "", err
	}
	codigo := codigoDeConsulta(token)
	bitacora.AnotarDelSistema(ctx, s.q, s.log, sqlc.AccionAuditoriaCambiarEstado, "consulta_corte", token,
		"El cliente aceptó la cotización del corte "+codigo+" ("+formato.Moneda(total.F())+")")
	if s.push != nil {
		go s.push.Avisar(context.WithoutCancel(ctx), push.Aviso{
			Titulo: "Corte aceptado · " + codigo, Cuerpo: material + ": aceptó " + formato.Importe(total.F()) + ". Pasalo a corte.",
			URL: "/corte/c/" + token, Etiqueta: "corte-" + token, Pantalla: "/admin/cortes",
		})
	}
	return "Listo, aceptaste el corte. Te avisamos cuando entre al taller.", nil
}
