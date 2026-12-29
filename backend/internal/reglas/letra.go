package reglas

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/fiscal"
)

// LetraPara es la letra que sale a un receptor con esa condición frente al
// IVA: la condición del emisor (configuracion_fiscal; sin cargar, inscripto)
// y la regla factura_al_monotributista. La usan el checkout (qué factura le
// va a llegar), el panel y el correo del pedido, para decir lo mismo que la
// emisión (facturacion.letraPara).
func LetraPara(ctx context.Context, c Consultador, receptor string) (string, error) {
	emisor := fiscal.ResponsableInscripto
	err := c.QueryRow(ctx, `SELECT condicion_iva::text FROM configuracion_fiscal LIMIT 1`).Scan(&emisor)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	regla, err := Valor(ctx, c, FacturaAlMonotributista)
	if err != nil {
		return "", err
	}
	return fiscal.LetraConRegla(emisor, receptor, regla), nil
}
