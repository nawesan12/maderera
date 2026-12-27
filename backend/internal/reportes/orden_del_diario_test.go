package reportes

import (
	"context"
	"strings"
	"testing"
	"time"
)

// Dos gastos del mismo día salían en cualquier orden (ORDER BY la fecha,
// que es el día): al armar de nuevo un mes cerrado los asientos cambiaban de
// número y el CSV ya no era el congelado (tres meses simulados). Ahora,
// dentro del día, por cómo se cargaron; lo mismo las facturas de compra.
func TestLosGastosDelMismoDiaVanEnElOrdenEnQueSeCargaron(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	// El que se cargó primero queda físicamente segundo en la tabla.
	e.exec(t, `insert into expenses (fecha, categoria, descripcion, importe, medio, created_at) values
		('2026-10-05T00:00:00Z', 'flete', 'Segundo', 15000, 'transferencia', '2026-10-05T15:00:00Z'),
		('2026-10-05T00:00:00Z', 'mantenimiento', 'Primero', 24000, 'transferencia', '2026-10-05T13:00:00Z')`)
	p := PeriodoDelCierre("2026-10", time.Date(2026, 11, 5, 12, 0, 0, 0, Argentina))
	a, err := e.s.AsientosDelPeriodo(ctx, p.Desde, p.Hasta)
	if err != nil {
		t.Fatal(err)
	}
	var orden []string
	for _, x := range a {
		if strings.Contains(x.Concepto, "Primero") {
			orden = append(orden, "Primero")
		}
		if strings.Contains(x.Concepto, "Segundo") {
			orden = append(orden, "Segundo")
		}
	}
	if strings.Join(orden, ",") != "Primero,Segundo" {
		t.Errorf("el diario los pone %v", orden)
	}
}
