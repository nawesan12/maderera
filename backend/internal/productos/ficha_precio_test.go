package productos

import (
	"context"
	"encoding/json"
	"testing"
)

// **Dos personas y el mismo precio (casos sin señal y a la vez, 10).** La
// dueña abre la ficha del fenólico a las diez ($ 84.500). A las diez y
// cuarto, desde Precios, alguien sube la lista a $ 92.000. A las diez y
// media la dueña cambia la descripción y guarda: el precio que no tocó no
// pisa el aumento. Antes volvía a $ 84.500 sin que nadie se enterara. Si lo
// tocó, gana lo que escribió (es lo último que alguien decidió), y queda en
// el historial con el de antes. Al vendedor, que no cambia precios, el mismo
// guardado ya no le dice «lo cambia administración».
func TestLaFichaNoPisaElPrecioQueCambioOtro(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	adm := e.staff(t, "admin@prueba.test", "admin")
	ven := e.staff(t, "vendedor@prueba.test", "vendedor")
	u := e.srv.URL + "/api/v1/admin/productos"
	c, b := pedir(t, adm, "POST", u, e.ficha("Fenólico", map[string]string{}))
	if c != 201 {
		t.Fatalf("crear: %d %s", c, b)
	}
	var creado struct{ ID string }
	_ = json.Unmarshal([]byte(b), &creado)
	_, b = pedir(t, adm, "GET", u+"/"+creado.ID, nil)
	var f Ficha
	_ = json.Unmarshal([]byte(b), &f)
	vid := f.Variantes[0].ID
	precio := func(lista string) float64 {
		var p float64
		_ = e.pool.QueryRow(ctx, `select i.price::float8 from price_list_items i join price_lists l on l.id = i.price_list_id
			where i.variant_id = $1 and l.slug = $2`, vid, lista).Scan(&p)
		return p
	}
	// Mientras la ficha está abierta, Precios sube las dos listas.
	if _, err := e.pool.Exec(ctx, `update price_list_items set price = price + 7500 where variant_id = $1`, vid); err != nil {
		t.Fatal(err)
	}
	general, profesional := precio("general"), precio("profesional")
	if general != 92000 || profesional != 77500 {
		t.Fatalf("listas: %v %v", general, profesional)
	}
	vio := map[string]string{"id": vid, "description": "Nueva descripción",
		"precioGeneral": "84500", "precioProfesional": "70000", "precioGeneralVisto": "84.500", "precioProfesionalVisto": "70.000",
		"stockCentral": "3", "stockCentralVisto": "3", "stockAserraderoVisto": "0"}
	guardar := func(quien string, campos map[string]string) (int, string) {
		t.Helper()
		cli := adm
		if quien == "vendedor" {
			cli = ven
		}
		return pedir(t, cli, "PUT", u+"/"+creado.ID, e.ficha("Fenólico", campos))
	}
	// El vendedor guarda la ficha vieja: ni pisa ni lo frena.
	if c, b := guardar("vendedor", vio); c != 200 {
		t.Fatalf("el vendedor guardó la ficha sin tocar precios: %d %s", c, b)
	}
	if g, p := precio("general"), precio("profesional"); g != 92000 || p != 77500 {
		t.Errorf("el vendedor pisó el aumento: %v %v", g, p)
	}
	// La dueña, igual.
	if c, b := guardar("admin", vio); c != 200 {
		t.Fatalf("guardar: %d %s", c, b)
	}
	if g, p := precio("general"), precio("profesional"); g != 92000 || p != 77500 {
		t.Errorf("la ficha vieja pisó el aumento: %v %v", g, p)
	}
	// Si lo cambia ella, gana lo que escribió.
	tocado := map[string]string{}
	for k, v := range vio {
		tocado[k] = v
	}
	tocado["precioGeneral"] = "95000"
	if c, b := guardar("admin", tocado); c != 200 {
		t.Fatalf("guardar tocado: %d %s", c, b)
	}
	if g, p := precio("general"), precio("profesional"); g != 95000 || p != 77500 {
		t.Errorf("con el precio tocado: %v %v", g, p)
	}
	// Sin lo visto (quien no lo manda), como siempre: el valor tal cual.
	sinVisto := map[string]string{"id": vid, "precioGeneral": "84500", "precioProfesional": "70000"}
	if c, b := guardar("admin", sinVisto); c != 200 {
		t.Fatalf("guardar sin visto: %d %s", c, b)
	}
	if g := precio("general"); g != 84500 {
		t.Errorf("sin lo visto: %v", g)
	}
}
