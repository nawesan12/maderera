// Package moldava carga en el catálogo la línea propia de molduras y listones
// tal como la trae el catálogo Moldava 2026 (el PDF que se baja desde
// /moldava). La clienta lo dijo el 8/12/2026: «ahí está absolutamente todo».
//
// El PDF son curvas, no texto: los perfiles están pasados a mano en
// catalogo-2026.tsv, que es lo que se revisa si el catálogo cambia. El
// importador es repetible como la migración de ISIS (internal/migracion):
// la clave es el código de cada perfil, que es el `sku` de su medida de
// 3,05 m, así que correrlo dos veces actualiza en vez de duplicar.
//
// Lo que el catálogo no trae no se inventa: no hay precios ni stock. Un
// producto sin precio se ve en el sitio con «Consultar precio», como
// cualquier otro.
package moldava

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	"mjbj/internal/productos"
)

//go:embed catalogo-2026.tsv
var catalogoTSV string

// Categoria es la categoría del sitio donde vive la línea Moldava
// (CATEGORIA_MOLDAVA en lib/catalogo/moldava.ts).
const Categoria = "molduras"

// Marca va en `products.brand`: es el filtro de la marca en el catálogo.
const Marca = "Moldava"

// Material de todas las medidas.
const Material = "Pino finger joint"

// Los dos largos de la tira, en milímetros. Todo va de 3,05 m; los
// contramarcos, además, de 2,15 m (la grilla de molduras del catálogo).
const (
	Largo305 = 3050
	Largo215 = 2150
)

// Rubro es una de las subcategorías de Molduras que arma el catálogo.
type Rubro struct {
	Slug, Nombre string
	Orden        int
}

// tipos es cada tipo de perfil del catálogo con su rubro. El orden de los
// rubros es el del pedido de la clienta (contramarcos, zócalos y listonería
// primero) y después el del índice del catálogo (pág. 3: botagua, cornisa,
// antepecho, mediacaña). Los nombres, como los dice el índice.
var tipos = []struct {
	Tipo  string // como lo dice la grilla, en singular
	Rubro Rubro
}{
	{"Contramarco", Rubro{"contramarcos", "Contramarcos", 1}},
	{"Zócalo", Rubro{"zocalos", "Zócalos", 2}},
	{"Listón", Rubro{"listoneria", "Listonería", 3}},
	{"Tapacintas", Rubro{"tapacintas", "Tapacintas", 4}},
	{"Tapajuntas", Rubro{"tapajuntas", "Tapajuntas", 5}},
	{"Rinconero", Rubro{"rinconeros", "Rinconeros", 6}},
	{"Esquinero", Rubro{"esquineros", "Esquineros", 7}},
	{"Contravidrio", Rubro{"contravidrios", "Contravidrios", 8}},
	{"Pasamano", Rubro{"pasamanos", "Pasamanos", 9}},
	{"Botagua", Rubro{"botaguas", "Botaguas", 10}},
	{"Cornisa", Rubro{"cornisas", "Cornisas", 11}},
	{"Antepecho", Rubro{"antepechos", "Antepechos", 12}},
	{"Mediacaña", Rubro{"mediacanas", "Mediacañas", 13}},
}

// Rubros en el orden en que se muestran.
func Rubros() []Rubro {
	out := make([]Rubro, len(tipos))
	for i, t := range tipos {
		out[i] = t.Rubro
	}
	return out
}

// Medida es una tira de un largo, con su código.
type Medida struct {
	SKU      string
	Etiqueta string
	LargoMm  int
	Orden    int
}

// Perfil es un renglón del catálogo: un producto del sitio.
type Perfil struct {
	Tipo      string
	Codigo    string
	EspesorMm int
	AnchoMm   int
	Pulgadas  string // «1/2 x 2 1/2», como lo imprime el catálogo
	Rubro     Rubro
}

// Slug del producto: estable, para encontrarlo aunque le cambien el nombre.
func (p Perfil) Slug() string {
	return "moldava-" + productos.GenerarSlug(p.Tipo) + "-" + p.Codigo
}

// Nombre del producto: el tipo, la sección y el código, que es como lo
// pide el carpintero («el contramarco 9060»).
func (p Perfil) Nombre() string {
	return fmt.Sprintf("%s %dx%d mm · %s", p.Tipo, p.EspesorMm, p.AnchoMm, p.Codigo)
}

// Descripcion para la ficha. Las pulgadas se escriben con comillas.
func (p Perfil) Descripcion() string {
	largos := "Se vende por tira de 3,05 m."
	if p.EsContramarco() {
		largos = "Se vende por tira de 3,05 m o de 2,15 m."
	}
	return fmt.Sprintf("%s Moldava de pino finger joint, sin nudos. Sección de %d × %d mm (%s). %s",
		p.Tipo, p.EspesorMm, p.AnchoMm, pulgadas(p.Pulgadas), largos)
}

// EsContramarco: los únicos que también van de 2,15 m.
func (p Perfil) EsContramarco() bool { return p.Rubro.Slug == "contramarcos" }

// Medidas del perfil. La de 3,05 va primero —es la de siempre, la que la
// ficha deja elegida— y lleva el código del catálogo tal cual; la de 2,15,
// el código con «-215».
func (p Perfil) Medidas() []Medida {
	m305 := Medida{SKU: p.Codigo, Etiqueta: "Tira de 3,05 m", LargoMm: Largo305, Orden: 0}
	if !p.EsContramarco() {
		return []Medida{m305}
	}
	return []Medida{m305, {SKU: p.Codigo + "-215", Etiqueta: "Tira de 2,15 m", LargoMm: Largo215, Orden: 1}}
}

// pulgadas: «1/2 x 2 1/2» → «1/2" × 2 1/2"».
func pulgadas(s string) string {
	partes := strings.Split(s, " x ")
	for i, parte := range partes {
		partes[i] = strings.TrimSpace(parte) + `"`
	}
	return strings.Join(partes, " × ")
}

// Perfiles lee el catálogo. Un renglón mal escrito es un error de quien
// editó el archivo, y se dice cuál.
func Perfiles() ([]Perfil, error) {
	rubroDe := map[string]Rubro{}
	for _, t := range tipos {
		rubroDe[t.Tipo] = t.Rubro
	}
	var out []Perfil
	vistos := map[string]int{}
	for i, linea := range strings.Split(catalogoTSV, "\n") {
		n := i + 1
		if strings.TrimSpace(linea) == "" || strings.HasPrefix(linea, "#") {
			continue
		}
		c := strings.Split(linea, "\t")
		if len(c) != 4 {
			return nil, fmt.Errorf("catalogo-2026.tsv:%d: tiene %d columnas y van 4", n, len(c))
		}
		rubro, ok := rubroDe[c[0]]
		if !ok {
			return nil, fmt.Errorf("catalogo-2026.tsv:%d: no conozco el tipo «%s»", n, c[0])
		}
		if _, err := strconv.Atoi(c[1]); err != nil {
			return nil, fmt.Errorf("catalogo-2026.tsv:%d: el código «%s» no es un número", n, c[1])
		}
		if antes, ok := vistos[c[1]]; ok {
			return nil, fmt.Errorf("catalogo-2026.tsv:%d: el código %s ya está en el renglón %d", n, c[1], antes)
		}
		vistos[c[1]] = n
		mm := strings.Split(c[2], "x")
		if len(mm) != 2 {
			return nil, fmt.Errorf("catalogo-2026.tsv:%d: la sección «%s» no es «espesor x ancho»", n, c[2])
		}
		espesor, err1 := strconv.Atoi(mm[0])
		ancho, err2 := strconv.Atoi(mm[1])
		if err1 != nil || err2 != nil || espesor <= 0 || ancho <= 0 {
			return nil, fmt.Errorf("catalogo-2026.tsv:%d: la sección «%s» no son milímetros", n, c[2])
		}
		out = append(out, Perfil{Tipo: c[0], Codigo: c[1], EspesorMm: espesor, AnchoMm: ancho, Pulgadas: c[3], Rubro: rubro})
	}
	return out, nil
}
