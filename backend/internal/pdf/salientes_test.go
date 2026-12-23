package pdf

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"
)

// Los papeles que le llegan a la gente (docs/lo-que-sale-hacia-afuera.md),
// armados por Go con los datos de cada caso golden más el presupuesto de
// corte y la orden de pago, que no tienen golden. Falla si el texto del PDF
// trae algo sin reemplazar («undefined», «NaN», «null», «{{», «%!»), un
// importe negativo con el signo después del peso o un acento roto (el «?»
// o el «Ã» de una codificación mal hecha). Con MJBJ_SALIENTES=<carpeta>
// escribe un PDF de cada documento para mirarlo.

var reRotoEnPDF = regexp.MustCompile(`\bundefined\b|\bNaN\b|\bnull\b|\{\{|%!|<nil>|\$ -|Ã|Â|�`)

func pdfsSalientes(t *testing.T) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	docs, err := os.ReadDir(dirGolden)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range docs {
		if !d.IsDir() {
			continue
		}
		gen := generadores[d.Name()]
		casos, _ := filepath.Glob(filepath.Join(dirGolden, d.Name(), "*.json"))
		sort.Strings(casos)
		for _, c := range casos {
			crudo, err := os.ReadFile(c)
			if err != nil {
				t.Fatal(err)
			}
			var caso casoGolden
			if err := json.Unmarshal(crudo, &caso); err != nil {
				t.Fatal(err)
			}
			b, err := gen(caso.Datos, caso.Ahora)
			if err != nil {
				t.Fatalf("%s: %v", c, err)
			}
			out[d.Name()+"-"+strings.TrimSuffix(filepath.Base(c), ".json")] = b
		}
	}
	ahora := time.Date(2026, 12, 22, 13, 0, 0, 0, time.UTC)
	piezas := []PiezaDelPresupuesto{
		{Nombre: "Lateral", LargoMm: 720, AnchoMm: 560, Cantidad: 2, CantoLargo: 1, Veta: true},
		{Nombre: "Estante", LargoMm: 764, AnchoMm: 540, Cantidad: 3, CantoLargo: 1},
		{Nombre: "Techo y piso", LargoMm: 800, AnchoMm: 560, Cantidad: 2, CantoLargo: 1},
	}
	placa := PlacaDelPresupuesto{Que: "Media placa", Largo: 1830, Ancho: 1300, Precio: 62500, Pasadas: 6,
		Piezas: []PiezaDibujada{{X: 0, Y: 0, Ancho: 720, Alto: 560, Indice: 0, Rotulo: "720×560"}, {X: 724, Y: 0, Ancho: 720, Alto: 560, Indice: 0, Rotulo: "720×560"},
			{X: 0, Y: 564, Ancho: 764, Alto: 540, Indice: 1, Rotulo: "764×540"}}}
	g := GrupoDelPresupuesto{Material: "Melamina Blanca — 2600 × 1830 mm — 18mm", Tapacanto: "PVC blanco 22 mm", Piezas: piezas,
		Placas: []PlacaDelPresupuesto{placa}, SubtotalMaterial: 62500, Pasadas: 6, PrecioPorPasada: 1320,
		SubtotalCorte: 7920, MetrosCanto: 5.6, PrecioPorMetro: 1095.61, SubtotalCanto: 6135.42, Total: 76555.42}
	b, err := PresupuestoDeCorte(DatosPresupuestoDeCorte{Codigo: "K7M2Q9PX", Enlace: "https://mjbj.com.ar/corte/c/k7m2q9px",
		Grupos: []GrupoDelPresupuesto{g}, Total: 76555.42, ConIva: true, Sucursal: "Aserradero (Diagonal Canosa 61, Mar del Plata · 223 506-0817)"}, ahora)
	if err != nil {
		t.Fatal(err)
	}
	out["presupuesto-de-corte"] = b
	b, err = OrdenDePago(DatosOrdenDePago{Fecha: ahora, Total: 1231250, Neto: 1231250, Referencia: "OP-0087",
		Proveedor: struct{ Nombre, RazonSocial, Cuit string }{"Egger Argentina", "Egger Argentina S.A.", "30-71234567-8"},
		Medios:    []MedioDeLaOrden{{Medio: "Transferencia", Detalle: "Banco Provincia · CBU terminado en 4411", Importe: 1231250}}})
	if err != nil {
		t.Fatal(err)
	}
	out["orden-de-pago"] = b
	return out
}

func TestLosPapelesNoTraenNadaRoto(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("falta pdftotext (brew install poppler)")
	}
	todos := pdfsSalientes(t)
	dir := os.Getenv("MJBJ_SALIENTES")
	nombres := make([]string, 0, len(todos))
	for n := range todos {
		nombres = append(nombres, n)
	}
	sort.Strings(nombres)
	for _, n := range nombres {
		texto := textoDelPDF(t, todos[n])
		if m := reRotoEnPDF.FindString(texto); m != "" {
			i := strings.Index(texto, m)
			desde, hasta := max(0, i-60), min(len(texto), i+60)
			t.Errorf("%s: %q en «%s»", n, m, strings.Join(strings.Fields(texto[desde:hasta]), " "))
		}
		if dir != "" {
			_ = os.MkdirAll(dir, 0o755)
			if err := os.WriteFile(filepath.Join(dir, n+".pdf"), todos[n], 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}
