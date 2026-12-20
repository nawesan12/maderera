package cobros

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// El cheque sin cliente que rebota (17/12/2026, migración 00730).
//
// Un cheque recibido con ficha que rebota le vuelve al cliente como nota de
// débito y aparece en su cuenta. Uno sin ficha —de un tercero, de una venta
// de mostrador a consumidor final— no tiene cuenta a la que volver, y
// pasaba derecho a «Terminados»: la plata se perdía sin que nadie lo viera.
// Queda «pendiente» de reclamar, en Cheques y en «Para hoy», hasta que
// alguien lo resuelve: se cobró por otra vía o se perdió, con el motivo.

// Resultados de un reclamo.
const (
	ReclamoPendiente = "pendiente"
	ReclamoCobrado   = "cobrado"
	ReclamoPerdido   = "perdido"
)

// AReclamar dice si el rechazo deja el cheque a reclamar: recibido, sin
// cliente, y que contaba como plata (uno informado que no se aceptó nunca
// fue nuestro).
func AReclamar(desde, hacia Estado, sentido sqlc.SentidoCheque, cliente *string) bool {
	return hacia == "rechazado" && desde != "informado" && sentido == sqlc.SentidoChequeRecibido && cliente == nil
}

// ResolverReclamo cierra el reclamo de un cheque sin cliente rechazado:
// «cobrado» (lo pagó por otra vía: la plata se registra donde entró, en la
// caja o en el banco) o «perdido». El motivo es obligatorio: es lo que se
// lee el día que alguien pregunta qué pasó con esa plata.
func (s *Servicio) ResolverReclamo(ctx context.Context, ses *auth.Sesion, id, resultado, motivo string) (string, error) {
	m := strings.TrimSpace(motivo)
	if resultado != ReclamoCobrado && resultado != ReclamoPerdido {
		return "", plataforma.Invalido(map[string]string{"resultado": "Elegí si se cobró o se perdió."})
	}
	if utf8.RuneCountInString(m) < 3 {
		return "", plataforma.Invalido(map[string]string{"motivo": "Escribí qué pasó: cómo se cobró o por qué se da por perdido."})
	}
	if r := []rune(m); len(r) > 300 {
		m = string(r[:300])
	}
	var numero, estado string
	var reclamo *string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT numero, reclamo FROM cheques WHERE id = $1 FOR UPDATE`, id).Scan(&numero, &reclamo)
		if errors.Is(err, pgx.ErrNoRows) {
			return errCobro("Ese cheque no está.")
		}
		if err != nil {
			return err
		}
		if reclamo == nil || *reclamo != ReclamoPendiente {
			return errCobro("Este cheque no está para reclamar: ya se resolvió o no hace falta.")
		}
		estado = resultado
		_, err = tx.Exec(ctx, `UPDATE cheques SET reclamo = $2, reclamo_motivo = $3, reclamo_resuelto_at = now(),
			reclamo_resuelto_por = $4, updated_at = now() WHERE id = $1`, id, resultado, m, ses.UserID)
		return err
	})
	if err != nil {
		return "", comoProblema(err)
	}
	que := "se cobró por otra vía"
	if estado == ReclamoPerdido {
		que = "se dio por perdido"
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaCambiarEstado, "cheque", id,
		"Cheque "+numero+" rechazado sin cliente: "+que+" ("+m+")", map[string]any{"reclamo": resultado})
	if estado == ReclamoPerdido {
		return "Cheque " + numero + " dado por perdido.", nil
	}
	return "Cheque " + numero + " cobrado por otra vía. Registrá la plata donde entró: la caja o el banco.", nil
}
