package entregas

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/sqlc"
)

// La hoja de ruta del reparto (manual, 28/11/2026): la pantalla solo
// agrupaba los envíos por zona y día. Un viaje es un día, un chofer y un
// camión con las paradas en orden; se imprime y se abre en el mapa.

// Viaje es un viaje del reparto con los pedidos en el orden de las paradas.
type Viaje struct {
	ID string `json:"id"`
	// Fecha es «2026-12-01».
	Fecha    string   `json:"fecha"`
	Chofer   string   `json:"chofer"`
	Vehiculo string   `json:"vehiculo"`
	Pedidos  []string `json:"pedidos"`
}

// FormViaje es lo que guarda la pantalla.
type FormViaje struct {
	ID       string
	Fecha    time.Time
	Chofer   string
	Vehiculo string
	Pedidos  []string
}

// Viajes son los de una semana para atrás en adelante.
func (s *Servicio) Viajes(ctx context.Context) ([]Viaje, error) {
	filas, err := s.pool.Query(ctx, `
		SELECT v.id, to_char(v.fecha, 'YYYY-MM-DD'), v.chofer, v.vehiculo,
		  coalesce(array_agg(p.order_id::text ORDER BY p.orden) FILTER (WHERE p.order_id IS NOT NULL), '{}')
		FROM viajes_de_reparto v LEFT JOIN paradas_de_reparto p ON p.viaje_id = v.id
		WHERE v.fecha >= current_date - 7
		GROUP BY v.id ORDER BY v.fecha, v.created_at`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(filas, func(r pgx.CollectableRow) (Viaje, error) {
		var v Viaje
		err := r.Scan(&v.ID, &v.Fecha, &v.Chofer, &v.Vehiculo, &v.Pedidos)
		return v, err
	})
}

// GuardarViaje da de alta o cambia un viaje y reemplaza sus paradas.
func (s *Servicio) GuardarViaje(ctx context.Context, ses *auth.Sesion, f FormViaje) (string, error) {
	f.Chofer, f.Vehiculo = strings.TrimSpace(f.Chofer), strings.TrimSpace(f.Vehiculo)
	vistos := map[string]bool{}
	for _, p := range f.Pedidos {
		if vistos[p] {
			return "", invalido("pedidos", "Un pedido va una sola vez en el viaje.")
		}
		vistos[p] = true
	}
	id := f.ID
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if id == "" {
			if err := tx.QueryRow(ctx, `INSERT INTO viajes_de_reparto (fecha, chofer, vehiculo, creado_por) VALUES ($1, $2, $3, $4) RETURNING id`,
				f.Fecha, f.Chofer, f.Vehiculo, ses.UserID).Scan(&id); err != nil {
				return err
			}
		} else {
			t, err := tx.Exec(ctx, `UPDATE viajes_de_reparto SET fecha = $2, chofer = $3, vehiculo = $4, updated_at = now() WHERE id = $1`,
				id, f.Fecha, f.Chofer, f.Vehiculo)
			if err != nil {
				return err
			}
			if t.RowsAffected() == 0 {
				return noEsta("Ese viaje ya no existe.")
			}
			if _, err := tx.Exec(ctx, `DELETE FROM paradas_de_reparto WHERE viaje_id = $1`, id); err != nil {
				return err
			}
		}
		for i, p := range f.Pedidos {
			var tipo string
			if err := tx.QueryRow(ctx, `SELECT coalesce(tipo_entrega::text, '') FROM orders WHERE id = $1`, p).Scan(&tipo); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return invalido("pedidos", "Uno de los pedidos ya no existe.")
				}
				return err
			}
			if tipo != "envio" {
				return invalido("pedidos", "Solo van al viaje los pedidos con envío.")
			}
			if _, err := tx.Exec(ctx, `INSERT INTO paradas_de_reparto (viaje_id, order_id, orden) VALUES ($1, $2, $3)`, id, p, i+1); err != nil {
				var pg *pgconn.PgError
				if errors.As(err, &pg) && pg.Code == "23505" {
					var numero string
					var fecha time.Time
					_ = tx.QueryRow(ctx, `SELECT o.numero, v.fecha FROM paradas_de_reparto x JOIN viajes_de_reparto v ON v.id = x.viaje_id
						JOIN orders o ON o.id = x.order_id WHERE x.order_id = $1`, p).Scan(&numero, &fecha)
					return conflicto(numero + " ya va en el viaje del " + fecha.Format("2/1") + ": sacalo de ahí primero.")
				}
				return err
			}
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	bitacora.Anotar(ctx, sqlc.New(s.pool), s.log, ses, sqlc.AccionAuditoriaEditar, "reparto", id,
		"Armó el viaje del "+f.Fecha.Format("2/1")+" con "+strconv.Itoa(len(f.Pedidos))+" paradas", nil)
	return id, nil
}

// BorrarViaje borra un viaje; los pedidos quedan sin viaje.
func (s *Servicio) BorrarViaje(ctx context.Context, ses *auth.Sesion, id string) error {
	t, err := s.pool.Exec(ctx, `DELETE FROM viajes_de_reparto WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if t.RowsAffected() == 0 {
		return noEsta("Ese viaje ya no existe.")
	}
	bitacora.Anotar(ctx, sqlc.New(s.pool), s.log, ses, sqlc.AccionAuditoriaEliminar, "reparto", id, "Borró un viaje del reparto", nil)
	return nil
}
