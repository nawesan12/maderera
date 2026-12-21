package auth

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// El empleado de temporada (casos de la tercera tanda, 54): entra hasta una
// fecha. Ese día trabaja; al siguiente, el worker le da la baja sola
// (VencerTemporadas), con lo mismo que «Dar de baja». Unos días antes, a la
// dueña le llega el aviso (PorVencer).

// AvisarDiasAntes es cuántos días antes llega el aviso.
const AvisarDiasAntes = 3

var argentina = func() *time.Location {
	l, err := time.LoadLocation("America/Argentina/Buenos_Aires")
	if err != nil {
		return time.FixedZone("ART", -3*3600)
	}
	return l
}()

// HoyEnArgentina es el día de hoy en la maderera, «2026-12-20».
func HoyEnArgentina(ahora time.Time) string { return ahora.In(argentina).Format(time.DateOnly) }

// LeerHasta valida la fecha del formulario: vacía es «sin fecha»; si no, de
// hoy en adelante y como mucho a dos años.
func LeerHasta(texto string, ahora time.Time) (*string, error) {
	if texto == "" {
		return nil, nil
	}
	d, err := time.ParseInLocation(time.DateOnly, texto, argentina)
	if err != nil {
		return nil, plataforma.Invalido(map[string]string{"hasta": "Elegí el último día que trabaja."})
	}
	hoy := HoyEnArgentina(ahora)
	if texto < hoy {
		return nil, plataforma.Invalido(map[string]string{"hasta": "La fecha ya pasó."})
	}
	if d.After(ahora.AddDate(2, 0, 0)) {
		return nil, plataforma.Invalido(map[string]string{"hasta": "Como mucho, dos años."})
	}
	return &texto, nil
}

// FijarHasta pone o saca (nil) el último día de alguien del personal.
// Devuelve su nombre. El propio no: un admin que se pone fecha se deja
// afuera solo.
func FijarHasta(ctx context.Context, tx pgx.Tx, quien *Sesion, userID string, hasta *string) (string, error) {
	if quien != nil && userID == quien.UserID && hasta != nil {
		return "", plataforma.Invalido(map[string]string{"hasta": "Tu fecha la pone otro admin."})
	}
	nombre, rol, err := delPersonal(ctx, tx, userID)
	if err != nil {
		return "", err
	}
	if rol == sqlc.StaffRoleAdmin && hasta != nil {
		if err := quedaOtroAdmin(ctx, tx, userID); err != nil {
			return "", err
		}
	}
	_, err = tx.Exec(ctx, `UPDATE profiles SET personal_hasta = $2::date, personal_hasta_avisado = NULL, updated_at = now()
		WHERE user_id = $1`, userID, hasta)
	return nombre, err
}

// Vencido es alguien de temporada al que se le dio la baja (o no, si era el
// único admin).
type Vencido struct {
	ID, Nombre, Hasta string
	// SinBaja: era el único admin y quedó (con su fecha) para no dejar el
	// panel sin nadie que lo administre.
	SinBaja bool
}

// VencerTemporadas da de baja a quien pasó su último día. Cada uno en su
// transacción: uno que falla no frena a los demás.
func VencerTemporadas(ctx context.Context, pool *pgxpool.Pool, ahora time.Time) ([]Vencido, error) {
	hoy := HoyEnArgentina(ahora)
	filas, err := pool.Query(ctx, `SELECT p.user_id FROM profiles p
		WHERE p.role = 'staff' AND p.personal_hasta IS NOT NULL AND p.personal_hasta < $1::date ORDER BY p.personal_hasta, p.user_id`, hoy)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(filas, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	out := []Vencido{}
	for _, id := range ids {
		var v Vencido
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			// Se vuelve a mirar con la fila tomada: una fecha corrida mientras
			// tanto no se vence.
			var hasta *string
			if err := tx.QueryRow(ctx, `SELECT to_char(personal_hasta, 'YYYY-MM-DD') FROM profiles WHERE user_id = $1 AND role = 'staff' FOR UPDATE`,
				id).Scan(&hasta); err != nil {
				return err
			}
			if hasta == nil || *hasta >= hoy {
				return nil
			}
			nombre, rol, err := delPersonal(ctx, tx, id)
			if err != nil {
				return err
			}
			v = Vencido{ID: id, Nombre: nombre, Hasta: *hasta}
			if rol == sqlc.StaffRoleAdmin {
				if quedaOtroAdmin(ctx, tx, id) != nil {
					v.SinBaja = true
					return nil
				}
			}
			return sacarDelPersonal(ctx, tx, id)
		})
		if err != nil {
			return out, err
		}
		if v.ID != "" {
			out = append(out, v)
		}
	}
	return out, nil
}

// PorVencer son los de temporada cuyo último día llega en AvisarDiasAntes
// días o menos y todavía no se avisó (por esa fecha). Los marca avisados.
func PorVencer(ctx context.Context, pool *pgxpool.Pool, ahora time.Time) ([]Vencido, error) {
	hoy := HoyEnArgentina(ahora)
	filas, err := pool.Query(ctx, `UPDATE profiles p SET personal_hasta_avisado = p.personal_hasta
		FROM "user" u WHERE u.id = p.user_id AND p.role = 'staff' AND p.personal_hasta IS NOT NULL
		  AND p.personal_hasta >= $1::date AND p.personal_hasta <= $1::date + $2::int
		  AND p.personal_hasta_avisado IS DISTINCT FROM p.personal_hasta
		RETURNING p.user_id, u.name, to_char(p.personal_hasta, 'YYYY-MM-DD')`, hoy, AvisarDiasAntes)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(filas, func(r pgx.CollectableRow) (Vencido, error) {
		var v Vencido
		return v, r.Scan(&v.ID, &v.Nombre, &v.Hasta)
	})
}
