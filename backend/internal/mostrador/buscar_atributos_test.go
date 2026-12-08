package mostrador

import (
	"context"
	"strings"
	"testing"
)

// La búsqueda encuentra la variante por cualquiera de sus atributos (la
// clienta, 8/12/2026): «melamina 18 blanca» trae la blanca de 18 aunque la
// etiqueta no diga el color y el color sea «Blanco»; «12,5» encuentra el
// espesor con decimales. Y la copia local lleva lo mismo en `busqueda`.
func TestBuscarPorAtributos(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	cat := e.txt(t, `select id::text from categories limit 1`)
	prod := e.txt(t, `insert into products (slug, name, category_id, description, unit, atributos) values ('melamina', 'Melamina', $1, '', 'placa', '{medida,espesor,color}') returning id::text`, cat)
	alta := func(sku, color string, espesor string) string {
		v := e.txt(t, `insert into product_variants (product_id, sku, label, largo_mm, ancho_mm, espesor_exacto_mm, color, sort_order)
			values ($1, $2, '2600 x 1830 mm', 2600, 1830, $3::numeric, $4, 1) returning id::text`, prod, sku, espesor, color)
		if _, err := e.pool.Exec(ctx, `insert into price_list_items (price_list_id, variant_id, price) values ($1, $2, 1000)`, e.general, v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	blanca := alta("MEL-A", "Blanco", "18")
	alta("MEL-B", "Negro", "18")
	fina := alta("MEL-C", "Blanco", "12.5")

	r, err := e.svc.Buscar(ctx, "melamina 18 blanca", e.central, nil)
	if err != nil || len(r) == 0 || r[0].VariantID != blanca {
		t.Fatalf("melamina 18 blanca: %+v %v", r, err)
	}
	for _, x := range r {
		if x.Sku == "MEL-B" {
			t.Errorf("trajo la negra: %+v", r)
		}
	}
	r, err = e.svc.Buscar(ctx, "melamina 12,5", e.central, nil)
	if err != nil || len(r) != 1 || r[0].VariantID != fina {
		t.Fatalf("melamina 12,5: %+v %v", r, err)
	}

	// El disparador dejó el entero al lado del exacto.
	if n := e.txt(t, `select espesor_mm::text from product_variants where id = $1`, fina); n != "13" {
		t.Errorf("espesor_mm = %s", n)
	}

	copia, err := e.svc.Copia(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range copia.Variantes {
		if v.VariantID == blanca && !strings.Contains(v.Busqueda, "18 mm blanco") {
			t.Errorf("la copia no lleva los atributos: %q", v.Busqueda)
		}
	}
}
