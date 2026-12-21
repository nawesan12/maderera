package fiscal

import (
	"context"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/formato"
)

// El monto desde el que una factura B a consumidor final tiene que
// identificar al comprador (DNI o CUIT). ARCA rechaza la que llega sin
// documento, y un rechazo traba la serie entera: por eso se mira antes de
// numerar, no al pedir el CAE.
//
// Va con su vigencia: cuando ARCA lo suba se agrega un renglón, y los
// comprobantes con fecha anterior siguen con el monto de su día. Es sobre el
// total con impuestos (ImpTotal), que es lo que ARCA compara.
//
// Hoy: $10.000.000, RG 5700/2025. Es el de arranque: desde los casos de la
// tercera tanda (45) el monto vigente se cambia sin programador en ARCA e
// impuestos (site_settings, ClaveUmbral) y lo leen la emisión y el
// mostrador (UmbralVigente). **Lo confirma el contador**
// (docs/CONTADOR-SIN-CAE.md): si ARCA lo sube, se cambia desde la pantalla.
// lib/fiscal/umbral.ts tiene el mismo de arranque (tests/umbral-b.test.ts).
var umbralesIdentificacion = []struct {
	desde time.Time
	monto float64
}{
	{time.Time{}, 10_000_000},
}

// MontoIdentificarConsumidorFinal es el umbral vigente en esa fecha.
func MontoIdentificarConsumidorFinal(fecha time.Time) float64 {
	monto := umbralesIdentificacion[0].monto
	for _, u := range umbralesIdentificacion {
		if !fecha.Before(u.desde) {
			monto = u.monto
		}
	}
	return monto
}

// ClaveUmbral es la fila de site_settings con el monto vigente.
const ClaveUmbral = "monto_identificar_consumidor_final"

// Los bordes de lo que se acepta guardar: menos de un millón o más de mil
// millones es un cero de más o de menos, no una resolución de ARCA.
const (
	UmbralMinimo = 1_000_000
	UmbralMaximo = 1_000_000_000
)

// ParsearUmbral lee el monto como lo escribe una persona («10.000.000»,
// «$ 12000000», «10000000,00») y dice si está entre los bordes.
func ParsearUmbral(texto string) (float64, bool) {
	t := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(texto), "$"))
	if i := strings.LastIndex(t, ","); i >= 0 && len(t)-i <= 3 {
		t = t[:i]
	}
	t = strings.NewReplacer(".", "", " ", "", "\u00a0", "").Replace(t)
	n, err := strconv.ParseInt(t, 10, 64)
	if err != nil || n < UmbralMinimo || n > UmbralMaximo {
		return 0, false
	}
	return float64(n), true
}

// Consultador es un pool o una transacción.
type Consultador interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// UmbralVigente es el monto guardado en ARCA e impuestos, o el de arranque
// de esa fecha si nadie lo cambió (o lo guardado no se entiende).
func UmbralVigente(ctx context.Context, c Consultador, fecha time.Time) (float64, error) {
	var valor string
	err := c.QueryRow(ctx, `SELECT valor FROM site_settings WHERE clave = $1`, ClaveUmbral).Scan(&valor)
	if errors.Is(err, pgx.ErrNoRows) {
		return MontoIdentificarConsumidorFinal(fecha), nil
	}
	if err != nil {
		return 0, err
	}
	if n, ok := ParsearUmbral(valor); ok && !math.IsNaN(n) {
		return n, nil
	}
	return MontoIdentificarConsumidorFinal(fecha), nil
}

// FaltaIdentificarComprador es el motivo para no numerar una B sin documento
// que llega al umbral de arranque de esa fecha, o "" si se puede. La
// emisión usa FaltaIdentificarDesde con el vigente (UmbralVigente).
func FaltaIdentificarComprador(tipo string, total float64, cuit *string, fecha time.Time) string {
	return FaltaIdentificarDesde(tipo, total, cuit, MontoIdentificarConsumidorFinal(fecha))
}

// FaltaIdentificarDesde es FaltaIdentificarComprador con el umbral dado.
func FaltaIdentificarDesde(tipo string, total float64, cuit *string, umbral float64) string {
	if LetraDe(tipo) != "B" {
		return ""
	}
	if total < umbral {
		return ""
	}
	if tipoDoc, _ := DocumentoReceptor(cuit); tipoDoc != DocConsumidorFinal {
		return ""
	}
	return "Desde " + formato.MonedaEntera(umbral) + " hay que cargar el DNI o CUIT del comprador."
}
