package cortes

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/jsmath"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// Cambiar la sierra a tiempo (casos de la cuarta tanda, 78, migración 00960).
// Cada corte que sale de la máquina deja anotados los metros que cortó: la
// suma de las líneas de su plano. Una tarea de mantenimiento («Afilar la
// sierra», cada 800 m) suma los de los cortes terminados desde la última vez
// que se hizo; cerca del límite el taller ve el aviso, y al hacerla el
// contador vuelve a cero con el registro de quién, cuándo y con cuántos.

// AvisoDesde es la parte del límite desde la que el taller ve el aviso.
const AvisoDesde = 0.9

// MetrosDelPlano son los metros de sierra del plano: el largo de cada línea
// de corte de cada placa, en metros con dos decimales.
func MetrosDelPlano(p Plano) float64 {
	mm := 0.0
	for _, placa := range p.Placas {
		for _, c := range placa.Cortes {
			if c.Direccion == "horizontal" {
				mm = float64(mm + math.Abs(c.X2-c.X1))
			} else {
				mm = float64(mm + math.Abs(c.Y2-c.Y1))
			}
		}
	}
	return jsmath.Redondear2(mm / 1000)
}

// anotarMetros guarda los metros del corte que acaba de terminar. Un error
// no frena el corte (ya salió de la máquina): queda en el registro.
func (s *Servicio) anotarMetros(ctx context.Context, id string) {
	f, err := s.Ficha(ctx, id)
	if err != nil || f == nil {
		if err != nil {
			s.log.Error("metros del corte", "corte", id, "error", err)
		}
		return
	}
	if _, err := s.pool.Exec(ctx, `UPDATE cutting_orders SET metros_corte = $2::numeric WHERE id = $1`,
		id, jsmath.Fijo2(MetrosDelPlano(f.Plano))); err != nil {
		s.log.Error("metros del corte", "corte", id, "error", err)
	}
}

// Mantenimiento es una tarea con lo que lleva cortado desde la última vez.
type Mantenimiento struct {
	ID         string  `json:"id"`
	Maquina    string  `json:"maquina"`
	Tarea      string  `json:"tarea"`
	BranchID   *string `json:"branchId"`
	Sucursal   *string `json:"sucursal"`
	CadaMetros int32   `json:"cadaMetros"`
	// Metros cortados desde Desde.
	Metros float64   `json:"metros"`
	Desde  time.Time `json:"desde"`
	// Estado: «bien», «cerca» (desde el 90 %) o «vencido».
	Estado string `json:"estado"`
	// La última vez que se hizo, si se hizo.
	UltimoAt  *time.Time `json:"ultimoAt"`
	UltimoPor *string    `json:"ultimoPor"`
	Hechos    []Hecho    `json:"hechos"`
}

// Hecho es una vez que se hizo la tarea.
type Hecho struct {
	ID     string    `json:"id"`
	Metros float64   `json:"metros"`
	Nota   *string   `json:"nota"`
	Por    *string   `json:"por"`
	At     time.Time `json:"at"`
}

// EstadoDelMantenimiento dice si la tarea está bien, cerca del límite o
// pasada.
func EstadoDelMantenimiento(metros float64, cada int32) string {
	switch {
	case metros >= float64(cada):
		return "vencido"
	case metros >= float64(cada)*AvisoDesde:
		return "cerca"
	}
	return "bien"
}

// Mantenimientos son las tareas activas, la más urgente primero, con las
// últimas cinco veces que se hizo cada una.
func (s *Servicio) Mantenimientos(ctx context.Context) ([]Mantenimiento, error) {
	filas, err := s.pool.Query(ctx, `
		SELECT m.id, m.maquina, m.tarea, m.branch_id, b.name, m.cada_metros, m.desde,
		  coalesce((SELECT sum(co.metros_corte) FROM cutting_orders co
		    WHERE co.metros_corte IS NOT NULL AND co.terminado_at >= m.desde
		      AND co.estado IN ('terminado', 'retirado')
		      AND (m.branch_id IS NULL OR co.branch_id = m.branch_id)), 0)::float8
		FROM mantenimientos m LEFT JOIN branches b ON b.id = m.branch_id
		WHERE m.activo
		ORDER BY m.created_at`)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(filas, func(r pgx.CollectableRow) (Mantenimiento, error) {
		var m Mantenimiento
		err := r.Scan(&m.ID, &m.Maquina, &m.Tarea, &m.BranchID, &m.Sucursal, &m.CadaMetros, &m.Desde, &m.Metros)
		m.Metros = jsmath.Redondear2(m.Metros)
		m.Estado = EstadoDelMantenimiento(m.Metros, m.CadaMetros)
		m.Hechos = []Hecho{}
		return m, err
	})
	if err != nil {
		return nil, err
	}
	for i := range out {
		h, err := s.pool.Query(ctx, `
			SELECT h.id, h.metros::float8, h.nota, u.name, h.hecho_at FROM mantenimientos_hechos h
			LEFT JOIN "user" u ON u.id = h.hecho_por
			WHERE h.mantenimiento_id = $1 ORDER BY h.hecho_at DESC LIMIT 5`, out[i].ID)
		if err != nil {
			return nil, err
		}
		hechos, err := pgx.CollectRows(h, pgx.RowToStructByPos[Hecho])
		if err != nil {
			return nil, err
		}
		out[i].Hechos = append(out[i].Hechos, hechos...)
		if len(hechos) > 0 {
			out[i].UltimoAt, out[i].UltimoPor = &hechos[0].At, hechos[0].Por
		}
	}
	// Lo que más apura arriba: lo vencido, después lo cerca, por cuánto
	// falta.
	orden := map[string]int{"vencido": 0, "cerca": 1, "bien": 2}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0; j-- {
			a, b := out[j-1], out[j]
			fa, fb := float64(a.Metros/float64(a.CadaMetros)), float64(b.Metros/float64(b.CadaMetros))
			if orden[a.Estado] > orden[b.Estado] || (orden[a.Estado] == orden[b.Estado] && fa < fb) {
				out[j-1], out[j] = b, a
			}
		}
	}
	return out, nil
}

// FormMantenimiento es el alta o el cambio de una tarea.
type FormMantenimiento struct {
	ID         string
	Maquina    string
	Tarea      string
	Sucursal   string
	CadaMetros int
}

var mantenimientoNoEsta = plataforma.NuevoProblema(http.StatusNotFound, "Esa tarea ya no existe.")

// GuardarMantenimiento da de alta una tarea o la cambia. Cambiar el límite
// no toca el contador.
func (s *Servicio) GuardarMantenimiento(ctx context.Context, ses *auth.Sesion, f FormMantenimiento) (string, error) {
	f.Maquina, f.Tarea = strings.TrimSpace(f.Maquina), strings.TrimSpace(f.Tarea)
	errs := map[string]string{}
	if f.Maquina == "" || len([]rune(f.Maquina)) > 80 {
		errs["maquina"] = "Escribí qué máquina es."
	}
	if f.Tarea == "" || len([]rune(f.Tarea)) > 120 {
		errs["tarea"] = "Escribí qué hay que hacerle."
	}
	if f.CadaMetros < 1 || f.CadaMetros > 1_000_000 {
		errs["cadaMetros"] = "Escribí cada cuántos metros de corte (de 1 a 1.000.000)."
	}
	if len(errs) > 0 {
		return "", plataforma.Invalido(errs)
	}
	var sucursal *string
	if plataforma.UUIDValido(f.Sucursal) {
		sucursal = &f.Sucursal
	}
	id := f.ID
	if id == "" {
		err := s.pool.QueryRow(ctx, `INSERT INTO mantenimientos (maquina, tarea, branch_id, cada_metros, creado_por)
			VALUES ($1, $2, $3, $4, $5) RETURNING id`, f.Maquina, f.Tarea, sucursal, f.CadaMetros, ses.UserID).Scan(&id)
		if err != nil {
			return "", err
		}
		bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaCrear, "mantenimiento", id,
			fmt.Sprintf("Sumó el mantenimiento «%s» de %s cada %d m", f.Tarea, f.Maquina, f.CadaMetros), nil)
		return id, nil
	}
	if !plataforma.UUIDValido(id) {
		return "", mantenimientoNoEsta
	}
	t, err := s.pool.Exec(ctx, `UPDATE mantenimientos SET maquina = $2, tarea = $3, branch_id = $4, cada_metros = $5
		WHERE id = $1 AND activo`, id, f.Maquina, f.Tarea, sucursal, f.CadaMetros)
	if err != nil {
		return "", err
	}
	if t.RowsAffected() == 0 {
		return "", mantenimientoNoEsta
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "mantenimiento", id,
		fmt.Sprintf("Cambió el mantenimiento «%s» de %s: cada %d m", f.Tarea, f.Maquina, f.CadaMetros), nil)
	return id, nil
}

// BorrarMantenimiento lo saca de la lista; el registro queda.
func (s *Servicio) BorrarMantenimiento(ctx context.Context, ses *auth.Sesion, id string) error {
	if !plataforma.UUIDValido(id) {
		return mantenimientoNoEsta
	}
	var tarea string
	err := s.pool.QueryRow(ctx, `UPDATE mantenimientos SET activo = false WHERE id = $1 AND activo RETURNING tarea`, id).Scan(&tarea)
	if errors.Is(err, pgx.ErrNoRows) {
		return mantenimientoNoEsta
	}
	if err != nil {
		return err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEliminar, "mantenimiento", id, "Sacó el mantenimiento «"+tarea+"»", nil)
	return nil
}

// HacerMantenimiento anota que se hizo la tarea con los metros que llevaba y
// pone el contador en cero. El candado de la fila: dos toques a la vez no
// anotan dos.
func (s *Servicio) HacerMantenimiento(ctx context.Context, ses *auth.Sesion, id, nota string) (string, error) {
	if !plataforma.UUIDValido(id) {
		return "", mantenimientoNoEsta
	}
	nota = strings.TrimSpace(nota)
	if len([]rune(nota)) > 300 {
		return "", plataforma.Invalido(map[string]string{"nota": "La nota es muy larga."})
	}
	var notaP *string
	if nota != "" {
		notaP = &nota
	}
	var tarea, maquina string
	var metros float64
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var desde time.Time
		var sucursal *string
		err := tx.QueryRow(ctx, `SELECT tarea, maquina, desde, branch_id FROM mantenimientos WHERE id = $1 AND activo FOR UPDATE`, id).
			Scan(&tarea, &maquina, &desde, &sucursal)
		if errors.Is(err, pgx.ErrNoRows) {
			return mantenimientoNoEsta
		}
		if err != nil {
			return err
		}
		// Un segundo toque dentro del mismo minuto no anota otra vez.
		var reciente bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM mantenimientos_hechos WHERE mantenimiento_id = $1 AND hecho_at > now() - interval '1 minute')`, id).Scan(&reciente); err != nil {
			return err
		}
		if reciente {
			return plataforma.NuevoProblema(http.StatusConflict, "Ya quedó anotado recién.")
		}
		if err := tx.QueryRow(ctx, `SELECT coalesce(sum(metros_corte), 0)::float8 FROM cutting_orders
			WHERE metros_corte IS NOT NULL AND terminado_at >= $1 AND estado IN ('terminado', 'retirado')
			  AND ($2::uuid IS NULL OR branch_id = $2)`, desde, sucursal).Scan(&metros); err != nil {
			return err
		}
		metros = jsmath.Redondear2(metros)
		if _, err := tx.Exec(ctx, `INSERT INTO mantenimientos_hechos (mantenimiento_id, metros, nota, hecho_por) VALUES ($1, $2::numeric, $3, $4)`,
			id, jsmath.Fijo2(metros), notaP, ses.UserID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE mantenimientos SET desde = now() WHERE id = $1`, id)
		return err
	})
	if err != nil {
		return "", err
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaCambiarEstado, "mantenimiento", id,
		fmt.Sprintf("%s: %s, con %s m cortados", maquina, tarea, jsmath.Texto(metros)), nil)
	return tarea + " anotado. El contador volvió a cero.", nil
}
