package cortes

import "testing"

// Lo que no entra por superficie o por medida se descarta sin buscar, y la
// compra sobre un plano ya calculado es la misma (clientes del sitio, 2/1).
func TestPuedeEntrarYCompraSobreElPlano(t *testing.T) {
	chica := []PiezaAcortar{{LargoMm: 600, AnchoMm: 400, Cantidad: 1}}
	if !puedeEntrar(chica, 1300, 915) {
		t.Error("600 × 400 entra en un cuarto")
	}
	if puedeEntrar([]PiezaAcortar{{LargoMm: 1400, AnchoMm: 100, Cantidad: 1}}, 1300, 915) {
		t.Error("1400 de largo no entra en 1300 × 915")
	}
	if puedeEntrar([]PiezaAcortar{{LargoMm: 900, AnchoMm: 900, Cantidad: 2}}, 1300, 915) {
		t.Error("dos de 900 × 900 no entran por superficie")
	}
	d := DatosDeCompra{
		Piezas: []PiezaAcortar{
			{LargoMm: 800, AnchoMm: 550, Cantidad: 2}, {LargoMm: 720, AnchoMm: 400, Cantidad: 2, CantoLargo: 2, CantoAncho: 2},
			{LargoMm: 500, AnchoMm: 120, Cantidad: 8}, {LargoMm: 1200, AnchoMm: 100, Cantidad: 1},
		},
		PlacaLargo: 2600, PlacaAncho: 1830, AnchoSierra: AnchoDeSierraMm, Fracciones: FraccionesQueSeVenden, PctMedia: 62.5,
		PrecioPorPlaca: 96500, PrecioPorPasada: 1320, PrecioPorMetroCanto: 1320,
	}
	plano, armada := ArmarCompra(d)
	sobre := CompraSobre(plano, d)
	if sobre.Total != armada.Total || len(sobre.Placas) != len(armada.Placas) || sobre.Placas[0].Fraccion.Clave != armada.Placas[0].Fraccion.Clave {
		t.Errorf("la compra cambia: %+v contra %+v", sobre, armada)
	}
}
