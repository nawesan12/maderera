package reportes

import (
	"sort"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// La pantalla de Reposición pedía el reporte entero: las 4.000 medidas del
// catálogo, 2 MB con un año de datos, para mostrar «Para comprar», los 40 que
// más se venden y un número de lo que no se vendió (docs/volumen.md). Ahora
// el reporte se arma igual (la cuenta no cambia, ni el archivo, que sigue
// llevando todo) y a la pantalla le va solo lo que muestra.

// GrupoDeReposicion es una parte de la pantalla: sus filas y cuántas son.
type GrupoDeReposicion struct {
	Filas []FilaDeReposicion `json:"filas"`
	Total int                `json:"total"`
}

// SugeridoDeOrden es una medida de una orden de compra, con lo que se compra.
type SugeridoDeOrden struct {
	VariantID string  `json:"variantId"`
	Cantidad  float64 `json:"cantidad"`
}

// OrdenDeReposicion es la orden de compra de un proveedor habitual: las
// primeras 40 medidas (la orden nueva no se arma con más) y cuántas son.
type OrdenDeReposicion struct {
	ProveedorID *string           `json:"proveedorId"`
	Proveedor   *string           `json:"proveedor"`
	Cantidad    int               `json:"cantidad"`
	Sugeridos   []SugeridoDeOrden `json:"sugeridos"`
}

// PantallaDeReposicion es lo que va a /admin/reportes/reposicion.
type PantallaDeReposicion struct {
	ParaComprar       GrupoDeReposicion     `json:"paraComprar"`
	SeMueven          GrupoDeReposicion     `json:"seMueven"`
	SinVentas         GrupoDeReposicion     `json:"sinVentas"`
	Ordenes           []OrdenDeReposicion   `json:"ordenes"`
	PorCategoria      []VendidoPorCategoria `json:"porCategoria"`
	DiasDelPeriodo    float64               `json:"diasDelPeriodo"`
	CoberturaObjetivo float64               `json:"coberturaObjetivo"`
}

// topeDeGrupo: cuántas filas de «Se venden» (y de «Sin ventas» al buscar)
// van a la pantalla, y cuántas medidas lleva cada orden de compra.
const topeDeGrupo = 40

// sinTildes deja un texto en minúsculas y sin tildes, para buscar como
// f_unaccent(...) ILIKE en la base.
func sinTildes(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		if !unicode.Is(unicode.Mn, r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ParaComprar dice si una fila va en «Para comprar»: hay que comprarla,
// traerla de la otra sucursal o está en negativo (M2S4-001).
func ParaComprar(f FilaDeReposicion) bool {
	return f.Sugerido > 0 || f.TrasladoACentral > 0 || f.TrasladoAAserradero > 0 || f.Negativo
}

// PantallaReposicion parte el reporte en lo que muestra la pantalla. La
// búsqueda (palabras sueltas, todas en el producto, la medida o el código)
// filtra las filas antes de partirlas: busca en las 4.000, no en lo que se
// ve. El gráfico por categoría es el del período entero, sin la búsqueda.
// «Para comprar» va de a `limite` desde `desplazamiento`.
func PantallaReposicion(r ReporteDeReposicion, busqueda string, limite, desplazamiento int) PantallaDeReposicion {
	if limite <= 0 || limite > 200 {
		limite = 30
	}
	desplazamiento = max(desplazamiento, 0)
	terminos := strings.Fields(sinTildes(busqueda))
	coincide := func(f FilaDeReposicion) bool {
		if len(terminos) == 0 {
			return true
		}
		texto := f.Producto + " " + f.Medida
		if f.Sku != nil {
			texto += " " + *f.Sku
		}
		texto = sinTildes(texto)
		for _, t := range terminos {
			if !strings.Contains(texto, t) {
				return false
			}
		}
		return true
	}

	var comprar, mueven, quietas []FilaDeReposicion
	for _, f := range r.Filas {
		switch {
		case !coincide(f):
		case ParaComprar(f):
			comprar = append(comprar, f)
		case f.Vendido > 0:
			mueven = append(mueven, f)
		default:
			quietas = append(quietas, f)
		}
	}

	// Una orden por proveedor habitual: juntos, la bisagra de Herrajes salía
	// en la orden de Placas del Sur (simulación del mes, H377). Las sin
	// proveedor, en su orden, al final; las demás, la de más medidas primero.
	ordenes := []OrdenDeReposicion{}
	indice := map[string]int{}
	for _, f := range comprar {
		if f.Sugerido <= 0 {
			continue
		}
		clave := ""
		if f.ProveedorID != nil {
			clave = *f.ProveedorID
		}
		i, ya := indice[clave]
		if !ya {
			i = len(ordenes)
			indice[clave] = i
			o := OrdenDeReposicion{Sugeridos: []SugeridoDeOrden{}}
			if clave != "" {
				o.ProveedorID, o.Proveedor = f.ProveedorID, f.Proveedor
			}
			ordenes = append(ordenes, o)
		}
		ordenes[i].Cantidad++
		if len(ordenes[i].Sugeridos) < topeDeGrupo {
			ordenes[i].Sugeridos = append(ordenes[i].Sugeridos, SugeridoDeOrden{f.VariantID, f.Sugerido})
		}
	}
	sort.SliceStable(ordenes, func(i, j int) bool {
		a, b := ordenes[i], ordenes[j]
		if (a.ProveedorID == nil) != (b.ProveedorID == nil) {
			return b.ProveedorID == nil
		}
		return a.Cantidad > b.Cantidad
	})

	pagina := func(filas []FilaDeReposicion, desde, cuantas int) []FilaDeReposicion {
		if desde >= len(filas) {
			return []FilaDeReposicion{}
		}
		return filas[desde:min(desde+cuantas, len(filas))]
	}
	sinVentas := []FilaDeReposicion{}
	if len(terminos) > 0 {
		sinVentas = pagina(quietas, 0, topeDeGrupo)
	}
	return PantallaDeReposicion{
		ParaComprar:       GrupoDeReposicion{pagina(comprar, desplazamiento, limite), len(comprar)},
		SeMueven:          GrupoDeReposicion{pagina(mueven, 0, topeDeGrupo), len(mueven)},
		SinVentas:         GrupoDeReposicion{sinVentas, len(quietas)},
		Ordenes:           ordenes,
		PorCategoria:      r.PorCategoria,
		DiasDelPeriodo:    r.DiasDelPeriodo,
		CoberturaObjetivo: r.CoberturaObjetivo,
	}
}
