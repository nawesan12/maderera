package fiscal

import (
	"math"
	"math/rand"
	"testing"
)

// Caso 12 de docs/casos-fiscales-arca.md: los redondeos entre renglones y
// total. Cada renglón se desagrega por su lado y los centavos se acumulan;
// lo que va a ARCA tiene que cerrar igual, al centavo, con las tres cuentas
// que ARCA controla: ImpTotal = ImpNeto + ImpIVA + ImpTrib + ImpOpEx
// (10048), la suma de AlicIva.Importe = ImpIVA (10023) y la de las bases =
// ImpNeto. Cinco mil comprobantes al azar con 21, 10,5, 27 y exento
// mezclados, cantidades con decimales (metros, pies) y percepción de IIBB.
func TestLosRedondeosCierranComoLosPideARCA(t *testing.T) {
	r := rand.New(rand.NewSource(20261222))
	centavos := func(v float64) int64 { return int64(math.Round(v * 100)) }
	alicuotas := []float64{21, 21, 21, 10.5, 27, 0}
	for caso := 0; caso < 5000; caso++ {
		n := 1 + r.Intn(12)
		lineas := make([]LineaEntrada, n)
		for i := range lineas {
			a := alicuotas[r.Intn(len(alicuotas))]
			lineas[i] = LineaEntrada{Descripcion: "x", Cantidad: float64(1+r.Intn(4000)) / 100,
				PrecioFinalUnitario: float64(1+r.Intn(5_000_000)) / 100, Alicuota: &a}
		}
		percibe := r.Intn(3) == 0
		im := Importes(lineas, nil, percibe, 3)
		// Lo que arma facturacion.paraArca desde los renglones guardados.
		var iva []IvaDeAlicuota
		for _, l := range im.Totales.Lineas {
			iva = AgruparIva(iva, l.Alicuota, l.Neto, l.Iva)
		}
		var sumaIva, sumaBases, trib int64
		for _, x := range iva {
			sumaIva += centavos(x.Importe)
			sumaBases += centavos(x.Base)
		}
		for _, x := range im.Tributos {
			trib += centavos(x.Importe)
		}
		neto, exento, total := centavos(im.Totales.Neto), centavos(im.Totales.Exento), centavos(im.Total)
		if sumaBases != neto {
			t.Fatalf("caso %d: bases %d, neto %d (%+v)", caso, sumaBases, neto, lineas)
		}
		if sumaIva != centavos(im.Totales.Iva) {
			t.Fatalf("caso %d: AlicIva %d, IVA %d", caso, sumaIva, centavos(im.Totales.Iva))
		}
		if total != neto+sumaIva+trib+exento {
			t.Fatalf("caso %d: total %d ≠ %d + %d + %d + %d", caso, total, neto, sumaIva, trib, exento)
		}
		// Y el total es lo que se cobró: la suma de los renglones con IVA.
		var cobrado int64
		for _, l := range lineas {
			cobrado += centavos(Redondear(float64(l.PrecioFinalUnitario * l.Cantidad)))
		}
		if cobrado+trib != total {
			t.Fatalf("caso %d: se cobró %d y se factura %d", caso, cobrado+trib, total)
		}
	}
}
