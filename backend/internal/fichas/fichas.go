// Package fichas tiene la regla de la ficha apagada: la que se unió con
// otra (clientes/unir.go) o quedó inactiva no recibe cobros, movimientos,
// presupuestos, pedidos ni cortes (31/12/2026). Lo nuevo iba a parar a una
// ficha que nadie mira y la cuenta del cliente quedaba partida otra vez.
//
// Es un paquete aparte para que lo usen clientes, cobros, pedidos, cortes y
// el mostrador sin depender unos de otros.
package fichas

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/plataforma"
)

// Consultor es el pool o una transacción.
type Consultor interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// MensajeApagada es lo que lee quien intenta usar una ficha apagada.
const MensajeApagada = "Esa ficha ya no se usa (se unió con otra o está inactiva). Abrí la que quedó."

// ErrApagada es el 409 de una ficha apagada.
var ErrApagada = plataforma.NuevoProblema(http.StatusConflict, MensajeApagada)

// DescripcionDeVinculo es lo que anota la bitácora al vincular una cuenta
// web con la ficha del mostrador (clientes.DescripcionDeVinculo).
const DescripcionDeVinculo = "Vinculó una cuenta web con la ficha del mostrador"

// PrefijoDeLaQueSale es el comienzo de lo que anota la bitácora en la ficha
// que sale al unir dos (clientes.UnirFichas), con {"queda": id} en el
// detalle.
const PrefijoDeLaQueSale = "Unió esta ficha con «"

// UnidaA es la ficha a la que se unió `cliente` (al unir dos fichas o al
// vincular su cuenta web con otra), o nil. Si esa también se unió después,
// sigue hasta la última activa (como mucho unas vueltas).
func UnidaA(ctx context.Context, db Consultor, cliente string) (*string, error) {
	actual := cliente
	var destino *string
	for range 5 {
		var d string
		err := db.QueryRow(ctx, `SELECT coalesce(
			  (SELECT detalle::jsonb ->> 'queda' FROM audit_log
			   WHERE entidad = 'cliente' AND entidad_id = $1 AND descripcion LIKE $2 || '%'
			   ORDER BY created_at DESC LIMIT 1),
			  (SELECT entidad_id FROM audit_log
			   WHERE entidad = 'cliente' AND descripcion = $3 AND detalle LIKE '%"cuentaWebId":"' || $1 || '"%'
			   ORDER BY created_at DESC LIMIT 1), '')`, actual, PrefijoDeLaQueSale, DescripcionDeVinculo).Scan(&d)
		if err != nil {
			return nil, err
		}
		if d == "" || d == actual {
			break
		}
		destino, actual = &d, d
		var activa bool
		if err := db.QueryRow(ctx, `SELECT active FROM customers WHERE id::text = $1`, d).Scan(&activa); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		} else if activa {
			break
		}
	}
	return destino, nil
}

// EnUso devuelve ErrApagada si la ficha existe y está apagada. Sin ficha
// (nil o vacía) no dice nada: es una venta sin cliente. Una que no existe
// tampoco: de eso se encarga la clave foránea de quien la usa.
func EnUso(ctx context.Context, db Consultor, cliente *string) error {
	if cliente == nil || *cliente == "" || !plataforma.UUIDValido(*cliente) {
		return nil
	}
	var activa bool
	err := db.QueryRow(ctx, `SELECT active FROM customers WHERE id = $1`, *cliente).Scan(&activa)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if !activa {
		return ErrApagada
	}
	return nil
}
