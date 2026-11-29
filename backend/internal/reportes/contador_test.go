package reportes

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"mjbj/internal/planilla"
)

// El contador ve solo el circuito blanco (repasada contable, decisión de
// Nahuel del 25/11): ni los avisos del B, ni sus asientos, ni lo vendido o el
// resultado, que mezclan los dos. El filtro está en Go, no en la pantalla.
// Cierra el mes, pero no lo reabre.
func TestElContadorNoVeElB(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", "admin")
	cont := e.staff(t, "contador@prueba.test", "contador")

	// Un recibo partido (lo de más va al B) y un gasto marcado en negro.
	cons := e.id(t, `insert into customers (nombre) values ('Constructora') returning id`)
	e.exec(t, `insert into invoices (tipo, punto_venta, numero, receptor_nombre, neto, iva21, iva105, iva27, tributos, total, estado,
		fecha_emision, created_at, customer_id) values ('factura_a', 15, 9, 'Constructora', 623966.94, 131033.06, 0, 0, 0, 755000, 'emitida',
		'2026-09-05T15:00:00Z', '2026-09-05T15:00:00Z', $1)`, cons)
	e.recibir(t, &cons, "REC-0040", "2026-09-06T15:00:00Z", [2]any{"transferencia", 500000.0}, [2]any{"efectivo", 268000.0})
	e.exec(t, `insert into expenses (fecha, descripcion, importe, medio, circuito) values ('2026-09-03', 'Changa', 9000, 'efectivo', 'negro'),
		('2026-09-03', 'Flete', 200, 'efectivo', 'blanco')`)

	_, cuerpo, _ := pedir(t, adm, e.u+"cierre/pendientes?periodo=2026-09")
	if _, ok := pendientesDe(t, cuerpo)["recibos-partidos"]; !ok {
		t.Fatalf("el admin ve el recibo partido: %s", cuerpo)
	}
	_, cuerpo, _ = pedir(t, cont, e.u+"cierre/pendientes?periodo=2026-09")
	for clave := range pendientesDe(t, cuerpo) {
		if soloDelDueno[clave] {
			t.Fatalf("el contador ve %s: %s", clave, cuerpo)
		}
	}

	var asientos []Asiento
	_, cuerpo, _ = pedir(t, cont, e.u+"cierre/asientos?periodo=2026-09&circuito=negro")
	if err := json.Unmarshal([]byte(cuerpo), &asientos); err != nil {
		t.Fatal(cuerpo)
	}
	for _, a := range asientos {
		if a.Circuito == CircuitoNegro {
			t.Fatalf("el contador recibe un asiento del B: %+v", a)
		}
	}
	if strings.Contains(cuerpo, "Changa") {
		t.Fatalf("el gasto en negro llega al contador: %s", cuerpo)
	}
	if st, _, _ := pedir(t, cont, e.u+"cierre/asientos-csv?periodo=2026-09&circuito=negro"); st != 403 {
		t.Fatalf("el CSV del B al contador: %d", st)
	}
	if st, _, _ := pedir(t, adm, e.u+"cierre/asientos-csv?periodo=2026-09&circuito=negro"); st != 200 {
		t.Fatalf("el CSV del B al admin: %d", st)
	}

	// Los deudores: sin la columna del circuito ni la antigüedad, que la
	// mezcla (la columna se llamaba «B», «Sin factura»…, según la regla).
	_, csvAdmin, _ := pedir(t, adm, e.u+"contador/deudores-csv")
	_, csvCont, _ := pedir(t, cont, e.u+"contador/deudores-csv")
	encabezado := func(csv string) []string {
		return strings.Split(strings.TrimSpace(strings.SplitN(strings.TrimPrefix(csv, "\ufeff"), "\n", 2)[0]), ";")
	}
	if n := len(encabezado(csvAdmin)); n != 15 {
		t.Fatalf("el admin baja las 15 columnas: %d %v", n, encabezado(csvAdmin))
	}
	if h := encabezado(csvCont); len(h) != 9 || h[len(h)-1] != `"Anticipos (2.1.06)"` {
		t.Fatalf("el contador baja sin el B: %v", h)
	}

	// En Excel (entrega A): el mismo archivo, que se abre sin importar nada.
	st, cuerpo, cab := pedir(t, cont, e.u+"cierre/asientos-csv?periodo=2026-09&formato=xlsx")
	if st != 200 || !strings.Contains(cab.Get("Content-Disposition"), "asientos-2026-09.xlsx") {
		t.Fatalf("asientos en Excel: %d %v", st, cab)
	}
	if filas, _, err := planilla.LeerXlsx([]byte(cuerpo)); err != nil || len(filas) < 2 {
		t.Fatalf("el Excel no se lee: %v %d", err, len(filas))
	}
	if st, cuerpo, _ := pedir(t, cont, e.u+"contador/deudores-csv?formato=xlsx"); st != 200 || !strings.HasPrefix(cuerpo, "PK") {
		t.Fatalf("deudores en Excel: %d", st)
	}

	var resumen ResumenDelMes
	_, cuerpo, _ = pedir(t, cont, e.u+"cierre/resumen?periodo=2026-09")
	if err := json.Unmarshal([]byte(cuerpo), &resumen); err != nil {
		t.Fatal(cuerpo)
	}
	if resumen.GastosB.Total != 0 || resumen.Vendido.Total != 0 || resumen.Resultado.Actual.Gastos != 0 {
		t.Fatalf("el resumen del contador trae lo del B: %s", cuerpo)
	}
	if resumen.Gastos.Total != 200 {
		t.Fatalf("el gasto del estudio sí: %s", cuerpo)
	}

	cerrar := func(c *http.Client, cerrado bool) int {
		t.Helper()
		b, _ := json.Marshal(map[string]any{"periodo": "2026-09", "cerrado": cerrado, "motivo": "Faltaba una factura"})
		req, _ := http.NewRequest("POST", e.u+"cierre/cerrado", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if st := cerrar(cont, true); st != 200 {
		t.Fatalf("el contador cierra: %d", st)
	}
	if st := cerrar(cont, false); st != 403 {
		t.Fatalf("el contador no reabre: %d", st)
	}
	if st := cerrar(adm, false); st != 200 {
		t.Fatalf("el admin reabre: %d", st)
	}
}
