package cortes

import (
	"testing"

	"mjbj/internal/pdf"
)

// El PDF del corte del profesional va sin IVA con la cuenta de la ficha: el
// material a la alícuota de la placa, el corte y el canto al 21, y el total
// del grupo es la suma de los netos (lo mismo que suma /corte).
func TestGrupoSinIvaConLaCuentaDeLaFicha(t *testing.T) {
	g := pdf.GrupoDelPresupuesto{SubtotalMaterial: 48400, PrecioPorPasada: 1320, SubtotalCorte: 5280, PrecioPorMetro: 1210,
		SubtotalCanto: 12100, Total: 65780, Placas: []pdf.PlacaDelPresupuesto{{Precio: 48400}}}
	n := GrupoSinIva(g, 21)
	casos := map[string][2]float64{
		"material": {n.SubtotalMaterial, 40000}, "pasada": {n.PrecioPorPasada, 1090.91}, "corte": {n.SubtotalCorte, 4363.64},
		"metro": {n.PrecioPorMetro, 1000}, "canto": {n.SubtotalCanto, 10000}, "total": {n.Total, 54363.64}, "placa": {n.Placas[0].Precio, 40000},
	}
	for que, c := range casos {
		if c[0] != c[1] {
			t.Errorf("%s: %v, quería %v", que, c[0], c[1])
		}
	}
	if g.Placas[0].Precio != 48400 {
		t.Error("tocó las placas del grupo original")
	}
}
