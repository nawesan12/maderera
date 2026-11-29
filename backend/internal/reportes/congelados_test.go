package reportes

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// Cerrado el mes, sus asientos quedan como estaban al cerrarlo aunque
// después algo los mueva (un dato cargado por debajo de los candados); el
// CSV del estudio es el mismo. Reabierto, se vuelven a calcular (00471).
func TestLosAsientosDeUnMesCerradoNoCambian(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", "admin")
	cerrar := func(cerrado bool) {
		t.Helper()
		b, _ := json.Marshal(map[string]any{"periodo": "2026-09", "cerrado": cerrado, "motivo": "Faltaba un gasto"})
		req, _ := http.NewRequest("POST", e.u+"cierre/cerrado", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		resp, err := adm.Do(req)
		if err != nil || resp.StatusCode != 200 {
			t.Fatalf("cerrar %v: %v %v", cerrado, err, resp)
		}
		resp.Body.Close()
	}
	e.exec(t, `insert into expenses (fecha, descripcion, importe, medio, circuito) values ('2026-09-03', 'Flete de septiembre', 200, 'efectivo', 'blanco')`)

	cerrar(true)
	_, antes, _ := pedir(t, adm, e.u+"cierre/asientos-csv?periodo=2026-09")

	// Por debajo de los candados, como haría un cambio de regla.
	e.exec(t, `alter table expenses disable trigger mes_cerrado_gastos`)
	e.exec(t, `insert into expenses (fecha, descripcion, importe, medio, circuito) values ('2026-09-04', 'Gasto que llegó tarde', 300, 'efectivo', 'blanco')`)
	e.exec(t, `alter table expenses enable trigger mes_cerrado_gastos`)

	_, despues, _ := pedir(t, adm, e.u+"cierre/asientos-csv?periodo=2026-09")
	if despues != antes || strings.Contains(despues, "llegó tarde") {
		t.Fatalf("el CSV de un mes cerrado cambió:\n%s\n---\n%s", antes, despues)
	}
	if !strings.Contains(antes, "Flete de septiembre") {
		t.Fatalf("el gasto del mes está: %s", antes)
	}

	cerrar(false)
	if _, reabierto, _ := pedir(t, adm, e.u+"cierre/asientos-csv?periodo=2026-09"); !strings.Contains(reabierto, "llegó tarde") {
		t.Fatalf("reabierto se recalcula: %s", reabierto)
	}
}
