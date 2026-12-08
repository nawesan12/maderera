package cortes

import (
	"math"
	"testing"
)

func TestFactorDeFraccionEsLaParteMasVeinticincoPorCiento(t *testing.T) {
	// Con una placa de $10.000 (la tabla que eligió Nahuel el 8/12/2026).
	casos := map[float64]float64{1.0 / 2: 6250, 1.0 / 3: 4166.67, 2.0 / 3: 8333.33, 1.0 / 4: 3125, 3.0 / 4: 9375, 1: 10000}
	for parte, quiere := range casos {
		if got := redondear(10000 * FactorDeFraccion(parte, 62.5)); math.Abs(got-quiere) > 0.01 {
			t.Errorf("parte %.3f: %.2f, quería %.2f", parte, got, quiere)
		}
	}
}

func TestLasMedidasDescuentanLaSierra(t *testing.T) {
	if got := tramo(1830, 4, 3, 1); got != 607 {
		t.Errorf("un tercio de 1830: %v", got)
	}
	if got := tramo(1830, 4, 3, 2); got != 1219 {
		t.Errorf("dos tercios de 1830: %v", got)
	}
	if got := tramo(2440, 4, 2, 1); got != 1218 {
		t.Errorf("media de 2440: %v", got)
	}
	fs := FraccionesDe(2440, 1220, 4, 62.5, []string{"1/4"})
	claves := []string{}
	for _, f := range fs {
		claves = append(claves, f.Clave)
	}
	if len(fs) != 3 || fs[2].Clave != "1/4-cruz" || fs[2].Largo != 1218 || fs[2].Ancho != 608 {
		t.Fatalf("los cuartos: %v %+v", claves, fs)
	}
}

func compraDe(piezas []PiezaAcortar, fracciones []string) Compra {
	_, c := ArmarCompra(DatosDeCompra{Piezas: piezas, PlacaLargo: 2440, PlacaAncho: 1220, AnchoSierra: 4,
		Fracciones: fracciones, PctMedia: 62.5, PrecioPorPlaca: 10000, PrecioPorPasada: 1320, PrecioPorMetroCanto: 1320})
	return c
}

func TestLaMediaDelProductoMarcaLaProporcion(t *testing.T) {
	// Con la media cargada al 50 % (sin recargo), el cuarto es un cuarto.
	if got := FactorDeFraccion(0.25, 50); got != 0.25 {
		t.Errorf("con la media al 50 %%, el cuarto: %v", got)
	}
	// Sin dato, la de la clienta: 62,5 %.
	if got := FactorDeFraccion(0.5, 0); got != 0.625 {
		t.Errorf("sin dato, la media: %v", got)
	}
	// Nunca más que la entera.
	if got := FactorDeFraccion(0.75, 90); got != 1 {
		t.Errorf("tres cuartos con la media al 90 %%: %v", got)
	}
}

func TestUnaPiezaChicaCompraUnCuarto(t *testing.T) {
	c := compraDe([]PiezaAcortar{{LargoMm: 500, AnchoMm: 400, Cantidad: 1}}, FraccionesQueSeVenden)
	if len(c.Placas) != 1 || c.Placas[0].Fraccion.Parte != 0.25 {
		t.Fatalf("quería un cuarto: %+v", c.Placas)
	}
	p := c.Placas[0]
	if p.Precio != 3125 || c.SubtotalMaterial != 3125 {
		t.Errorf("el cuarto vale 3125: %v", p.Precio)
	}
	if p.Plano.PlacaLargo != p.Fraccion.Largo || p.Plano.PlacaAncho != p.Fraccion.Ancho {
		t.Errorf("el plano tiene que tener la medida del cuarto: %v × %v", p.Plano.PlacaLargo, p.Plano.PlacaAncho)
	}
	if c.SubtotalCorte != float64(c.Pasadas)*1320 || c.Total != c.SubtotalMaterial+c.SubtotalCorte+c.SubtotalCanto {
		t.Errorf("la cuenta no cierra: %+v", c)
	}
}

func TestElFenolicoSoloVendeLaMitad(t *testing.T) {
	c := compraDe([]PiezaAcortar{{LargoMm: 500, AnchoMm: 400, Cantidad: 1}}, []string{"1/2"})
	if len(c.Placas) != 1 || c.Placas[0].Fraccion.Parte != 0.5 || c.Placas[0].Precio != 6250 {
		t.Fatalf("quería media a $6.250: %+v", c.Placas[0].Fraccion)
	}
}

func TestUnaPiezaGrandeCompraLaEntera(t *testing.T) {
	c := compraDe([]PiezaAcortar{{LargoMm: 2000, AnchoMm: 1000, Cantidad: 1}}, FraccionesQueSeVenden)
	if len(c.Placas) != 1 || c.Placas[0].Fraccion.Clave != "entera" || c.Placas[0].Precio != 10000 {
		t.Fatalf("quería la entera: %+v", c.Placas[0].Fraccion)
	}
}

func TestVariasPlacasLaUltimaEnFraccionYLosIndicesDelDespiece(t *testing.T) {
	piezas := []PiezaAcortar{
		{LargoMm: 2400, AnchoMm: 1200, Cantidad: 2},
		{LargoMm: 300, AnchoMm: 300, Cantidad: 1, CantoLargo: 2, CantoAncho: 2},
	}
	c := compraDe(piezas, FraccionesQueSeVenden)
	if len(c.Placas) < 2 {
		t.Fatalf("quería al menos dos placas: %+v", c.Placas)
	}
	enteras, chicas := 0, 0
	for _, p := range c.Placas {
		if p.Fraccion.Clave == "entera" {
			enteras++
		} else {
			chicas++
		}
		for _, x := range p.Plano.Placas[0].Piezas {
			if x.Indice < 0 || x.Indice >= len(piezas) {
				t.Fatalf("índice fuera del despiece: %d", x.Indice)
			}
		}
	}
	if enteras != 2 || chicas != 1 {
		t.Errorf("quería dos enteras y una fracción: %d y %d", enteras, chicas)
	}
	// 300 × 300 con los cuatro lados: 1,2 m de canto.
	if c.MetrosCanto != 1.2 || c.SubtotalCanto != 1584 {
		t.Errorf("canto: %v m, $%v", c.MetrosCanto, c.SubtotalCanto)
	}
}

func TestLaVetaNoSeGiraEnLaFraccion(t *testing.T) {
	// 1000 × 500 a la veta: en el cuarto a lo largo (2440 × 302) no entra y
	// girada tampoco; en el cuarto al ancho (607 × 1220) solo entraría
	// girada, que con veta no se puede. Tiene que ir a la cruz (1218 × 608).
	c := compraDe([]PiezaAcortar{{LargoMm: 1000, AnchoMm: 500, Cantidad: 1, RespetaVeta: 1}}, FraccionesQueSeVenden)
	if c.Placas[0].Fraccion.Clave != "1/4-cruz" {
		t.Fatalf("quería el cuarto en cruz: %s", c.Placas[0].Fraccion.Clave)
	}
	for _, x := range c.Placas[0].Plano.Placas[0].Piezas {
		if x.Girada {
			t.Error("una pieza a la veta salió girada")
		}
	}
}
