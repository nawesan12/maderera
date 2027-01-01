package cortes

import (
	"strconv"
	"testing"
)

// Recorrido del taller del 1/1/2027: la hoja de una placa vendida en
// fracción cortaba las piezas sobre la placa entera y el resto, que el stock
// daba por devuelto, quedaba partido. Ahora las piezas van dentro de la
// fracción y el primer corte de la hoja la separa: lo que queda de ese
// corte es el resto de la placa, entero.
func TestLaHojaCortaDentroDeLaFraccion(t *testing.T) {
	const largo, ancho, sierra = 2600.0, 1830.0, 5.0
	variante := "v"
	casos := []struct {
		nombre string
		piezas []PiezaDelCorte
		clave  string
	}{
		// CRT-10: dos puertas en ½ a lo largo; el motor las ponía giradas a lo ancho.
		{"media a lo largo", []PiezaDelCorte{{LargoMm: 1200, AnchoMm: 900, Cantidad: 2}}, "1/2-largo"},
		// CRT-12: un lateral en ⅓ al ancho; la primera tira atravesaba los dos tercios.
		{"tercio al ancho", []PiezaDelCorte{{LargoMm: 1700, AnchoMm: 850, Cantidad: 1}}, "1/3-ancho"},
		// CRT-11: un estante en ¼ al ancho.
		{"cuarto al ancho", []PiezaDelCorte{{LargoMm: 800, AnchoMm: 600, Cantidad: 1}}, "1/4-ancho"},
		{"cuarto en cruz", []PiezaDelCorte{{LargoMm: 1250, AnchoMm: 880, Cantidad: 1}}, "1/4-cruz"},
		{"dos tercios a lo largo", []PiezaDelCorte{{LargoMm: 2500, AnchoMm: 580, Cantidad: 2}}, "2/3-largo"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			piezas := make([]PiezaAcortar, len(c.piezas))
			for i, p := range c.piezas {
				piezas[i] = PiezaAcortar{LargoMm: p.LargoMm, AnchoMm: p.AnchoMm, Cantidad: p.Cantidad}
			}
			_, compra := ArmarCompra(DatosDeCompra{Piezas: piezas, PlacaLargo: largo, PlacaAncho: ancho, AnchoSierra: sierra,
				Fracciones: FraccionesQueSeVenden, PrecioPorPlaca: 96500, PrecioPorPasada: 1320})
			if claves := ClavesDeLaCompra(compra); len(claves) != 1 || claves[0] != c.clave {
				t.Fatalf("la venta eligió %v, el caso es de %s", claves, c.clave)
			}
			corte := &Corte{VariantID: &variante, Piezas: c.piezas, Medida: MedidaDePlaca{Largo: largo, Ancho: ancho},
				AnchoSierraMm: sierra, MotorPlano: MotorActual, Fracciones: []string{c.clave}}
			plano := PlanoDelCorte(corte)
			f, _ := fraccionDeLaClave(c.clave, largo, ancho, sierra)
			for _, p := range plano.Placas[0].Piezas {
				if p.X+p.Ancho > f.Largo+eps || p.Y+p.Alto > f.Ancho+eps {
					t.Errorf("una pieza sale de la fracción %v × %v: %+v", f.Largo, f.Ancho, p)
				}
			}
			hoja, err := ArmarHojaDeCorte(plano)
			if err != nil {
				t.Fatal(err)
			}
			primera := hoja.Patrones[0].Operaciones[0]
			if primera.Sobra == nil {
				t.Fatalf("el primer corte no deja el resto de la placa: %+v", primera)
			}
			// Lo que queda del primer corte es, por lo menos, lo que no se vendió.
			resto := Rect{Ancho: largo, Alto: ancho - f.Ancho - sierra}
			if f.Ancho == ancho {
				resto = Rect{Ancho: largo - f.Largo - sierra, Alto: ancho}
			}
			if c.clave == "1/4-cruz" {
				// En cruz, el primer corte deja la otra mitad de la placa.
				resto = Rect{Ancho: largo, Alto: ancho - f.Ancho - sierra}
			}
			if primera.Sobra.Largo < resto.Ancho-eps || primera.Sobra.Ancho < resto.Alto-eps {
				t.Errorf("queda %v × %v y no vuelve el resto (%v × %v)", primera.Sobra.Largo, primera.Sobra.Ancho, resto.Ancho, resto.Alto)
			}
			if c.clave == "1/3-ancho" || c.clave == "1/4-ancho" {
				if primera.Direccion != "transversal" {
					t.Errorf("la fracción al ancho se separa de través: %s", primera.Direccion)
				}
			}
		})
	}

	// La placa entera (o un corte sin fracciones guardadas) no cambia.
	entera := &Corte{VariantID: &variante, Piezas: []PiezaDelCorte{{LargoMm: 2600, AnchoMm: 900, Cantidad: 2}},
		Medida: MedidaDePlaca{Largo: largo, Ancho: ancho}, AnchoSierraMm: sierra, MotorPlano: MotorActual}
	sin := PlanoDelCorte(entera)
	entera.Fracciones = []string{"entera"}
	con := PlanoDelCorte(entera)
	if strconv.Itoa(len(sin.Placas[0].Cortes)) != strconv.Itoa(len(con.Placas[0].Cortes)) || sin.Placas[0].Piezas[1] != con.Placas[0].Piezas[1] {
		t.Errorf("la entera cambió: %+v / %+v", sin.Placas[0], con.Placas[0])
	}
}
