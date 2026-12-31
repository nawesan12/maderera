package pedidos

import (
	"context"
	"strings"
	"testing"

	"mjbj/internal/entregas"
	"mjbj/internal/sqlc"
)

// Las fracciones de placa en el presupuesto del panel (decisión del
// 31/12/2026): la placa entera va por unidad —«1,3 placas» salía a precio
// proporcional y sin recargo— y un pedazo se vende en una fracción que el
// producto tiene, con el +25 % de fraccion.Precio. La reserva y la entrega
// mueven la parte de la placa, como la media.
func TestFraccionesEnElPresupuestoDelPanel(t *testing.T) {
	e := armar(t)
	ven, ses := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	_, admin := e.staff(t, "admin@prueba.test", sqlc.StaffRoleAdmin)
	general := e.id(t, `insert into price_lists (name, slug, is_default) values ('General', 'general', true) returning id`)
	e.exec(t, `insert into price_list_items (price_list_id, variant_id, price) values ($1, $2, 10000)`, general, e.placa)
	e.exec(t, `update products set unit = 'placa', forma_de_venta = 'entera_o_media', precio_media_pct = 62.5, fracciones = '{1/3,1/4}'
		where id = (select product_id from product_variants where id = $1)`, e.placa)
	// Un tablero que se vende solo entero.
	cat := e.texto(t, `select category_id::text from products p join product_variants v on v.product_id = p.id where v.id = $1`, e.placa)
	tablero := e.id(t, `insert into products (slug, name, category_id, description, alicuota_iva, unit) values ('tablero', 'Tablero', $1, '', 21, 'placa') returning id`, cat)
	entero := e.id(t, `insert into product_variants (product_id, sku, label) values ($1, 'TAB', '1220 x 2440') returning id`, tablero)

	u := e.srv.URL + "/api/v1/admin/presupuestos"
	linea := func(variante string, cantidad float64, pres string, precio float64) map[string]any {
		l := map[string]any{"variantId": variante, "descripcion": "MDF 18 mm", "unidad": "placa", "cantidad": cantidad, "precioUnitario": precio}
		if pres != "" {
			l["presentacion"] = pres
		}
		return l
	}
	crear := func(lineas ...any) (int, string) {
		return pedir(t, ven, "POST", u, map[string]any{"cabecera": map[string]any{"contactoNombre": "Carpintería López", "branchId": e.sucursal},
			"lineas": lineas})
	}

	// Lo que no entra, con qué hacer.
	for _, caso := range []struct {
		nombre string
		l      map[string]any
		quiere string
	}{
		{"1,3 placas", linea(e.placa, 1.3, "", 10000), "va por placa entera: para un pedazo, elegí la fracción (½, ⅓ o ¼)"},
		{"un tercio y medio", linea(e.placa, 1.5, "1/3-largo", 4167), "va por placa entera"},
		{"dos tercios, que no vende", linea(e.placa, 1, "2/3-largo", 8333), "no se vende en ⅔: elegí entera, ½, ⅓ o ¼"},
		{"media de un tablero entero", linea(entero, 1, "media_largo", 6250), "se vende solo entera"},
		{"tablero con decimales", linea(entero, 2.5, "", 10000), "la cantidad va sin decimales"},
	} {
		if c, b := crear(caso.l); c != 422 || !strings.Contains(b, caso.quiere) {
			t.Errorf("%s: %d %s", caso.nombre, c, b)
		}
	}
	if n := e.numero(t, `select count(*)::float8 from quotes`); n != 0 {
		t.Fatalf("se guardaron %v presupuestos rechazados", n)
	}

	// Tres tercios, un cuarto en cruz y dos enteras.
	c, b := crear(linea(e.placa, 3, "1/3-largo", 4167), linea(e.placa, 1, "1/4-cruz", 3125), linea(e.placa, 2, "", 10000))
	r := leer[struct{ ID string }](t, b)
	if c != 200 || r.ID == "" {
		t.Fatalf("crear: %d %s", c, b)
	}
	// El precio de lista de cada pedazo es el de la regla única: su parte
	// con un 25 % encima, al peso.
	if s := e.texto(t, `select string_agg(precio_lista::text, ' ' order by orden) from quote_items where quote_id = $1`, r.ID); s != "4167.00 3125.00 10000.00" {
		t.Errorf("listas al emitir: %s", s)
	}
	// La ficha trae cómo se vende y el precio de hoy de la entera (para
	// duplicar y para el selector).
	if _, b := pedir(t, ven, "GET", u+"/"+r.ID, nil); !strings.Contains(b, `"fracciones":["1/3","1/4"]`) || !strings.Contains(b, `"precioEntera":10000`) {
		t.Errorf("ficha: %s", b)
	}

	antes := e.reservado(t, e.placa)
	p, err := e.s.ConvertirEnPedido(t.Context(), ses, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	// 3 × ⅓ + ¼ + 2 = 3,25 placas apartadas, no 6.
	if d := e.reservado(t, e.placa) - antes; d != 3.25 {
		t.Errorf("reservó %v, quería 3,25", d)
	}

	// Se retiran los tres tercios: sale una placa del físico y de la reserva.
	fisico := e.fisico(t, e.placa)
	tercios := e.texto(t, `select id::text from order_items where order_id = $1 and presentacion = '1/3-largo'`, p.ID)
	nombre, dni := "Juan Pérez", "30111222"
	if _, err := entregas.Nuevo(e.pool, silencio).CrearEntrega(context.Background(), admin, entregas.FormRemito{OrderID: p.ID, Tipo: "retiro",
		ReceptorNombre: &nombre, ReceptorDocumento: &dni,
		Lineas: []entregas.LineaAEntregar{{OrderItemID: tercios, Cantidad: 3}}}); err != nil {
		t.Fatal(err)
	}
	if d := fisico - e.fisico(t, e.placa); d != 1 {
		t.Errorf("el retiro de tres tercios bajó %v del físico", d)
	}
	if d := e.reservado(t, e.placa) - antes; d != 2.25 {
		t.Errorf("después del retiro quedan %v reservadas, quería 2,25", d)
	}
}
