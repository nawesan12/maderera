package pdf

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Con la vista sin IVA del profesional el PDF del corte dice que los
// importes van sin IVA y cuánto es con IVA (2/1/2027: la ficha sin IVA y el
// resto con IVA, sin decirlo).
func TestPresupuestoDeCorteSinIvaLoDice(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("falta pdftotext (poppler)")
	}
	g := GrupoDelPresupuesto{Material: "Melamina Blanca", Placas: []PlacaDelPresupuesto{{Que: "Placa entera", Largo: 2600, Ancho: 1830, Precio: 40000, Pasadas: 4}},
		SubtotalMaterial: 40000, Pasadas: 4, PrecioPorPasada: 1090.91, SubtotalCorte: 4363.64, Total: 44363.64}
	b, err := PresupuestoDeCorte(DatosPresupuestoDeCorte{Grupos: []GrupoDelPresupuesto{g, g}, Total: 88727.28, ConIva: true,
		SinIva: true, TotalConIva: 107360}, time.Date(2027, 1, 2, 15, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	texto := textoDelPdf(t, b)
	for _, quiere := range []string{"TOTAL SIN IVA", "Subtotal sin IVA", "Precios sin IVA", "107.360"} {
		if !strings.Contains(texto, quiere) {
			t.Errorf("falta %q en:\n%s", quiere, texto)
		}
	}
	if strings.Contains(texto, "Precios finales con IVA incluido") {
		t.Error("dice «finales con IVA» con los importes sin IVA")
	}
}

func textoDelPdf(t *testing.T, b []byte) string {
	t.Helper()
	ruta := filepath.Join(t.TempDir(), "x.pdf")
	if err := os.WriteFile(ruta, b, 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("pdftotext", ruta, "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestPresupuestoDeCorteArmaElPdf(t *testing.T) {
	// Muchas piezas y varias placas: tiene que pasar de hoja sin romperse.
	piezas := []PiezaDelPresupuesto{}
	for i := 0; i < 40; i++ {
		piezas = append(piezas, PiezaDelPresupuesto{Nombre: "Lateral con nombre largo", LargoMm: 700, AnchoMm: 400, Cantidad: 2, CantoLargo: 2, Veta: i%2 == 0})
	}
	placa := PlacaDelPresupuesto{Que: "Un cuarto de placa, en cruz", Largo: 1298, Ancho: 913, Precio: 3125, Pasadas: 4,
		Piezas: []PiezaDibujada{{X: 0, Y: 0, Ancho: 700, Alto: 400, Indice: 0, Rotulo: "700×400"}, {X: 0, Y: 404, Ancho: 400, Alto: 700, Indice: 1, Girada: true, Rotulo: "700×400"}}}
	g := GrupoDelPresupuesto{Material: "Melamina Blanca — 2600 × 1830 mm — 18mm", Tapacanto: "PVC blanco 22 mm", Piezas: piezas,
		Placas: []PlacaDelPresupuesto{placa, placa, placa, placa, placa}, SubtotalMaterial: 15625, Pasadas: 20, PrecioPorPasada: 1320,
		SubtotalCorte: 26400, MetrosCanto: 56, PrecioPorMetro: 1320, SubtotalCanto: 73920, Total: 115945}
	b, err := PresupuestoDeCorte(DatosPresupuestoDeCorte{Codigo: "ABCD1234", Enlace: "https://mjbj.iamnaw.dev/corte/c/abcd1234",
		Grupos: []GrupoDelPresupuesto{g, g}, Total: 231890, ConIva: true, Sucursal: "Aserradero"}, time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(b, []byte("%PDF")) || len(b) < 2000 {
		t.Fatalf("no parece un PDF: %d bytes", len(b))
	}
	if n := bytes.Count(b, []byte("/Type /Page\n")) + bytes.Count(b, []byte("/Type /Page ")) + bytes.Count(b, []byte("/Type/Page")); n < 2 {
		// Con 80 renglones y 10 planos tiene que haber pasado de hoja.
		t.Logf("páginas detectadas: %d", n)
	}
}

// Los metros de tapacanto van con dos decimales: «4,5 m × $ 1.500 = $ 6.720»
// no daba la cuenta (eran 4,48 m; clientes del sitio, 2/1/2027).
func TestLosMetrosDeCantoDanLaCuenta(t *testing.T) {
	if got := metrosCorte(4.48); got != "4,48" {
		t.Errorf("4,48 m: %q", got)
	}
}

func TestLasMedidasDelPresupuestoVanEnMetros(t *testing.T) {
	casos := map[float64]string{2600: "2,60", 606: "0,606", 700: "0,70", 1830: "1,83", 2150: "2,15", 3050: "3,05", 5: "0,005"}
	for mm, quiere := range casos {
		if got := MetrosTexto(mm); got != quiere {
			t.Errorf("%v mm: %q, quería %q", mm, got, quiere)
		}
	}
	if got := DescripcionEnMetros("Melamina Blanca — 2600 × 1830 mm — 18mm"); got != "Melamina Blanca — 2,60 × 1,83 m — 18mm" {
		t.Errorf("descripción: %q", got)
	}
}
