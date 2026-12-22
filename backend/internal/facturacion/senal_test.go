package facturacion

import (
	"sync"
	"testing"

	"mjbj/internal/sqlc"
)

// **La factura manual que se vuelve a emitir (casos sin señal y a la vez,
// 18).** La señal se corta después de que Go numeró la factura de contado:
// la pantalla dice que no salió y se vuelve a tocar «Emitir» (o se toca
// desde dos pestañas). Con la clave del formulario, cinco envíos a la vez
// son una sola factura, un solo recibo y un solo ingreso a la caja, y todos
// devuelven la misma. Sin clave (como antes), dos envíos eran dos facturas
// con números seguidos.
func TestLaMismaFacturaManualCincoVecesEsUna(t *testing.T) {
	e := armar(t, false)
	admin := e.staff(t, "admin@mjbj.test", sqlc.StaffRoleAdmin)
	url := e.srv.URL + "/api/v1/admin/facturacion/comprobantes"
	var sucursal, caja string
	e.uno(t, `INSERT INTO branches (slug, name, sort_order) VALUES ('central', 'Central', 1) RETURNING id`, &sucursal)
	e.uno(t, `INSERT INTO cash_sessions (branch_id, abierta_por) VALUES ($1, (SELECT id FROM "user" LIMIT 1)) RETURNING id`, &caja, sucursal)

	campos := consumidor()
	campos["comoPaga"], campos["medio"] = "contado", "efectivo"
	campos["clave"] = "3f6a9c2e-1b4d-4e7f-9a0b-8c7d6e5f4a3b"
	const n = 5
	ids := make([]string, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			st, b := pedir(t, admin, "POST", url, manual(campos, [4]string{"Fenólico", "1", "12100", "21"}))
			if st != 200 {
				t.Errorf("emitir %d: %d %s", i, st, b)
				return
			}
			ids[i] = leerJSON[map[string]string](t, b)["invoiceId"]
		}()
	}
	wg.Wait()
	var facturas, recibos, caja2 string
	e.uno(t, `SELECT count(*)::text FROM invoices`, &facturas)
	if facturas != "1" {
		t.Fatalf("facturas: %s", facturas)
	}
	e.uno(t, `SELECT count(*)::text FROM receipts`, &recibos)
	if recibos != "1" {
		t.Errorf("recibos: %s", recibos)
	}
	e.uno(t, `SELECT coalesce(sum(monto), 0)::text FROM cash_movements WHERE session_id = $1`, &caja2, caja)
	if caja2 != "12100.00" {
		t.Errorf("caja: %s", caja2)
	}
	for _, id := range ids {
		if id != ids[0] || id == "" {
			t.Errorf("ids distintos: %v", ids)
			break
		}
	}

	// Sin clave, como antes: cada envío es otra factura.
	delete(campos, "clave")
	for range 2 {
		if st, b := pedir(t, admin, "POST", url, manual(campos, [4]string{"Fenólico", "1", "12100", "21"})); st != 200 {
			t.Fatalf("sin clave: %d %s", st, b)
		}
	}
	e.uno(t, `SELECT count(*)::text FROM invoices`, &facturas)
	if facturas != "3" {
		t.Errorf("facturas sin clave: %s", facturas)
	}
}
