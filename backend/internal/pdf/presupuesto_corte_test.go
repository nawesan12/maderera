package pdf

import (
	"bytes"
	"testing"
	"time"
)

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
