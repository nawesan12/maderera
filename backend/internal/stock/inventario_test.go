package stock

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
)

// El inventario anual entre varios (casos, 57): dos personas cuentan dos
// sectores a la vez, lo contado se suma por medida, las diferencias se ven
// antes de cerrar, y el cierre ajusta el stock una sola vez aunque se toque
// dos veces; después nadie suma conteos.
func TestInventarioPorSectores(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	dep := e.staff(t, "deposito@prueba.test", "deposito")
	ven := e.staff(t, "vendedor@prueba.test", "vendedor")
	u := e.srv.URL + "/api/v1/admin/stock/inventarios"

	c, b := pedir(t, dep, "POST", u, map[string]any{"sucursalId": e.central, "sectores": []string{"Placas", " placas ", "Ferretería", ""}})
	var inv Inventario
	_ = json.Unmarshal([]byte(b), &inv)
	if c != 200 || inv.Numero != "INV-0001" || len(inv.Sectores) != 2 || inv.Sectores[0].Nombre != "Placas" {
		t.Fatalf("abrir: %d %s", c, b)
	}
	// Uno abierto por sucursal.
	if c, b := pedir(t, ven, "POST", u, map[string]any{"sucursalId": e.central, "sectores": []string{"Todo"}}); c != 422 || !strings.Contains(b, "Ya hay un inventario abierto") {
		t.Fatalf("dos abiertos: %d %s", c, b)
	}
	placas, ferreteria := inv.Sectores[0].ID, inv.Sectores[1].ID
	contar := func(cli any, sector, variante string, cantidad any) (int, string) {
		cl := dep
		if cli == "ven" {
			cl = ven
		}
		return pedir(t, cl, "PUT", u+"/"+inv.ID+"/sectores/"+sector+"/conteos", map[string]any{"variantId": variante, "cantidad": cantidad})
	}
	// La placa está en dos sectores: 3 en Placas y 1 en Ferretería. Los dos
	// cuentan a la vez.
	var wg sync.WaitGroup
	for _, x := range []struct {
		quien, sector, variante, cantidad string
	}{{"dep", placas, e.placa, "3"}, {"ven", ferreteria, e.placa, "1"}, {"ven", ferreteria, e.tornillo, "150"}} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if c, b := contar(x.quien, x.sector, x.variante, x.cantidad); c != 200 {
				t.Errorf("contar: %d %s", c, b)
			}
		}()
	}
	wg.Wait()
	// Corregir es volver a contar; decimales en algo que va por unidad, no.
	if c, _ := contar("dep", placas, e.placa, "4"); c != 200 {
		t.Fatalf("corregir")
	}
	if c, b := contar("dep", placas, e.tornillo, "2,5"); c != 422 || !strings.Contains(b, "sin decimales") {
		t.Fatalf("decimales: %d %s", c, b)
	}
	if c, b := pedir(t, dep, "POST", u+"/"+inv.ID+"/sectores/"+placas+"/terminado", map[string]any{"terminado": true}); c != 204 {
		t.Fatalf("terminar: %d %s", c, b)
	}

	// Las diferencias: la placa 5 contra 10, el tornillo 150 contra 0.
	c, b = pedir(t, dep, "GET", u+"/"+inv.ID+"/diferencias", nil)
	var d DiferenciasDeInventario
	_ = json.Unmarshal([]byte(b), &d)
	if c != 200 || d.Contadas != 2 || d.Coinciden != 0 || len(d.Filas) != 2 {
		t.Fatalf("diferencias: %d %s", c, b)
	}
	for _, f := range d.Filas {
		if f.VariantID == e.placa && (f.Sistema != 10 || f.Contado != 5 || f.Diferencia != -5 || f.Sectores != "Placas 4 · Ferretería 1") {
			t.Fatalf("placa: %+v", f)
		}
	}
	if e.qty(t, e.placa, e.central) != 10 {
		t.Fatalf("contar tocó el stock")
	}

	// Dos cierres a la vez: ajusta una vez.
	resultados := make([]int, 2)
	for i := range resultados {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			resultados[i], _ = pedir(t, dep, "POST", u+"/"+inv.ID+"/cerrar", nil)
		}(i)
	}
	wg.Wait()
	if !(resultados[0] == 200 && resultados[1] == 422 || resultados[0] == 422 && resultados[1] == 200) {
		t.Fatalf("cierres: %v", resultados)
	}
	if q := e.qty(t, e.placa, e.central); q != 5 {
		t.Fatalf("placa: %v", q)
	}
	if q := e.qty(t, e.tornillo, e.central); q != 150 {
		t.Fatalf("tornillo: %v", q)
	}
	var movimientos int
	var notas string
	_ = e.pool.QueryRow(ctx, `select count(*), string_agg(note, ' | ' order by note) from inventory_movements where documento_tipo = 'inventario' and documento_id = $1`, inv.ID).
		Scan(&movimientos, &notas)
	if movimientos != 2 || notas != "Inventario INV-0001 (0 → 150) | Inventario INV-0001 (10 → 5)" {
		t.Fatalf("movimientos: %d %s", movimientos, notas)
	}
	var bitacora int
	_ = e.pool.QueryRow(ctx, `select count(*) from audit_log where entidad = 'inventario' and descripcion like 'Cerró el inventario INV-0001%'`).Scan(&bitacora)
	if bitacora != 1 {
		t.Fatalf("bitácora: %d", bitacora)
	}
	// Cerrado, nadie suma.
	if c, b := contar("dep", placas, e.placa, "9"); c != 422 || !strings.Contains(b, "ya se cerró") {
		t.Fatalf("contar cerrado: %d %s", c, b)
	}
	// Ya se puede abrir otro, y anularlo no toca nada.
	c, b = pedir(t, dep, "POST", u, map[string]any{"sucursalId": e.central, "sectores": []string{"Todo"}})
	_ = json.Unmarshal([]byte(b), &inv)
	if c != 200 || inv.Numero != "INV-0002" {
		t.Fatalf("otro: %d %s", c, b)
	}
	_, _ = contar("dep", inv.Sectores[0].ID, e.placa, "0")
	if c, b := pedir(t, dep, "POST", u+"/"+inv.ID+"/anular", nil); c != 200 || !strings.Contains(b, "anulado") {
		t.Fatalf("anular: %d %s", c, b)
	}
	if q := e.qty(t, e.placa, e.central); q != 5 {
		t.Fatalf("anular tocó el stock: %v", q)
	}
}
