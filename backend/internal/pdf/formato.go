package pdf

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"mjbj/internal/formato"
	"mjbj/internal/jsmath"
)

// Los formatos de lib/formato.ts que usan los documentos. Los golden de
// formato_test.go los comparan con Intl de Node.

// Moneda es moneda.format() de lib/formato.ts: pesos sin decimales al estilo
// es-AR, con espacio duro («$ 1.235», «-$ 0»). Intl redondea la mitad hacia
// afuera, como math.Round, y muestra el signo también en el -0.
func Moneda(v float64) string {
	if math.IsNaN(v) {
		return "$ NaN"
	}
	signo := ""
	if math.Signbit(v) {
		signo = "-"
	}
	a := math.Abs(v)
	if math.IsInf(a, 0) {
		return signo + "$ ∞"
	}
	return signo + "$ " + formato.Miles(strconv.FormatFloat(math.Round(a), 'f', 0, 64))
}

// MonedaDe es moneda.format(Number(texto)) para un importe que llega como
// texto de la base.
func MonedaDe(texto string) string { return Moneda(jsmath.Numero(texto)) }

// Moneda2 es la plata con centavos, «$ 1.234,56» («-$ 0,00»): la de los
// documentos donde el importe vale como tal —la factura, el recibo, el
// presupuesto—. Moneda redondea a pesos y sirve para una lista de precios;
// en una factura A con neto 101,45 imprimía «Neto $ 101, IVA $ 21, total
// $ 123», y en una B «3 × $ 40 = $ 121».
//
// Es valor.toLocaleString("es-AR", {style: "currency", currency: "ARS",
// minimumFractionDigits: 2}), la pesos() que repetían recibo.ts y
// resumen-cuenta.ts. Ojo: Intl (ICU) no redondea el valor exacto del
// double, como toFixed, sino su representación decimal más corta: 21021.995
// es 21021.99499… en binario y toFixed da «21021.99», pero Intl lee
// «21021.995» y da «21.022,00». Se redondea la mitad hacia afuera sobre esa
// tira.
func Moneda2(v float64) string {
	if math.IsNaN(v) {
		return "$ NaN"
	}
	signo := ""
	if math.Signbit(v) {
		signo = "-"
	}
	a := math.Abs(v)
	if math.IsInf(a, 0) {
		return signo + "$ ∞"
	}
	entero, dec := redondear2(a)
	return signo + "$\u00a0" + formato.Miles(entero) + "," + dec
}

// UnitarioQueCierra es el precio unitario de un renglón escrito con los
// decimales que hagan falta (de dos a seis) para que cantidad × unitario dé
// el subtotal impreso, a centavos. Con dos decimales no cerraba: «5 ×
// $ 58.857,02» daba 294.285,10 y el renglón decía 294.285,12 (mes simulado,
// M2S1-154). El subtotal y los totales no cambian: es solo cómo se escribe
// el unitario.
func UnitarioQueCierra(subtotal, cantidad float64) string {
	if !(cantidad > 0) || math.IsNaN(subtotal) || math.IsInf(subtotal, 0) {
		return Moneda2(subtotal)
	}
	objetivo := jsmath.Round(float64(subtotal * 100))
	exacto := subtotal / cantidad
	for d := 2; d <= 6; d++ {
		f := math.Pow(10, float64(d))
		u := jsmath.Round(float64(exacto*f)) / f
		if jsmath.Round(float64(u*cantidad*100)) == objetivo {
			if d == 2 {
				return Moneda2(u)
			}
			return monedaConDecimales(u, d)
		}
	}
	return monedaConDecimales(jsmath.Round(float64(exacto*1e6))/1e6, 6)
}

// DecimalesQueCierran son los decimales (de dos a seis) que necesita el
// unitario de un renglón para que cantidad × unitario dé el subtotal.
func DecimalesQueCierran(subtotal, cantidad float64) int {
	if !(cantidad > 0) || math.IsNaN(subtotal) || math.IsInf(subtotal, 0) {
		return 2
	}
	objetivo := jsmath.Round(float64(subtotal * 100))
	exacto := subtotal / cantidad
	for d := 2; d <= 6; d++ {
		f := math.Pow(10, float64(d))
		if jsmath.Round(float64(jsmath.Round(float64(exacto*f))/f*cantidad*100)) == objetivo {
			return d
		}
	}
	return 6
}

// UnitarioConDecimales es el unitario del renglón con exactamente d
// decimales: la columna del comprobante va con la misma precisión en todos
// los renglones, la que pide el que más necesita (recorrido M4-018 y
// M4-031: «$ 58.857,02», «$ 36.033,058» y «$ 23.884,2975» en el mismo papel
// fiscal).
func UnitarioConDecimales(subtotal, cantidad float64, d int) string {
	if !(cantidad > 0) {
		return Moneda2(subtotal)
	}
	f := math.Pow(10, float64(d))
	u := jsmath.Round(float64(subtotal/cantidad*f)) / f
	if d <= 2 {
		return Moneda2(u)
	}
	signo := ""
	if u < 0 {
		signo, u = "-", -u
	}
	entero, dec, _ := strings.Cut(strconv.FormatFloat(u, 'f', d, 64), ".")
	return signo + "$\u00a0" + formato.Miles(entero) + "," + dec
}

// monedaConDecimales escribe un importe con d decimales, sin los ceros de
// más a la derecha pasados los dos primeros.
func monedaConDecimales(v float64, d int) string {
	signo := ""
	if v < 0 {
		signo = "-"
		v = -v
	}
	t := strconv.FormatFloat(v, 'f', d, 64)
	entero, dec, _ := strings.Cut(t, ".")
	for len(dec) > 2 && dec[len(dec)-1] == '0' {
		dec = dec[:len(dec)-1]
	}
	return signo + "$\u00a0" + formato.Miles(entero) + "," + dec
}

// Moneda2De es Moneda2 para un importe que llega como texto de la base.
func Moneda2De(texto string) string { return Moneda2(jsmath.Numero(texto)) }

// redondear2 redondea un importe sin signo a dos decimales como Moneda2 (la
// mitad hacia arriba sobre la tira más corta) y lo devuelve partido en
// entero y centavos. El importe en letras del recibo sale de acá, así dice
// lo mismo que los números.
func redondear2(a float64) (string, string) {
	entero, dec, _ := strings.Cut(strconv.FormatFloat(a, 'f', -1, 64), ".")
	dec += "000"
	digitos := []byte(entero + dec[:2])
	if dec[2] >= '5' {
		i := len(digitos) - 1
		for ; i >= 0; i-- {
			if digitos[i] == '9' {
				digitos[i] = '0'
				continue
			}
			digitos[i]++
			break
		}
		if i < 0 {
			digitos = append([]byte{'1'}, digitos...)
		}
	}
	n := len(digitos)
	return string(digitos[:n-2]), string(digitos[n-2:])
}

// Argentina es la hora de los documentos.
//
// El TS formatea con la zona del proceso, y el contenedor de Next no tiene
// TZ: en producción las fechas «de hoy» salían en UTC, así que una lista
// bajada después de las 21 decía mañana, y la hora de la firma del remito
// salía tres horas corrida. Go las escribe siempre en la hora argentina.
var Argentina = func() *time.Location {
	if l, err := time.LoadLocation("America/Argentina/Buenos_Aires"); err == nil {
		return l
	}
	return time.FixedZone("ART", -3*60*60)
}()

// FechaLocal es toLocaleDateString("es-AR"): «5/3/2026», sin ceros.
func FechaLocal(t time.Time) string {
	t = t.In(Argentina)
	return strconv.Itoa(t.Day()) + "/" + strconv.Itoa(int(t.Month())) + "/" + strconv.Itoa(t.Year())
}

// FechaDelDia es una fecha que es un día y no un instante (guardada como la
// medianoche UTC de ese día), con el mismo formato que FechaLocal.
func FechaDelDia(t time.Time) string {
	t = t.UTC()
	return strconv.Itoa(t.Day()) + "/" + strconv.Itoa(int(t.Month())) + "/" + strconv.Itoa(t.Year())
}

// FechaSolaCorta es fechaSolaCorta de lib/formato.ts: «05/03/26», en UTC.
// Es para fechas que son un día y no un instante (las que llegan ya como el
// día argentino a medianoche UTC). Un instante —el created_at de un
// presupuesto o de un remito— va con FechaCortaHoy: el servidor corre en
// UTC y lo de las 21 en adelante salía con la fecha de mañana.
func FechaSolaCorta(t time.Time) string {
	return t.UTC().Format("02/01/06")
}

// FechaCortaHoy es fechaSolaCorta.format(new Date()): «05/03/26» de un
// instante (hoy, o cuándo se creó algo), en la hora argentina por lo mismo
// que FechaLocal.
func FechaCortaHoy(t time.Time) string {
	return t.In(Argentina).Format("02/01/06")
}

// FechaHora es fechaHora de lib/formato.ts («5/3, 12:04»: el ICU de es-AR
// no rellena el día y el mes aunque se le pida 2-digit), en hora argentina.
func FechaHora(t time.Time) string {
	t = t.In(Argentina)
	return strconv.Itoa(t.Day()) + "/" + strconv.Itoa(int(t.Month())) + ", " + t.Format("15:04")
}

// cortarJS es s.slice(0, n) de JS: por unidades de UTF-16. Una mitad de un
// par sustituto queda como U+FFFD, que Limpiar después borra (en el TS
// también se borra).
func cortarJS(s string, n int) string {
	u := utf16.Encode([]rune(s))
	if len(u) <= n {
		return s
	}
	return string(utf16.Decode(u[:n]))
}

// largoJS es s.length de JS.
func largoJS(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// Unidad es formatearUnidad de lib/formato.ts.
func Unidad(u string) string {
	if u == "" {
		return "u."
	}
	if a, ok := abreviaturaUnidad[u]; ok {
		return a
	}
	return strings.ReplaceAll(u, "_", " ")
}

// envase: un tamaño en litros o kilos en el nombre del producto.
var envase = regexp.MustCompile(`(?i)\d\s*(l|lts?|litros?|kg|kilos?)\b`)

// UnidadDeVenta es unidadDeVenta de lib/formato.ts: un producto en litros o
// en kilos que trae su envase en el nombre («Laca — 4 litros») se cuenta
// por envase, «unidad» (mes simulado, H110: «2 l» eran dos latas).
func UnidadDeVenta(u, descripcion string) string {
	if (u == "litro" || u == "kg") && envase.MatchString(descripcion) {
		return "unidad"
	}
	// La media placa se cuenta en medias (mes simulado 2: el remito firmado
	// decía «1 placa» de una media).
	if u == "placa" && mediaPlaca.MatchString(descripcion) {
		return "media_placa"
	}
	return u
}

var mediaPlaca = regexp.MustCompile(`(?i)\bmedia placa\b`)

var abreviaturaUnidad = map[string]string{
	"unidad":         "u.",
	"metro_lineal":   "m",
	"metro_cuadrado": "m²",
	"tabla":          "tabla",
	"placa":          "placa",
	"rollo":          "rollo",
	"par":            "par",
	"juego":          "juego",
	"kg":             "kg",
	"litro":          "l",
	"tira":           "tira",
	// La línea del corte a medida se cobra por pasada: «4 cortes» (H145).
	"pasada": "cortes",
}

// Cuit es formatearCuit de lib/formato.ts.
func Cuit(cuit string) string {
	if cuit == "" {
		return "—"
	}
	var d strings.Builder
	for _, r := range cuit {
		if r >= '0' && r <= '9' {
			d.WriteRune(r)
		}
	}
	l := d.String()
	if len(l) != 11 {
		return cuit
	}
	return l[:2] + "-" + l[2:10] + "-" + l[10:]
}

// numeroJS es String(n) de JS.
func numeroJS(n float64) string { return jsmath.Texto(n) }
