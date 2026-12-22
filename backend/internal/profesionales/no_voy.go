package profesionales

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Se anotó y no va a poder ir (casos del portal y el reparto, 8). El correo
// de confirmación decía «avisanos así le damos el lugar a otra persona»,
// pero no había dónde: contestaba el correo, alguien lo leía cuando podía y
// el lugar seguía ocupado en un taller con cupo y gente esperando.
//
// NoVoy lo libera desde la ficha del evento, con la sesión de quien se
// anotó y hasta que empieza. Lo que se pagó no se devuelve solo: es plata,
// y la devolución la hace una persona (el lugar queda hasta que la hablen).

// MsjNoVoyPagado: la inscripción pagada no se suelta sola.
const MsjNoVoyPagado = "Ya pagaste la inscripción: escribinos y vemos la devolución."

// NoVoy cancela la inscripción del usuario a un evento.
func (s *Servicio) NoVoy(ctx context.Context, userID, eventID string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// El candado del evento: el mismo que Anotar, así el lugar que se
		// libera no se cuenta a mitad de otra inscripción.
		if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtext($1))`, eventID); err != nil {
			return err
		}
		var id, estado string
		var pago *string
		var inicia time.Time
		err := tx.QueryRow(ctx, `select er.id, er.estado::text, er.payment_id::text, e.inicia
			from event_registrations er join events e on e.id = er.event_id
			where er.event_id = $1 and er.user_id = $2 limit 1 for update of er`, eventID, userID).Scan(&id, &estado, &pago, &inicia)
		if errors.Is(err, pgx.ErrNoRows) {
			return invalido("No estás anotado en este evento.")
		}
		if err != nil {
			return err
		}
		switch {
		case estado == "cancelada":
			return invalido("Ya nos avisaste que no venís.")
		case !inicia.After(s.ahora()):
			return invalido("El evento ya empezó.")
		case estado != "confirmada" && estado != "reservada":
			return invalido("Esa inscripción ya no se puede cambiar.")
		case pago != nil:
			return invalido(MsjNoVoyPagado)
		}
		_, err = tx.Exec(ctx, `update event_registrations set estado = 'cancelada', updated_at = now() where id = $1`, id)
		return err
	})
}
