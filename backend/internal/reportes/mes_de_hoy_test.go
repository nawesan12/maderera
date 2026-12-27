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
	// Un valor a medias o malo completa con el mes argentino, no el de UTC.
	for _, v := range []string{"2026", "2026-xx", "xx", "2026-"} {
		if p := PeriodoDelCierre(v, noche); p.Clave != "2026-08" {
			t.Errorf("con %q, el cierre de las 22 del 31/8 abre en %s", v, p.Clave)
		}
	}
	// Y el año: a las 22 del 31/12 en UTC ya es el año siguiente.
	if p := PeriodoDelCierre("xx", time.Date(2026, 12, 31, 22, 0, 0, 0, Argentina)); p.Clave != "2026-12" {
		t.Errorf("el 31/12 a las 22 abre en %s", p.Clave)
	}
}
