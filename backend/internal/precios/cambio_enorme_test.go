package precios

import (
	"encoding/json"
	"strings"
	"testing"

	"mjbj/internal/sqlc"
)

func TestCambioEnorme(t *testing.T) {
	casos := []struct {
		antes, nuevo float64
		si           bool
	}{
		{84500, 845000, true}, {84500, 8450, true}, {84500, 253500, false}, {84500, 253501, true},
		{84500, 28167, false}, {84500, 28166, true}, {84500, 92000, false}, {0, 845000, false},
	}
	for _, c := range casos {
		if CambioEnorme(c.antes, c.nuevo) != c.si {
			t.Errorf("%v → %v: quería %v", c.antes, c.nuevo, c.si)
		}
	}
	if m := AvisoDeCambioEnorme(84500, 845000); m != "Pasa de $\u00a084.500 a $\u00a0845.000: 10 veces más." {
		t.Errorf("%q", m)
	}
	if m := AvisoDeCambioEnorme(84500, 8450); !strings.Contains(m, ": 10 veces menos.") {
		t.Errorf("%q", m)
	}
}

// La planilla con un cero de más lo dice en la vista previa, antes de
// aplicar; el aumento normal no.
func TestLaPlanillaMarcaElCeroDeMas(t *testing.T) {
	e := armar(t)
	s := Nuevo(e.pool, silencio)
	diez, nueve := "845000", "92000"
	v, err := s.Comparar(t.Context(), []FilaLeida{{Linea: 2, SKU: "FEN18", PrecioGeneral: &diez}, {Linea: 3, SKU: "FEN12", PrecioGeneral: &nueve}})
	if err != nil {
		t.Fatal(err)
	}
	if f := v.Filas[0]; f.Estado != "cambia" || f.Detalle == nil || !strings.Contains(*f.Detalle, "10 veces más") {
		t.Fatalf("el cero de más: %+v", f)
	}
	if f := v.Filas[1]; f.Estado != "cambia" || f.Detalle != nil {
		t.Fatalf("un aumento normal: %+v", f)
	}
}

// **Un cero de más (casos, 39).** Se tipea 845000 en vez de 84500: no se
// guarda sin preguntar; confirmado, sí. Y desde «Últimos cambios» vuelve al
// precio de antes en un toque, salvo que alguien lo haya cambiado después.
func TestUnCeroDeMasSePreguntaYSeVuelveAtras(t *testing.T) {
	e := armar(t)
	admin := e.staff(t, "duena@prueba.test", sqlc.StaffRoleAdmin)
	editar := func(precio string, confirmar bool) (int, string) {
		cuerpo := map[string]any{"variantId": e.fen18, "priceListId": e.general, "precio": precio}
		if confirmar {
			cuerpo["confirmar"] = true
		}
		return pedir(t, admin, "POST", e.srv.URL+"/api/v1/admin/precios/editar", cuerpo)
	}
	c, b := editar("845000", false)
	if c != 422 || !strings.Contains(b, `"confirmar"`) || !strings.Contains(b, "10 veces más") {
		t.Fatalf("sin confirmar: %d %s", c, b)
	}
	if p := e.precio(t, e.fen18, e.general); p != "84500.00" {
		t.Fatalf("se guardó sin preguntar: %s", p)
	}
	// Un aumento de verdad no pregunta.
	if c, b := editar("92000", false); c != 204 {
		t.Fatalf("un 9 %%: %d %s", c, b)
	}
	if c, b := editar("920000", true); c != 204 {
		t.Fatalf("confirmado: %d %s", c, b)
	}

	c, b = pedir(t, admin, "GET", e.srv.URL+"/api/v1/admin/precios/historial?limite=5", nil)
	var historial []CambioDePrecio
	if c != 200 || json.Unmarshal([]byte(b), &historial) != nil || len(historial) != 2 {
		t.Fatalf("historial: %d %s", c, b)
	}
	ultimo, anterior := historial[0], historial[1]
	if !ultimo.SePuedeVolver || anterior.SePuedeVolver || ultimo.PrecioNuevo != "920000.00" {
		t.Fatalf("qué se puede volver: %+v / %+v", ultimo, anterior)
	}
	// Quinta tanda, 93: con el precio mal se vendió una placa. ¿A quién?
	var pedido string
	if err := e.pool.QueryRow(t.Context(), `insert into orders (numero, contacto_nombre, estado, total) values ('PED-0777', 'Marta Giménez', 'entregado', 920000) returning id`).Scan(&pedido); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(t.Context(), `insert into order_items (order_id, variant_id, descripcion, cantidad, precio_unitario, subtotal) values ($1, $2, 'Fenólico', 1, 920000, 920000)`, pedido, e.fen18); err != nil {
		t.Fatal(err)
	}
	c, b = pedir(t, admin, "GET", e.srv.URL+"/api/v1/admin/precios/historial/"+ultimo.ID+"/ventas", nil)
	var ventas VentasDeUnPrecio
	if c != 200 || json.Unmarshal([]byte(b), &ventas) != nil || len(ventas.Ventas) != 1 || ventas.Ventas[0].Numero != "PED-0777" ||
		ventas.Ventas[0].Cliente != "Marta Giménez" || ventas.Ventas[0].PrecioUnitario != 920000 || ventas.Hasta != nil {
		t.Fatalf("ventas con el precio: %d %s", c, b)
	}
	// Con el precio de antes, que rigió hasta el cambio, no se vendió nada.
	c, b = pedir(t, admin, "GET", e.srv.URL+"/api/v1/admin/precios/historial/"+anterior.ID+"/ventas", nil)
	if c != 200 || !strings.Contains(b, `"ventas":[]`) || !strings.Contains(b, `"hasta":"`) {
		t.Fatalf("el precio de antes: %d %s", c, b)
	}
	if c, b := pedir(t, admin, "POST", e.srv.URL+"/api/v1/admin/precios/historial/"+anterior.ID+"/volver", nil); c != 422 || !strings.Contains(b, "se cambió después") {
		t.Fatalf("volver uno viejo: %d %s", c, b)
	}
	if c, b := pedir(t, admin, "POST", e.srv.URL+"/api/v1/admin/precios/historial/"+ultimo.ID+"/volver", nil); c != 200 || !strings.Contains(b, "volvió a $\u00a092.000") {
		t.Fatalf("volver: %d %s", c, b)
	}
	if p := e.precio(t, e.fen18, e.general); p != "92000.00" {
		t.Fatalf("quedó %s", p)
	}
	var anotado int
	_ = e.pool.QueryRow(t.Context(), `select count(*) from audit_log where descripcion like 'Volvió atrás el precio General de Fenólico%'`).Scan(&anotado)
	if anotado != 1 {
		t.Fatalf("bitácora: %d", anotado)
	}
	// Dos veces no: ya no es el último cambio.
	if c, _ := pedir(t, admin, "POST", e.srv.URL+"/api/v1/admin/precios/historial/"+ultimo.ID+"/volver", nil); c != 422 {
		t.Fatalf("volver dos veces: %d", c)
	}
	// El vendedor no entra a Precios.
	vendedor := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	if c, _ := pedir(t, vendedor, "POST", e.srv.URL+"/api/v1/admin/precios/historial/"+ultimo.ID+"/volver", nil); c != 403 {
		t.Fatalf("el vendedor: %d", c)
	}
}
