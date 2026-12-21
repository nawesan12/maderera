package compras

import (
	"context"
	"strings"
	"testing"
)

// Objeciones del sábado, D-01: la orden de un producto que después se borró
// del catálogo llegaba al depósito como «Vino 40 de 40», sin decir de qué.
// El renglón se lee con la descripción de la orden.
func TestRecepcionDeUnProductoQueYaNoEsta(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", "admin")
	linea := map[string]any{"variantId": e.placa, "descripcion": "Fenólico 18 mm de la orden", "cantidad": 2, "costoUnitario": 100, "alicuotaIva": 21}
	_, b := pedir(t, adm, "POST", e.u+"compras/ordenes", map[string]any{"supplierId": e.proveedor, "branchId": e.central, "lineas": []any{linea}})
	orden := idDe(t, b)
	pedir(t, adm, "POST", e.u+"compras/ordenes/"+orden+"/enviada", nil)
	_, b = pedir(t, adm, "POST", e.u+"compras/ordenes/"+orden+"/recibir", map[string]string{"numeroRemito": "R-10"})
	recepcion := idDe(t, b)
	// Ni goods_receipt_items ni purchase_order_items tienen clave foránea a
	// la variante: borrada, el id queda apuntando a nada.
	const fantasma = "77439015-0000-4000-8000-0000000000aa"
	for _, q := range []string{
		`update goods_receipt_items set variant_id = $1 where receipt_id = $2`,
		`update purchase_order_items set variant_id = $1 where purchase_order_id = (select purchase_order_id from goods_receipts where id = $2)`,
	} {
		if _, err := e.pool.Exec(context.Background(), q, fantasma, recepcion); err != nil {
			t.Fatal(err)
		}
	}
	if _, b := pedir(t, adm, "GET", e.u+"recepciones/"+recepcion, nil); !strings.Contains(b, `"producto":"Fenólico 18 mm de la orden"`) {
		t.Fatalf("el renglón sin nombre: %s", b)
	}
}
