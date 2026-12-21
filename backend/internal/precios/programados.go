package precios

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// El aumento del 1.º, cargado con tiempo (casos de la tercera tanda, 56): el
// mismo ajuste masivo, guardado para que entre solo el día y la hora
// elegidos. Lo aplica el worker cada minuto (AplicarProgramados) con
// ajustarEn, el mismo código que el ajuste en el acto; el estado pasa a
// «aplicado» en la misma transacción que cambia los precios, así que entra
// una sola vez aunque corran dos workers. Hasta ese momento se cancela.

// AjusteProgramado es una fila de ajustes_programados para la pantalla.
type AjusteProgramado struct {
	ID         string     `json:"id"`
	Texto      string     `json:"texto"`
	Para       time.Time  `json:"para"`
	Estado     string     `json:"estado"`
	Resultado  *string    `json:"resultado"`
	Tocados    *int32     `json:"tocados"`
	Quien      *string    `json:"quien"`
	CreatedAt  time.Time  `json:"createdAt"`
	AplicadoAt *time.Time `json:"aplicadoAt"`
}

// LeerMomento lee «AAAA-MM-DDTHH:MM» (lo que manda un input datetime-local)
// en hora argentina.
func LeerMomento(texto string) (time.Time, bool) {
	for _, f := range []string{"2006-01-02T15:04", "2006-01-02T15:04:05", "2006-01-02 15:04"} {
		if t, err := time.ParseInLocation(f, texto, zonaArgentina); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// textoDelMomento es «el viernes 1/1 a las 00:00».
func textoDelMomento(t time.Time) string {
	dias := [...]string{"domingo", "lunes", "martes", "miércoles", "jueves", "viernes", "sábado"}
	l := t.In(zonaArgentina)
	return fmt.Sprintf("el %s %d/%d a las %02d:%02d", dias[l.Weekday()], l.Day(), int(l.Month()), l.Hour(), l.Minute())
}

// Programar guarda el ajuste para que entre solo en `para`. Valida igual
// que el ajuste en el acto y exige que hoy toque algún precio: un filtro
// vacío no se programa para que falle de madrugada.
func (s *Servicio) Programar(ctx context.Context, ses *auth.Sesion, p PedidoDeAjuste, para, ahora time.Time) (string, error) {
	if !para.After(ahora.Add(time.Minute)) {
		return "", plataforma.Invalido(map[string]string{"para": "Elegí un día y una hora que todavía no pasaron."})
	}
	if para.After(ahora.AddDate(1, 0, 0)) {
		return "", plataforma.Invalido(map[string]string{"para": "Se programa hasta con un año de anticipación."})
	}
	plan, err := s.planear(ctx, s.q, p)
	if err != nil {
		return "", err
	}
	if plan.r.Tocados == 0 {
		if p.Base == "" || p.Base == "precio" {
			return "", plataforma.Invalido(map[string]string{"porcentaje": "No se encontraron precios para ajustar con ese filtro."})
		}
		return "", plataforma.Invalido(map[string]string{"base": "Ninguno de esos productos tiene costo cargado, así que no hay de dónde calcular."})
	}
	pedido, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	var id string
	if err := s.pool.QueryRow(ctx, `INSERT INTO ajustes_programados (pedido, texto, para, created_by_user_id)
		VALUES ($1, $2, $3, $4) RETURNING id::text`, pedido, plan.texto, para, ses.UserID).Scan(&id); err != nil {
		return "", err
	}
	cuando := textoDelMomento(para)
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaCrear, "precio", id,
		"Programó «"+plan.texto+"» para "+cuando+" (hoy serían "+strconv.Itoa(plan.r.Tocados)+" precio"+plural(plan.r.Tocados)+")", nil)
	return "«" + plan.texto + "» queda programado para " + cuando + ".", nil
}

// Programados son los que esperan, los que entraron (o no) en los últimos
// 30 días y los cancelados de hoy.
func (s *Servicio) Programados(ctx context.Context) ([]AjusteProgramado, error) {
	filas, err := s.pool.Query(ctx, `
		SELECT a.id::text, a.texto, a.para, a.estado, a.resultado, a.tocados, u.name, a.created_at, a.aplicado_at
		FROM ajustes_programados a LEFT JOIN "user" u ON u.id = a.created_by_user_id
		WHERE a.estado = 'programado'
		   OR (a.estado IN ('aplicado', 'fallido') AND a.aplicado_at > now() - interval '30 days')
		   OR (a.estado = 'cancelado' AND a.cancelado_at > now() - interval '1 day')
		ORDER BY (a.estado = 'programado') DESC, a.para DESC
		LIMIT 20`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(filas, pgx.RowToStructByPos[AjusteProgramado])
}

// CancelarProgramado lo cancela mientras no entró.
func (s *Servicio) CancelarProgramado(ctx context.Context, ses *auth.Sesion, id string) (string, error) {
	if !plataforma.UUIDValido(id) {
		return "", plataforma.Invalido(map[string]string{"id": "Ese ajuste no existe."})
	}
	var texto string
	var para time.Time
	err := s.pool.QueryRow(ctx, `UPDATE ajustes_programados SET estado = 'cancelado', cancelado_por = $2, cancelado_at = now()
		WHERE id = $1 AND estado = 'programado' RETURNING texto, para`, id, ses.UserID).Scan(&texto, &para)
	if errors.Is(err, pgx.ErrNoRows) {
		var estado string
		var aplicado *time.Time
		err := s.pool.QueryRow(ctx, `SELECT estado, aplicado_at FROM ajustes_programados WHERE id = $1`, id).Scan(&estado, &aplicado)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return "", plataforma.Invalido(map[string]string{"id": "Ese ajuste no existe."})
		case err != nil:
			return "", err
		case estado == "aplicado" && aplicado != nil:
			return "", plataforma.Invalido(map[string]string{"id": "Ya entró " + textoDelMomento(*aplicado) + ": para volver atrás, «Deshacer» el último ajuste."})
		}
		return "", plataforma.Invalido(map[string]string{"id": "Ese ajuste ya estaba cancelado."})
	}
	if err != nil {
		return "", err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "precio", id,
		"Canceló el ajuste programado «"+texto+"» de "+textoDelMomento(para), nil)
	return "Se canceló «" + texto + "». Los precios quedan como están.", nil
}

// sesionDe arma la sesión de quien lo programó, para la bitácora del
// ajuste que entra solo.
func (s *Servicio) sesionDe(ctx context.Context, usuario *string) *auth.Sesion {
	ses := &auth.Sesion{Nombre: bitacora.DelSistema, Rol: sqlc.UserRoleStaff}
	if usuario == nil {
		return ses
	}
	ses.UserID = *usuario
	var rol *sqlc.StaffRole
	if err := s.pool.QueryRow(ctx, `SELECT u.name, u.email, p.staff_role FROM "user" u LEFT JOIN profiles p ON p.user_id = u.id WHERE u.id = $1`,
		*usuario).Scan(&ses.Nombre, &ses.Correo, &rol); err == nil {
		ses.RolStaff = rol
	}
	return ses
}

// AplicarProgramados aplica los que ya vencieron, de a uno y en orden. Un
// ajuste que hoy no toca nada (se borró la categoría, nadie tiene costo)
// queda «fallido» con el motivo y no se reintenta. Devuelve cuántos entraron.
func (s *Servicio) AplicarProgramados(ctx context.Context, ahora time.Time) (int, error) {
	aplicados := 0
	for {
		var (
			hubo    bool
			id      string
			usuario *string
			p       PedidoDeAjuste
			plan    *planDeAjuste
			lote    = uuid()
			fallo   string
		)
		err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			var crudo []byte
			err := tx.QueryRow(ctx, `SELECT id::text, pedido, created_by_user_id FROM ajustes_programados
				WHERE estado = 'programado' AND para <= $1 ORDER BY para, created_at LIMIT 1 FOR UPDATE SKIP LOCKED`, ahora).
				Scan(&id, &crudo, &usuario)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			if err != nil {
				return err
			}
			hubo = true
			if err := json.Unmarshal(crudo, &p); err != nil {
				return err
			}
			// En un punto de guardado: si el ajuste no se puede aplicar, la
			// fila igual queda «fallido» y no se vuelve a intentar.
			sub, err := tx.Begin(ctx)
			if err != nil {
				return err
			}
			plan, err = s.ajustarEn(ctx, sub, valor(usuario), p, lote)
			if err == nil && plan.r.Tocados == 0 {
				_, err = mensajeDelAjuste(p, plan)
			}
			if err != nil {
				_ = sub.Rollback(ctx)
				var prob *plataforma.Problema
				if !errors.As(err, &prob) {
					return err
				}
				fallo = mensajeDelProblemaDeAjuste(prob)
				_, err = tx.Exec(ctx, `UPDATE ajustes_programados SET estado = 'fallido', resultado = $2, aplicado_at = now() WHERE id = $1`, id, fallo)
				return err
			}
			if err := sub.Commit(ctx); err != nil {
				return err
			}
			ok, _ := mensajeDelAjuste(p, plan)
			_, err = tx.Exec(ctx, `UPDATE ajustes_programados SET estado = 'aplicado', resultado = $2, lote_id = $3::uuid, tocados = $4, aplicado_at = now()
				WHERE id = $1`, id, ok, lote, plan.r.Tocados)
			return err
		})
		if err != nil {
			return aplicados, err
		}
		if !hubo {
			return aplicados, nil
		}
		ses := s.sesionDe(ctx, usuario)
		if fallo != "" {
			bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "precio", id, "El ajuste programado no entró: "+fallo, nil)
			continue
		}
		s.anotarAjuste(ctx, ses, p, plan, lote, " (programado, entró solo)")
		aplicados++
	}
}

func valor(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// mensajeDelProblemaDeAjuste es el primer error de un 422 del ajuste.
func mensajeDelProblemaDeAjuste(p *plataforma.Problema) string {
	for _, m := range p.Errores {
		return m
	}
	return p.Detalle
}
