package compras

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// La lista del proveedor se deshace (casos, 58): los precios vuelven salvo
// el que alguien corrigió después, el costo de reposición vuelve al de antes
// y el código que la lista había creado se borra. Dos veces no deshace nada.
func TestDeshacerListaDelProveedor(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", "admin")
	ctx := context.Background()
	var lista string
	_ = e.pool.QueryRow(ctx, `insert into price_lists (slug, name, is_default) values ('general', 'General', true) returning id`).Scan(&lista)
	_, _ = e.pool.Exec(ctx, `insert into price_list_items (price_list_id, variant_id, price) values ($1, $2, 28500)`, lista, e.placa)
	_, _ = e.pool.Exec(ctx, `insert into supplier_variant_codes (supplier_id, variant_id, codigo, costo_neto, costo_at) values ($1, $2, 'FEN18', 15000, '2026-11-01')`,
		e.proveedor, e.placa)
	u := e.u + "compras/lista-proveedor/"
	if c, b := pedir(t, adm, "GET", u+"ultima?supplierId="+e.proveedor, nil); c != 200 || strings.TrimSpace(b) != "null" {
		t.Fatalf("sin listas: %d %s", c, b)
	}
	aplicar := map[string]string{"supplierId": e.proveedor, "columnaCodigo": "Código", "columnaPrecio": "Precio", "margenPorcentaje": "40",
		"filas": fmt.Sprintf(`[{"codigo":"FEN18","variantId":%q,"costo":17640,"costoNeto":17640,"precioSugerido":30000},`+
			`{"codigo":"NUEVO-1","variantId":%q,"costo":100,"costoNeto":100,"precioSugerido":0}]`, e.placa, e.placa)}
	if c, b := pedir(t, adm, "POST", u+"aplicar", aplicar); c != 200 || !strings.Contains(b, "1 precio actualizado") {
		t.Fatalf("aplicar: %d %s", c, b)
	}
	if n := e.numero(t, `select price::float8 from price_list_items where variant_id = $1`, e.placa); n != 30000 {
		t.Fatalf("precio: %v", n)
	}
	if c, b := pedir(t, adm, "GET", u+"ultima?supplierId="+e.proveedor, nil); c != 200 || !strings.Contains(b, `"deshacibles":1`) || !strings.Contains(b, `"precios":1`) {
		t.Fatalf("última: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "POST", u+"deshacer", map[string]string{"supplierId": e.proveedor}); c != 200 || !strings.Contains(b, "1 precio volvió al anterior y los costos volvieron a los de antes") {
		t.Fatalf("deshacer: %d %s", c, b)
	}
	if n := e.numero(t, `select price::float8 from price_list_items where variant_id = $1`, e.placa); n != 28500 {
		t.Fatalf("no volvió el precio: %v", n)
	}
	if n := e.numero(t, `select costo_neto::float8 from supplier_variant_codes where codigo = 'FEN18'`); n != 15000 {
		t.Fatalf("no volvió el costo: %v", n)
	}
	if n := e.numero(t, `select count(*)::float8 from supplier_variant_codes where codigo = 'NUEVO-1'`); n != 0 {
		t.Fatalf("quedó el código que trajo la lista")
	}
	if c, b := pedir(t, adm, "POST", u+"deshacer", map[string]string{"supplierId": e.proveedor}); c != 422 || !strings.Contains(b, "No hay ninguna lista") {
		t.Fatalf("dos veces: %d %s", c, b)
	}

	// Otra lista; alguien corrige el precio a mano: deshacer no lo pisa.
	if c, b := pedir(t, adm, "POST", u+"aplicar", aplicar); c != 200 {
		t.Fatalf("aplicar otra vez: %d %s", c, b)
	}
	_, _ = e.pool.Exec(ctx, `update price_list_items set price = 31000 where variant_id = $1`, e.placa)
	if c, b := pedir(t, adm, "POST", u+"deshacer", map[string]string{"supplierId": e.proveedor}); c != 200 || !strings.Contains(b, "los costos volvieron a los de antes") {
		t.Fatalf("deshacer con corrección: %d %s", c, b)
	}
	if n := e.numero(t, `select price::float8 from price_list_items where variant_id = $1`, e.placa); n != 31000 {
		t.Fatalf("pisó la corrección: %v", n)
	}
}
