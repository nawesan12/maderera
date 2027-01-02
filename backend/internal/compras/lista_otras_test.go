package compras

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// La lista del proveedor sube la general y, en la misma proporción, las
// otras listas con precio propio (la profesional): antes su descuento se
// agrandaba con cada lista. Lo que está en oferta no se toca, y deshacer
// vuelve todo junto.
func TestLaListaDelProveedorArrastraLaProfesional(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", "admin")
	ctx := context.Background()
	var general, pro, may string
	_ = e.pool.QueryRow(ctx, `insert into price_lists (slug, name, is_default) values ('general', 'General', true) returning id`).Scan(&general)
	_ = e.pool.QueryRow(ctx, `insert into price_lists (slug, name) values ('profesional', 'Profesional') returning id`).Scan(&pro)
	_ = e.pool.QueryRow(ctx, `insert into price_lists (slug, name) values ('mayorista', 'Mayorista') returning id`).Scan(&may)
	_, _ = e.pool.Exec(ctx, `insert into price_list_items (price_list_id, variant_id, price) values ($1, $4, 28500), ($2, $4, 22800), ($3, $4, 20000)`,
		general, pro, may, e.placa)
	_, _ = e.pool.Exec(ctx, `update price_list_items set precio_anterior = 21000, oferta_hasta = now() + interval '5 days' where price_list_id = $1`, may)
	u := e.u + "compras/lista-proveedor/"
	aplicar := map[string]string{"supplierId": e.proveedor, "columnaCodigo": "Código", "columnaPrecio": "Precio", "margenPorcentaje": "40",
		"filas": fmt.Sprintf(`[{"codigo":"FEN18","variantId":%q,"costo":17640,"costoNeto":17640,"precioSugerido":30000}]`, e.placa)}
	if c, b := pedir(t, adm, "POST", u+"aplicar", aplicar); c != 200 || !strings.Contains(b, "1 precio actualizado") {
		t.Fatalf("aplicar: %d %s", c, b)
	}
	precio := func(l string) float64 {
		return e.numero(t, `select price::float8 from price_list_items where price_list_id = $1 and variant_id = $2`, l, e.placa)
	}
	if n := precio(pro); n != 24000 {
		t.Fatalf("la profesional no siguió a la general: %v", n)
	}
	if n := precio(may); n != 20000 {
		t.Fatalf("tocó la oferta: %v", n)
	}
	if c, b := pedir(t, adm, "POST", u+"deshacer", map[string]string{"supplierId": e.proveedor}); c != 200 {
		t.Fatalf("deshacer: %d %s", c, b)
	}
	if precio(general) != 28500 || precio(pro) != 22800 {
		t.Fatalf("deshacer no volvió las dos: %v %v", precio(general), precio(pro))
	}

	// La general en oferta (normal 28.500, oferta 20.000): el factor sale
	// del precio normal, no del de la oferta.
	_, _ = e.pool.Exec(ctx, `update price_list_items set price = 20000, precio_anterior = 28500, oferta_hasta = now() + interval '3 days'
		where price_list_id = $1 and variant_id = $2`, general, e.placa)
	if c, b := pedir(t, adm, "POST", u+"aplicar", aplicar); c != 200 {
		t.Fatalf("aplicar con oferta: %d %s", c, b)
	}
	if n := precio(pro); n != 24000 {
		t.Fatalf("con la general en oferta la profesional quedó en %v", n)
	}
}
