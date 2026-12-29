package fiscal

import (
	"strings"

	cuits "mjbj/internal/cuit"
)

// La factura que pidió quien compró en el sitio (migración 01330): la
// condición frente al IVA, el CUIT, la razón social, el domicilio fiscal y
// el correo, guardados en el pedido. Van en el pedido y no solo en la ficha
// porque la mayoría compra sin cuenta, y porque una ficha con otro CUIT (la
// de un carpintero que compra para la empresa de un cliente) no tiene por
// qué cambiar: la factura de esa compra sale a nombre de lo que se pidió.

// Provincias son las 24 jurisdicciones, como se escriben en el domicilio
// fiscal. El formulario del sitio ofrece estas (lib/checkout/factura.ts).
var Provincias = []string{
	"Buenos Aires", "Ciudad Autónoma de Buenos Aires", "Catamarca", "Chaco", "Chubut", "Córdoba", "Corrientes",
	"Entre Ríos", "Formosa", "Jujuy", "La Pampa", "La Rioja", "Mendoza", "Misiones", "Neuquén", "Río Negro", "Salta",
	"San Juan", "San Luis", "Santa Cruz", "Santa Fe", "Santiago del Estero", "Tierra del Fuego", "Tucumán",
}

// EsProvincia dice si p es una de Provincias, tal cual.
func EsProvincia(p string) bool {
	for _, x := range Provincias {
		if x == p {
			return true
		}
	}
	return false
}

// CondicionesConCuit son las que el sitio ofrece para facturar a un CUIT:
// el consumidor final va sin CUIT y el no categorizado no se ofrece (ARCA
// lo admite, pero nadie lo pide en una compra).
var CondicionesConCuit = []string{ResponsableInscripto, Monotributista, Exento}

// FacturaPedida es lo que se guardó en el pedido. Condicion vacía es «no
// pidió nada»: la factura sale como siempre, con la ficha.
type FacturaPedida struct {
	Condicion    string `json:"condicionIva"`
	Cuit         string `json:"cuit"`
	RazonSocial  string `json:"razonSocial"`
	Calle        string `json:"calle"`
	Localidad    string `json:"localidad"`
	Provincia    string `json:"provincia"`
	CodigoPostal string `json:"codigoPostal"`
	Email        string `json:"email"`
}

// ConCuit: pidió factura a un CUIT (no la de consumidor final).
func (f *FacturaPedida) ConCuit() bool { return f != nil && f.Cuit != "" }

// Domicilio es el domicilio fiscal en un renglón, como va en la factura:
// «Av. Colón 1234, Mar del Plata (7600), Buenos Aires». Vacío si no hay.
func (f *FacturaPedida) Domicilio() string {
	if f == nil {
		return ""
	}
	return DomicilioEnUnRenglon(f.Calle, f.Localidad, f.Provincia, f.CodigoPostal)
}

// DomicilioEnUnRenglon arma el domicilio con lo que haya.
func DomicilioEnUnRenglon(calle, localidad, provincia, cp string) string {
	var partes []string
	if c := strings.TrimSpace(calle); c != "" {
		partes = append(partes, c)
	}
	l := strings.TrimSpace(localidad)
	if cp = strings.TrimSpace(cp); cp != "" {
		if l != "" {
			l += " (" + cp + ")"
		} else {
			l = "CP " + cp
		}
	}
	if l != "" {
		partes = append(partes, l)
	}
	if p := strings.TrimSpace(provincia); p != "" {
		partes = append(partes, p)
	}
	return strings.Join(partes, ", ")
}

// Rotulo es como se nombra en el panel, el correo y el seguimiento:
// «Factura A · CUIT 30-58944525-9 · Maderera S.R.L.». La letra la decide
// quien llama (la regla del monotributista y la condición del emisor).
// Vacío si no pidió factura a un CUIT.
func (f *FacturaPedida) Rotulo(letra string) string {
	if !f.ConCuit() {
		return ""
	}
	r := "Factura " + letra + " · CUIT " + cuits.FormatearLargo(f.Cuit)
	if f.RazonSocial != "" {
		r += " · " + f.RazonSocial
	}
	return r
}
