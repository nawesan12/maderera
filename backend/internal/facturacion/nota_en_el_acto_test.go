package facturacion

import (
	"context"
	"testing"

	"mjbj/internal/sqlc"
)

// **La nota de crédito de Facturación sale a ARCA en el acto.** Anular y la
// nota parcial dejaban la nota sin CAE hasta que alguien tocaba Autorizar o
// pasaba el reintento (diez minutos); la devolución y la venta del mostrador
// la pedían en el acto. Ahora las dos van por AutorizarAlEmitir, y si ARCA no
// contesta la nota queda pendiente y el reintento la toma (recorrido del
// contador, 2/1/2027).
func TestLaNotaDeFacturacionSeAutorizaEnElActo(t *testing.T) {
	e := armar(t, true)
	ctx := context.Background()
	admin := e.staff(t, "admin@mjbj.test", sqlc.StaffRoleAdmin)

	emitirAutorizada := func(precio string) string {
		t.Helper()
		st, b := pedir(t, admin, "POST", e.srv.URL+"/api/v1/admin/facturacion/comprobantes",
			manual(consumidor(), [4]string{"Fenólico 18 mm", "4", precio, "21"}))
		if st != 200 {
			t.Fatalf("emitir: %d %s", st, b)
		}
		id := leerJSON[map[string]string](t, b)["invoiceId"]
		_, b = pedir(t, admin, "POST", e.srv.URL+"/api/v1/admin/facturacion/comprobantes/"+id+"/autorizar", nil)
		if leerJSON[map[string]string](t, b)["ok"] == "" {
			t.Fatalf("la factura: %s", b)
		}
		return id
	}
	estadoDe := func(id string) (bool, string) {
		t.Helper()
		var si bool
		var estado string
		if err := e.pool.QueryRow(ctx, `SELECT cae IS NOT NULL, estado::text FROM invoices WHERE id = $1`, id).Scan(&si, &estado); err != nil {
			t.Fatal(err)
		}
		return si, estado
	}
	avisos := func(id string) int {
		t.Helper()
		var n int
		e.uno(t, `SELECT count(*)::int FROM trabajos WHERE tipo = $1 AND carga->>'invoiceId' = $2`, &n, TrabajoAvisoDeFactura, id)
		return n
	}

	// La parcial.
	f := emitirAutorizada("12100")
	c, _ := e.s.Obtener(ctx, f)
	st, b := pedir(t, admin, "POST", e.srv.URL+"/api/v1/admin/facturacion/comprobantes/"+f+"/nota-de-credito",
		map[string]any{"motivo": "Devolvió una", "parciales": []map[string]any{{"itemId": c.Items[0].ID, "cantidad": 1}}})
	if st != 200 {
		t.Fatalf("parcial: %d %s", st, b)
	}
	parcial := leerJSON[map[string]string](t, b)["invoiceId"]
	if si, estado := estadoDe(parcial); !si || estado != "autorizada" {
		t.Fatalf("la parcial quedó sin CAE: %s", estado)
	}
	// El de la emisión y el del definitivo, como al tocar Autorizar.
	if n := avisos(parcial); n != 2 {
		t.Fatalf("el cliente no recibe la nota con CAE: %d avisos", n)
	}

	// Anular: la nota por lo que queda, también en el acto.
	st, b = pedir(t, admin, "POST", e.srv.URL+"/api/v1/admin/facturacion/comprobantes/"+f+"/anular", map[string]string{"motivo": "Error de carga"})
	if st != 200 {
		t.Fatalf("anular: %d %s", st, b)
	}
	resto := leerJSON[map[string]string](t, b)["invoiceId"]
	if si, estado := estadoDe(resto); !si || estado != "autorizada" {
		t.Fatalf("la nota de la anulación quedó sin CAE: %s", estado)
	}

	// ARCA no contesta: la anulación se hace igual, la nota queda pendiente
	// y el reintento la autoriza cuando vuelve.
	g := emitirAutorizada("5000")
	e.sim.Caer(true)
	st, b = pedir(t, admin, "POST", e.srv.URL+"/api/v1/admin/facturacion/comprobantes/"+g+"/anular", map[string]string{"motivo": "Error de carga"})
	if st != 200 {
		t.Fatalf("anular sin ARCA: %d %s", st, b)
	}
	pendiente := leerJSON[map[string]string](t, b)["invoiceId"]
	if si, estado := estadoDe(pendiente); si || estado != "emitida" {
		t.Fatalf("sin ARCA la nota tenía que quedar pendiente: %v %s", si, estado)
	}
	e.sim.Caer(false)
	if r, err := e.s.ReintentarPendientes(ctx); err != nil || r.Autorizados != 1 {
		t.Fatalf("el reintento: %+v %v", r, err)
	}
	if si, _ := estadoDe(pendiente); !si {
		t.Fatal("el reintento no tomó la nota")
	}
}
