package mostrador

import (
	"context"
	"testing"
)

// Objeciones del sábado, S-01: «pino» traía primero los listones sin precio
// (el pino estaba en la categoría) y lo que se vende quedaba afuera. A igual
// relevancia de nombre, lo que tiene precio va antes; y el nombre con la
// palabra gana a lo que coincide solo por la categoría.
func TestBuscarPoneLoVendibleAntes(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	cat := e.txt(t, `insert into categories (slug, name) values ('molduras-pino', 'Molduras de pino') returning id::text`)
	otra := e.txt(t, `select id::text from categories where id::text <> $1 limit 1`, cat)
	liston := e.txt(t, `insert into products (slug, name, category_id, description, unit) values ('liston', 'Listón', $1, '', 'unidad') returning id::text`, cat)
	for i, sku := range []string{"LIS-1", "LIS-2", "LIS-3"} {
		e.txt(t, `insert into product_variants (product_id, sku, label, sort_order) values ($1, $2, '9x20', $3) returning id::text`, liston, sku, i)
	}
	tirante := e.txt(t, `insert into products (slug, name, category_id, description, unit) values ('tirante-pino', 'Tirante Pino', $1, '', 'unidad') returning id::text`, otra)
	conPrecio := e.txt(t, `insert into product_variants (product_id, sku, label, sort_order) values ($1, 'TIR-1', '2x4', 9) returning id::text`, tirante)
	sinPrecio := e.txt(t, `insert into product_variants (product_id, sku, label, sort_order) values ($1, 'TIR-0', '2x3', 0) returning id::text`, tirante)
	if _, err := e.pool.Exec(ctx, `insert into price_list_items (price_list_id, variant_id, price) values ($1, $2, 1000)`, e.general, conPrecio); err != nil {
		t.Fatal(err)
	}
	r, err := e.svc.Buscar(ctx, "pino", e.central, nil)
	if err != nil || len(r) < 2 {
		t.Fatalf("pino: %+v %v", r, err)
	}
	if r[0].VariantID != conPrecio || r[1].VariantID != sinPrecio {
		t.Fatalf("primero el tirante con precio y después el sin precio: %+v", r)
	}
	for _, x := range r[2:] {
		if x.VariantID == conPrecio || x.VariantID == sinPrecio {
			t.Fatalf("el tirante quedó atrás de los listones: %+v", r)
		}
	}
}
