package cortes

import (
	"testing"

	"mjbj/internal/jsmath"
)

// El mismo corte cuesta lo mismo en la calculadora y en el carrito
// (auditoría del 17/12/2026): una pieza de 1000 × 800 en melamina de
// 2600 × 1830 a $ 96.500 salía $ 32.556,25 en /corte (¼ en cruz más dos
// pasadas) y $ 2.400 en el carrito (la regla vieja: menos de media placa, el
// material de regalo).
func TestElCarritoCobraLoQueLaCalculadora(t *testing.T) {
	placa := &PlacaCortable{VariantID: "v", Descripcion: "Melamina Blanca — 2600 × 1830 mm · 18 mm", LargoMm: 2600, AnchoMm: 1830,
		Precio: 96500, AdmiteMedia: true, Fracciones: []string{"1/2", "1/3", "2/3", "1/4", "3/4"}, PrecioMediaPct: 62.5,
		PrecioPorPasada: 1320, PrecioPorMetroCanto: 1320}
	piezas := []PiezaAcortar{{LargoMm: 1000, AnchoMm: 800, Cantidad: 1, CantoLargo: 1}}
	_, compra := ArmarCompra(DatosDeCompra{Piezas: piezas, PlacaLargo: 2600, PlacaAncho: 1830, AnchoSierra: 5,
		Fracciones: placa.Fracciones, PctMedia: 62.5, PrecioPorPlaca: 96500, PrecioPorPasada: 1320, PrecioPorMetroCanto: 1320})
	if len(compra.Placas) != 1 || compra.Placas[0].Fraccion.Clave != "1/4-cruz" {
		t.Fatalf("fracción: %+v", compra.Placas)
	}
	// Al peso, como la ficha y el mostrador: 96.500 × 0,3125 = 30.156,25.
	if compra.Placas[0].Precio != 30156 {
		t.Errorf("precio del cuarto: %v", compra.Placas[0].Precio)
	}

	lineas := LineasDeLaCompra(placa, compra, nil, piezas)
	if len(lineas) != 3 {
		t.Fatalf("renglones: %+v", lineas)
	}
	m := lineas[0]
	if !m.EsMaterial || m.Presentacion == nil || *m.Presentacion != "1/4-cruz" || m.Cantidad != 1 || m.PrecioUnitario != 30156 ||
		m.Descripcion != "Melamina Blanca — 2600 × 1830 mm · 18 mm — un cuarto de placa, en cruz" {
		t.Errorf("material: %+v", m)
	}
	// El renglón de las pasadas se llama como en el mostrador (17/12/2026).
	if p := lineas[1]; p.Unidad != "pasada" || p.Cantidad != float64(compra.Pasadas) || p.PrecioUnitario != 1320 ||
		p.Descripcion != "Corte a medida · 1 pieza" {
		t.Errorf("pasadas: %+v", p)
	}
	if c := lineas[2]; c.Unidad != "m" || c.Cantidad != compra.MetrosCanto || c.Descripcion != "Tapacanto pegado" {
		t.Errorf("canto: %+v", c)
	}
	suma := 0.0
	for _, l := range lineas {
		suma = jsmath.Round(float64(suma+float64(l.Cantidad*l.PrecioUnitario))*100) / 100
	}
	if suma != compra.Total {
		t.Errorf("los renglones suman %v y la calculadora %v", suma, compra.Total)
	}
}

// Dos placas de la misma fracción van en un renglón; la entera, en otro y
// sin presentación.
func TestLasPlacasSeAgrupanPorFraccion(t *testing.T) {
	placa := &PlacaCortable{VariantID: "v", Descripcion: "MDF", Precio: 10000}
	compra := Compra{Placas: []PlacaAComprar{
		{Fraccion: PlacaEntera(2600, 1830), Precio: 10000},
		{Fraccion: Fraccion{Clave: "1/2-largo", Parte: 0.5}, Precio: 6250},
		{Fraccion: Fraccion{Clave: "1/2-largo", Parte: 0.5}, Precio: 6250},
	}}
	lineas := LineasDeLaCompra(placa, compra, nil, nil)
	if len(lineas) != 2 || lineas[0].Presentacion != nil || lineas[0].Cantidad != 1 ||
		lineas[1].Presentacion == nil || *lineas[1].Presentacion != "media_largo" || lineas[1].Cantidad != 2 ||
		lineas[1].Descripcion != "MDF — media placa, al largo" {
		t.Errorf("%+v", lineas)
	}
}
