package stock

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"mjbj/internal/sqlc"
)

// **El traslado que se vuelve a tocar (casos sin señal y a la vez, 8).** En
// el fondo del galpón la señal se corta después de que Go guardó el
// traslado; la pantalla dice que no salió y se vuelve a tocar «Mandar». Con
// la clave del diálogo, cinco envíos a la vez son un solo traslado y el
// origen baja una sola vez. Sin clave (como antes), cada envío era otro
// traslado y otra baja del origen.
func TestElMismoTrasladoCincoVecesEsUnTraslado(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", sqlc.StaffRoleAdmin)
	u := e.srv.URL + "/api/v1/admin/stock/traslados"
	const clave = "5d2c8b1a-9e7f-4a6b-8c5d-3e2f1a0b9c8d"
	cuerpo := map[string]any{"origenId": e.central, "destinoId": e.aserradero, "clave": clave,
		"renglones": []any{map[string]any{"variantId": e.placa, "cantidad": "1"}}}
	antes := e.qty(t, e.placa, e.central)
	const n = 5
	codigos := make([]string, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, b := pedir(t, adm, "POST", u, cuerpo)
			if c != 201 {
				t.Errorf("traslado %d: %d %s", i, c, b)
				return
			}
			var r struct{ Codigo string }
			_ = json.Unmarshal([]byte(b), &r)
			codigos[i] = r.Codigo
		}()
	}
	wg.Wait()
	var traslados int
	_ = e.pool.QueryRow(t.Context(), `select count(*) from stock_traslados`).Scan(&traslados)
	if traslados != 1 {
		t.Fatalf("traslados: %d", traslados)
	}
	if q := e.qty(t, e.placa, e.central); q != antes-1 {
		t.Errorf("el origen bajó de %v a %v", antes, q)
	}
	for _, c := range codigos {
		if c != codigos[0] || c == "" {
			t.Errorf("códigos distintos: %v", codigos)
			break
		}
	}

	// La misma clave hacia otro lado no se toma por un reintento.
	if c, b := pedir(t, adm, "POST", u, map[string]any{"origenId": e.aserradero, "destinoId": e.central, "clave": clave,
		"renglones": []any{map[string]any{"variantId": e.placa, "cantidad": "1"}}}); c != 422 || !strings.Contains(b, "otros datos") {
		t.Errorf("misma clave, otro camino: %d %s", c, b)
	}
	// Ni con otra cantidad u otra nota (revisión del 23/12): devolvía el
	// traslado viejo en silencio y lo nuevo no salía.
	for nombre, cambio := range map[string]map[string]any{
		"otra cantidad": {"origenId": e.central, "destinoId": e.aserradero, "clave": clave,
			"renglones": []any{map[string]any{"variantId": e.placa, "cantidad": "2"}}},
		"otra nota": {"origenId": e.central, "destinoId": e.aserradero, "clave": clave, "nota": "Para la obra",
			"renglones": []any{map[string]any{"variantId": e.placa, "cantidad": "1"}}},
	} {
		if c, b := pedir(t, adm, "POST", u, cambio); c != 422 || !strings.Contains(b, "ya salió como "+codigos[0]+" con otros datos") {
			t.Errorf("%s: %d %s", nombre, c, b)
		}
	}
	if q := e.qty(t, e.placa, e.central); q != antes-1 {
		t.Errorf("con otros datos, el origen bajó a %v", q)
	}

	// Sin clave, como antes: cada envío es otro traslado.
	sin := map[string]any{"origenId": e.central, "destinoId": e.aserradero,
		"renglones": []any{map[string]any{"variantId": e.placa, "cantidad": "1"}}}
	for range 2 {
		if c, b := pedir(t, adm, "POST", u, sin); c != 201 {
			t.Fatalf("sin clave: %d %s", c, b)
		}
	}
	if q := e.qty(t, e.placa, e.central); q != antes-3 {
		t.Errorf("sin clave, el origen quedó en %v", q)
	}
}
