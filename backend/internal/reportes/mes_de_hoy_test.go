package reportes

import (
	"testing"
	"time"
)

// A las 22 del último día del mes, en UTC ya es el mes siguiente: el Cierre,
// la Ganancia y la posición de IVA abrían en un mes vacío (tres meses
// simulados, docs/tres-meses-simulados.md).
func TestElCierreAbreEnElMesDeHoy(t *testing.T) {
	noche := time.Date(2026, 8, 31, 22, 0, 0, 0, Argentina)
	if p := PeriodoDelCierre("", noche); p.Clave != "2026-08" {
		t.Errorf("el cierre de las 22 del 31/8 abre en %s", p.Clave)
	}
	if p := PeriodoDelCierre("2026-09", noche); p.Clave != "2026-09" {
		t.Errorf("el mes pedido manda: %s", p.Clave)
	}
}
