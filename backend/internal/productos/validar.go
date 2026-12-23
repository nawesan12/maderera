// Package productos es la gestión de productos del panel: la ficha (con sus
// medidas, precios y stock), las imágenes, los sugeridos, los rubros y los
// candidatos a dar de baja. Era app/admin/productos y lib/dal/admin/products.ts.
package productos

import (
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/text/unicode/norm"

	"mjbj/internal/atributos"
	"mjbj/internal/jsmath"
	"mjbj/internal/plataforma"
	"mjbj/internal/precios"
)

// FormProducto es lo que manda el formulario, todo como texto, igual que lo
// leía parsearFormulario del TS. Lo vacío de los opcionales es «no vino».
type FormProducto struct {
	ID                    string   `json:"id"`
	Name                  string   `json:"name"`
	Slug                  string   `json:"slug"`
	CategoryID            string   `json:"categoryId"`
	Subcategory           string   `json:"subcategory"`
	SubcategoryID         string   `json:"subcategoryId"`
	Description           string   `json:"description"`
	Brand                 string   `json:"brand"`
	Unit                  string   `json:"unit"`
	FormaDeVenta          string   `json:"formaDeVenta"`
	PrecioMediaPct        string   `json:"precioMediaPct"`
	Fracciones            []string `json:"fracciones"`
	AlicuotaIva           string   `json:"alicuotaIva"`
	RecargoElaboracionPct string   `json:"recargoElaboracionPct"`
	Imputacion            string   `json:"imputacion"`
	Usos                  string   `json:"usos"`
	Cuidados              string   `json:"cuidados"`
	Featured              bool     `json:"featured"`
	APedido               bool     `json:"aPedido"`
	Active                bool     `json:"active"`
	Imagen                string   `json:"imagen"`
	// Atributos son los que usan las variantes (00490); AtributoLibre, el
	// nombre del libre.
	Atributos     []string       `json:"atributos"`
	AtributoLibre string         `json:"atributoLibre"`
	Fotos         []FotoDelAlta  `json:"fotos"`
	Variantes     []FormVariante `json:"variantes"`
	// ConfirmarPrecios guarda aunque un precio pase a más del triple o a
	// menos de un tercio (precios.CambioEnorme): la ficha lo pregunta antes.
	ConfirmarPrecios bool `json:"confirmarPrecios"`
	// Clave hace repetible el alta (revisión del 23/12): sin señal la ficha
	// no sabe si se guardó, y el segundo toque creaba otro producto igual.
	// Solo en el alta; al editar no se mira.
	Clave string `json:"clave"`
}

// FormVariante es una medida o presentación, como texto.
type FormVariante struct {
	ID                string `json:"id"`
	SKU               string `json:"sku"`
	Label             string `json:"label"`
	LargoMm           string `json:"largoMm"`
	AnchoMm           string `json:"anchoMm"`
	EspesorMm         string `json:"espesorMm"`
	Material          string `json:"material"`
	Color             string `json:"color"`
	Terminacion       string `json:"terminacion"`
	Calidad           string `json:"calidad"`
	ValorLibre        string `json:"valorLibre"`
	CodigoBarras      string `json:"codigoBarras"`
	PrecioGeneral     string `json:"precioGeneral"`
	PrecioProfesional string `json:"precioProfesional"`
	StockCentral      string `json:"stockCentral"`
	StockAserradero   string `json:"stockAserradero"`
	MinCentral        string `json:"minCentral"`
	MinAserradero     string `json:"minAserradero"`
	// Lo que había cuando se abrió la ficha: el stock se corrige por
	// diferencia contra esto, no se pisa con un valor viejo.
	StockCentralVisto    string `json:"stockCentralVisto"`
	StockAserraderoVisto string `json:"stockAserraderoVisto"`
	// Los precios que mostraba la ficha al abrirse (casos sin señal y a la
	// vez, 10): si no se tocaron, el precio de la lista no se pisa, aunque
	// mientras tanto alguien lo haya cambiado desde Precios. Nil: no vino.
	PrecioGeneralVisto     *string `json:"precioGeneralVisto"`
	PrecioProfesionalVisto *string `json:"precioProfesionalVisto"`
	// Stocks es el stock por sucursal, con el id de la fila de `branches`.
	// Si viene, manda: los cuatro campos de arriba son el formato de cuando
	// había dos sucursales escritas en el código, y quedan para quien todavía
	// lo mande (y para el golden de zod).
	Stocks []FormStock `json:"stocks"`
}

// FormStock es el stock de una medida en una sucursal, como texto.
type FormStock struct {
	Sucursal string `json:"sucursal"`
	Stock    string `json:"stock"`
	Minimo   string `json:"minimo"`
	Visto    string `json:"visto"`
}

// Producto es la ficha ya validada (lo que daba productoSchema).
type Producto struct {
	ID, Name, Slug, CategoryID                    string
	Subcategory, SubcategoryID, Brand, Imputacion *string
	// Usos y Cuidados son la ficha pública (migración 00095).
	Usos, Cuidados                               *string
	Description, Unit, FormaDeVenta, AlicuotaIva string
	PrecioMediaPct                               float64
	// Las fracciones que se venden además de la entera (00479).
	Fracciones                []string
	RecargoElaboracionPct     *float64
	Featured, APedido, Active bool
	Imagen                    string
	// Atributos ya normalizados; AtributoLibre, nil si no usa el libre.
	Atributos     []string
	AtributoLibre *string
	Fotos         []FotoDelAlta
	Variantes     []Variante
}

// Variante ya validada. Las medidas en mm pueden faltar; las cantidades,
// redondeadas a 3 decimales como cantidadDeStock.
type Variante struct {
	ID, SKU, Label                        string
	LargoMm, AnchoMm, EspesorMm           *float64
	Material, Color, Terminacion, Calidad string
	ValorLibre                            string
	CodigoBarras                          string
	PrecioGeneral, PrecioProfesional      string
	// Lo que la ficha mostraba al abrirse; nil si no vino (un alta).
	PrecioGeneralVisto, PrecioProfesionalVisto *float64
	Stocks                                     []StockDeSucursal
}

// StockDeSucursal es el stock validado de una sucursal. La sucursal va por id
// (Sucursal) o, en el formato viejo, por slug.
type StockDeSucursal struct {
	Sucursal, Slug string
	// Los nombres de los campos, para señalar el error en la pantalla.
	CampoSucursal, CampoStock, CampoMinimo string
	// Stock nil: no vino, el físico no se toca. Mínimo nil: queda en 0.
	Stock, Minimo *float64
	// Visto nil: no vino (un alta, o quien no lo manda).
	Visto *float64
}

// StockDe es el de la sucursal con ese slug (formato viejo), o nil.
func (v Variante) StockDe(slug string) *StockDeSucursal {
	for i := range v.Stocks {
		if v.Stocks[i].Slug == slug {
			return &v.Stocks[i]
		}
	}
	return nil
}

// visto lee lo que la pantalla vio al abrir la ficha. No es un dato del
// usuario: si no se entiende, es como si no hubiera venido.
func visto(s string) *float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	n := NumeroDelCampo(s)
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return nil
	}
	n = jsmath.Round(n*1000) / 1000
	return &n
}

// UnidadesDeProducto en el orden del enum del TS.
var UnidadesDeProducto = []string{"unidad", "metro_lineal", "metro_cuadrado", "tabla", "placa", "rollo", "par", "juego", "kg", "litro", "tira"}

// AdmiteDecimales: las unidades que se fraccionan (lib/unidades.ts).
func AdmiteDecimales(u string) bool {
	switch u {
	case "metro_lineal", "metro_cuadrado", "placa", "kg", "litro":
		return true
	}
	return false
}

// ErrorDeCampo es el primer problema del formulario, como issues[0] de zod:
// el mensaje y el camino del campo («variantes.0.sku»).
type ErrorDeCampo struct{ Mensaje, Campo string }

func (e *ErrorDeCampo) Error() string { return e.Mensaje }

// Problema lo pasa a problem+json con el campo, que el formulario resalta.
func (e *ErrorDeCampo) Problema() *plataforma.Problema {
	return plataforma.Invalido(map[string]string{e.Campo: e.Mensaje})
}

var reSlug = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// validador junta los problemas en el orden en que zod los encuentra y se
// queda con el primero.
type validador struct{ primero *ErrorDeCampo }

func (v *validador) mal(campo, mensaje string) {
	if v.primero == nil {
		v.primero = &ErrorDeCampo{mensaje, campo}
	}
}

func demasiadoLargo(n int) string {
	return "Too big: expected string to have <=" + strconv.Itoa(n) + " characters"
}

func (v *validador) texto(campo, s string, min, max int, msjMin string) string {
	s = strings.TrimSpace(s)
	switch largo := plataforma.LargoJS(s); {
	case largo < min:
		if msjMin == "" {
			msjMin = "Too small: expected string to have >=" + strconv.Itoa(min) + " characters"
		}
		v.mal(campo, msjMin)
	case max > 0 && largo > max:
		v.mal(campo, demasiadoLargo(max))
	}
	return s
}

// opcional es un texto con trim y tope que puede no venir: "" es nil.
func (v *validador) opcional(campo, s string, max int) *string {
	if s == "" {
		return nil
	}
	t := v.texto(campo, s, 0, max, "")
	return &t
}

func positivo(n float64) bool { return !math.IsNaN(n) && !math.IsInf(n, 0) && n >= 0 }

// reemplazarComa es .replace(",", ".") de JS: solo la primera.
func reemplazarComa(s string) string { return strings.Replace(s, ",", ".", 1) }

// NumeroDelCampo es el único lugar donde la ficha lee un número escrito:
// «2,15», «18,5» y «0,75» con coma; «1.830» es mil ochocientos treinta y
// «1.250,5», con decimales. Es la lectura de los campos de plata
// (precios.ParsearImporte) y la de numeroDelCampo en la pantalla
// (lib/catalogo/atributos.ts). Antes las medidas y el stock solo cambiaban
// la primera coma por un punto: «1.250,5» no se entendía y el navegador,
// con type="number", ni dejaba escribir la coma. Vacío o ilegible es NaN.
func NumeroDelCampo(s string) float64 {
	return precios.ParsearImporte(strings.TrimSpace(s))
}

// medida es un largo, un ancho o un espesor en mm, con decimales.
func (v *validador) medida(campo, s string) *float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	n := NumeroDelCampo(s)
	if !positivo(n) {
		v.mal(campo, "Tiene que ser un número positivo.")
		return nil
	}
	return &n
}

func (v *validador) cantidad(campo, s string) *float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	n := NumeroDelCampo(s)
	if !positivo(n) {
		v.mal(campo, "Tiene que ser un número positivo.")
		return nil
	}
	n = jsmath.Round(n*1000) / 1000
	return &n
}

// precio se lee como cualquier otro campo de plata del panel (Precios,
// Compras, Caja): «55.000» son cincuenta y cinco mil y «84.500,50», con
// centavos. Solo cambiar la coma por el punto guardaba «55.000» como $ 55
// (recorrido M4-001).
func (v *validador) precio(campo, s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "0"
	}
	n := precios.ParsearImporte(s)
	if !positivo(n) {
		v.mal(campo, "Revisá el precio.")
		return s
	}
	return strconv.FormatFloat(n, 'f', -1, 64)
}

// precioVisto lee el precio que la ficha mostraba al abrirse. Vacío es sin
// precio (0); lo que no se entiende es como si no hubiera venido.
func precioVisto(s *string) *float64 {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	n := 0.0
	if t != "" {
		n = precios.ParsearImporte(t)
	}
	if math.IsNaN(n) || math.IsInf(n, 0) || n < 0 {
		return nil
	}
	return &n
}

func (v *validador) uuid(campo, s, mensaje string) {
	if !plataforma.UUIDValido(s) {
		if mensaje == "" {
			mensaje = "Invalid UUID"
		}
		v.mal(campo, mensaje)
	}
}

// urlValida: lo que aceptaba z.string().url(), pero solo http y https (zod
// también deja pasar «javascript:…»; el mensaje ya pide https).
func urlValida(s string) bool {
	if strings.ContainsAny(s, " \t\n") {
		return false
	}
	// Las fotos del propio sitio son rutas: desde la migración 00091 las de
	// muestra viven en /fotos/ y las subidas en /subidas/. Sin esto, ningún
	// producto con foto se podía volver a guardar desde el panel.
	if strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "//") {
		return true
	}
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != ""
}

// Validar es productoSchema.safeParse sobre lo que armaba parsearFormulario.
func Validar(f FormProducto) (Producto, *ErrorDeCampo) {
	var v validador
	p := Producto{Featured: f.Featured, APedido: f.APedido, Active: f.Active}

	if f.ID != "" {
		v.uuid("id", f.ID, "")
		p.ID = f.ID
	}
	p.Name = v.texto("name", f.Name, 2, 160, "El nombre es obligatorio.")
	p.Slug = strings.TrimSpace(f.Slug)
	switch largo := plataforma.LargoJS(p.Slug); {
	case largo < 2:
		v.mal("slug", "Too small: expected string to have >=2 characters")
	case largo > 160:
		v.mal("slug", demasiadoLargo(160))
	case !reSlug.MatchString(p.Slug):
		v.mal("slug", "Solo se pueden usar minúsculas, números y guiones (sin espacios ni acentos).")
	}
	v.uuid("categoryId", f.CategoryID, "Elegí una categoría.")
	p.CategoryID = f.CategoryID
	p.Subcategory = v.opcional("subcategory", f.Subcategory, 80)
	if f.SubcategoryID != "" {
		v.uuid("subcategoryId", f.SubcategoryID, "")
		p.SubcategoryID = &f.SubcategoryID
	}
	p.Description = v.texto("description", f.Description, 0, 2000, "")
	p.Brand = v.opcional("brand", f.Brand, 80)

	p.Unit = f.Unit
	unidadValida := false
	for _, u := range UnidadesDeProducto {
		unidadValida = unidadValida || u == f.Unit
	}
	if !unidadValida {
		v.mal("unit", `Invalid option: expected one of "unidad"|"metro_lineal"|"metro_cuadrado"|"tabla"|"placa"|"rollo"|"par"|"juego"|"kg"|"litro"|"tira"`)
	}
	p.FormaDeVenta = f.FormaDeVenta
	if p.FormaDeVenta == "" {
		p.FormaDeVenta = "entera"
	}
	if p.FormaDeVenta != "entera" && p.FormaDeVenta != "entera_o_media" && p.FormaDeVenta != "metro_cuadrado" {
		v.mal("formaDeVenta", `Invalid option: expected one of "entera"|"entera_o_media"|"metro_cuadrado"`)
	}
	media := f.PrecioMediaPct
	if strings.TrimSpace(media) == "" {
		media = "62,5"
	}
	switch p.PrecioMediaPct = NumeroDelCampo(media); {
	case math.IsNaN(p.PrecioMediaPct):
		v.mal("precioMediaPct", "Invalid input: expected number, received NaN")
	case p.PrecioMediaPct < 1:
		v.mal("precioMediaPct", "El precio de la media tiene que ser mayor a cero.")
	case p.PrecioMediaPct > 100:
		v.mal("precioMediaPct", "La media no puede costar más que la entera.")
	}
	p.Fracciones = fraccionesDelFormulario(f.Fracciones, p.Unit, p.FormaDeVenta)
	p.AlicuotaIva = f.AlicuotaIva
	if p.AlicuotaIva == "" {
		p.AlicuotaIva = "21"
	}
	if p.AlicuotaIva != "21" && p.AlicuotaIva != "10.5" && p.AlicuotaIva != "0" {
		// El orden es el de las claves de un objeto JS: primero las que
		// parecen enteros.
		v.mal("alicuotaIva", `Invalid option: expected one of "0"|"21"|"10.5"`)
	}
	if f.RecargoElaboracionPct != "" {
		switch r := NumeroDelCampo(f.RecargoElaboracionPct); {
		case math.IsNaN(r):
			v.mal("recargoElaboracionPct", "Invalid input: expected number, received NaN")
		case r < 0:
			v.mal("recargoElaboracionPct", "Too small: expected number to be >=0")
		case r > 500:
			v.mal("recargoElaboracionPct", "Too big: expected number to be <=500")
		default:
			p.RecargoElaboracionPct = &r
		}
	}
	p.Imputacion = v.opcional("imputacion", f.Imputacion, 80)
	p.Usos = v.opcional("usos", strings.TrimSpace(f.Usos), 3000)
	p.Cuidados = v.opcional("cuidados", strings.TrimSpace(f.Cuidados), 3000)
	// .trim().url().or(z.literal("")): el literal se compara sin recortar.
	if f.Imagen != "" {
		p.Imagen = strings.TrimSpace(f.Imagen)
		if !urlValida(p.Imagen) {
			v.mal("imagen", "Pegá la dirección completa de la foto; tiene que empezar con https://")
		}
	}

	p.Atributos = atributos.Normalizar(f.Atributos)
	if slices.Contains(p.Atributos, atributos.Libre) {
		libre := v.texto("atributoLibre", f.AtributoLibre, 1, 40, "Poné cómo se llama el atributo libre: «Presentación», «Tipo».")
		p.AtributoLibre = &libre
	}
	p.Fotos = f.Fotos
	for i, foto := range p.Fotos {
		v.uuid("fotos."+strconv.Itoa(i)+".id", foto.ID, "")
	}

	if len(f.Variantes) == 0 {
		v.mal("variantes", "Cargá al menos una medida o presentación.")
	}
	for i, fv := range f.Variantes {
		c := "variantes." + strconv.Itoa(i) + "."
		var x Variante
		if fv.ID != "" {
			v.uuid(c+"id", fv.ID, "")
			x.ID = fv.ID
		}
		x.SKU = v.texto(c+"sku", fv.SKU, 2, 60, "El código tiene que tener al menos 2 letras o números.")
		for k, otra := range p.Variantes {
			if x.SKU != "" && strings.EqualFold(otra.SKU, x.SKU) {
				v.mal(c+"sku", "El código "+x.SKU+" ya está en la medida "+strconv.Itoa(k+1)+".")
			}
		}
		etiqueta := fv.Label
		if strings.TrimSpace(etiqueta) == "" && len(p.Atributos) > 0 {
			etiqueta = atributos.Etiqueta(p.Atributos, valoresDe(fv))
		}
		x.Label = v.texto(c+"label", etiqueta, 1, 120, "Poné cómo se muestra la medida.")
		x.LargoMm = v.medida(c+"largoMm", fv.LargoMm)
		x.AnchoMm = v.medida(c+"anchoMm", fv.AnchoMm)
		x.EspesorMm = v.medida(c+"espesorMm", fv.EspesorMm)
		if x.EspesorMm != nil {
			// La columna guarda dos decimales (00490).
			e := math.Round(*x.EspesorMm*100) / 100
			x.EspesorMm = &e
			if e >= 100000 {
				v.mal(c+"espesorMm", "Revisá el espesor: va en milímetros.")
			}
		}
		x.Material = v.texto(c+"material", fv.Material, 0, 80, "")
		x.Color = v.texto(c+"color", fv.Color, 0, 80, "")
		x.Terminacion = v.texto(c+"terminacion", fv.Terminacion, 0, 80, "")
		x.Calidad = v.texto(c+"calidad", fv.Calidad, 0, 80, "")
		x.ValorLibre = v.texto(c+"valorLibre", fv.ValorLibre, 0, 80, "")
		x.CodigoBarras = v.texto(c+"codigoBarras", fv.CodigoBarras, 0, 60, "")
		x.PrecioGeneral = v.precio(c+"precioGeneral", fv.PrecioGeneral)
		x.PrecioProfesional = v.precio(c+"precioProfesional", fv.PrecioProfesional)
		x.PrecioGeneralVisto = precioVisto(fv.PrecioGeneralVisto)
		x.PrecioProfesionalVisto = precioVisto(fv.PrecioProfesionalVisto)
		if len(fv.Stocks) > 0 {
			repetida := map[string]bool{}
			for k, st := range fv.Stocks {
				cs := c + "stocks." + strconv.Itoa(k) + "."
				if !plataforma.UUIDValido(st.Sucursal) {
					v.mal(cs+"sucursal", "No se encontró la sucursal.")
					continue
				}
				if repetida[st.Sucursal] {
					v.mal(cs+"sucursal", "La sucursal está dos veces.")
					continue
				}
				repetida[st.Sucursal] = true
				x.Stocks = append(x.Stocks, StockDeSucursal{Sucursal: st.Sucursal, CampoSucursal: cs + "sucursal",
					CampoStock: cs + "stock", CampoMinimo: cs + "minimo",
					Stock: v.cantidad(cs+"stock", st.Stock), Minimo: v.cantidad(cs+"minimo", st.Minimo)})
				if x.ID != "" {
					x.Stocks[len(x.Stocks)-1].Visto = visto(st.Visto)
				}
			}
		} else {
			// El formato viejo, en el orden en que lo validaba zod.
			central := StockDeSucursal{Slug: "casa-central", CampoStock: c + "stockCentral", CampoMinimo: c + "minCentral"}
			aserradero := StockDeSucursal{Slug: "aserradero", CampoStock: c + "stockAserradero", CampoMinimo: c + "minAserradero"}
			central.Stock = v.cantidad(central.CampoStock, fv.StockCentral)
			aserradero.Stock = v.cantidad(aserradero.CampoStock, fv.StockAserradero)
			central.Minimo = v.cantidad(central.CampoMinimo, fv.MinCentral)
			aserradero.Minimo = v.cantidad(aserradero.CampoMinimo, fv.MinAserradero)
			if x.ID != "" {
				central.Visto = visto(fv.StockCentralVisto)
				aserradero.Visto = visto(fv.StockAserraderoVisto)
			}
			x.Stocks = []StockDeSucursal{central, aserradero}
		}
		p.Variantes = append(p.Variantes, x)
	}
	if v.primero != nil {
		return Producto{}, v.primero
	}

	// Dos variantes con los mismos atributos no se pueden elegir en el sitio:
	// el selector no sabría cuál es cuál.
	if len(p.Atributos) > 0 {
		vistas := map[string]int{}
		for i, x := range p.Variantes {
			clave := atributos.Etiqueta(p.Atributos, valoresDeVariante(x))
			if clave == "" {
				continue
			}
			if k, ya := vistas[clave]; ya {
				v.mal("variantes."+strconv.Itoa(i)+"."+campoDelPrimero(p.Atributos),
					"La variante "+strconv.Itoa(i+1)+" es igual a la "+strconv.Itoa(k+1)+" ("+clave+"): cambiá algún atributo o sacala.")
				break
			}
			vistas[clave] = i
		}
	}

	// El superRefine: solo corre si lo de arriba validó.
	if p.Unit == "placa" && p.FormaDeVenta == "metro_cuadrado" {
		for i, x := range p.Variantes {
			if x.LargoMm == nil || *x.LargoMm == 0 || x.AnchoMm == nil || *x.AnchoMm == 0 {
				nombre := x.Label
				if nombre == "" {
					nombre = x.SKU
				}
				v.mal("variantes."+strconv.Itoa(i)+".largoMm", "Para vender por m², «"+nombre+"» necesita largo y ancho de la placa.")
			}
		}
	}
	if !AdmiteDecimales(p.Unit) {
		for _, x := range p.Variantes {
			// Primero los stocks y después los mínimos, como lo revisaba zod.
			type campo struct {
				nombre string
				valor  *float64
			}
			var campos []campo
			for _, st := range x.Stocks {
				campos = append(campos, campo{st.CampoStock, st.Stock})
			}
			for _, st := range x.Stocks {
				campos = append(campos, campo{st.CampoMinimo, st.Minimo})
			}
			for _, c := range campos {
				if c.valor != nil && *c.valor != math.Trunc(*c.valor) {
					v.mal(c.nombre, "Este producto se cuenta en unidades enteras: el stock va sin decimales.")
				}
			}
		}
	}
	if v.primero != nil {
		return Producto{}, v.primero
	}
	return p, nil
}

// GenerarSlug es generarSlug: sin tildes, minúsculas y guiones.
func GenerarSlug(s string) string {
	s = strings.ToLower(quitarTildes(s))
	var b strings.Builder
	guion := false
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			if guion && b.Len() > 0 {
				b.WriteByte('-')
			}
			guion = false
			b.WriteRune(r)
		} else {
			guion = true
		}
	}
	return b.String()
}

// quitarTildes es normalize("NFD") y sacar las marcas combinantes.
func quitarTildes(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(s) {
		if r >= 0x300 && r <= 0x36f {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// FraccionesQueSeVenden son las fracciones de placa que se pueden elegir, en
// el orden de la ficha (las mismas que cortes.FraccionesQueSeVenden).
var FraccionesQueSeVenden = []string{"1/2", "1/3", "2/3", "1/4", "3/4"}

// fraccionesDelFormulario deja las conocidas, sin repetir y en orden. Solo
// una placa que se vende partida tiene fracciones, y por lo menos la media:
// «entera o media» sin ninguna marcada es la media sola, como siempre.
func fraccionesDelFormulario(elegidas []string, unidad, forma string) []string {
	out := []string{}
	if unidad != "placa" || forma != "entera_o_media" {
		return out
	}
	for _, f := range FraccionesQueSeVenden {
		if slices.Contains(elegidas, f) {
			out = append(out, f)
		}
	}
	if len(out) == 0 {
		out = []string{"1/2"}
	}
	return out
}

// valoresDeVariante son los atributos de una variante ya validada.
func valoresDeVariante(x Variante) atributos.Valores {
	return atributos.Valores{LargoMm: mm(x.LargoMm), AnchoMm: mm(x.AnchoMm), EspesorMm: x.EspesorMm,
		Material: x.Material, Color: x.Color, Terminacion: x.Terminacion, Calidad: x.Calidad, Libre: x.ValorLibre}
}

// valoresDe lee los atributos del formulario para armar la etiqueta; lo
// ilegible no suma (el error lo da su campo).
func valoresDe(fv FormVariante) atributos.Valores {
	var aux validador
	x := Variante{LargoMm: aux.medida("", fv.LargoMm), AnchoMm: aux.medida("", fv.AnchoMm), EspesorMm: aux.medida("", fv.EspesorMm),
		Material: fv.Material, Color: fv.Color, Terminacion: fv.Terminacion, Calidad: fv.Calidad, ValorLibre: fv.ValorLibre}
	if x.EspesorMm != nil {
		e := math.Round(*x.EspesorMm*100) / 100
		x.EspesorMm = &e
	}
	return valoresDeVariante(x)
}

// campoDelPrimero es el campo de la grilla donde se marca una variante
// repetida: el del primer atributo.
func campoDelPrimero(lista []string) string {
	switch lista[0] {
	case atributos.Medida, atributos.Largo:
		return "largoMm"
	case atributos.Ancho:
		return "anchoMm"
	case atributos.Espesor:
		return "espesorMm"
	case atributos.Libre:
		return "valorLibre"
	}
	return lista[0]
}
