package entregas

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
	"mjbj/internal/zodjs"
)

// Lo que vuelve en el camión (casos del portal y el reparto, 15 y 16): en
// la casa no había nadie, o el camión se rompió a mitad del recorrido. La
// gira no tenía cómo decirlo: el remito seguía «en la calle», el pedido «en
// camino» para siempre y el viaje lo retenía (un pedido va en un solo viaje),
// así que no se podía sumar al de mañana. Había que entrar a cada pedido,
// anular el remito y después editar el viaje para sacarlo.
//
// NoSeEntrego hace eso de una: anula los remitos del camión que nadie firmó
// (la mercadería vuelve al depósito, reservada para el cliente, y el pedido
// a como estaba antes de salir), saca el pedido del viaje y deja el motivo en
// su historial. Sin pedido, lo hace con todas las paradas sin entregar del
// viaje: «el camión no sigue». Lo firmado no se toca.

// MotivosDeNoEntrega son los que ofrece la gira; se acepta otro texto corto.
var MotivosDeNoEntrega = []string{"No había nadie", "El camión no pudo seguir", "No llegamos a tiempo", "La dirección estaba mal"}

// SinEntregar es lo que devolvió NoSeEntrego.
type SinEntregar struct {
	Pedidos []string `json:"pedidos"`
}

// NoSeEntrego vuelve al depósito lo que el camión no pudo dejar.
func (s *Servicio) NoSeEntrego(ctx context.Context, ses *auth.Sesion, viaje, pedido, motivo string) (*SinEntregar, error) {
	motivo = zodjs.TrimJS(motivo)
	if motivo == "" {
		return nil, invalido("motivo", "Elegí por qué no se entregó.")
	}
	if len([]rune(motivo)) > 120 {
		return nil, invalido("motivo", "El motivo es muy largo.")
	}
	if !plataforma.UUIDValido(viaje) || (pedido != "" && !plataforma.UUIDValido(pedido)) {
		return nil, noEsta("Ese viaje ya no existe.")
	}
	var fecha time.Time
	if err := s.pool.QueryRow(ctx, `SELECT fecha FROM viajes_de_reparto WHERE id = $1`, viaje).Scan(&fecha); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, noEsta("Ese viaje ya no existe.")
		}
		return nil, err
	}
	// Las paradas que todavía no se entregaron (la pedida, o todas).
	filas, err := s.pool.Query(ctx, `
		SELECT o.id::text, o.numero FROM paradas_de_reparto p JOIN orders o ON o.id = p.order_id
		WHERE p.viaje_id = $1 AND ($2 = '' OR o.id::text = $2) AND o.estado NOT IN ('entregado', 'cancelado')
		ORDER BY p.orden`, viaje, pedido)
	if err != nil {
		return nil, err
	}
	type parada struct{ id, numero string }
	paradas, err := pgx.CollectRows(filas, func(r pgx.CollectableRow) (parada, error) {
		var p parada
		return p, r.Scan(&p.id, &p.numero)
	})
	if err != nil {
		return nil, err
	}
	if len(paradas) == 0 {
		if pedido != "" {
			return nil, invalido("pedido", "Ese pedido ya no está en el viaje, o ya se entregó.")
		}
		return nil, invalido("pedido", "No queda ninguna parada sin entregar.")
	}
	nota := "No se entregó en el viaje del " + fecha.Format("2/1") + ": " + motivo
	out := &SinEntregar{Pedidos: []string{}}
	for _, p := range paradas {
		// Los remitos del camión sin firmar: anularlos devuelve la
		// mercadería y el pedido a como estaba (VueltaDelViaje).
		filas, err := s.pool.Query(ctx, `SELECT id::text FROM deliveries WHERE order_id = $1 AND tipo = 'envio' AND estado = 'preparada'
			ORDER BY created_at`, p.id)
		if err != nil {
			return nil, err
		}
		remitos, err := pgx.CollectRows(filas, pgx.RowTo[string])
		if err != nil {
			return nil, err
		}
		for _, r := range remitos {
			if err := s.AnularEntregaCon(ctx, ses, r, Anulacion{Motivo: nota}); err != nil {
				return nil, err
			}
		}
		err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			// El viaje primero, como GuardarViaje: si no, quien lo guarda a
			// la vez vuelve a sumar la parada que esto saca.
			if _, err := tx.Exec(ctx, `SELECT 1 FROM viajes_de_reparto WHERE id = $1 FOR UPDATE`, viaje); err != nil {
				return err
			}
			pd, err := pedidoBloqueado(ctx, tx, p.id)
			if err != nil {
				return err
			}
			if pd == nil {
				return nil
			}
			// Salió «en camino» sin remito (o con uno que ya no está): vuelve
			// a donde estaba antes de salir.
			if pd.estado == "en-camino" {
				antes, err := estadoAntesDelViaje(ctx, tx, p.id)
				if err != nil {
					return err
				}
				if err := pasarA(ctx, tx, p.id, antes, nota, &ses.UserID, false); err != nil {
					return err
				}
			} else if len(remitos) == 0 {
				if _, err := tx.Exec(ctx, `INSERT INTO order_status_history (order_id, estado, nota, created_by_user_id) VALUES ($1, $2, $3, $4)`,
					p.id, pd.estado, nota, ses.UserID); err != nil {
					return err
				}
			}
			// Fuera del viaje: así se suma al próximo.
			_, err = tx.Exec(ctx, `DELETE FROM paradas_de_reparto WHERE viaje_id = $1 AND order_id = $2`, viaje, p.id)
			return err
		})
		if err != nil {
			return nil, err
		}
		out.Pedidos = append(out.Pedidos, p.numero)
	}
	bitacora.Anotar(ctx, sqlc.New(s.pool), s.log, ses, sqlc.AccionAuditoriaEditar, "reparto", viaje,
		"Volvieron sin entregar del viaje del "+fecha.Format("2/1")+": "+strings.Join(out.Pedidos, ", ")+" ("+motivo+")", nil)
	return out, nil
}

// MensajeSinEntregar es lo que lee quien tocó el botón.
func MensajeSinEntregar(numeros []string) string {
	if len(numeros) == 1 {
		return numeros[0] + " vuelve al depósito y queda para otro viaje."
	}
	return strconv.Itoa(len(numeros)) + " pedidos vuelven al depósito y quedan para otro viaje."
}
