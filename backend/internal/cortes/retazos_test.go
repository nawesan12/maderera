package cortes

import (
	"context"
	"strings"
	"testing"

	"mjbj/internal/sqlc"
)

func TestMedidaQueSirve(t *testing.T) {
	casos := []struct {
		largo, ancho, l, a int
		sirve              bool
	}{
		{1200, 330, 1000, 300, true},
		{1200, 330, 300, 1000, true}, // girado
		{1200, 330, 1300, 300, false},
		{1200, 330, 1000, 400, false},
		{600, 600, 600, 600, true},
	}
	for _, c := range casos {
		if MedidaQueSirve(c.largo, c.ancho, c.l, c.a) != c.sirve {
			t.Errorf("%+v", c)
		}
	}
}

// Casos del equipo, 25: el aserradero guarda el retal útil del corte (con
// el material y la sucursal del corte), no lo guarda dos veces con un doble
// toque, quien vende lo encuentra por la medida que necesita (girado
// también) y al venderlo sale de la lista, con «Deshacer».
func TestRetazosDelCorte(t *testing.T) {
	e := armar(t)
	ase := e.staff(t, "aserradero@prueba.test", sqlc.StaffRoleAserradero)
	ven := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	con := e.staff(t, "contador@prueba.test", sqlc.StaffRoleContador)
	var corte string
	if err := e.pool.QueryRow(context.Background(), `insert into cutting_orders (numero, contacto_nombre, material_descripcion, estado, branch_id, variant_id)
		values ('CRT-77', 'Gómez', 'Melamina Blanca 18 mm', 'terminado', $1, $2) returning id`, e.central, e.melamina).Scan(&corte); err != nil {
		t.Fatal(err)
	}
	u := e.srv.URL + "/api/v1/admin/retazos"

	c, b := pedir(t, ase, "POST", u, map[string]any{"corte": corte, "largo": 330, "ancho": 1200})
	if c != 200 || !strings.Contains(b, `"largo":1200`) || !strings.Contains(b, `"ancho":330`) ||
		!strings.Contains(b, `"sucursal":"Casa Central"`) || !strings.Contains(b, `"corte":"CRT-77"`) || !strings.Contains(b, `"codigo":"R-`) {
		t.Fatalf("guardar: %d %s", c, b)
	}
	if !strings.Contains(b, `"material":"Melamina Blanca 18 mm"`) || !strings.Contains(b, `"variantId":"`+e.melamina+`"`) {
		t.Errorf("el material del corte: %s", b)
	}
	if c, b := pedir(t, ase, "POST", u, map[string]any{"corte": corte, "largo": 1200, "ancho": 330}); c != 422 || !strings.Contains(b, "ya está guardado") {
		t.Errorf("doble toque: %d %s", c, b)
	}
	if c, b := pedir(t, ase, "POST", u, map[string]any{"corte": corte, "largo": 10, "ancho": 330}); c != 422 || !strings.Contains(b, "largo") {
		t.Errorf("muy chico: %d %s", c, b)
	}
	// A mano, sin sucursal: no.
	if c, b := pedir(t, ven, "POST", u, map[string]any{"material": "Fenólico 18", "largo": 900, "ancho": 500}); c != 422 || !strings.Contains(b, "sucursal") {
		t.Errorf("sin sucursal: %d %s", c, b)
	}
	if c, b := pedir(t, ven, "POST", u, map[string]any{"material": "Fenólico 18", "largo": 900, "ancho": 500, "sucursal": e.central}); c != 200 {
		t.Fatalf("a mano: %d %s", c, b)
	}

	// Busca 1000 × 300 «melamina»: el de 1200 × 330, aunque se pida girado.
	c, b = pedir(t, ven, "GET", u+"?largo=300&ancho=1000&material=melamina", nil)
	if c != 200 || !strings.Contains(b, "CRT-77") || strings.Contains(b, "Fenólico") {
		t.Fatalf("buscar: %d %s", c, b)
	}
	// Uno que no entra: vacío.
	if _, b := pedir(t, ven, "GET", u+"?largo=1300&ancho=300", nil); b != "[]\n" {
		t.Errorf("no entra: %s", b)
	}
	// Con 800 × 300 sirven los dos: primero el más chico (1200 × 330 es
	// menos que 900 × 500).
	_, b = pedir(t, ven, "GET", u+"?largo=800&ancho=300", nil)
	if strings.Index(b, "Fenólico") < strings.Index(b, "Melamina") {
		t.Errorf("el más chico primero: %s", b)
	}

	var id string
	_ = e.pool.QueryRow(context.Background(), `select id from retazos where cutting_order_id = $1`, corte).Scan(&id)
	if c, b := pedir(t, ven, "POST", u+"/"+id+"/estado", map[string]any{"estado": "vendido"}); c != 200 || !strings.Contains(b, `"estado":"vendido"`) {
		t.Fatalf("vender: %d %s", c, b)
	}
	if _, b := pedir(t, ven, "GET", u+"?material=melamina", nil); b != "[]\n" {
		t.Errorf("vendido sigue en la lista: %s", b)
	}
	if c, b := pedir(t, ven, "POST", u+"/"+id+"/estado", map[string]any{"estado": "descartado"}); c != 422 || !strings.Contains(b, "se vendió") {
		t.Errorf("tirar uno vendido: %d %s", c, b)
	}
	if c, _ := pedir(t, ven, "POST", u+"/"+id+"/estado", map[string]any{"estado": "disponible"}); c != 200 {
		t.Errorf("deshacer: %d", c)
	}
	var anotados int
	_ = e.pool.QueryRow(context.Background(), `select count(*) from audit_log where entidad = 'retazo'`).Scan(&anotados)
	if anotados != 4 {
		t.Errorf("bitácora: %d", anotados)
	}
	// El contador no entra.
	if c, _ := pedir(t, con, "GET", u, nil); c != 403 {
		t.Errorf("contador: %d", c)
	}
}
