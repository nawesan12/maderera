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
	"mjbj/internal/jsmath"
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
	// El flete (casos de la cuarta tanda, 80, migración 00961): «propio» o
	// «tercerizado», con el fletero y lo que se le paga. GastoID es el gasto
	// que lo anotó (compras.CargarGasto), si no se anuló.
	Flete      string   `json:"flete"`
	Fletero    string   `json:"fletero"`
	CostoFlete *float64 `json:"costoFlete"`
	GastoID    *string  `json:"gastoId"`
}

// FormViaje es lo que guarda la pantalla.
type FormViaje struct {
	ID       string
	Fecha    time.Time
	Chofer   string
	Vehiculo string
	Pedidos  []string
	// Antes son las paradas que veía quien guarda (nulo: no se controla).
	// La pantalla manda la lista entera y el servidor la reemplaza: con la
	// pantalla vieja, un pedido que el chofer devolvió («No se entregó») o
	// que otro sumó volvía o se perdía sin aviso (recorrido del reparto,
	// 29/12/2026).
	Antes *[]string
	// Nulos: quedan como estaban.
	Flete      *string
	Fletero    *string
	CostoFlete *float64
}

// Viajes son los de una semana para atrás en adelante.
func (s *Servicio) Viajes(ctx context.Context) ([]Viaje, error) {
	filas, err := s.pool.Query(ctx, `
		SELECT v.id, to_char(v.fecha, 'YYYY-MM-DD'), v.chofer, v.vehiculo,
		  coalesce(array_agg(p.order_id::text ORDER BY p.orden) FILTER (WHERE p.order_id IS NOT NULL), '{}'),
		  v.flete, v.fletero, v.costo_flete::float8,
		  (SELECT e.id::text FROM expenses e WHERE e.id = v.gasto_id AND e.anulado_at IS NULL)
		FROM viajes_de_reparto v LEFT JOIN paradas_de_reparto p ON p.viaje_id = v.id
		WHERE v.fecha >= current_date - 7
		GROUP BY v.id ORDER BY v.fecha, v.created_at`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(filas, func(r pgx.CollectableRow) (Viaje, error) {
		var v Viaje
		err := r.Scan(&v.ID, &v.Fecha, &v.Chofer, &v.Vehiculo, &v.Pedidos, &v.Flete, &v.Fletero, &v.CostoFlete, &v.GastoID)
		return v, err
	})
}

// GuardarViaje da de alta o cambia un viaje y reemplaza sus paradas.
func (s *Servicio) GuardarViaje(ctx context.Context, ses *auth.Sesion, f FormViaje) (string, error) {
	f.Chofer, f.Vehiculo = strings.TrimSpace(f.Chofer), strings.TrimSpace(f.Vehiculo)
	if f.Flete != nil && *f.Flete != "propio" && *f.Flete != "tercerizado" {
		return "", invalido("flete", "Elegí si el flete es propio o de afuera.")
	}
	if f.Fletero != nil {
		t := strings.TrimSpace(*f.Fletero)
		if len([]rune(t)) > 120 {
			return "", invalido("fletero", "El nombre del fletero es muy largo.")
		}
		f.Fletero = &t
	}
	if f.CostoFlete != nil && (*f.CostoFlete < 0 || *f.CostoFlete > 100_000_000) {
		return "", invalido("costoFlete", "Revisá lo que se le paga al fletero.")
	}
	var costoTxt *string
	if f.CostoFlete != nil {
		t := jsmath.Fijo2(*f.CostoFlete)
		costoTxt = &t
	}
	vistos := map[string]bool{}
	for _, p := range f.Pedidos {
		if vistos[p] {
			return "", invalido("pedidos", "Un pedido va una sola vez en el viaje.")
		}
		vistos[p] = true
	}
	id := f.ID
	var movidas []entregaMovida
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Los que ya iban en el viaje no se vuelven a controlar: un
		// entregado sigue tildado en su parada.
		yaIban := map[string]bool{}
		if id == "" {
			if err := tx.QueryRow(ctx, `INSERT INTO viajes_de_reparto (fecha, chofer, vehiculo, creado_por, flete, fletero, costo_flete)
				VALUES ($1, $2, $3, $4, coalesce($5, 'propio'), coalesce($6, ''), $7::numeric) RETURNING id`,
				f.Fecha, f.Chofer, f.Vehiculo, ses.UserID, f.Flete, f.Fletero, costoTxt).Scan(&id); err != nil {
				return err
			}
		} else {
			// Con el gasto del flete anotado, el flete no cambia a escondidas
			// de Gastos: se anula el gasto primero.
			var anotado bool
			var flete string
			var costo *float64
			err := tx.QueryRow(ctx, `SELECT v.flete, v.costo_flete::float8, EXISTS (SELECT 1 FROM expenses e WHERE e.id = v.gasto_id AND e.anulado_at IS NULL)
				FROM viajes_de_reparto v WHERE v.id = $1 FOR UPDATE`, id).Scan(&flete, &costo, &anotado)
			if errors.Is(err, pgx.ErrNoRows) {
				return noEsta("Ese viaje ya no existe.")
			}
			if err != nil {
				return err
			}
			cambiaFlete := (f.Flete != nil && *f.Flete != flete) ||
				(f.CostoFlete != nil && (costo == nil || *costo != *f.CostoFlete))
			if anotado && cambiaFlete {
				return invalido("costoFlete", "El gasto de este flete ya está anotado: para cambiarlo, anulalo en Gastos.")
			}
			var actuales []string
			if err := tx.QueryRow(ctx, `SELECT coalesce(array_agg(order_id::text ORDER BY orden), '{}') FROM paradas_de_reparto WHERE viaje_id = $1`,
				id).Scan(&actuales); err != nil {
				return err
			}
			if f.Antes != nil && !mismasParadas(*f.Antes, actuales) {
				return conflicto("Alguien cambió este viaje mientras lo mirabas. Ya ves cómo quedó: volvé a hacer el cambio.")
			}
			for _, p := range actuales {
				yaIban[p] = true
			}
			// Lo que ya salió no se saca del viaje a mano: el remito queda en
			// la calle y el pedido «en camino» sin viaje. Va por NoSeEntrego.
			var salieron []string
			if err := tx.QueryRow(ctx, `SELECT coalesce(array_agg(o.numero ORDER BY p.orden), '{}') FROM paradas_de_reparto p
				JOIN orders o ON o.id = p.order_id
				WHERE p.viaje_id = $1 AND o.estado = 'en-camino' AND NOT (p.order_id::text = ANY($2::text[]))`, id, append([]string{}, f.Pedidos...)).Scan(&salieron); err != nil {
				return err
			}
			if len(salieron) > 0 {
				return invalido("pedidos", strings.Join(salieron, ", ")+" ya salió en el camión: si vuelve, usá «No se entregó» en la gira.")
			}
			t, err := tx.Exec(ctx, `UPDATE viajes_de_reparto SET fecha = $2, chofer = $3, vehiculo = $4, updated_at = now(),
				flete = coalesce($5, flete), fletero = coalesce($6, fletero),
				costo_flete = CASE WHEN $8 THEN $7::numeric ELSE costo_flete END
				WHERE id = $1`,
				id, f.Fecha, f.Chofer, f.Vehiculo, f.Flete, f.Fletero, costoTxt, f.CostoFlete != nil || (f.Flete != nil && *f.Flete == "propio"))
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
			var tipo, estado, numero string
			if err := tx.QueryRow(ctx, `SELECT coalesce(tipo_entrega::text, ''), estado::text, numero FROM orders WHERE id = $1`, p).Scan(&tipo, &estado, &numero); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return invalido("pedidos", "Uno de los pedidos ya no existe.")
				}
				return err
			}
			if tipo != "envio" {
				return invalido("pedidos", "Solo van al viaje los pedidos con envío.")
			}
			if !yaIban[p] && (estado == "cancelado" || estado == "entregado") {
				return invalido("pedidos", numero+" ya está "+estado+": no se suma al viaje.")
			}
			// Cancelado mientras se guardaba (pedidos.cancelarEnTx lo saca):
			// no vuelve.
			if estado == "cancelado" {
				continue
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
		var err error
		movidas, err = entregaAlDiaDelViaje(ctx, tx, id)
		return err
	})
	if err != nil {
		return "", err
	}
	bitacora.Anotar(ctx, sqlc.New(s.pool), s.log, ses, sqlc.AccionAuditoriaEditar, "reparto", id,
		"Armó el viaje del "+f.Fecha.Format("2/1")+" con "+strconv.Itoa(len(f.Pedidos))+" paradas", nil)
	for _, m := range movidas {
		bitacora.Anotar(ctx, sqlc.New(s.pool), s.log, ses, sqlc.AccionAuditoriaEditar, "pedido", m.id,
			"La entrega de "+m.numero+" pasó del "+m.antes.Format("02/01/2006")+" al "+m.ahora.Format("02/01/2006")+
				": va en el viaje de ese día", map[string]any{"viajeId": id, "antes": m.antes.Format("2006-01-02")})
	}
	return id, nil
}

// entregaMovida es un pedido cuyo día comprometido pasó al del viaje.
type entregaMovida struct {
	id, numero   string
	antes, ahora time.Time
}

// entregaAlDiaDelViaje pasa el día comprometido de los pedidos del viaje al
// día del viaje. Reprogramar un envío en otro viaje (o cambiarle el día al
// viaje) dejaba el pedido con la fecha pactada vieja al lado de la nueva: el
// pedido la daba por atrasada y el reparto mostraba las dos (recorrido del
// contador, 2/1/2027). La que vale es la del viaje; la vieja queda en la
// bitácora. Al cliente no se le avisa nada desde acá. Lo entregado, lo
// cancelado y el pedido sin día comprometido no se tocan. Tampoco con el
// viaje de un día que ya pasó (hora argentina): corregirle el chofer a un
// viaje viejo le ponía al pedido que no salió una fecha pactada en el pasado
// (revisión, 2/1/2027).
func entregaAlDiaDelViaje(ctx context.Context, tx pgx.Tx, viaje string) ([]entregaMovida, error) {
	filas, err := tx.Query(ctx, `
		WITH antes AS (
			SELECT o.id, o.entregar_el FROM orders o JOIN paradas_de_reparto p ON p.order_id = o.id
			JOIN viajes_de_reparto v ON v.id = p.viaje_id
			WHERE p.viaje_id = $1 AND o.entregar_el IS NOT NULL AND o.entregar_el <> v.fecha
			  AND o.estado NOT IN ('entregado', 'cancelado')
			  AND v.fecha >= (now() AT TIME ZONE 'America/Argentina/Buenos_Aires')::date
			FOR UPDATE OF o)
		UPDATE orders o SET entregar_el = v.fecha, updated_at = now()
		FROM antes, viajes_de_reparto v
		WHERE o.id = antes.id AND v.id = $1
		RETURNING o.id::text, o.numero, antes.entregar_el, v.fecha`, viaje)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(filas, func(r pgx.CollectableRow) (entregaMovida, error) {
		var m entregaMovida
		return m, r.Scan(&m.id, &m.numero, &m.antes, &m.ahora)
	})
}

// BorrarViaje borra un viaje; los pedidos quedan sin viaje.
func (s *Servicio) BorrarViaje(ctx context.Context, ses *auth.Sesion, id string) error {
	// Con el camión en la calle no se borra: la gira es lo que el chofer
	// tiene abierto, y lo que vuelve se resuelve con «No se entregó»
	// (recorrido del reparto, 29/12/2026).
	var enLaCalle []string
	if err := s.pool.QueryRow(ctx, `SELECT coalesce(array_agg(o.numero ORDER BY p.orden), '{}') FROM paradas_de_reparto p
		JOIN orders o ON o.id = p.order_id WHERE p.viaje_id = $1 AND o.estado = 'en-camino'`, id).Scan(&enLaCalle); err != nil {
		return err
	}
	if len(enLaCalle) > 0 {
		return conflicto(strings.Join(enLaCalle, ", ") + " ya salió en este viaje: entregalo o usá «No se entregó» antes de borrarlo.")
	}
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

// mismasParadas compara dos listas de paradas en orden.
func mismasParadas(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !strings.EqualFold(a[i], b[i]) {
			return false
		}
	}
	return true
}
