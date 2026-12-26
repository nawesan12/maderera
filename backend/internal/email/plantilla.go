package email

import (
	"net/url"
	"regexp"
	"strings"

	"mjbj/internal/formato"
	"mjbj/internal/sucursales"
)

// La plantilla de los correos (scripts/golden/originales/email/plantillas.ts → envolver): HTML con
// tablas y estilos en línea, que es lo único que se ve igual en Gmail, en
// Outlook y en el Mail del iPhone, y su versión en texto plano, que los
// filtros de spam piden. El golden (testdata/golden/email) la compara byte a
// byte con la del TS.

const (
	naranja       = "#F16A00"
	naranjaOscuro = "#B83300"
	gris          = "#1E1A16"
	grisSuave     = "#6B625A"
	crema         = "#F9F4EE"
	borde         = "#E4DCD1"
	blanco        = "#FFFFFF"
	fuente        = "-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif"
	// accion es el naranja de los botones del sitio (--accion de
	// app/globals.css): el blanco sobre él da 4,6:1. Sobre el de marca
	// (#F16A00) daba 3,1:1, que no alcanza para un texto de 15 px.
	accion = "#CF4700"
	// soloClaro le dice a Apple Mail y a Outlook que el correo no se
	// invierte en modo oscuro: la franja de arriba pasaba a gris claro y el
	// botón quedaba con letras negras. Gmail no lo lee e invierte igual, y
	// se sigue leyendo (docs/lo-que-sale-hacia-afuera.md).
	soloClaro = `<meta name="color-scheme" content="light only">
<meta name="supported-color-schemes" content="light only">
<style>:root{color-scheme:light only;}</style>
`
)

// fondoDelBoton y metaDeColor cambian solo en los golden contra el TS
// (ComoElTS), que tenía el naranja de marca y no decía nada del modo oscuro.
var (
	fondoDelBoton = accion
	metaDeColor   = soloClaro
)

// escapador es uno solo para el paquete: armarlo en cada llamada eran unos
// 98 KB por correo de campaña. Un Replacer se puede usar desde varias
// goroutines a la vez.
var escapador = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")

// Escapar prepara texto de afuera para meterlo en el HTML. Envolver ya
// escapa todo lo que es texto (Opciones.Parrafos, Cierre, los datos…): esto
// es para armar un HTML a mano con algo de afuera adentro.
func Escapar(t string) string { return escapador.Replace(t) }

// HTML es un fragmento que ya es HTML y va tal cual en el correo: los
// párrafos con <strong> o <br> de las plantillas propias y el cuerpo de una
// campaña. Quien lo arma escapa lo que venga de afuera (Escapar).
//
// Es un tipo aparte para que el HTML crudo sea una decisión y no lo que
// pasa por defecto (revisión de seguridad, 22/12/2026): los párrafos y el
// cierre iban crudos, y el correo de invitación a una cuenta metía ahí el
// nombre de quien invitaba, que es texto libre del usuario.
type HTML string

// Bloque es una fila etiqueta/valor.
type Bloque struct{ Etiqueta, Valor string }

// LineaCorreo es un renglón de un pedido o un remito. Importe nil: sin
// precio (un remito no lleva).
type LineaCorreo struct {
	Descripcion string
	Cantidad    string
	Unidad      string
	Importe     *float64
}

// Enlace es el botón.
type Enlace struct{ Texto, URL string }

// Imagen va arriba del título (las campañas).
type Imagen struct{ URL, Alt string }

// Pie es algo más para el pie: el enlace de baja.
type Pie struct{ HTML, Texto string }

// Opciones del correo.
//
// Todo lo que es string es texto y se escapa; lo que es HTML va tal cual.
type Opciones struct {
	Titulo   string
	Adelanto string // la primera línea que se ve en la bandeja
	Saludo   string
	// Parrafos son texto: se escapan.
	Parrafos []string
	// ParrafosHTML van después de Parrafos, tal cual (ver HTML).
	ParrafosHTML []HTML
	Datos        []Bloque
	Lineas       []LineaCorreo
	Total        *float64
	CTA          *Enlace
	// Cierre es texto: se escapa. CierreHTML, si está, va en su lugar tal
	// cual (ver HTML).
	Cierre     string
	CierreHTML HTML
	Imagen     *Imagen
	Pie        *Pie
	// Tabla es un listado en columnas, debajo de los datos: el reporte de
	// quienes bajaron el catálogo de Moldava.
	Tabla *Tabla
}

// Tabla son columnas con su encabezado, las filas y un pie (el total). Los
// textos van tal cual: se escapan al armar el correo.
type Tabla struct {
	Columnas []string
	Filas    [][]string
	Pie      []string
}

func celdas(xs []string, estilo string, ultima string) string {
	var b strings.Builder
	for i, x := range xs {
		e := estilo
		// Solo la primera columna (el nombre) parte en renglones: un
		// teléfono o una fecha cortados al medio no se leen.
		if i > 0 {
			e += "white-space:nowrap;"
		}
		if i == len(xs)-1 && ultima != "" {
			e += ultima
		}
		b.WriteString(`<td style="` + e + `">` + Escapar(x) + `</td>`)
	}
	return b.String()
}

func tablaHTML(t *Tabla) string {
	if t == nil {
		return ""
	}
	base := "padding:9px 8px 9px 0;font-size:14px;vertical-align:top;"
	derecha := "text-align:right;white-space:nowrap;padding-right:0;"
	filas := ""
	for _, f := range t.Filas {
		filas += `<tr>` + celdas(f, base+"border-bottom:1px solid "+borde+";color:"+gris+";", derecha) + `</tr>`
	}
	pie := ""
	if len(t.Pie) > 0 {
		pie = `<tr>` + celdas(t.Pie, "padding:14px 8px 0 0;font-size:15px;font-weight:700;color:"+gris+";", derecha) + `</tr>`
	}
	return `<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="margin:18px 0;border-collapse:collapse;">
        <tr>` + celdas(t.Columnas, "padding:0 8px 8px 0;font-size:12px;font-weight:600;color:"+grisSuave+";border-bottom:1px solid "+borde+";", derecha) + `</tr>
        ` + filas + pie + `
       </table>`
}

var etiquetas = regexp.MustCompile(`<[^>]+>`)

func sinEtiquetas(s string) string { return etiquetas.ReplaceAllString(s, "") }

func filaDato(b Bloque) string {
	return `<tr>
    <td style="padding:6px 0;font-size:14px;color:` + grisSuave + `;">` + Escapar(b.Etiqueta) + `</td>
    <td style="padding:6px 0;font-size:14px;color:` + gris + `;font-weight:600;text-align:right;">` + Escapar(b.Valor) + `</td>
  </tr>`
}

func cantidadDe(l LineaCorreo) string {
	if l.Unidad != "" {
		return l.Cantidad + " " + UnidadDelCorreo(l.Unidad, l.Cantidad)
	}
	return l.Cantidad
}

// unidadesDelCorreo son las unidades de order_items dichas como en el resto
// de lo que lee el cliente: el corte se cobra por pasada y se dice «cortes»
// (como el remito y el mostrador), y lo abreviado no se pluraliza.
var unidadesDelCorreo = map[string][2]string{
	"pasada":         {"corte", "cortes"},
	"metro_lineal":   {"m", "m"},
	"metro_cuadrado": {"m²", "m²"},
	"litro":          {"l", "l"},
	"kg":             {"kg", "kg"},
	"media_placa":    {"media placa", "medias placas"},
}

// UnidadDelCorreo concuerda la unidad con la cantidad: el pedido recibido
// decía «Corte a medida · 4 piezas (5 pasada)» (la tienda encendida,
// 26/12/2026). La cantidad llega ya escrita («5», «2.5»).
func UnidadDelCorreo(u, cantidad string) string {
	uno := cantidad == "1"
	if par, ok := unidadesDelCorreo[u]; ok {
		if uno {
			return par[0]
		}
		return par[1]
	}
	u = strings.ReplaceAll(u, "_", " ")
	if uno || u == "" || strings.HasSuffix(u, "s") || strings.ContainsAny(u, ". ²") || len([]rune(u)) <= 2 {
		return u
	}
	if strings.ContainsAny(u[len(u)-1:], "aeiou") {
		return u + "s"
	}
	return u + "es"
}

func filaLinea(l LineaCorreo) string {
	importe := ""
	if l.Importe != nil {
		importe = `<td style="padding:10px 0;border-bottom:1px solid ` + borde + `;font-size:14px;color:` + gris + `;text-align:right;white-space:nowrap;">
      ` + Escapar(importeDelCorreo(*l.Importe)) + `
    </td>`
	}
	return `<tr>
    <td style="padding:10px 0;border-bottom:1px solid ` + borde + `;font-size:14px;color:` + gris + `;">
      ` + Escapar(l.Descripcion) + `<br>
      <span style="font-size:12px;color:` + grisSuave + `;">` + Escapar(cantidadDe(l)) + `</span>
    </td>
    ` + importe + `
  </tr>`
}

func unir[T any](xs []T, f func(T) string) string {
	var b strings.Builder
	for _, x := range xs {
		b.WriteString(f(x))
	}
	return b.String()
}

func si(c bool, s string) string {
	if c {
		return s
	}
	return ""
}

// Envolver arma el correo completo; sitio es la URL pública (APP_URL).
func Envolver(sitio string, o Opciones) (html, texto string) {
	sitio = strings.TrimSuffix(sitio, "/")
	host := sitio
	if u, err := url.Parse(sitio); err == nil {
		host = u.Host
	}

	parrafo := func(p HTML) string {
		return `<p style="margin:0 0 14px;font-size:15px;line-height:1.6;color:` + gris + `;">` + string(p) + `</p>`
	}
	parrafos := unir(o.Parrafos, func(p string) string { return parrafo(HTML(Escapar(p))) }) + unir(o.ParrafosHTML, parrafo)
	datos := si(len(o.Datos) > 0, `<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="margin:18px 0;padding:16px;background:`+crema+`;border-radius:10px;">
        `+unir(o.Datos, filaDato)+`
       </table>`)
	lineas := ""
	if len(o.Lineas) > 0 {
		total := ""
		if o.Total != nil {
			total = `<tr>
                <td style="padding:14px 0 0;font-size:16px;font-weight:700;color:` + gris + `;">Total</td>
                <td style="padding:14px 0 0;font-size:18px;font-weight:700;color:` + gris + `;text-align:right;">` + Escapar(importeDelCorreo(*o.Total)) + `</td>
              </tr>`
		}
		lineas = `<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="margin:18px 0;">
        ` + unir(o.Lineas, filaLinea) + `
        ` + total + `
       </table>`
	}
	cta := ""
	if o.CTA != nil {
		cta = `<table role="presentation" cellpadding="0" cellspacing="0" style="margin:22px 0;">
        <tr><td style="border-radius:8px;background:` + fondoDelBoton + `;">
          <a href="` + o.CTA.URL + `" style="display:inline-block;padding:14px 26px;font-family:` + fuente + `;font-size:15px;font-weight:600;color:` + blanco + `;text-decoration:none;">` + Escapar(o.CTA.Texto) + `</a>
        </td></tr>
       </table>`
	}
	imagen := ""
	if o.Imagen != nil {
		imagen = `<tr><td><img src="` + Escapar(o.Imagen.URL) + `" alt="` + Escapar(o.Imagen.Alt) + `" width="600" style="display:block;width:100%;max-width:600px;height:auto;border:0;"></td></tr>`
	}
	pie := ""
	if o.Pie != nil {
		pie = `<br><br>` + o.Pie.HTML
	}
	cierre, cierreTexto := HTML(Escapar(o.Cierre)), o.Cierre
	if o.CierreHTML != "" {
		cierre, cierreTexto = o.CierreHTML, sinEtiquetas(string(o.CierreHTML))
	}

	html = `<!doctype html>
<html lang="es"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
` + metaDeColor + `<title>` + Escapar(o.Titulo) + `</title></head>
<body style="margin:0;padding:0;background:` + crema + `;">
<div style="display:none;max-height:0;overflow:hidden;opacity:0;">` + Escapar(o.Adelanto) + `</div>
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background:` + crema + `;padding:24px 12px;">
<tr><td align="center">
  <table role="presentation" width="600" cellpadding="0" cellspacing="0" style="width:100%;max-width:600px;background:` + blanco + `;border-radius:14px;overflow:hidden;border:1px solid ` + borde + `;">
    <tr><td style="background:` + gris + `;padding:20px 28px;">
      <span style="font-family:` + fuente + `;font-size:17px;font-weight:700;color:` + blanco + `;letter-spacing:-0.2px;">Maderera Juan B. Justo</span><br>
      <span style="font-family:` + fuente + `;font-size:12px;color:#B9AFA4;">Construí con propósito y respaldo.</span>
    </td></tr>
    ` + imagen + `
    <tr><td style="padding:28px;font-family:` + fuente + `;">
      <h1 style="margin:0 0 16px;font-size:21px;line-height:1.3;color:` + gris + `;">` + Escapar(o.Titulo) + `</h1>
      ` + si(o.Saludo != "", `<p style="margin:0 0 14px;font-size:15px;color:`+gris+`;">Hola `+Escapar(o.Saludo)+`,</p>`) + `
      ` + parrafos + `
      ` + datos + `
      ` + lineas + tablaHTML(o.Tabla) + `
      ` + cta + `
      ` + si(cierre != "", `<p style="margin:18px 0 0;font-size:14px;color:`+grisSuave+`;line-height:1.6;">`+string(cierre)+`</p>`) + `
    </td></tr>
    <tr><td style="padding:18px 28px;background:` + crema + `;border-top:1px solid ` + borde + `;font-family:` + fuente + `;font-size:12px;color:` + grisSuave + `;line-height:1.6;">
      ` + pieSucursalesHTML() + `
      <a href="` + sitio + `" style="color:` + naranjaOscuro + `;text-decoration:none;">` + host + `</a>
      ` + pie + `
    </td></tr>
  </table>
</td></tr></table>
</body></html>`

	t := []string{o.Titulo, ""}
	if o.Saludo != "" {
		t = append(t, "Hola "+o.Saludo+",")
	}
	t = append(t, o.Parrafos...)
	for _, p := range o.ParrafosHTML {
		t = append(t, sinEtiquetas(string(p)))
	}
	if len(o.Datos) > 0 {
		filas := make([]string, len(o.Datos))
		for i, d := range o.Datos {
			filas[i] = d.Etiqueta + ": " + d.Valor
		}
		t = append(t, "\n"+strings.Join(filas, "\n"))
	}
	if len(o.Lineas) > 0 {
		filas := make([]string, len(o.Lineas))
		for i, l := range o.Lineas {
			filas[i] = "- " + l.Descripcion + " (" + cantidadDe(l) + ")"
			if l.Importe != nil {
				filas[i] += " " + importeDelCorreo(*l.Importe)
			}
		}
		t = append(t, "\n"+strings.Join(filas, "\n"))
	}
	if o.Total != nil {
		t = append(t, "\nTotal: "+importeDelCorreo(*o.Total))
	}
	if o.Tabla != nil {
		filas := make([]string, 0, len(o.Tabla.Filas)+1)
		for _, f := range o.Tabla.Filas {
			filas = append(filas, "- "+strings.Join(f, " · "))
		}
		// El pie sin las celdas vacías que lo alinean en la tabla:
		// «Total: 3 personas».
		var pie []string
		for _, c := range o.Tabla.Pie {
			if c != "" {
				pie = append(pie, c)
			}
		}
		if len(pie) > 0 {
			filas = append(filas, "\n"+strings.Join(pie, ": "))
		}
		t = append(t, "\n"+strings.Join(filas, "\n"))
	}
	if o.CTA != nil {
		t = append(t, "\n"+o.CTA.Texto+": "+o.CTA.URL)
	}
	if cierreTexto != "" {
		t = append(t, "\n"+cierreTexto)
	}
	t = append(t, "\n—\nMaderera Juan B. Justo · Mar del Plata\n"+pieSucursalesTexto())
	if o.Pie != nil {
		t = append(t, "\n"+o.Pie.Texto)
	}
	return html, strings.Join(t, "\n")
}

// El pie con las dos sucursales sale de internal/sucursales, como el del
// presupuesto en PDF: antes estaba escrito acá con dos teléfonos que no eran
// los publicados («(0223) 474-3328» y «(0223) 483-0535») y «Canosa 61» por
// «Diagonal Canosa 61». Igual que pieSucursales de scripts/golden/originales/email/plantillas.ts.
func pieSucursalesHTML() string {
	var b strings.Builder
	for _, s := range sucursales.Vigentes() {
		b.WriteString(s.Nombre + " · " + s.Direccion + " · " + s.Telefono + "<br>")
	}
	return b.String()
}

func pieSucursalesTexto() string {
	vigentes := sucursales.Vigentes()
	partes := make([]string, len(vigentes))
	for i, s := range vigentes {
		partes[i] = s.Nombre + " " + s.Telefono
	}
	return strings.Join(partes, " · ")
}

// importeDelCorreo es el importe de un renglón o del total con los centavos
// cuando los hay («$ 84.500,50»), como la cuenta del cliente y el PDF: el
// correo decía «$ 84.501» del mismo presupuesto (mes simulado, H034). Sin
// importe, lo de siempre («A consultar»). Es una variable para que los
// golden contra el TS (que redondeaba a pesos) sigan comparando el resto.
var importeDelCorreo = func(v float64) string {
	if !(v > 0) {
		return formato.Precio(v)
	}
	return formato.Importe(v)
}

// Monto es la plata de un dato del correo (el importe de un recibo, el
// saldo, el total de un comprobante) como en el PDF: con los centavos
// cuando los hay, y un saldo en cero es «$ 0». Con formato.Precio el recibo
// de $ 150.000,50 decía «$ 150.001» y un saldo saldado, «A consultar».
func Monto(v float64) string { return montoDelCorreo(v) }

var montoDelCorreo = formato.Importe

// ComoElTS deja los correos como los escribía el TS hasta que la prueba
// termina (los importes redondeados a pesos, el naranja de marca en el botón
// y sin el meta del modo oscuro). Solo para los golden.
func ComoElTS(t interface{ Cleanup(func()) }) {
	antes, antesMonto, antesBoton, antesMeta := importeDelCorreo, montoDelCorreo, fondoDelBoton, metaDeColor
	importeDelCorreo, montoDelCorreo, fondoDelBoton, metaDeColor = formato.Precio, formato.Precio, naranja, ""
	t.Cleanup(func() {
		importeDelCorreo, montoDelCorreo, fondoDelBoton, metaDeColor = antes, antesMonto, antesBoton, antesMeta
	})
}
