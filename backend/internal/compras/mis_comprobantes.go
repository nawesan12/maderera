package compras

import (
	"context"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"mjbj/internal/cuit"
	"mjbj/internal/fiscal"
	"mjbj/internal/planilla"
	"mjbj/internal/precios"
)

// El cruce con «Mis Comprobantes» de ARCA (repasada contable, entrega B): se
// sube el archivo de los comprobantes recibidos que baja ARCA (CSV o Excel)
// y se ve qué factura de un proveedor está en ARCA y falta cargar acá, y qué
// está cargado acá y ARCA no tiene. No guarda nada: es una lectura para el
// cierre del mes.

// ComprobanteDeArca es un renglón del archivo de ARCA que no está cargado.
type ComprobanteDeArca struct {
	Fecha  string  `json:"fecha"`
	Tipo   string  `json:"tipo"`
	Numero string  `json:"numero"`
	Emisor string  `json:"emisor"`
	Cuit   string  `json:"cuit"`
	Total  float64 `json:"total"`
}

// ComprobanteCargado es una factura de compra que ARCA no tiene.
type ComprobanteCargado struct {
	ID        string  `json:"id"`
	Fecha     string  `json:"fecha"`
	Tipo      string  `json:"tipo"`
	Numero    string  `json:"numero"`
	Proveedor string  `json:"proveedor"`
	Total     float64 `json:"total"`
	// TotalArca: el de ARCA, en los que tienen otro total (con el de acá
	// solo, el contador tenía que ir a buscar a ARCA cuánto era).
	TotalArca *float64 `json:"totalArca,omitempty"`
}

// CruceMisComprobantes es lo que sale de cruzar.
type CruceMisComprobantes struct {
	Error string `json:"error,omitempty"`
	// Desde y Hasta: las fechas del archivo (las de acá se miran en ese rango).
	Desde         string               `json:"desde"`
	Hasta         string               `json:"hasta"`
	Coinciden     int                  `json:"coinciden"`
	FaltanAca     []ComprobanteDeArca  `json:"faltanAca"`
	NoEstanEnArca []ComprobanteCargado `json:"noEstanEnArca"`
	// DistintoTotal: los que están en los dos con otro total (más de $ 1).
	DistintoTotal []ComprobanteCargado `json:"distintoTotal"`
}

func normalizarEncabezado(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "º", "", "°", "").Replace(s)
}

var reCodigoTipo = regexp.MustCompile(`^\s*(\d+)`)

// tiposDeArca: el código de comprobante de ARCA → el de acá. Los que no
// están (recibos, tiques) no se cruzan.
var tiposDeArca = map[int]string{
	1: "factura_a", 2: "nota_debito_a", 3: "nota_credito_a",
	6: "factura_b", 7: "nota_debito_b", 8: "nota_credito_b",
	11: "factura_c", 12: "nota_debito_c", 13: "nota_credito_c",
	51: "factura_m", 52: "nota_debito_m", 53: "nota_credito_m",
}

func fechaDeArca(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	for _, f := range []string{"02/01/2006", "2006-01-02", "2006-01-02T15:04:05.000Z"} {
		if t, err := time.Parse(f, s); err == nil {
			return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), true
		}
	}
	return time.Time{}, false
}

// CruzarMisComprobantes lee el archivo de ARCA y lo cruza con las facturas
// de compra cargadas (sin anular) de las mismas fechas.
func (s *Servicio) CruzarMisComprobantes(ctx context.Context, archivo []byte) (CruceMisComprobantes, error) {
	vacio := func(m string) (CruceMisComprobantes, error) { return CruceMisComprobantes{Error: m}, nil }
	if len(archivo) == 0 {
		return vacio("Elegí el archivo que bajaste de Mis Comprobantes.")
	}
	if len(archivo) > TopeDeLista {
		return vacio("El archivo supera los 5 MB.")
	}
	leida := planilla.LeerPlanilla(archivo)
	if leida.Error != "" {
		return vacio(leida.Error)
	}
	// El encabezado: ARCA pone un título arriba («Mis Comprobantes
	// Recibidos - CUIT …»). Es la primera fila con «punto de venta».
	inicio, col := -1, map[string]int{}
	for i, fila := range leida.Filas {
		for j, c := range fila {
			if strings.Contains(normalizarEncabezado(c), "punto de venta") {
				inicio = i
				break
			}
			_ = j
		}
		if inicio >= 0 {
			for j, c := range fila {
				n := normalizarEncabezado(c)
				switch {
				case n == "fecha" || strings.HasPrefix(n, "fecha de emision") || n == "fecha emision":
					col["fecha"] = j
				case n == "tipo" || strings.HasPrefix(n, "tipo de comprobante"):
					col["tipo"] = j
				case strings.Contains(n, "punto de venta"):
					col["pv"] = j
				case strings.HasPrefix(n, "numero desde") || n == "numero" || strings.HasPrefix(n, "numero de comprobante"):
					col["numero"] = j
				// El número de documento, no su tipo («Tipo Doc. Emisor» es 80).
				case !strings.HasPrefix(n, "tipo") && (strings.Contains(n, "nro. doc") || strings.Contains(n, "numero de doc") || n == "cuit" || n == "cuit emisor"):
					if _, ya := col["cuit"]; !ya {
						col["cuit"] = j
					}
				case strings.Contains(n, "denominacion"):
					col["emisor"] = j
				case n == "imp. total" || n == "importe total" || n == "total":
					col["total"] = j
				}
			}
			break
		}
	}
	for _, k := range []string{"fecha", "tipo", "pv", "numero", "cuit"} {
		if _, ok := col[k]; !ok {
			return vacio("No parece el archivo de Mis Comprobantes: falta la columna de " + map[string]string{
				"fecha": "la fecha", "tipo": "el tipo", "pv": "el punto de venta", "numero": "el número", "cuit": "el CUIT del emisor"}[k] + ".")
		}
	}
	celda := func(f []string, k string) string {
		if j, ok := col[k]; ok && j < len(f) {
			return strings.TrimSpace(f[j])
		}
		return ""
	}
	type claveDe struct {
		cuit   string
		pv, nu int
	}
	enArca := map[claveDe]ComprobanteDeArca{}
	var desde, hasta time.Time
	for _, f := range leida.Filas[inicio+1:] {
		fecha, ok := fechaDeArca(celda(f, "fecha"))
		if !ok {
			continue
		}
		m := reCodigoTipo.FindStringSubmatch(celda(f, "tipo"))
		if m == nil {
			continue
		}
		codigo, _ := strconv.Atoi(m[1])
		tipo, ok := tiposDeArca[codigo]
		if !ok {
			continue
		}
		pv, e1 := strconv.Atoi(strings.TrimLeft(celda(f, "pv"), "0 "))
		nu, e2 := strconv.Atoi(strings.TrimLeft(celda(f, "numero"), "0 "))
		c := cuit.SoloDigitos(celda(f, "cuit"))
		if e1 != nil || e2 != nil || c == "" {
			continue
		}
		if desde.IsZero() || fecha.Before(desde) {
			desde = fecha
		}
		if fecha.After(hasta) {
			hasta = fecha
		}
		total := precios.ParsearImporte(celda(f, "total"))
		if math.IsNaN(total) || math.IsInf(total, 0) {
			total = 0 // sin importe no se compara el total
		}
		enArca[claveDe{c, pv, nu}] = ComprobanteDeArca{Fecha: fecha.Format("2006-01-02"), Tipo: fiscal.NombreComprobante(tipo),
			Numero: formatoNumero(pv, nu), Emisor: celda(f, "emisor"), Cuit: c, Total: total}
	}
	if len(enArca) == 0 {
		return vacio("El archivo no tiene facturas ni notas para cruzar.")
	}
	// Hasta el final del último día y no hasta su medianoche: con «<= hasta»
	// las facturas cargadas ese día con hora quedaban afuera y el cruce las
	// daba como «En ARCA, falta cargar acá» estando cargadas (la jornada del
	// contador, 27/12).
	out := CruceMisComprobantes{Desde: desde.Format("2006-01-02"), Hasta: hasta.Format("2006-01-02"),
		FaltanAca: []ComprobanteDeArca{}, NoEstanEnArca: []ComprobanteCargado{}, DistintoTotal: []ComprobanteCargado{}}

	filas, err := s.pool.Query(ctx, `
		SELECT f.id, f.fecha_emision, f.tipo::text, f.punto_venta, f.numero, s.nombre, coalesce(s.cuit, ''), f.total::float8
		FROM purchase_invoices f JOIN suppliers s ON s.id = f.supplier_id
		WHERE f.anulada_at IS NULL AND f.fecha_emision >= $1 AND f.fecha_emision < $2 AND f.tipo::text NOT LIKE 'interno%'
		ORDER BY f.fecha_emision, f.numero`, desde, hasta.AddDate(0, 0, 1))
	if err != nil {
		return out, err
	}
	defer filas.Close()
	vistos := map[claveDe]bool{}
	for filas.Next() {
		var x ComprobanteCargado
		var fecha time.Time
		var pv, nu int32
		var c string
		if err := filas.Scan(&x.ID, &fecha, &x.Tipo, &pv, &nu, &x.Proveedor, &c, &x.Total); err != nil {
			return out, err
		}
		x.Fecha, x.Numero, x.Tipo = fecha.UTC().Format("2006-01-02"), formatoNumero(int(pv), int(nu)), fiscal.NombreComprobante(x.Tipo)
		k := claveDe{cuit.SoloDigitos(c), int(pv), int(nu)}
		arca, ok := enArca[k]
		if !ok {
			out.NoEstanEnArca = append(out.NoEstanEnArca, x)
			continue
		}
		vistos[k] = true
		out.Coinciden++
		if d := arca.Total - x.Total; arca.Total != 0 && (d > 1 || d < -1) {
			t := arca.Total
			x.TotalArca = &t
			out.DistintoTotal = append(out.DistintoTotal, x)
		}
	}
	if err := filas.Err(); err != nil {
		return out, err
	}
	for k, v := range enArca {
		if !vistos[k] {
			out.FaltanAca = append(out.FaltanAca, v)
		}
	}
	sort.Slice(out.FaltanAca, func(i, j int) bool {
		return out.FaltanAca[i].Fecha < out.FaltanAca[j].Fecha ||
			out.FaltanAca[i].Fecha == out.FaltanAca[j].Fecha && out.FaltanAca[i].Numero < out.FaltanAca[j].Numero
	})
	return out, nil
}

func formatoNumero(pv, nu int) string {
	return strconv.Itoa(10000 + pv)[1:] + "-" + strconv.Itoa(100000000 + nu)[1:]
}
