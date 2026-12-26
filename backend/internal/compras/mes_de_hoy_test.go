package compras

import (
	"testing"
	"time"

	"mjbj/internal/fiscal"
)

// A las 22 del último día del mes, en UTC ya es el mes siguiente: el libro
// IVA compras abría en un mes vacío y el de ventas en el de hoy (tres meses
// simulados, docs/tres-meses-simulados.md).
func TestElLibroDeComprasAbreEnElMesDeHoy(t *testing.T) {
	noche := time.Date(2026, 8, 31, 22, 0, 0, 0, fiscal.Argentina)
	if p := LeerPeriodoMensual("", noche); p.Clave != "2026-08" {
		t.Errorf("el libro de las 22 del 31/8 abre en %s", p.Clave)
	}
}
