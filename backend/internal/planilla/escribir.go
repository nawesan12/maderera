package planilla

import (
	"archive/zip"
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// El escritor de Excel (repasada contable, entrega A): lo que se le manda al
// estudio sale también en .xlsx, para abrirlo sin importar un CSV a mano. Se
// escribe a mano y no con una biblioteca: es una hoja sola, con texto,
// números y fechas, y así el binario no crece (excelize pesa varios MB).
//
// XlsxDesdeCsv toma el CSV que ya arma cada exportación (csvexcel.ArmarCsv:
// BOM, «;», texto entre comillas, números con coma decimal y fechas
// dd/mm/aaaa), así las dos salidas no pueden decir cosas distintas. El texto
// va como texto en línea (inlineStr), que Excel no evalúa: el apóstrofo que
// le pone SinFormula al CSV se saca.

var (
	reNumeroCsv = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(,[0-9]+)?$`)
	reFechaCsv  = regexp.MustCompile(`^([0-9]{2})/([0-9]{2})/([0-9]{4})$`)
)

// celda es un valor leído del CSV, con su tipo.
type celda struct {
	texto  string
	numero float64
	fecha  time.Time
	tipo   byte // 't' texto, 'n' número, 'f' fecha, 0 vacía
}

// leerCsvExportado separa el CSV de una exportación en filas de celdas.
func leerCsvExportado(csv string) [][]celda {
	csv = strings.TrimPrefix(csv, "\ufeff")
	var filas [][]celda
	var fila []celda
	var campo strings.Builder
	entreComillas, citado := false, false
	cerrarCampo := func() {
		fila = append(fila, tipar(campo.String(), citado))
		campo.Reset()
		citado = false
	}
	for i := 0; i < len(csv); i++ {
		c := csv[i]
		switch {
		case entreComillas && c == '"' && i+1 < len(csv) && csv[i+1] == '"':
			campo.WriteByte('"')
			i++
		case c == '"':
			entreComillas = !entreComillas
			citado = true
		case entreComillas:
			campo.WriteByte(c)
		case c == ';':
			cerrarCampo()
		case c == '\r':
		case c == '\n':
			cerrarCampo()
			filas = append(filas, fila)
			fila = nil
		default:
			campo.WriteByte(c)
		}
	}
	if campo.Len() > 0 || len(fila) > 0 {
		cerrarCampo()
		filas = append(filas, fila)
	}
	return filas
}

func tipar(v string, citado bool) celda {
	if v == "" {
		return celda{}
	}
	if citado {
		// El apóstrofo que SinFormula le pone al CSV para que Excel no lo
		// evalúe: en una celda de texto no hace falta.
		if len(v) > 1 && v[0] == '\'' && strings.ContainsRune("=+-@\t\r", rune(v[1])) {
			v = v[1:]
		}
		return celda{texto: v, tipo: 't'}
	}
	if reNumeroCsv.MatchString(v) {
		if n, err := strconv.ParseFloat(strings.Replace(v, ",", ".", 1), 64); err == nil {
			return celda{numero: n, tipo: 'n'}
		}
	}
	if g := reFechaCsv.FindStringSubmatch(v); g != nil {
		d, _ := strconv.Atoi(g[1])
		m, _ := strconv.Atoi(g[2])
		a, _ := strconv.Atoi(g[3])
		if f := time.Date(a, time.Month(m), d, 0, 0, 0, 0, time.UTC); f.Day() == d && int(f.Month()) == m {
			return celda{fecha: f, tipo: 'f'}
		}
	}
	return celda{texto: v, tipo: 't'}
}

// XlsxDesdeCsv arma el .xlsx de una exportación: la primera fila es el
// encabezado (en negrita, fijo al bajar y con filtro), los números con
// separador de miles y dos decimales, y las fechas como fechas.
func XlsxDesdeCsv(csv, hoja string) ([]byte, error) {
	filas := leerCsvExportado(csv)
	columnas := 0
	for _, f := range filas {
		columnas = max(columnas, len(f))
	}
	anchos := make([]int, columnas)
	for _, f := range filas {
		for j, c := range f {
			l := 10
			if c.tipo == 't' {
				l = utf8.RuneCountInString(c.texto) + 2
			} else if c.tipo == 'n' {
				l = len(strconv.FormatFloat(c.numero, 'f', 2, 64)) + 4
			}
			anchos[j] = min(max(anchos[j], l), 60)
		}
	}

	var x strings.Builder
	x.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)
	if len(filas) > 1 {
		x.WriteString(`<sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews>`)
	}
	if columnas > 0 {
		x.WriteString(`<cols>`)
		for j, a := range anchos {
			fmt.Fprintf(&x, `<col min="%d" max="%d" width="%d" customWidth="1"/>`, j+1, j+1, max(a, 8))
		}
		x.WriteString(`</cols>`)
	}
	x.WriteString(`<sheetData>`)
	for i, f := range filas {
		fmt.Fprintf(&x, `<row r="%d">`, i+1)
		for j, c := range f {
			ref := columna(j) + strconv.Itoa(i+1)
			estilo := 0
			if i == 0 {
				estilo = 1
			}
			switch c.tipo {
			case 't':
				fmt.Fprintf(&x, `<c r="%s" t="inlineStr" s="%d"><is><t xml:space="preserve">%s</t></is></c>`, ref, estilo, escaparXML(c.texto))
			case 'n':
				fmt.Fprintf(&x, `<c r="%s" s="2"><v>%s</v></c>`, ref, strconv.FormatFloat(c.numero, 'f', -1, 64))
			case 'f':
				// Días desde el 30/12/1899, la fecha cero de Excel.
				dias := c.fecha.Sub(time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)).Hours() / 24
				fmt.Fprintf(&x, `<c r="%s" s="3"><v>%d</v></c>`, ref, int(dias))
			}
		}
		x.WriteString(`</row>`)
	}
	x.WriteString(`</sheetData>`)
	if len(filas) > 1 && columnas > 0 {
		fmt.Fprintf(&x, `<autoFilter ref="A1:%s%d"/>`, columna(columnas-1), len(filas))
	}
	x.WriteString(`</worksheet>`)

	nombre := escaparXML(nombreDeHoja(hoja))
	partes := []struct{ ruta, xml string }{
		{"[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
			`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
			`<Default Extension="xml" ContentType="application/xml"/>` +
			`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
			`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>` +
			`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>` +
			`</Types>`},
		{"_rels/.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
			`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>` +
			`</Relationships>`},
		{"xl/workbook.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
			`<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">` +
			`<sheets><sheet name="` + nombre + `" sheetId="1" r:id="rId1"/></sheets>` +
			(func() string {
				if len(filas) > 1 && columnas > 0 {
					return fmt.Sprintf(`<definedNames><definedName name="_xlnm._FilterDatabase" localSheetId="0" hidden="1">'%s'!$A$1:$%s$%d</definedName></definedNames>`,
						strings.ReplaceAll(nombre, "'", "''"), columna(columnas-1), len(filas))
				}
				return ""
			})() +
			`</workbook>`},
		{"xl/_rels/workbook.xml.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
			`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>` +
			`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>` +
			`</Relationships>`},
		// Los estilos: 0 normal, 1 encabezado en negrita, 2 número con miles
		// y dos decimales (Excel lo muestra con la coma de la configuración
		// regional), 3 fecha dd/mm/aaaa.
		{"xl/styles.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
			`<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
			`<numFmts count="1"><numFmt numFmtId="164" formatCode="dd/mm/yyyy"/></numFmts>` +
			`<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts>` +
			`<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>` +
			`<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>` +
			`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
			`<cellXfs count="4">` +
			`<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>` +
			`<xf numFmtId="0" fontId="1" fillId="0" borderId="0" xfId="0" applyFont="1"/>` +
			`<xf numFmtId="4" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` +
			`<xf numFmtId="164" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` +
			`</cellXfs></styleSheet>`},
		{"xl/worksheets/sheet1.xml", x.String()},
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, p := range partes {
		w, err := z.Create(p.ruta)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write([]byte(p.xml)); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// columna es la letra de una columna: 0 → A, 26 → AA.
func columna(j int) string {
	s := ""
	for j++; j > 0; j = (j - 1) / 26 {
		s = string(rune('A'+(j-1)%26)) + s
	}
	return s
}

// nombreDeHoja: Excel admite hasta 31 caracteres y ninguno de []:*?/\.
func nombreDeHoja(n string) string {
	n = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`[]:*?/\`, r) {
			return '-'
		}
		return r
	}, strings.TrimSpace(n))
	if n == "" {
		n = "Hoja1"
	}
	if utf8.RuneCountInString(n) > 31 {
		n = string([]rune(n)[:31])
	}
	return n
}

func escaparXML(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '&':
			b.WriteString("&amp;")
		case r == '<':
			b.WriteString("&lt;")
		case r == '>':
			b.WriteString("&gt;")
		case r == '"':
			b.WriteString("&quot;")
		case r == '\t' || r == '\n' || r == '\r' || r >= 0x20 && r != 0xFFFE && r != 0xFFFF:
			b.WriteRune(r)
		}
	}
	return b.String()
}
