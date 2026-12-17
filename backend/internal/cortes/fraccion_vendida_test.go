package cortes

import (
	"strings"
	"testing"
	"time"
)

// Coherencia del 17/12/2026: el corte guarda qué se vendió de cada placa y
// el archivo PTX lo lleva en la INFORMATION de la placa, sin cambiar el
// formato (un texto libre que la máquina muestra).
func TestResumenDeFraccionesPtx(t *testing.T) {
	casos := map[string][]string{
		"":                                     nil,
		"SE VENDE 1 ENTERA":                    {"entera"},
		"SE VENDE 2 ENTERAS + 1 x 1/4 EN CRUZ": {"entera", "1/4-cruz", "entera"},
		"SE VENDE 2 x 1/2 A LO LARGO":          {"1/2-largo", "1/2-largo"},
		"SE VENDE 1 x 1/3 AL ANCHO":            {"1/3-ancho"},
	}
	for want, claves := range casos {
		if got := ResumenDeFraccionesPtx(claves); got != want {
			t.Errorf("%v: %q, quería %q", claves, got, want)
		}
	}
}

func TestElPtxLlevaLaFraccionVendida(t *testing.T) {
	sierra := 4.0
	plano := CalcularPlano(DatosDelPlano{PlacaLargo: 2440, PlacaAncho: 1220, AnchoSierra: &sierra,
		Piezas: []PiezaAcortar{{LargoMm: 600, AnchoMm: 300, Cantidad: 3}}})
	hoja, err := ArmarHojaDeCorte(plano)
	if err != nil {
		t.Fatal(err)
	}
	trabajo := TrabajoParaPtx{Numero: "CRT-9", Cliente: "Juan", Material: "Fenólico 18mm", CreatedAt: time.Now(),
		Piezas: []PiezaPtx{{LargoMm: 600, AnchoMm: 300, Cantidad: 3}}}
	sin := ArmarPtx(trabajo, hoja)
	trabajo.Fracciones = []string{"1/4-cruz"}
	con := ArmarPtx(trabajo, hoja)
	tablero := func(ptx string) string {
		for _, l := range strings.Split(ptx, "\n") {
			if strings.HasPrefix(l, "BOARDS,") {
				return l
			}
		}
		return ""
	}
	if !strings.Contains(tablero(con), ",SE VENDE 1 x 1/4 EN CRUZ,") {
		t.Fatalf("BOARDS sin la fracción: %s", tablero(con))
	}
	// Los mismos campos: solo cambia el texto de INFORMATION.
	if strings.Count(tablero(con), ",") != strings.Count(tablero(sin), ",") ||
		strings.Replace(con, "SE VENDE 1 x 1/4 EN CRUZ", "", 1) != sin {
		t.Fatalf("el PTX cambió más que la INFORMATION:\n%s\n%s", tablero(sin), tablero(con))
	}
}
