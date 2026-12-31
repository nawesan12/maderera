package stock

import (
	"encoding/json"
	"testing"
)

// Lo que se mueve entre el conteo y el cierre (recorrido de stock, 31/12):
// el inventario anual dura el día y el negocio sigue abierto. Se contaron 6
// placas donde el sistema decía 10; después entró un camión con 3 y se
// cargó una rotura de 1. Al cerrar, el stock queda en 6 + 3 − 1 = 8: el
// cierre comparaba contra el galpón del momento (12) y dejaba 6, borrando
// el camión, o lo vendido volvía a sumarse.
func TestElInventarioNoPisaLoQueSeMovioDespuesDeContar(t *testing.T) {
	e := armar(t)
	dep := e.staff(t, "deposito@prueba.test", "deposito")
	u := e.srv.URL + "/api/v1/admin/stock/inventarios"
	c, b := pedir(t, dep, "POST", u, map[string]any{"sucursalId": e.central, "sectores": []string{"Placas"}})
	var inv Inventario
	_ = json.Unmarshal([]byte(b), &inv)
	if c != 200 {
		t.Fatalf("abrir: %d %s", c, b)
	}
	if q := e.qty(t, e.placa, e.central); q != 10 {
		t.Fatalf("al empezar: %v", q)
	}
	if c, b := pedir(t, dep, "PUT", u+"/"+inv.ID+"/sectores/"+inv.Sectores[0].ID+"/conteos", map[string]any{"variantId": e.placa, "cantidad": "6"}); c != 200 {
		t.Fatalf("contar: %d %s", c, b)
	}
	aj := e.srv.URL + "/api/v1/admin/stock/ajuste"
	if c, b := pedir(t, dep, "POST", aj, map[string]any{"variantId": e.placa, "branchSlug": "casa-central", "cantidad": 3, "motivo": "ingreso"}); c != 200 {
		t.Fatalf("ingreso: %d %s", c, b)
	}
	if c, b := pedir(t, dep, "POST", aj, map[string]any{"variantId": e.placa, "branchSlug": "casa-central", "cantidad": -1, "motivo": "rotura"}); c != 200 {
		t.Fatalf("rotura: %d %s", c, b)
	}

	// Las diferencias dicen lo que se vio al contar: 6 contra 10.
	c, b = pedir(t, dep, "GET", u+"/"+inv.ID+"/diferencias", nil)
	var d DiferenciasDeInventario
	_ = json.Unmarshal([]byte(b), &d)
	if c != 200 || len(d.Filas) != 1 || d.Filas[0].Sistema != 10 || d.Filas[0].Contado != 6 || d.Filas[0].Diferencia != -4 {
		t.Fatalf("diferencias: %d %s", c, b)
	}
	if c, b := pedir(t, dep, "POST", u+"/"+inv.ID+"/cerrar", nil); c != 200 {
		t.Fatalf("cerrar: %d %s", c, b)
	}
	if q := e.qty(t, e.placa, e.central); q != 8 {
		t.Errorf("después de cerrar: %v (quería 8)", q)
	}
	var nota string
	_ = e.pool.QueryRow(t.Context(), `select note from inventory_movements where documento_tipo = 'inventario' and documento_id = $1`, inv.ID).Scan(&nota)
	if nota != "Inventario INV-0001 (12 → 8)" {
		t.Errorf("movimiento: %q", nota)
	}
}
