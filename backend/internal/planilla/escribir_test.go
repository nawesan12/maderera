package planilla

import (
	"strings"
	"testing"
	"time"

	"mjbj/internal/csvexcel"
)

// El .xlsx dice lo mismo que el CSV del que sale: el encabezado, el texto
// (sin el apóstrofo anti fórmula), los números como números y las fechas
// como fechas. Se lee con el lector de planillas del sistema.
func TestXlsxDesdeCsv(t *testing.T) {
	f := time.Date(2026, 10, 5, 15, 0, 0, 0, time.UTC)
	csv := csvexcel.ArmarCsv([]string{"Fecha", "Cuenta", "Concepto", "Debe"},
		[][]string{
			{csvexcel.FechaCsv(&f), csvexcel.Texto("1.1.03"), csvexcel.Texto(`=Venta "A" 0003-00000001`), csvexcel.NumeroCsv(1234567.5, 2)},
			{csvexcel.FechaCsv(&f), csvexcel.Texto("0003"), csvexcel.Texto("Pago & cobro <x>"), csvexcel.NumeroCsv(-21000, 2)},
		}, []string{"", csvexcel.Texto("Total"), "", csvexcel.NumeroCsv(1213567.5, 2)})
	b, err := XlsxDesdeCsv(csv, "Asientos 2026-10")
	if err != nil {
		t.Fatal(err)
	}
	filas, hoja, err := LeerXlsx(b)
	if err != nil {
		t.Fatal(err)
	}
	if hoja != "Asientos 2026-10" {
		t.Errorf("hoja: %q", hoja)
	}
	got := []string{}
	for _, f := range filas {
		got = append(got, strings.Join(f, "|"))
	}
	want := []string{
		"Fecha|Cuenta|Concepto|Debe",
		`2026-10-05T00:00:00.000Z|1.1.03|=Venta "A" 0003-00000001|1234567.5`,
		"2026-10-05T00:00:00.000Z|0003|Pago & cobro <x>|-21000",
		"|Total||1213567.5",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("filas:\n%s\nquiero:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestColumna(t *testing.T) {
	for j, quiero := range map[int]string{0: "A", 25: "Z", 26: "AA", 27: "AB", 701: "ZZ", 702: "AAA"} {
		if c := columna(j); c != quiero {
			t.Errorf("%d: %s, quiero %s", j, c, quiero)
		}
	}
}
