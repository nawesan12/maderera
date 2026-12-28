package cobros

import (
	"strings"
	"testing"
	"time"
)

// E-21: la cartera en la planilla del contador, con el estado como lo dice
// la pantalla, la razón social del cliente y el total.
func TestPlanillaDeCheques(t *testing.T) {
	banco, cliente, razon, prov := "Galicia", "Roberto Fernández", "RF Construcciones SRL", "Maderas del Sur"
	pago := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	csv := PlanillaDeCheques([]ChequeListado{
		{Sentido: "recibido", Tipo: "fisico", Numero: "00012345", Banco: &banco, FechaPago: pago, Importe: 150000.5, Estado: "cartera", Cliente: &cliente, ClienteRazonSocial: &razon},
		{Sentido: "entregado", Tipo: "echeq", Numero: "778", FechaPago: pago, Importe: 49999.5, Estado: "entregado", Proveedor: &prov},
	})
	filas := strings.Split(strings.TrimLeft(csv, string(rune(0xFEFF))), "\r\n")
	if !strings.HasPrefix(filas[0], `"Sentido";"Tipo";"Número"`) {
		t.Fatalf("encabezado: %q", filas[0])
	}
	if want := `"Recibido";"Papel";"00012345";"Galicia";"";"RF Construcciones SRL";30/12/2026;150000,50;"En cartera";"";""`; filas[1] != want {
		t.Errorf("fila 1:\n%s\n%s", filas[1], want)
	}
	if !strings.Contains(filas[2], `"Entregado";"e-Cheq";"778"`) || !strings.Contains(filas[2], `"Maderas del Sur"`) {
		t.Errorf("fila 2: %q", filas[2])
	}
	if !strings.HasPrefix(filas[3], `"Total"`) || !strings.Contains(filas[3], "200000,00") {
		t.Errorf("total: %q", filas[3])
	}
}
