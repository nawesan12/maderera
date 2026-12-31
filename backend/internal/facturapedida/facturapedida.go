package facturapedida

import (
	"regexp"
	"strings"

	"mjbj/internal/cuit"
	"mjbj/internal/fiscal"
	"mjbj/internal/plataforma"
	"mjbj/internal/zodjs"
)

// «¿Qué factura necesitás?» (pedido de Nahuel, 29/12): consumidor final,
// como siempre, o a un CUIT con sus datos. Lo lee y lo valida Go, en la
// compra (checkout) y en la corrección desde el panel (facturacion); la
// pantalla (lib/checkout/factura.ts) repite las reglas y los mensajes solo
// para marcar el campo antes del viaje.

// Los dos valores del campo «factura».
const (
	ConsumidorFinal = "consumidor_final"
	ConCuit         = "cuit"
)

// Mensajes de la factura a un CUIT. Cortos: van al lado del campo.
const (
	MsjCuit      = "Escribí el CUIT, con o sin guiones."
	MsjCuitLargo = "El CUIT tiene 11 números."
	MsjCuitMal   = "Ese CUIT no es válido: revisá los números."
	MsjRazon     = "Escribí la razón social."
	MsjCondicion = "Elegí la condición frente al IVA."
	MsjCalle     = "Escribí la calle y el número."
	MsjLocalidad = "Escribí la localidad."
	MsjProvincia = "Elegí la provincia."
	MsjCodigo    = "Revisá el código postal."
	MsjCorreo    = "Revisá el correo para la factura."
	MsjConDni    = "Para facturar a un CUIT hace falta un CUIT, no un DNI."
)

// El código postal: los cuatro números de siempre o el CPA («B7600ABC»).
var reCodigoPostal = regexp.MustCompile(`^(?:\d{4}|[A-Za-z]\d{4}[A-Za-z]{3})$`)

// Leer lee los campos de la factura (después de los de siempre: el
// primer error de los datos de contacto sigue siendo el mismo que antes).
// Devuelve nil si es consumidor final.
func Leer(l *zodjs.Lector, m map[string]any, contacto string) *fiscal.FacturaPedida {
	tipo := l.Opcion("factura", zodjs.Opciones{Defecto: ConsumidorFinal}, ConsumidorFinal, ConCuit)
	if tipo == nil || *tipo != ConCuit {
		return nil
	}
	texto := func(campo string, max int) string {
		v, _ := m[campo].(string)
		v = zodjs.TrimJS(v)
		if zodjs.LargoJS(v) > max {
			l.Mal(campo, "Es demasiado largo.")
		}
		return v
	}
	f := &fiscal.FacturaPedida{}
	crudo := texto("facturaCuit", 20)
	digitos := cuit.SoloDigitos(crudo)
	switch {
	case crudo == "":
		l.Mal("facturaCuit", MsjCuit)
	case strings.Trim(crudo, "0123456789-. ") != "":
		l.Mal("facturaCuit", MsjCuitLargo)
	case len(digitos) == 7 || len(digitos) == 8:
		l.Mal("facturaCuit", MsjConDni)
	case len(digitos) != 11:
		l.Mal("facturaCuit", MsjCuitLargo)
	case !cuit.Valido(digitos):
		l.Mal("facturaCuit", MsjCuitMal)
	}
	f.Cuit = digitos
	if f.RazonSocial = texto("facturaRazonSocial", 160); zodjs.LargoJS(f.RazonSocial) < 2 {
		l.Mal("facturaRazonSocial", MsjRazon)
	}
	cond, _ := m["facturaCondicionIva"].(string)
	valida := false
	for _, c := range fiscal.CondicionesConCuit {
		valida = valida || c == cond
	}
	if !valida {
		l.Mal("facturaCondicionIva", MsjCondicion)
	}
	f.Condicion = cond
	if f.Calle = texto("facturaCalle", 160); zodjs.LargoJS(f.Calle) < 3 {
		l.Mal("facturaCalle", MsjCalle)
	}
	if f.Localidad = texto("facturaLocalidad", 80); zodjs.LargoJS(f.Localidad) < 2 {
		l.Mal("facturaLocalidad", MsjLocalidad)
	}
	if f.Provincia = texto("facturaProvincia", 60); !fiscal.EsProvincia(f.Provincia) {
		l.Mal("facturaProvincia", MsjProvincia)
	}
	if f.CodigoPostal = strings.ToUpper(texto("facturaCodigoPostal", 10)); !reCodigoPostal.MatchString(f.CodigoPostal) {
		l.Mal("facturaCodigoPostal", MsjCodigo)
	}
	// Sin correo propio para la factura, va al de la compra.
	if f.Email = texto("facturaEmail", 160); f.Email == "" {
		f.Email = contacto
	} else if !plataforma.CorreoValido(f.Email) {
		l.Mal("facturaEmail", MsjCorreo)
	}
	return f
}

// LeerSuelta lee solo la factura: la corrección desde el panel
// (facturacion.CorregirFacturaPedida). Devuelve el primer campo con error y
// su mensaje. Nil con «consumidor final».
func LeerSuelta(m map[string]any, contacto string) (f *fiscal.FacturaPedida, campo, mensaje string) {
	l := zodjs.Leer(m)
	f = Leer(l, m, contacto)
	campo, mensaje = l.Primero()
	return f, campo, mensaje
}
