package cortes

import "strings"

// Las piezas de una placa vendida en fracción se cortan dentro de la
// fracción (recorrido del taller del 1/1/2027).
//
// La venta elige la fracción con el plano de cada placa dentro de esa
// fracción (ArmarCompra), pero la ficha, la hoja y el archivo de la máquina
// rehacían el plano sobre la placa entera. En CRT-10, dos puertas de
// 1200 × 900 vendidas en ½ a lo largo (2600 × 912) salían en la hoja giradas,
// una al lado de la otra a lo ancho: el taller cortaba una tira de 1200 y la
// media que el stock daba por devuelta quedaba hecha dos retales (2600 × 625 y
// 790 × 1200). Con un tercio al ancho pasaba lo mismo: la primera tira
// longitudinal atravesaba los dos tercios de la casa.
//
// Ahora cada placa con fracción se vuelve a acomodar dentro de la fracción,
// en la esquina de la placa, y la hoja la empieza por el lado que la separa
// del resto: la fracción «al ancho» arranca con los cortes transversales. Lo
// que queda afuera es el resto de la placa, entero, que vuelve al stock.

// enLaFraccion reacomoda las placas de c que se vendieron en fracción. Las
// que no entran en su fracción (un disco cambiado, un acomodo viejo) quedan
// como estaban.
func enLaFraccion(c *Corte, p Plano) Plano {
	if c == nil || c.VariantID == nil || len(c.Fracciones) != len(p.Placas) || len(p.Placas) == 0 {
		return p
	}
	var out *Plano
	for i, clave := range c.Fracciones {
		f, ok := fraccionDeLaClave(clave, p.PlacaLargo, p.PlacaAncho, p.AnchoSierra)
		if !ok {
			continue
		}
		placa := p.Placas[i]
		sueltas := make([]PiezaAcortar, len(placa.Piezas))
		for k, x := range placa.Piezas {
			o := c.Piezas[x.Indice]
			sueltas[k] = PiezaAcortar{LargoMm: o.LargoMm, AnchoMm: o.AnchoMm, Cantidad: 1, RespetaVeta: o.RespetaVeta,
				Etiqueta: o.Etiqueta, CantoLargo: o.CantoLargo, CantoAncho: o.CantoAncho}
		}
		sola, entra := placaSola(sueltas, f.Largo, f.Ancho, p.AnchoSierra)
		if !entra {
			continue
		}
		if out == nil {
			copia := p
			copia.Placas = append([]PlacaDelPlano(nil), p.Placas...)
			out = &copia
		}
		nueva := placa
		nueva.Piezas = make([]PiezaColocada, len(sola.Placas[0].Piezas))
		for k, x := range sola.Placas[0].Piezas {
			// Del renglón suelto a la pieza de la placa: su índice en el
			// despiece y su unidad (la que mueve el acomodo a mano).
			deLaPlaca := placa.Piezas[x.Indice]
			x.Indice, x.Unidad = deLaPlaca.Indice, deLaPlaca.Unidad
			nueva.Piezas[k] = x
		}
		nueva.Cortes = sola.Placas[0].Cortes
		nueva.Recortes = sola.Placas[0].Recortes
		nueva.transversalPrimero = strings.HasSuffix(f.Clave, "-ancho")
		out.Placas[i] = nueva
	}
	if out == nil {
		return p
	}
	return *out
}

// fraccionDeLaClave es la fracción «1/2-largo», «1/3-ancho», «1/4-cruz»…
// de una placa de largo × ancho. La entera (o una clave que no se conoce)
// no es fracción.
func fraccionDeLaClave(clave string, largo, ancho, sierra float64) (Fraccion, bool) {
	partes := strings.SplitN(clave, "-", 2)
	if len(partes) != 2 {
		return Fraccion{}, false
	}
	for _, f := range FraccionesDe(largo, ancho, sierra, 0, []string{partes[0]}) {
		if f.Clave == clave {
			return f, true
		}
	}
	return Fraccion{}, false
}

// nivelInicial es el nivel con que la hoja empieza a partir una placa: la
// fracción al ancho se separa con un corte transversal (nivel 2).
func nivelInicial(p PlacaDelPlano) int {
	if p.transversalPrimero {
		return 2
	}
	return 1
}
