package clientes

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/cuit"
	"mjbj/internal/fichas"
	"mjbj/internal/formato"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// Unir dos fichas (decisión de Nahuel, 31/12/2026): dos del mostrador, dos
// con cuenta web o una de cada, cuando son el mismo cliente cargado dos
// veces. Es lo que hace «Vincular cuenta web» generalizado: todo lo de la
// ficha que sale se muda a la que queda, lo que la que queda no tenía pasa,
// y la que sale queda apagada. Lo hace solo el admin.
//
// Lo que no se toca: los asientos de un mes cerrado salen de lo congelado
// (asientos_congelados), y mudar el cliente de un movimiento no cambia su
// fecha ni su monto (el trigger mes_cerrado_cuentas solo mira eso); los
// cobros conservan su fecha de asiento (payments_fecha_asiento). Si con las
// dos cuentas juntas el reparto de un mes cerrado diera distinto (un saldo a
// favor de una que ahora cancela la deuda de la otra), lo cerrado no cambia:
// el cierre lo avisa como «cerró distinto» y la diferencia entra en el
// primer mes abierto, como cualquier otro cambio (01290).

// LoDeUnaFicha es lo que tiene una ficha, para mostrar qué se muda.
type LoDeUnaFicha struct {
	ID           string  `json:"id"`
	Nombre       string  `json:"nombre"`
	Cuit         *string `json:"cuit"`
	Email        *string `json:"email"`
	Telefono     *string `json:"telefono"`
	CuentaWeb    *string `json:"cuentaWeb"` // el correo de la cuenta web, si tiene
	Saldo        float64 `json:"saldo"`
	Limite       float64 `json:"limite"`
	Pedidos      int     `json:"pedidos"`
	Presupuestos int     `json:"presupuestos"`
	Movimientos  int     `json:"movimientos"`
	Recibos      int     `json:"recibos"`
	Facturas     int     `json:"facturas"`
	Cheques      int     `json:"cheques"`
	Pagos        int     `json:"pagos"`
	Seguimiento  int     `json:"seguimiento"`
	Eventos      int     `json:"eventos"`
	Direcciones  int     `json:"direcciones"`
	Personas     int     `json:"personas"`
	Cortes       int     `json:"cortes"`
	Activa       bool    `json:"-"`
	Anonimizada  bool    `json:"-"`
	userID       *string
}

// UnionDeFichas es lo que se ve antes de confirmar: las dos fichas y, si no
// se pueden unir, por qué.
type UnionDeFichas struct {
	Esta     LoDeUnaFicha `json:"esta"`
	Otra     LoDeUnaFicha `json:"otra"`
	Problema *string      `json:"problema"`
}

func (s *Servicio) loDeLaFicha(ctx context.Context, db auth.Consultor, id string) (LoDeUnaFicha, error) {
	var f LoDeUnaFicha
	err := db.QueryRow(ctx, `SELECT c.id, c.nombre, nullif(trim(c.cuit), ''), nullif(trim(c.email), ''), nullif(trim(c.telefono), ''),
		  u.email, c.user_id, c.active, c.anonimizado_at IS NOT NULL, c.limite_credito::float8,
		  (SELECT coalesce(sum(monto), 0)::float8 FROM account_movements WHERE customer_id = c.id),
		  (SELECT count(*)::int FROM orders WHERE customer_id = c.id),
		  (SELECT count(*)::int FROM quotes WHERE customer_id = c.id),
		  (SELECT count(*)::int FROM account_movements WHERE customer_id = c.id),
		  (SELECT count(*)::int FROM receipts WHERE customer_id = c.id),
		  (SELECT count(*)::int FROM invoices WHERE customer_id = c.id),
		  (SELECT count(*)::int FROM cheques WHERE customer_id = c.id),
		  (SELECT count(*)::int FROM payments WHERE customer_id = c.id),
		  (SELECT count(*)::int FROM customer_follow_ups WHERE customer_id = c.id),
		  (SELECT count(*)::int FROM event_registrations WHERE customer_id = c.id),
		  (SELECT count(*)::int FROM addresses WHERE customer_id = c.id),
		  (SELECT count(*)::int FROM customer_people WHERE customer_id = c.id),
		  (SELECT count(*)::int FROM cutting_orders WHERE customer_id = c.id)
		FROM customers c LEFT JOIN "user" u ON u.id = c.user_id WHERE c.id = $1`, id).
		Scan(&f.ID, &f.Nombre, &f.Cuit, &f.Email, &f.Telefono, &f.CuentaWeb, &f.userID, &f.Activa, &f.Anonimizada, &f.Limite, &f.Saldo,
			&f.Pedidos, &f.Presupuestos, &f.Movimientos, &f.Recibos, &f.Facturas, &f.Cheques, &f.Pagos, &f.Seguimiento,
			&f.Eventos, &f.Direcciones, &f.Personas, &f.Cortes)
	if errors.Is(err, pgx.ErrNoRows) {
		return f, plataforma.NuevoProblema(http.StatusNotFound, "Esa ficha ya no está. Recargá la pantalla.")
	}
	return f, err
}

// porQueNoSeUnen es el motivo para no unir dos fichas, o "".
func porQueNoSeUnen(a, b LoDeUnaFicha) string {
	switch {
	case a.ID == b.ID:
		return "Es la misma ficha."
	case !a.Activa || !b.Activa:
		return "Una de las dos ya se unió con otra ficha. Recargá la pantalla."
	case a.Anonimizada || b.Anonimizada:
		return "Una de las dos tiene los datos personales borrados: no se puede unir."
	}
	if a.Cuit != nil && b.Cuit != nil && cuit.SoloDigitos(*a.Cuit) != cuit.SoloDigitos(*b.Cuit) {
		return "Tienen CUIT distinto (" + cuit.FormatearLargo(*a.Cuit) + " y " + cuit.FormatearLargo(*b.Cuit) + "): no son el mismo cliente."
	}
	return ""
}

// PrepararUnion es lo que se muda si se unen las dos fichas.
func (s *Servicio) PrepararUnion(ctx context.Context, esta, otra string) (UnionDeFichas, error) {
	var u UnionDeFichas
	if !plataforma.UUIDValido(esta) || !plataforma.UUIDValido(otra) {
		return u, plataforma.NuevoProblema(http.StatusNotFound, "Esa ficha ya no está. Recargá la pantalla.")
	}
	var err error
	if u.Esta, err = s.loDeLaFicha(ctx, s.pool, esta); err != nil {
		return u, err
	}
	if u.Otra, err = s.loDeLaFicha(ctx, s.pool, otra); err != nil {
		return u, err
	}
	if p := porQueNoSeUnen(u.Esta, u.Otra); p != "" {
		u.Problema = &p
	}
	return u, nil
}

// Candidata es una ficha que se puede elegir para unir.
type Candidata struct {
	ID        string  `json:"id"`
	Nombre    string  `json:"nombre"`
	Cuit      *string `json:"cuit"`
	Email     *string `json:"email"`
	Telefono  *string `json:"telefono"`
	CuentaWeb bool    `json:"cuentaWeb"`
	Saldo     float64 `json:"saldo"`
}

// CandidatasParaUnir son las fichas activas que coinciden con la búsqueda
// (nombre, razón social, CUIT, correo o teléfono), sin la ficha misma.
func (s *Servicio) CandidatasParaUnir(ctx context.Context, id, texto string) ([]Candidata, error) {
	out := []Candidata{}
	if strings.TrimSpace(texto) == "" {
		return out, nil
	}
	ctes, args := carteraFiltrada(FiltrosDeClientes{Busqueda: texto})
	args = append(args, id)
	filas, err := s.pool.Query(ctx, ctes+`
		SELECT b.id, b.nombre, nullif(trim(b.cuit), ''), nullif(trim(b.email), ''), nullif(trim(b.telefono), ''),
		       (SELECT c.user_id IS NOT NULL FROM customers c WHERE c.id = b.id), coalesce(s.saldo, 0)::float8
		FROM base b LEFT JOIN saldos s ON s.customer_id = b.id
		WHERE b.id::text <> $`+strconv.Itoa(len(args))+`
		  AND NOT EXISTS (SELECT 1 FROM customers c WHERE c.id = b.id AND c.anonimizado_at IS NOT NULL)
		ORDER BY b.nombre LIMIT 8`, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(filas, func(r pgx.CollectableRow) (Candidata, error) {
		var c Candidata
		return c, r.Scan(&c.ID, &c.Nombre, &c.Cuit, &c.Email, &c.Telefono, &c.CuentaWeb, &c.Saldo)
	})
}

// UnirFichas une `sale` a `queda`: todo lo de `sale` pasa a `queda` y `sale`
// queda apagada. Con dos cuentas web, la de `queda` sigue siendo la titular
// y la persona de la otra pasa a entrar como persona de la cuenta, con todos
// los permisos (era la titular de lo que se mudó: sus pedidos, su cuenta).
// Las dos fichas se toman antes de mirarlas: dos uniones a la vez no se
// pisan. Devuelve el mensaje para la pantalla.
func (s *Servicio) UnirFichas(ctx context.Context, ses *auth.Sesion, queda, sale string) (string, error) {
	if ses != nil && ses.EsStaff() && !ses.Tiene(sqlc.StaffRoleAdmin) {
		return "", plataforma.NuevoProblema(http.StatusForbidden, "Unir fichas lo hace un administrador.")
	}
	if !plataforma.UUIDValido(queda) || !plataforma.UUIDValido(sale) {
		return "", plataforma.NuevoProblema(http.StatusNotFound, "Esa ficha ya no está. Recargá la pantalla.")
	}
	var d, o LoDeUnaFicha
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM customers WHERE id = ANY(ARRAY[$1, $2]::uuid[]) ORDER BY id FOR UPDATE`, queda, sale); err != nil {
			return err
		}
		var err error
		if d, err = s.loDeLaFicha(ctx, tx, queda); err != nil {
			return err
		}
		if o, err = s.loDeLaFicha(ctx, tx, sale); err != nil {
			return err
		}
		if p := porQueNoSeUnen(d, o); p != "" {
			return plataforma.NuevoProblema(http.StatusConflict, p)
		}
		titular := d.userID
		if titular == nil {
			titular = o.userID
		}
		// La cuenta web: la de la que queda manda. Sin cuenta, pasa la de la
		// otra (como al vincular). Con las dos, la otra persona entra como
		// persona de la cuenta.
		q := s.q.WithTx(tx)
		if err := q.SoltarCuentaWeb(ctx, sale); err != nil {
			return err
		}
		if d.userID == nil && o.userID != nil {
			if err := q.AtarCuentaWeb(ctx, sqlc.AtarCuentaWebParams{ID: queda, UserID: o.userID}); err != nil {
				return err
			}
		}
		if d.userID != nil && o.userID != nil && *d.userID != *o.userID {
			if _, err := tx.Exec(ctx, `INSERT INTO customer_people (customer_id, user_id, ver_precios, hacer_pedidos, ver_cuenta, pagar,
				  invitado_por_user_id, aceptada_at)
				VALUES ($1, $2, true, true, true, true, $3, now())
				ON CONFLICT (customer_id, user_id) DO UPDATE SET ver_precios = true, hacer_pedidos = true, ver_cuenta = true, pagar = true,
				  aceptada_at = coalesce(customer_people.aceptada_at, now())`, queda, *o.userID, quien(ses)); err != nil {
				return err
			}
		}
		if _, err := s.mudarFicha(ctx, tx, ses, queda, sale, titular); err != nil {
			return err
		}
		// La que sale dice adónde fue: abierta desde un link viejo, decía
		// solo «Inactivo».
		_, err = tx.Exec(ctx, `UPDATE customers SET notas = left(concat_ws(E'\n', 'Unida a la ficha «' || $2 || '» el ' || $3 || '.', nullif(trim(notas), '')), 2000)
			WHERE id = $1`, sale, d.Nombre, time.Now().In(argentina).Format("02/01/2006"))
		return err
	})
	if err != nil {
		return "", err
	}
	detalle := map[string]any{"queda": queda, "sale": sale, "saldoQueda": d.Saldo, "saldoSale": o.Saldo,
		"pedidos": o.Pedidos, "movimientos": o.Movimientos, "recibos": o.Recibos, "facturas": o.Facturas}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "cliente", queda,
		"Unió la ficha «"+o.Nombre+"» con esta", detalle)
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaCambiarEstado, "cliente", sale,
		fichas.PrefijoDeLaQueSale+d.Nombre+"»: todo pasó allá", detalle)
	return "Fichas unidas. " + d.Nombre + " tiene ahora todo y su saldo es " + formato.Moneda(d.Saldo+o.Saldo) + ".", nil
}

func quien(ses *auth.Sesion) *string {
	if ses == nil {
		return nil
	}
	return &ses.UserID
}

// mudarFicha pasa todo lo de `origen` a `destino`, dentro de la transacción
// que ya tomó las dos fichas (vincular y unir). `titular` es quien queda
// como titular de la cuenta web de `destino`: sus filas de persona no se
// mudan. Lo que `destino` no tenía (la lista, el tipo, el CUIT…) pasa; el
// límite de crédito, solo si quien lo hace puede darlo (el admin): si no, no
// pasa y queda un seguimiento para administración. Devuelve el límite que no
// se copió (0 si no hubo).
func (s *Servicio) mudarFicha(ctx context.Context, tx pgx.Tx, ses *auth.Sesion, destino, origen string, titular *string) (float64, error) {
	q := s.q.WithTx(tx)
	conLimite := daCredito(ses)
	var limiteSinCopiar float64
	if err := tx.QueryRow(ctx, `SELECT CASE WHEN d.limite_credito = 0 THEN o.limite_credito ELSE 0 END::float8
		FROM customers d, customers o WHERE d.id = $1 AND o.id = $2`, destino, origen).Scan(&limiteSinCopiar); err != nil {
		return 0, err
	}
	if conLimite {
		limiteSinCopiar = 0
	}
	// Lo que la ficha de origen tenía y la de destino no (recorrido de los
	// profesionales, 31/12): el profesional aprobado en el sitio perdía su
	// lista y su límite al vincularlo, y quedaba como particular. Lo que la
	// de destino ya tiene no se pisa.
	if _, err := tx.Exec(ctx, `UPDATE customers d SET
			price_list_id = coalesce(d.price_list_id, o.price_list_id),
			tipo = CASE WHEN d.tipo = 'particular' THEN o.tipo ELSE d.tipo END,
			rubro = coalesce(nullif(trim(d.rubro), ''), o.rubro),
			limite_credito = CASE WHEN $3 AND d.limite_credito = 0 THEN o.limite_credito ELSE d.limite_credito END,
			telefono = coalesce(nullif(trim(d.telefono), ''), o.telefono),
			email = coalesce(nullif(trim(d.email), ''), o.email),
			direccion = coalesce(nullif(trim(d.direccion), ''), o.direccion),
			razon_social = coalesce(nullif(trim(d.razon_social), ''), o.razon_social),
			seller_id = coalesce(d.seller_id, o.seller_id),
			asesor = coalesce(nullif(trim(d.asesor), ''), o.asesor),
			updated_at = now()
		FROM customers o WHERE d.id = $1 AND o.id = $2`, destino, origen, conLimite); err != nil {
		return 0, err
	}
	// El CUIT (y con él la condición frente al IVA) pasa si la de destino no
	// tiene: se le facturaba B a quien se aprobó con CUIT.
	if _, err := tx.Exec(ctx, `UPDATE customers d SET cuit = o.cuit, condicion_iva = o.condicion_iva
		FROM customers o WHERE d.id = $1 AND o.id = $2 AND nullif(trim(d.cuit), '') IS NULL AND nullif(trim(o.cuit), '') IS NOT NULL`,
		destino, origen); err != nil {
		return 0, err
	}
	for _, paso := range []func() error{
		func() error { return q.MudarPedidos(ctx, sqlc.MudarPedidosParams{Destino: &destino, Origen: &origen}) },
		func() error {
			return q.MudarPresupuestos(ctx, sqlc.MudarPresupuestosParams{Destino: &destino, Origen: &origen})
		},
		func() error {
			return q.MudarMovimientos(ctx, sqlc.MudarMovimientosParams{Destino: destino, Origen: origen})
		},
		func() error {
			return q.MudarDirecciones(ctx, sqlc.MudarDireccionesParams{Destino: destino, Origen: origen})
		},
	} {
		if err := paso(); err != nil {
			return 0, err
		}
	}
	// El resto de lo que es de la ficha (recorrido de los profesionales,
	// 31/12): quedaban en la ficha apagada la transferencia informada que
	// esperaba conciliarse (se acreditaba a esa ficha), los recibos y las
	// facturas (el portal ya no se los mostraba), los cheques, la inscripción
	// al evento, el seguimiento, y las personas con acceso, que lo perdían.
	for _, tabla := range tablasDeLaFicha {
		if _, err := tx.Exec(ctx, `UPDATE `+tabla+` SET customer_id = $1 WHERE customer_id = $2`, destino, origen); err != nil {
			return 0, err
		}
	}
	// Una retención con el mismo número en las dos queda donde estaba: el
	// número no se repite en una ficha.
	if _, err := tx.Exec(ctx, `UPDATE retenciones_sufridas r SET customer_id = $1 WHERE r.customer_id = $2
		AND NOT EXISTS (SELECT 1 FROM retenciones_sufridas o WHERE o.customer_id = $1 AND o.numero = r.numero AND o.anulada_at IS NULL)`,
		destino, origen); err != nil {
		return 0, err
	}
	// Las personas, salvo el titular mismo y quien ya estaba en las dos.
	if _, err := tx.Exec(ctx, `UPDATE customer_people p SET customer_id = $1 WHERE p.customer_id = $2 AND p.user_id IS DISTINCT FROM $3
		AND NOT EXISTS (SELECT 1 FROM customer_people o WHERE o.customer_id = $1 AND o.user_id = p.user_id)`,
		destino, origen, titular); err != nil {
		return 0, err
	}
	// Quien estaba mirando la cuenta vieja sigue en la nueva.
	if _, err := tx.Exec(ctx, `UPDATE session SET cuenta_id = $1 WHERE cuenta_id = $2`, destino, origen); err != nil {
		return 0, err
	}
	// El límite lo da administración (decisión de Nahuel, 31/12): si lo hizo
	// otro, no pasa, y queda para que lo vea un admin en Seguimiento (hoy).
	if limiteSinCopiar > 0 {
		hoy := time.Now().In(argentina)
		mediodia := time.Date(hoy.Year(), hoy.Month(), hoy.Day(), 12, 0, 0, 0, argentina)
		notas := "La otra ficha tenía un límite de " + formato.Moneda(limiteSinCopiar) + ". Lo pone administración."
		if err := q.CrearGestion(ctx, sqlc.CrearGestionParams{CustomerID: destino, Asunto: AsuntoDelLimite, Notas: &notas,
			ProximaAccionAt: &mediodia, ResponsableUserID: quien(ses)}); err != nil {
			return 0, err
		}
	}
	return limiteSinCopiar, nil
}

// AsuntoDelLimite es el seguimiento que queda cuando un vendedor vincula una
// ficha con límite de crédito: el límite no pasa y lo pone administración.
const AsuntoDelLimite = "Revisar el límite de crédito"
