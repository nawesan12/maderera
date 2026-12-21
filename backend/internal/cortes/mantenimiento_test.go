package cortes

import (
	"strings"
	"testing"

	"mjbj/internal/sqlc"
)

func TestMetrosDelPlano(t *testing.T) {
	p := Plano{Placas: []PlacaDelPlano{
		{Cortes: []LineaDeCorte{{Direccion: "horizontal", X1: 0, X2: 2600}, {Direccion: "vertical", Y1: 1830, Y2: 0}}},
		{Cortes: []LineaDeCorte{{Direccion: "vertical", Y1: 0, Y2: 600.5}}},
		{SeVendeEntera: true},
	}}
	if m := MetrosDelPlano(p); m != 5.03 {
		t.Errorf("metros: %v", m)
	}
	if m := MetrosDelPlano(Plano{}); m != 0 {
		t.Errorf("vacío: %v", m)
	}
}

func TestEstadoDelMantenimiento(t *testing.T) {
	casos := []struct {
		metros float64
		cada   int32
		estado string
	}{{0, 800, "bien"}, {719.9, 800, "bien"}, {720, 800, "cerca"}, {799.99, 800, "cerca"}, {800, 800, "vencido"}, {900, 800, "vencido"}}
	for _, c := range casos {
		if e := EstadoDelMantenimiento(c.metros, c.cada); e != c.estado {
			t.Errorf("%+v: %s", c, e)
		}
	}
}

func TestNumeroDeRetazo(t *testing.T) {
	casos := map[string]int32{"R-12": 12, "r12": 12, "R'12": 12, " 12 ": 12, "R´7": 7, "R-": 0, "PED-1": 0, "R12a": 0, "": 0}
	for in, n := range casos {
		if got := NumeroDeRetazo(in); got != n {
			t.Errorf("%q: %d, no %d", in, got, n)
		}
	}
}

// Casos de la cuarta tanda, 78: los metros de los cortes terminados de la
// sucursal suman en la tarea; cerca del límite dice «cerca»; «Hecho» anota
// los metros que llevaba y vuelve a cero, una vez aunque se toque dos.
func TestMantenimientoPorMetros(t *testing.T) {
	e := armar(t)
	ase := e.staff(t, "aserradero@prueba.test", sqlc.StaffRoleAserradero)
	ven := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	u := e.srv.URL + "/api/v1/admin/cortes/mantenimiento"

	if c, _ := pedir(t, ven, "GET", u, nil); c != 403 {
		t.Errorf("el vendedor no lo lleva: %d", c)
	}
	if c, b := pedir(t, ase, "POST", u, map[string]any{"maquina": "Seccionadora", "tarea": "", "cadaMetros": 0}); c != 422 || !strings.Contains(b, "tarea") || !strings.Contains(b, "cadaMetros") {
		t.Errorf("sin tarea ni límite: %d %s", c, b)
	}
	c, b := pedir(t, ase, "POST", u, map[string]any{"maquina": "Seccionadora", "tarea": "Afilar la sierra", "cadaMetros": 100, "sucursal": e.central})
	if c != 200 {
		t.Fatalf("alta: %d %s", c, b)
	}
	// Dos cortes terminados en la sucursal y uno en otra que no cuenta.
	// El de otra (sin sucursal) no cuenta.
	var otra *string
	for i, x := range []struct {
		suc    *string
		metros string
	}{{&e.central, "60.5"}, {&e.central, "31"}, {otra, "500"}} {
		e.exec(t, `insert into cutting_orders (numero, contacto_nombre, material_descripcion, estado, branch_id, terminado_at, metros_corte)
			values ($1, 'Gómez', 'Melamina', 'terminado', $2, now(), $3::numeric)`, "CRT-9"+string(rune('0'+i)), x.suc, x.metros)
	}
	_, b = pedir(t, ase, "GET", u, nil)
	if !strings.Contains(b, `"metros":91.5`) || !strings.Contains(b, `"estado":"cerca"`) {
		t.Fatalf("91,5 de 100 m, cerca: %s", b)
	}
	id := e.txt(t, `select id::text from mantenimientos limit 1`)
	if c, b := pedir(t, ase, "POST", u+"/"+id+"/hecho", map[string]any{"nota": "Sierra nueva"}); c != 200 || !strings.Contains(b, "volvió a cero") {
		t.Fatalf("hecho: %d %s", c, b)
	}
	if c, _ := pedir(t, ase, "POST", u+"/"+id+"/hecho", map[string]any{}); c != 409 {
		t.Errorf("el doble toque: %d", c)
	}
	_, b = pedir(t, ase, "GET", u, nil)
	if !strings.Contains(b, `"metros":0,`) || !strings.Contains(b, `"estado":"bien"`) || !strings.Contains(b, `"nota":"Sierra nueva"`) || !strings.Contains(b, `"metros":91.5`) {
		t.Fatalf("en cero, con el registro de 91,5 m: %s", b)
	}
	if c, _ := pedir(t, ase, "DELETE", u+"/"+id, nil); c != 204 {
		t.Errorf("sacarla: %d", c)
	}
	if _, b := pedir(t, ase, "GET", u, nil); b != "[]\n" {
		t.Errorf("sacada: %s", b)
	}
}

// Casos de la cuarta tanda, 76: la etiqueta del retazo lleva las barras de
// «R12» y el código se busca como lo escribe el lector.
func TestEtiquetasDeRetazos(t *testing.T) {
	e := armar(t)
	ven := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	c, b := pedir(t, ven, "POST", e.srv.URL+"/api/v1/admin/retazos", map[string]any{"material": "Fenólico 18", "largo": 900, "ancho": 500, "sucursal": e.central})
	if c != 200 {
		t.Fatalf("a mano: %d %s", c, b)
	}
	id := e.txt(t, `select id::text from retazos limit 1`)
	n := e.txt(t, `select numero::text from retazos limit 1`)
	_, b = pedir(t, ven, "GET", e.srv.URL+"/api/v1/admin/retazos/etiquetas?ids="+id+",nada", nil)
	if !strings.Contains(b, `"codigo":"R-`+n+`"`) || !strings.Contains(b, `"tipo":"code128"`) {
		t.Fatalf("etiqueta: %s", b)
	}
	_, b = pedir(t, ven, "GET", e.srv.URL+"/api/v1/admin/retazos?estado=todos&codigo=R%27"+n, nil)
	if !strings.Contains(b, id) {
		t.Errorf("por código: %s", b)
	}
	if _, b := pedir(t, ven, "GET", e.srv.URL+"/api/v1/admin/retazos?estado=todos&codigo=R99999", nil); b != "[]\n" {
		t.Errorf("otro código: %s", b)
	}
}
