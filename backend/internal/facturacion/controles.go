package facturacion

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"time"

	"mjbj/internal/cuit"
	"mjbj/internal/fiscal"
)

// Los controles del libro IVA ventas (repasada contable, entrega B): lo que
// ARCA rechaza al importar el Libro IVA Digital, dicho antes de bajarlo y
// con cada caso a mano para corregirlo. Mientras haya alguno, la pantalla no
// ofrece el archivo: se bajaba igual y el rechazo llegaba en el aplicativo.

// ControlDelLibro es un control que no pasa, con sus casos.
type ControlDelLibro struct {
	Clave  string          `json:"clave"`
	Titulo string          `json:"titulo"`
	Casos  []CasoDeControl `json:"casos"`
}

// CasoDeControl es un comprobante (o un salto) y dónde se corrige.
type CasoDeControl struct {
	Texto string `json:"texto"`
	Donde string `json:"donde"`
}

func numeroDeComprobante(tipo string, pv, numero int) string {
	return fiscal.NombreComprobante(tipo) + " " + fmt.Sprintf("%04d-%08d", pv, numero)
}

// ControlesDelLibro son los que no pasan en el mes: comprobantes sin la
// autorización de ARCA, CUIT del receptor que no es válido y saltos en la
// numeración de cada punto de venta y tipo. Vacío, el libro está listo.
func (s *Servicio) ControlesDelLibro(ctx context.Context, desde, hasta time.Time) ([]ControlDelLibro, error) {
	out := []ControlDelLibro{}

	// Sin CAE: no entran al libro, y el mes no cierra con ARCA.
	sinCae := ControlDelLibro{Clave: "sin-cae", Titulo: "Comprobantes sin la autorización de ARCA"}
	filas, err := s.pool.Query(ctx, `SELECT id, tipo::text, coalesce(punto_venta, 0), coalesce(numero, 0), coalesce(receptor_nombre, '')
		FROM invoices WHERE cae IS NULL AND estado IN ('emitida', 'rechazada') AND fecha_emision >= $1 AND fecha_emision <= $2
		ORDER BY fecha_emision, numero LIMIT 50`, desde, hasta)
	if err != nil {
		return nil, err
	}
	for filas.Next() {
		var id, tipo, nombre string
		var pv, numero int
		if err := filas.Scan(&id, &tipo, &pv, &numero, &nombre); err != nil {
			filas.Close()
			return nil, err
		}
		sinCae.Casos = append(sinCae.Casos, CasoDeControl{numeroDeComprobante(tipo, pv, numero) + " · " + nombre, "/admin/facturacion/" + id})
	}
	filas.Close()
	if len(sinCae.Casos) > 0 {
		out = append(out, sinCae)
	}

	// Los del libro: CUIT del receptor y la numeración.
	filas, err = s.pool.Query(ctx, `SELECT id, tipo::text, punto_venta, numero, coalesce(receptor_nombre, ''), coalesce(receptor_cuit, '')
		FROM invoices WHERE fecha_emision >= $1 AND fecha_emision <= $2 AND cae IS NOT NULL
		AND cae_ambiente IS DISTINCT FROM 'homologacion' ORDER BY punto_venta, tipo, numero`, desde, hasta)
	if err != nil {
		return nil, err
	}
	type clave struct {
		tipo string
		pv   int
	}
	numeros := map[clave][]int{}
	malCuit := ControlDelLibro{Clave: "cuit", Titulo: "CUIT del cliente que no es válido"}
	for filas.Next() {
		var id, tipo, nombre, c string
		var pv, numero int
		if err := filas.Scan(&id, &tipo, &pv, &numero, &nombre, &c); err != nil {
			filas.Close()
			return nil, err
		}
		numeros[clave{tipo, pv}] = append(numeros[clave{tipo, pv}], numero)
		// Una A sin CUIT, o cualquiera con un CUIT de 11 cifras que no
		// verifica (un DNI de consumidor final no se controla).
		d := cuit.SoloDigitos(c)
		if (tipo == "factura_a" || tipo == "nota_credito_a" || tipo == "nota_debito_a") && d == "" || len(d) == 11 && !cuit.Valido(d) {
			malCuit.Casos = append(malCuit.Casos, CasoDeControl{numeroDeComprobante(tipo, pv, numero) + " · " + nombre, "/admin/facturacion/" + id})
		}
	}
	filas.Close()
	if len(malCuit.Casos) > 0 {
		out = append(out, malCuit)
	}

	// Saltos: dentro del mes, y desde el último del mes anterior.
	huecos := ControlDelLibro{Clave: "numeracion", Titulo: "Saltos en la numeración"}
	claves := make([]clave, 0, len(numeros))
	for k := range numeros {
		claves = append(claves, k)
	}
	sort.Slice(claves, func(i, j int) bool {
		return claves[i].pv < claves[j].pv || claves[i].pv == claves[j].pv && claves[i].tipo < claves[j].tipo
	})
	for _, k := range claves {
		ns := numeros[k]
		var previo int
		if err := s.pool.QueryRow(ctx, `SELECT coalesce(max(numero), 0) FROM invoices WHERE tipo::text = $1 AND punto_venta = $2
			AND cae IS NOT NULL AND cae_ambiente IS DISTINCT FROM 'homologacion' AND fecha_emision < $3`, k.tipo, k.pv, desde).Scan(&previo); err != nil {
			return nil, err
		}
		for _, n := range ns {
			if previo > 0 && n > previo+1 {
				texto := fiscal.NombreComprobante(k.tipo) + " " + fmt.Sprintf("%04d", k.pv) + ": falta el " + strconv.Itoa(previo+1)
				if n-previo > 2 {
					texto = fiscal.NombreComprobante(k.tipo) + " " + fmt.Sprintf("%04d", k.pv) + ": faltan del " + strconv.Itoa(previo+1) + " al " + strconv.Itoa(n-1)
				}
				huecos.Casos = append(huecos.Casos, CasoDeControl{texto, "/admin/facturacion"})
			}
			previo = n
		}
	}
	if len(huecos.Casos) > 0 {
		out = append(out, huecos)
	}
	return out, nil
}
