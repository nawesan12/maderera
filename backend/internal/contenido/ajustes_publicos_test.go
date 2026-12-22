package contenido

import "testing"

// Lo interno no sale por la consulta pública: las reglas del circuito B, el
// tope de descuento, el correo de los reportes, el número de quien atiende.
func TestAjustesPublicosNoMuestranLoInterno(t *testing.T) {
	todos := map[string]string{
		"tienda_activa": "no", "whatsapp_principal": "5492235903118", "cupon_salida_codigo": "X",
		"cobro_antes_de_facturar": "circuito_b", "deuda_sin_comprobante": "circuito_b",
		"etiqueta_del_circuito": "b", "descuento_sin_autorizacion_pct": "5",
		"mails_reporte_catalogo": "a@b.c", "whatsapp_numero_humano": "549", "whatsapp_tope_mensajes": "1000",
	}
	v := SoloPublicos(todos)
	for _, k := range []string{"tienda_activa", "whatsapp_principal", "cupon_salida_codigo"} {
		if _, ok := v[k]; !ok {
			t.Errorf("falta %s, que el sitio usa", k)
		}
	}
	if len(v) != 3 {
		t.Errorf("salen %d claves, quedan afuera las internas: %v", len(v), v)
	}
}
