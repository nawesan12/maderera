package planilla

import "strings"

// Las columnas de la grilla que arma GrillaDeTextoPegado.
const (
	PegadoCodigo      = "Código"
	PegadoDescripcion = "Descripción"
	PegadoPrecio      = "Precio"
)

// GrillaDeTextoPegado arma una planilla con lo que se copió de un PDF
// (casos de compras, proveedores y precios, 1). Sacar una tabla de un PDF
// es adivinar; copiarla desde el visor deja un renglón por producto con
// las celdas separadas por espacios, y casi todas las listas de proveedor
// tienen el código adelante y el precio al final. Cada renglón queda como
// código (la primera palabra), descripción (lo del medio) y precio (el
// último número del renglón). Lo que no tiene número —títulos, encabezados,
// la página— no entra. Lo leído se ve igual en la vista previa antes de
// aplicar, así que un renglón mal partido se ve y se destilda.
func GrillaDeTextoPegado(texto string) [][]string {
	grilla := [][]string{{PegadoCodigo, PegadoDescripcion, PegadoPrecio}}
	for _, linea := range strings.Split(strings.ReplaceAll(texto, "\r", "\n"), "\n") {
		// Una tabla copiada a veces trae tabuladores: son espacios.
		campos := strings.Fields(linea)
		if len(campos) < 2 {
			continue
		}
		precio := -1
		for j := len(campos) - 1; j >= 1; j-- {
			if esPrecio(campos[j]) {
				precio = j
				break
			}
		}
		if precio == -1 {
			continue
		}
		// «$ 45.600»: el signo suelto no es parte de la descripción.
		medio := campos[1:precio]
		if n := len(medio); n > 0 && (medio[n-1] == "$" || strings.EqualFold(medio[n-1], "US$") || strings.EqualFold(medio[n-1], "u$s")) {
			medio = medio[:n-1]
		}
		grilla = append(grilla, []string{campos[0], strings.Join(medio, " "), campos[precio]})
	}
	return grilla
}

// esPrecio es una palabra que es un importe: solo cifras, separadores y,
// a lo sumo, el signo pegado adelante («$45.600», «US$12,50»).
func esPrecio(t string) bool {
	for _, prefijo := range []string{"US$", "U$S", "u$s", "$"} {
		t = strings.TrimPrefix(t, prefijo)
	}
	if t == "" {
		return false
	}
	digitos := false
	for i := 0; i < len(t); i++ {
		switch c := t[i]; {
		case c >= '0' && c <= '9':
			digitos = true
		case c == '.' || c == ',':
		default:
			return false
		}
	}
	if !digitos {
		return false
	}
	_, ok := InterpretarNumero(t)
	return ok
}
