package compras

import (
	"strings"
	"testing"
)

// Revisión del 29/12: corregir una nota de crédito aplicada a una factura y
// pasarla a factura dejaba la aplicación puesta: la factura quedaba pagada
// por un comprobante que ahora sumaba deuda. Lo mismo con una nota que
// devolvió mercadería.
func TestNotaAplicadaNoPasaAFactura(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", "admin")
	factura := e.facturaDeCompra(t, adm, 1, nil)
	nota := e.facturaDeCompra(t, adm, 90, map[string]any{"tipo": "nota_credito_a", "aplicaA": factura})
	corregir := func(id string, numero int, extra map[string]any) (int, string) {
		m := map[string]any{"supplierId": e.proveedor, "tipo": "factura_a", "puntoVenta": 3, "numero": numero, "fechaEmision": "2026-10-20",
			"neto": 100000, "iva21": 21000, "iva105": 0, "iva27": 0, "exento": 0, "percepciones": 0, "motivo": "Era factura"}
		for k, v := range extra {
			m[k] = v
		}
		return pedir(t, adm, "PUT", e.u+"compras/facturas/"+id, m)
	}
	if c, b := corregir(nota, 90, nil); c != 422 || !strings.Contains(b, "aplicada a la factura 0003-00000001") {
		t.Errorf("nota aplicada a factura: %d %s", c, b)
	}
	if a := e.numero(t, `SELECT `+AplicadoA("f")+`::float8 FROM purchase_invoices f WHERE f.id = $1`, factura); a != 121000 {
		t.Errorf("aplicado: %v", a)
	}
	// Sigue siendo nota (de A a B): se corrige.
	if c, b := corregir(nota, 90, map[string]any{"tipo": "nota_credito_b"}); c != 200 {
		t.Errorf("nota A a nota B: %d %s", c, b)
	}
	// La que devolvió mercadería tampoco pasa a factura.
	_, item := e.diezPlacasRecibidas(t, adm, 10)
	dev := e.facturaDeCompra(t, adm, 91, map[string]any{"tipo": "nota_credito_a", "neto": 4000, "iva21": 840,
		"devoluciones": []any{map[string]any{"itemId": item, "cantidad": 4}}})
	if c, b := corregir(dev, 91, map[string]any{"neto": 4000, "iva21": 840}); c != 422 || !strings.Contains(b, "devolvió mercadería") {
		t.Errorf("nota con devolución a factura: %d %s", c, b)
	}
}
