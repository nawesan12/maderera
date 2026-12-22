package contenido

import "strings"

// publicos son los ajustes que el sitio público lee (lib/tienda.ts,
// lib/cupon-de-salida.ts, lib/reglas.ts del lado del cliente, el número de
// WhatsApp de los enlaces). Una clave nueva que el sitio necesite se suma
// acá; el resto queda para el personal (/api/v1/panel/ajustes).
var publicos = map[string]bool{
	"tienda_activa":                  true,
	"stock_visible":                  true,
	"ficha_tecnica":                  true,
	"precios_profesional_sin_tienda": true,
	"precios_de_corte_sin_tienda":    true,
	"descuento_al_flete":             true,
	"escala_con_lista":               true,
	"whatsapp_principal":             true,
}

// EsPublico dice si un ajuste lo puede ver cualquiera.
func EsPublico(clave string) bool {
	return publicos[clave] || strings.HasPrefix(clave, "cupon_salida_")
}

// SoloPublicos filtra los ajustes que ve el sitio.
func SoloPublicos(todos map[string]string) map[string]string {
	out := make(map[string]string, len(publicos)+12)
	for k, v := range todos {
		if EsPublico(k) {
			out[k] = v
		}
	}
	return out
}
