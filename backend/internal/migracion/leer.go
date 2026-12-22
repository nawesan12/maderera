package migracion

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"mjbj/internal/cuit"
	"mjbj/internal/formato"
	"mjbj/internal/jsmath"
	"mjbj/internal/planilla"
)

// Lote son las filas por lote. Doscientas se aplican en una transacción
// corta, que no bloquea a nadie más mientras corre; la pantalla parte el
// archivo con esta medida y va mostrando el avance.
const Lote = 200

// Opcion es un valor de un campo de opciones, con cómo lo escribe el
// sistema viejo (los alias se comparan normalizados).
type Opcion struct {
	Valor    string   `json:"valor"`
	Etiqueta string   `json:"etiqueta"`
	Alias    []string `json:"alias"`
}

// Campo es un campo de destino.
type Campo struct {
	Clave     string   `json:"clave"`
	Etiqueta  string   `json:"etiqueta"`
	Tipo      string   `json:"tipo"` // texto | numero | entero | cuit | email | opcion | fecha
	Requerido bool     `json:"requerido,omitempty"`
	Ayuda     string   `json:"ayuda,omitempty"`
	Opciones  []Opcion `json:"opciones,omitempty"`
	// PorDefecto es el valor cuando la columna no está o viene vacía. Puntero
	// porque "" no es lo mismo que no tener.
	PorDefecto *string  `json:"porDefecto,omitempty"`
	Alias      []string `json:"alias"`
}

// porDefecto es `campo.porDefecto ?? ""`.
func (c Campo) porDefecto() string {
	if c.PorDefecto == nil {
		return ""
	}
	return *c.PorDefecto
}

// Entidad es lo que se puede migrar y cómo se reconoce lo ya migrado.
type Entidad struct {
	Clave     string  `json:"clave"`
	Titulo    string  `json:"titulo"`
	Resumen   string  `json:"resumen"`
	Escribe   string  `json:"escribe"`
	Identidad string  `json:"identidad"`
	Campos    []Campo `json:"campos"`
}

// DefinicionDe es definicionDe.
func DefinicionDe(clave string) (Entidad, bool) {
	for _, e := range Entidades {
		if e.Clave == clave {
			return e, true
		}
	}
	return Entidad{}, false
}

// Mapeo es el índice de columna de cada campo; -1 es «sin mapear».
type Mapeo map[string]int

func (m Mapeo) de(clave string) int {
	if i, ok := m[clave]; ok {
		return i
	}
	return -1
}

/* ------------------------------ JS ------------------------------ */

// esEspacioJS es `\s` y `trim()` de JS (cuenta el BOM, no el NEL).
func esEspacioJS(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

func trimJS(s string) string { return strings.TrimFunc(s, esEspacioJS) }

// minusculasJS es toLowerCase: la «İ» da «i̇» (con el punto combinado), y Go
// la deja en «i».
func minusculasJS(s string) string {
	return strings.ToLower(strings.ReplaceAll(s, "İ", "i̇"))
}

// numeroJS es Number(texto) (Number("") es 0).
func numeroJS(s string) float64 {
	t := trimJS(s)
	if strings.HasPrefix(t, "\u0085") || strings.HasSuffix(t, "\u0085") {
		return jsmath.Numero("x")
	}
	return jsmath.Numero(t)
}

/* ----------------------------- mapeo ----------------------------- */

// Automapear propone un mapeo mirando los nombres de las columnas. Una
// columna se usa una sola vez; primero las coincidencias exactas de todos los
// campos y después las parciales, donde gana el alias más largo.
func Automapear(e Entidad, columnas []string) Mapeo {
	normalizadas := make([]string, len(columnas))
	for i, c := range columnas {
		normalizadas[i] = planilla.NormalizarEncabezado(c)
	}
	tomadas := map[int]bool{}
	mapeo := Mapeo{}
	for _, c := range e.Campos {
		mapeo[c.Clave] = -1
	}

	for _, c := range e.Campos {
		if mapeo[c.Clave] != -1 {
			continue
		}
		for i, col := range normalizadas {
			if !tomadas[i] && col != "" && contiene(c.Alias, col) {
				mapeo[c.Clave] = i
				tomadas[i] = true
				break
			}
		}
	}

	for _, c := range e.Campos {
		if mapeo[c.Clave] != -1 {
			continue
		}
		mejor, largo := -1, 0
		for i, col := range normalizadas {
			if tomadas[i] || col == "" {
				continue
			}
			for _, a := range c.Alias {
				if len(a) < 4 || !strings.Contains(col, a) {
					continue
				}
				if mejor == -1 || len(a) > largo {
					mejor, largo = i, len(a)
				}
			}
		}
		if mejor != -1 {
			mapeo[c.Clave] = mejor
			tomadas[mejor] = true
		}
	}
	return mapeo
}

func contiene(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// Faltantes son las etiquetas de los campos obligatorios sin columna.
func Faltantes(e Entidad, m Mapeo) []string {
	out := []string{}
	for _, c := range e.Campos {
		if c.Requerido && m.de(c.Clave) < 0 {
			out = append(out, c.Etiqueta)
		}
	}
	return out
}

/* ---------------------------- campos ---------------------------- */

// Fila es una fila del archivo ya leída: los datos normalizados y lo que
// está mal en ella.
type Fila struct {
	// Linea es el renglón en el archivo, contando el encabezado.
	Linea   int               `json:"linea"`
	Datos   map[string]string `json:"datos"`
	Errores []string          `json:"errores"`
	Avisos  []string          `json:"avisos"`
	// Vacios son los campos que no vinieron en el archivo, o que vinieron con
	// algo que no se reconoció (y quedaron con su valor por defecto). Al re-migrar, uno vacío no pisa lo que la ficha
	// ya tenía: el límite de crédito por defecto, 0, dejaba sin cuenta a
	// clientes con límite cargado a mano (mes 23). No viaja en el JSON.
	Vacios map[string]bool `json:"-"`
}

func interpretarOpcion(bruto string, opciones []Opcion) (string, bool) {
	clave := planilla.NormalizarEncabezado(bruto)
	if clave == "" {
		return "", false
	}
	for _, o := range opciones {
		if contiene(o.Alias, clave) || planilla.NormalizarEncabezado(o.Valor) == clave {
			return o.Valor, true
		}
	}
	// Parcial, y gana el alias más largo: sin eso «metros cuadrados» se lo
	// lleva «metro» y el producto queda por metro lineal. Los de dos o tres
	// letras solo valen exactos.
	mejor, largo := "", 0
	for _, o := range opciones {
		for _, a := range o.Alias {
			if len(a) < 4 || !strings.Contains(clave, a) {
				continue
			}
			if largo == 0 || len(a) > largo {
				mejor, largo = o.Valor, len(a)
			}
		}
	}
	return mejor, largo > 0
}

func interpretarEntero(bruto string) (string, bool) {
	n, ok := planilla.InterpretarNumero(bruto)
	if !ok {
		return "", false
	}
	return jsmath.Texto(jsmath.Round(numeroJS(n))), true
}

var (
	reEmail   = regexp.MustCompile(`^[^` + claseEspacio + `@]+@[^` + claseEspacio + `@]+\.[^` + claseEspacio + `@]+$`)
	reIso     = regexp.MustCompile(`^(\d{4})-(\d{1,2})-(\d{1,2})$`)
	reCriollo = regexp.MustCompile(`^(\d{1,2})[/-](\d{1,2})[/-](\d{2,4})$`)
)

// claseEspacio es `\s` de JS para una clase de Go.
const claseEspacio = `\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}`

// InterpretarFecha pasa una fecha del sistema viejo a ISO. Día primero
// (03/09/2026 es el 3 de septiembre), d-m-aaaa, o el ISO aaaa-mm-dd. Con dos
// dígitos de año, 98 es 1998 y 26 es 2026. Rebota el 31 de febrero. El
// segundo valor es false si no la entiende.
func InterpretarFecha(texto string) (string, bool) {
	limpio := trimJS(texto)
	if i := strings.IndexFunc(limpio, func(r rune) bool { return r == 'T' || esEspacioJS(r) }); i >= 0 {
		limpio = limpio[:i]
	}
	if limpio == "" {
		return "", false
	}

	var anio, mes, dia int
	if m := reIso.FindStringSubmatch(limpio); m != nil {
		anio, _ = strconv.Atoi(m[1])
		mes, _ = strconv.Atoi(m[2])
		dia, _ = strconv.Atoi(m[3])
	} else if m := reCriollo.FindStringSubmatch(limpio); m != nil {
		dia, _ = strconv.Atoi(m[1])
		mes, _ = strconv.Atoi(m[2])
		anio, _ = strconv.Atoi(m[3])
		if anio < 100 {
			if anio < 70 {
				anio += 2000
			} else {
				anio += 1900
			}
		}
	} else {
		return "", false
	}

	if mes < 1 || mes > 12 || dia < 1 || dia > 31 {
		return "", false
	}
	// Date.UTC lee los años 0 a 99 como 1900 a 1999 (un «0050-01-01» del
	// ISO es 1950): se reproduce.
	if anio >= 0 && anio <= 99 {
		anio += 1900
	}
	f := time.Date(anio, time.Month(mes), dia, 0, 0, 0, 0, time.UTC)
	if int(f.Month()) != mes || f.Day() != dia {
		return "", false
	}
	return fmt.Sprintf("%04d-%02d-%02dT00:00:00.000Z", f.Year(), mes, dia), true
}

type leido struct {
	valor, error, aviso string
	// porDefecto: lo escrito no se reconoció y quedó el valor por defecto.
	// Para una ficha que ya existe cuenta como no venido: «Constructura»
	// en el tipo pasaba a particular a un profesional (mes 23).
	porDefecto bool
}

func leerCampo(c Campo, bruto string) leido {
	texto := trimJS(bruto)
	if texto == "" {
		if c.Requerido {
			return leido{error: "Falta " + minusculasJS(c.Etiqueta) + "."}
		}
		return leido{valor: c.porDefecto()}
	}

	switch c.Tipo {
	case "numero":
		n, ok := planilla.InterpretarNumero(texto)
		if !ok {
			return leido{valor: c.porDefecto(), error: fmt.Sprintf(`%s: "%s" no es un número.`, c.Etiqueta, texto)}
		}
		return leido{valor: n}
	case "entero":
		n, ok := interpretarEntero(texto)
		if !ok {
			return leido{valor: c.porDefecto(), error: fmt.Sprintf(`%s: "%s" no es un número.`, c.Etiqueta, texto)}
		}
		return leido{valor: n}
	case "cuit":
		d := cuit.SoloDigitos(texto)
		if d == "" {
			return leido{}
		}
		// El CUIT mal formado no frena la fila: se migra y el informe lo
		// avisa. Perder un cliente por un dígito es peor.
		if !cuit.Valido(d) {
			return leido{valor: d, aviso: fmt.Sprintf("El CUIT %s no verifica. Se migra igual, pero hay que corregirlo antes de facturar.", texto)}
		}
		return leido{valor: d}
	case "email":
		correo := minusculasJS(texto)
		if !reEmail.MatchString(correo) {
			return leido{aviso: fmt.Sprintf(`El correo "%s" no parece válido. Se deja vacío.`, texto)}
		}
		return leido{valor: correo}
	case "fecha":
		f, ok := InterpretarFecha(texto)
		if !ok {
			return leido{error: fmt.Sprintf(`%s: "%s" no es una fecha. Se espera día/mes/año.`, c.Etiqueta, texto)}
		}
		return leido{valor: f}
	case "opcion":
		v, ok := interpretarOpcion(texto, c.Opciones)
		if !ok && c.porDefecto() == "" && c.Clave == "rubro" {
			return leido{aviso: fmt.Sprintf(`%s: no se reconoció "%s", queda sin rubro.`, c.Etiqueta, texto)}
		}
		if !ok {
			queda := ""
			if c.porDefecto() != "" {
				queda = ", queda en " + strings.ReplaceAll(c.porDefecto(), "_", " ")
			}
			return leido{valor: c.porDefecto(), aviso: fmt.Sprintf(`%s: no se reconoció "%s"%s.`, c.Etiqueta, texto, queda), porDefecto: c.porDefecto() != ""}
		}
		return leido{valor: v}
	}
	return leido{valor: unRenglon(c.Clave, texto)}
}

// multilinea son los campos de texto que pueden tener varios renglones.
var multilinea = map[string]bool{"notas": true, "descripcion": true, "detalle": true}

// unRenglon junta los renglones de un campo de una línea: «Alem 3400⏎Piso 2»
// se guardaba con el salto y la vista previa lo mostraba en una línea
// (mes simulado, M2S3-018). El domicilio los separa con coma.
func unRenglon(clave, texto string) string {
	if multilinea[clave] || !strings.ContainsAny(texto, "\r\n") {
		return texto
	}
	var partes []string
	for _, r := range strings.FieldsFunc(texto, func(r rune) bool { return r == '\n' || r == '\r' }) {
		if r = trimJS(r); r != "" {
			partes = append(partes, r)
		}
	}
	sep := " "
	if clave == "direccion" {
		sep = ", "
	}
	return strings.Join(partes, sep)
}

// validarFila son las reglas que miran la fila entera.
func validarFila(e Entidad, d map[string]string) (errores, avisos []string) {
	switch e.Clave {
	case "saldos":
		if d["codigo"] == "" && d["cuit"] == "" && d["email"] == "" {
			errores = append(errores, "No hay con qué encontrar al cliente: hace falta el código, el CUIT o el correo.")
		}
	case "clientes":
		if d["codigo"] == "" && d["cuit"] == "" {
			avisos = append(avisos, "Sin código ni CUIT, la ficha se busca por nombre exacto. Dos clientes con el mismo nombre se pisan.")
		}
		if numeroJS(d["limiteCredito"]) < 0 {
			errores = append(errores, "El límite de cuenta corriente no puede ser negativo.")
		}
	case "productos":
		// Una alícuota fuera de las de ARCA («105» por 10,5) no entra en la
		// columna y deshacía el lote entero con «numeric field overflow».
		if !alicuotaDeArca(numeroJS(d["alicuotaIva"])) {
			errores = append(errores, fmt.Sprintf("La alícuota de IVA %s no es una de ARCA (0, 2,5, 5, 10,5, 21 o 27).", d["alicuotaIva"]))
		}
	case "stock":
		if numeroJS(d["cantidad"]) < 0 {
			errores = append(errores, "La existencia no puede ser negativa.")
		}
	}
	return errores, avisos
}

// rubroDelTipo completa el rubro con lo que dice la columna del tipo de
// cliente cuando nombra un oficio, y el tipo con el rubro cuando la columna
// del tipo no vino (M2S1-046).
func rubroDelTipo(m Mapeo, fila []string, d map[string]string) {
	bruto := func(clave string) string {
		if j := m.de(clave); j >= 0 && j < len(fila) {
			return trimJS(fila[j])
		}
		return ""
	}
	if d["rubro"] == "" {
		if r, ok := interpretarOpcion(bruto("tipo"), rubrosCliente); ok {
			d["rubro"] = r
		}
	}
	if bruto("tipo") == "" && d["rubro"] != "" && d["rubro"] != "particular" {
		d["tipo"] = "profesional"
	}
}

// NormalizarFilas convierte las filas crudas en registros listos para
// escribir, con lo que está mal en cada una. No toca la base.
func NormalizarFilas(e Entidad, m Mapeo, filas [][]string) []Fila {
	criollas := m.columnasCriollas(filas)
	out := make([]Fila, len(filas))
	for i, fila := range filas {
		f := Fila{Linea: i + 2, Datos: make(map[string]string, len(e.Campos)), Errores: []string{}, Avisos: []string{}}
		for _, c := range e.Campos {
			bruto := ""
			j := m.de(c.Clave)
			if j >= 0 && j < len(fila) {
				bruto = fila[j]
			}
			l := leerCampo(c, bruto)
			if c.Tipo == "numero" && criollas[j] && l.error == "" && reMilesOComa.MatchString(trimJS(bruto)) {
				// «1,500» en una columna que escribe los decimales con coma
				// es uno y medio, no mil quinientos. Con un cero más ya no se
				// puede leer como miles, y se lee igual que «1,5».
				if n, ok := planilla.InterpretarNumero(trimJS(bruto) + "0"); ok {
					l.valor = n
				}
			}
			f.Datos[c.Clave] = l.valor
			if trimJS(bruto) == "" || l.porDefecto {
				if f.Vacios == nil {
					f.Vacios = map[string]bool{}
				}
				f.Vacios[c.Clave] = true
			}
			if l.error != "" {
				f.Errores = append(f.Errores, l.error)
			}
			if l.aviso != "" {
				f.Avisos = append(f.Avisos, l.aviso)
			}
		}
		if e.Clave == "clientes" {
			rubroDelTipo(m, fila, f.Datos)
		}
		errs, avs := validarFila(e, f.Datos)
		f.Errores = append(f.Errores, errs...)
		f.Avisos = append(f.Avisos, avs...)
		out[i] = f
	}
	avisarRepetidas(e.Clave, out)
	return out
}

// reMilesOComa es el número que se lee de dos maneras: «1,500» son mil
// quinientos en una planilla que escribe «1,500.00» y uno y medio en una que
// escribe «1,5».
var reMilesOComa = regexp.MustCompile(`^-?\d{1,3},\d{3}$`)

// PrefijoComa marca en el mapeo las columnas del archivo que escriben los
// decimales con coma («coma:3» = 1). Lo pone Analizar, que ve el archivo
// entero, y vuelve con cada lote: un lote de 200 filas que solo trae «1,500»
// no alcanza para decidir, y la vista previa y la escritura tienen que leer
// el mismo número.
const PrefijoComa = "coma:"

// columnasCriollas son las columnas con decimales con coma: las que dice el
// mapeo, o —si el mapeo no lo dice (lo armó otro, o es una prueba)— las que
// se deducen de estas filas.
func (m Mapeo) columnasCriollas(filas [][]string) map[int]bool {
	out := map[int]bool{}
	dice := false
	for k, v := range m {
		if j, ok := strings.CutPrefix(k, PrefijoComa); ok {
			dice = true
			if n, err := strconv.Atoi(j); err == nil && v == 1 {
				out[n] = true
			}
		}
	}
	if dice {
		return out
	}
	for _, j := range m {
		if j >= 0 && escribeDecimalesConComa(filas, j) {
			out[j] = true
		}
	}
	return out
}

// marcarColumnasCriollas anota en el mapeo cuáles columnas del archivo
// escriben los decimales con coma, y cuáles no (con 0: un lote no vuelve a
// deducir).
func marcarColumnasCriollas(m Mapeo, columnas int, filas [][]string) {
	for j := 0; j < columnas; j++ {
		v := 0
		if escribeDecimalesConComa(filas, j) {
			v = 1
		}
		m[PrefijoComa+strconv.Itoa(j)] = v
	}
}

// escribeDecimalesConComa mira la columna entera: si algún valor usa la coma
// como decimal sin dudas («1.234,50», «12,5», «0,750») y ninguno usa el punto
// («1,234.50», «12.5»), la columna es de las criollas. ISIS exporta las
// existencias con tres decimales («2,500» metros de zócalo) y, leído de a un
// valor, cada uno era mil veces más grande (casos de la primera semana, 3).
func escribeDecimalesConComa(filas [][]string, j int) bool {
	coma, punto := false, false
	for _, fila := range filas {
		if j >= len(fila) {
			continue
		}
		t := strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' || r == ',' || r == '.' {
				return r
			}
			return -1
		}, fila[j])
		ic, ip := strings.LastIndex(t, ","), strings.LastIndex(t, ".")
		switch {
		case ic >= 0 && ip >= 0:
			if ic > ip {
				coma = true
			} else {
				punto = true
			}
		case ic >= 0:
			if strings.Count(t, ",") == 1 && (len(t)-ic-1 != 3 || t[:ic] == "0" || t[:ic] == "") {
				coma = true
			}
		case ip >= 0:
			if strings.Count(t, ".") == 1 && (len(t)-ip-1 != 3 || t[:ip] == "0" || t[:ip] == "") {
				punto = true
			}
		}
	}
	return coma && !punto
}

// repetida es con qué se reconoce que dos filas del archivo son la misma
// cosa, y qué pasa cuando se repite.
type repetida struct {
	campos []string
	nombre string
	queda  string
}

var clavesRepetidas = map[string][]repetida{
	"clientes": {
		{[]string{"codigo"}, "El código", "la ficha queda con los datos de esta línea"},
		{[]string{"cuit"}, "El CUIT", "se toma como el mismo cliente y la ficha queda con los datos y el código de esta línea"},
	},
	"proveedores": {
		{[]string{"codigo"}, "El código", "la ficha queda con los datos de esta línea"},
		{[]string{"cuit"}, "El CUIT", "se toma como el mismo proveedor y la ficha queda con los datos y el código de esta línea"},
	},
	"productos": {
		{[]string{"sku"}, "El código", "la medida queda con los datos de esta línea"},
	},
	"stock": {
		{[]string{"sku", "sucursal"}, "El código", "queda la existencia de esta línea, no se suman"},
	},
	"saldos": {
		{[]string{"codigo"}, "El cliente", "queda el saldo de esta línea, no se suman. Si son comprobantes, juntalos en una línea por cliente"},
		{[]string{"cuit"}, "El CUIT", "queda el saldo de esta línea, no se suman. Si son comprobantes, juntalos en una línea por cliente"},
	},
}

// avisarRepetidas marca las filas que repiten la clave de una anterior. La
// exportación de ISIS trae al mismo cliente dos veces (dado de alta de nuevo
// con otro código, o una vez por sucursal) y la vista previa decía «Entran 2»
// sin avisar que la segunda pisaba a la primera (casos de la primera
// semana, 2).
func avisarRepetidas(entidad string, filas []Fila) {
	for _, r := range clavesRepetidas[entidad] {
		vista := map[string]int{}
		for i := range filas {
			f := &filas[i]
			if len(f.Errores) > 0 || f.Datos[r.campos[0]] == "" {
				continue
			}
			partes := make([]string, len(r.campos))
			for k, c := range r.campos {
				partes[k] = comparable(f.Datos[c])
			}
			clave := strings.Join(partes, "\x00")
			antes, ok := vista[clave]
			vista[clave] = i
			if !ok {
				continue
			}
			// El CUIT repetido con el mismo código ya lo dijo el aviso del
			// código.
			if r.campos[0] == "cuit" && f.Datos["codigo"] != "" && filas[antes].Datos["codigo"] == f.Datos["codigo"] {
				continue
			}
			f.Avisos = append(f.Avisos, fmt.Sprintf("%s %s ya está en la línea %d: %s.", r.nombre, f.Datos[r.campos[0]], filas[antes].Linea, r.queda))
		}
	}
}

/* -------------------------- vista previa -------------------------- */

// Rechazo es una fila que no entró, con el motivo.
type Rechazo struct {
	Linea         int    `json:"linea"`
	Identificador string `json:"identificador"`
	Motivo        string `json:"motivo"`
}

// FilaPrevia es una fila de la muestra de la vista previa.
type FilaPrevia struct {
	Linea         int      `json:"linea"`
	Identificador string   `json:"identificador"`
	Resumen       string   `json:"resumen"`
	Errores       []string `json:"errores"`
	Avisos        []string `json:"avisos"`
	// Actualiza dice que la fila cae sobre una ficha que ya existe, y Cambios
	// qué le cambiaría («Domicilio: Ruta 11 km 5 → Ruta 11»). Los pone la
	// vista previa que mira la base (Servicio.Previsualizar).
	Actualiza bool     `json:"actualiza,omitempty"`
	Cambios   []string `json:"cambios,omitempty"`
}

// Sobre es lo que la base dice de una fila antes de migrarla.
type Sobre struct {
	Actualiza bool
	Cambios   []string
}

// VistaPrevia es lo que va a pasar si se migra, sin escribir nada.
type VistaPrevia struct {
	Error    string        `json:"error,omitempty"`
	Validas  *int          `json:"validas,omitempty"`
	ConAviso *int          `json:"conAviso,omitempty"`
	ConError *int          `json:"conError,omitempty"`
	Muestra  *[]FilaPrevia `json:"muestra,omitempty"`
	Rechazos *[]Rechazo    `json:"rechazos,omitempty"`
	// Actualizan son las válidas que caen sobre una ficha que ya existe.
	Actualizan *int `json:"actualizan,omitempty"`
}

func primero(xs ...string) string {
	for _, x := range xs {
		if x != "" {
			return x
		}
	}
	return ""
}

func unir(xs ...string) string {
	var no []string
	for _, x := range xs {
		if x != "" {
			no = append(no, x)
		}
	}
	return strings.Join(no, " · ")
}

// describir es cómo se muestra una fila en la vista previa y el informe.
func describir(entidad string, d map[string]string) (identificador, resumen string) {
	switch entidad {
	case "clientes":
		return primero(d["codigo"], d["cuit"], "—"), unir(d["nombre"], strings.ReplaceAll(d["condicionIva"], "_", " "))
	case "productos":
		return d["sku"], unir(d["nombre"], d["medida"], d["categoria"])
	case "stock":
		cantidad := d["cantidad"]
		if cantidad != "" {
			cantidad = jsmath.Texto(numeroJS(cantidad))
		}
		return d["sku"], cantidad + " en " + d["sucursal"]
	}
	// El saldo como en el resto del panel: salía «1234.50» (mes 23).
	saldo := d["saldo"]
	// Una cifra absurda (de otra columna) queda como vino: formato.Importe
	// cuenta con plata de verdad.
	if n := numeroJS(saldo); saldo != "" && !math.IsNaN(n) && math.Abs(n) < 1e12 {
		saldo = formato.Importe(n)
	}
	return primero(d["codigo"], d["cuit"], d["email"], "—"), unir(d["nombre"], saldo)
}

// Previsualizar valida el archivo entero sin escribir nada. La muestra va
// primero con lo que no entra, después con lo que entra con reparos.
func Previsualizar(e Entidad, m Mapeo, filas [][]string) VistaPrevia {
	if sin := Faltantes(e, m); len(sin) > 0 {
		return VistaPrevia{Error: "Falta indicar qué columna es " + strings.Join(sin, ", ") + "."}
	}
	return armarVista(e, NormalizarFilas(e, m, filas), nil)
}

// armarVista es la vista previa de filas ya normalizadas; sobre (por línea)
// es lo que dijo la base, o nil.
func armarVista(e Entidad, normalizadas []Fila, sobre map[int]Sobre) VistaPrevia {
	var conError, conAviso, bien []Fila
	for _, f := range normalizadas {
		switch {
		case len(f.Errores) > 0:
			conError = append(conError, f)
		case len(f.Avisos) > 0:
			conAviso = append(conAviso, f)
		default:
			bien = append(bien, f)
		}
	}
	if sobre != nil {
		// Las que pisan una ficha, primero entre las buenas: es lo que hay que
		// mirar antes de migrar (M2S1-030).
		slices.SortStableFunc(bien, func(a, b Fila) int {
			switch {
			case sobre[a.Linea].Actualiza && !sobre[b.Linea].Actualiza:
				return -1
			case !sobre[a.Linea].Actualiza && sobre[b.Linea].Actualiza:
				return 1
			}
			return 0
		})
	}
	orden := append(append(append([]Fila{}, conError...), conAviso...), bien...)
	if len(orden) > 60 {
		orden = orden[:60]
	}
	muestra := make([]FilaPrevia, len(orden))
	for i, f := range orden {
		id, res := describir(e.Clave, f.Datos)
		muestra[i] = FilaPrevia{Linea: f.Linea, Identificador: id, Resumen: res, Errores: f.Errores, Avisos: f.Avisos}
		if x, ok := sobre[f.Linea]; ok && len(f.Errores) == 0 {
			muestra[i].Actualiza, muestra[i].Cambios = x.Actualiza, x.Cambios
		}
	}
	rechazos := make([]Rechazo, len(conError))
	for i, f := range conError {
		id, _ := describir(e.Clave, f.Datos)
		rechazos[i] = Rechazo{Linea: f.Linea, Identificador: id, Motivo: strings.Join(f.Errores, " ")}
	}
	validas, avisos, errores := len(normalizadas)-len(conError), len(conAviso), len(conError)
	v := VistaPrevia{Validas: &validas, ConAviso: &avisos, ConError: &errores, Muestra: &muestra, Rechazos: &rechazos}
	if sobre != nil {
		n := 0
		for _, f := range normalizadas {
			if len(f.Errores) == 0 && sobre[f.Linea].Actualiza {
				n++
			}
		}
		v.Actualizan = &n
	}
	return v
}

// alicuotaDeArca dice si el porcentaje es una de las alícuotas de IVA que
// existen.
func alicuotaDeArca(a float64) bool {
	for _, v := range []float64{0, 2.5, 5, 10.5, 21, 27} {
		if math.Abs(a-v) < 1e-9 {
			return true
		}
	}
	return false
}
