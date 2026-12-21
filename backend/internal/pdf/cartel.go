package pdf

import (
	"strings"
	"time"

	"mjbj/internal/jsmath"
)

// CartelDePrecios es la lista para colgar en el mostrador (casos, quinta
// tanda, 98): letra grande para leerla a un metro, sin códigos, el producto
// con su medida y el precio, agrupada por categoría y con la fecha arriba.
// Lleva los mismos renglones que ListaDePrecios.
func CartelDePrecios(d DatosLista, ahora time.Time) ([]byte, error) {
	h := NuevaHoja()
	derecha := AnchoA4 - Margen
	const tam, renglon, interlinea = 15.0, 24.0, 17.0
	anchoTexto := derecha - Margen - Mm(45)
	titulo := func() float64 {
		y := AltoA4 - Margen
		h.Escribir(d.Titulo, Opciones{X: Margen, Y: y - 8, Tamano: 24, Fuente: Negrita})
		h.Escribir("Vigente al "+FechaLocal(ahora), Opciones{X: derecha, Y: y - 8, Tamano: 13, Derecha: true})
		y -= 22
		h.Raya(y, 0, Color{})
		return y - 26
	}
	y := titulo()
	categoria := ""
	for _, f := range d.Filas {
		nombre := strings.TrimSpace(f.Producto)
		if m := strings.TrimSpace(f.Medida); m != "" && m != nombre {
			nombre += " · " + m
		}
		lineas := Renglones(nombre, Normal, tam, anchoTexto)
		extra := float64(max(len(lineas), 1)-1) * interlinea
		nuevaCategoria := f.Categoria != categoria
		necesita := extra + renglon
		if nuevaCategoria {
			necesita += 30
		}
		if y-necesita < Margen+Mm(12) {
			h.NuevaPagina()
			y = titulo()
			nuevaCategoria = true
		}
		if nuevaCategoria {
			categoria = f.Categoria
			y -= 6
			h.Escribir(Mayusculas(categoria), Opciones{X: Margen, Y: y, Tamano: 13, Fuente: Negrita, Color: TintaSuave})
			y -= renglon
		}
		h.EscribirParrafo(nombre, Parrafo{Opciones: Opciones{X: Margen, Y: y, Tamano: tam}, Ancho: anchoTexto, Interlineado: interlinea})
		if f.Precio != nil && *f.Precio != "" && jsmath.Numero(*f.Precio) > 0 {
			h.EscribirNumero(MonedaDe(*f.Precio), Opciones{X: derecha, Y: y, Tamano: 17, Fuente: Negrita, Derecha: true}, Mm(42))
		} else {
			h.Escribir("a consultar", Opciones{X: derecha, Y: y, Tamano: 13, Color: TintaSuave, Derecha: true})
		}
		y -= renglon + extra
	}
	y -= 4
	h.Raya(y, 0, Color{})
	h.Escribir(d.LeyendaIva+".", Opciones{X: Margen, Y: y - 16, Tamano: 11, Color: TintaSuave})
	return h.Bytes()
}
