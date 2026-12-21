package stock

import (
	"encoding/json"
	"strings"
	"testing"
)

// Casos, quinta tanda, 95 y 96: el robo se anota con su denuncia, y la
// pantalla de Roturas y robos suma al costo lo que restó, por motivo.
func TestRoboYRoturasDelAnio(t *testing.T) {
	e := armar(t)
	dep := e.staff(t, "deposito@prueba.test", "deposito")
	adm := e.staff(t, "admin@prueba.test", "admin")
	u := e.srv.URL + "/api/v1/admin/stock/ajuste"
	if c, b := pedir(t, dep, "POST", u, map[string]any{"variantId": e.tornillo, "branchSlug": "casa-central", "cantidad": 10, "motivo": "ingreso"}); c != 200 {
		t.Fatalf("ingreso: %d %s", c, b)
	}
	if _, err := e.pool.Exec(t.Context(), `INSERT INTO variant_costs (variant_id, costo_promedio) VALUES ($1, 100)
		ON CONFLICT (variant_id) DO UPDATE SET costo_promedio = 100`, e.tornillo); err != nil {
		t.Fatal(err)
	}
	if c, b := pedir(t, dep, "POST", u, map[string]any{"variantId": e.tornillo, "branchSlug": "casa-central", "cantidad": 2, "motivo": "robo"}); c != 422 || !strings.Contains(b, "resta") {
		t.Fatalf("un robo que suma: %d %s", c, b)
	}
	if c, b := pedir(t, dep, "POST", u, map[string]any{"variantId": e.tornillo, "branchSlug": "casa-central", "cantidad": -3, "motivo": "robo", "denuncia": "4512/26"}); c != 200 {
		t.Fatalf("robo: %d %s", c, b)
	}
	if c, b := pedir(t, dep, "POST", u, map[string]any{"variantId": e.tornillo, "branchSlug": "casa-central", "cantidad": -1, "motivo": "rotura"}); c != 200 {
		t.Fatalf("rotura: %d %s", c, b)
	}
	// El depósito no ve costos: no entra.
	if c, _ := pedir(t, dep, "GET", e.srv.URL+"/api/v1/admin/stock/perdidas", nil); c != 403 {
		t.Fatalf("el depósito vio las pérdidas: %d", c)
	}
	c, b := pedir(t, adm, "GET", e.srv.URL+"/api/v1/admin/stock/perdidas", nil)
	if c != 200 {
		t.Fatalf("pérdidas: %d %s", c, b)
	}
	var p PerdidasDelAnio
	if err := json.Unmarshal([]byte(b), &p); err != nil {
		t.Fatal(err)
	}
	if p.Total != 400 || len(p.PorMotivo) != 2 || p.PorMotivo[0].Motivo != "Rotura" || p.PorMotivo[1].Valor != 300 {
		t.Fatalf("pérdidas: %+v", p)
	}
	if len(p.Renglones) != 2 || p.Renglones[1].Detalle == nil || *p.Renglones[1].Detalle != "Denuncia 4512/26" || p.Renglones[1].Cantidad != 3 {
		t.Fatalf("renglones: %+v", p.Renglones)
	}
	if c, b := pedir(t, adm, "GET", e.srv.URL+"/api/v1/admin/stock/perdidas?sucursal=aserradero", nil); c != 200 || !strings.Contains(b, `"total":0`) {
		t.Fatalf("aserradero: %d %s", c, b)
	}
}
