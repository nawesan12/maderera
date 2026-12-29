package compras

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// Revisión del 29/12: el candado del mes cerrado de las facturas de compra
// miraba la fecha, la anulación, el total y el neto. Corregir una factura
// de octubre ya cerrado le cambiaba el tipo, el IVA de cada alícuota o el
// número sin que nada frenara, y el libro IVA que tiene el estudio dejaba
// de coincidir.
func TestLoFiscalDeUnaCompraCerradaNoCambia(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", "admin")
	ctx := context.Background()
	factura := e.facturaDeCompra(t, adm, 1, nil)
	if _, err := e.pool.Exec(ctx, `INSERT INTO meses_cerrados (mes) VALUES ('2026-10')`); err != nil {
		t.Fatal(err)
	}
	base := map[string]any{"supplierId": e.proveedor, "tipo": "factura_a", "puntoVenta": 3, "numero": 1, "fechaEmision": "2026-10-20",
		"neto": 100000, "iva21": 21000, "iva105": 0, "iva27": 0, "exento": 0, "percepciones": 0, "motivo": "Vino mal"}
	con := func(cambios map[string]any) map[string]any {
		m := map[string]any{}
		for k, v := range base {
			m[k] = v
		}
		for k, v := range cambios {
			m[k] = v
		}
		return m
	}
	for nombre, cambios := range map[string]map[string]any{
		"el IVA de alícuota":   {"iva21": 0, "iva105": 21000},
		"el tipo":              {"tipo": "factura_c", "neto": 121000, "iva21": 0},
		"el número":            {"numero": 2},
		"el punto de venta":    {"puntoVenta": 4},
		"lo exento":            {"neto": 90000, "exento": 10000},
		"las percepciones":     {"neto": 99000, "percepciones": 1000, "percepcionIva": 1000},
		"el CAE":               {"cae": "71234567890123"},
		"la fecha a noviembre": {"fechaEmision": "2026-11-02"},
	} {
		c, b := pedir(t, adm, "PUT", e.u+"compras/facturas/"+factura, con(cambios))
		if c != 422 || !strings.Contains(b, "La factura es de octubre de 2026, que está cerrado") {
			t.Errorf("%s: %d %s", nombre, c, b)
		}
	}
	if n := e.numero(t, `SELECT iva21::float8 FROM purchase_invoices WHERE id = $1`, factura); n != 21000 {
		t.Errorf("el IVA cambió: %v", n)
	}
	// Una de noviembre no pasa a octubre.
	otra := e.facturaDeCompra(t, adm, 5, map[string]any{"fechaEmision": "2026-11-05"})
	c, b := pedir(t, adm, "PUT", e.u+"compras/facturas/"+otra, con(map[string]any{"numero": 5, "fechaEmision": "2026-10-30"}))
	if c != 422 || !strings.Contains(b, "octubre de 2026, que está cerrado") {
		t.Errorf("pasar a octubre: %d %s", c, b)
	}
	// Lo que no es fiscal se corrige igual.
	if c, b := pedir(t, adm, "PUT", e.u+"compras/facturas/"+factura, con(map[string]any{"observaciones": "Remito 0031-412"})); c != 200 {
		t.Errorf("observaciones: %d %s", c, b)
	}
	// Las retenciones practicadas de un mes cerrado tampoco cambian, venga
	// de donde venga.
	reg := e.regimen(t, "IIBB-MI", "iibb", 1.5)
	var pago string
	if err := e.pool.QueryRow(ctx, `INSERT INTO supplier_payments (supplier_id, fecha, total, neto, medio) VALUES ($1, '2026-11-10T15:00:00Z', 1000, 985, 'transferencia') RETURNING id`, e.proveedor).Scan(&pago); err != nil {
		t.Fatal(err)
	}
	var ret string
	if err := e.pool.QueryRow(ctx, `INSERT INTO retenciones_practicadas (payment_id, supplier_id, regimen_id, numero, codigo_regimen, impuesto, base, alicuota, importe, fecha)
		VALUES ($1, $2, $3, 'IIB-2026-000001', 'IIBB-MI', 'iibb', 1000, 1.5, 15, '2026-11-10T15:00:00Z') RETURNING id`, pago, e.proveedor, reg).Scan(&ret); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO meses_cerrados (mes) VALUES ('2026-11')`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE retenciones_practicadas SET importe = 20 WHERE id = $1`, ret); err == nil || !strings.Contains(err.Error(), "MES_CERRADO 2026-11") {
		t.Errorf("cambiar el importe de una retención de un mes cerrado: %v", err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE supplier_payments SET total = 2000 WHERE id = $1`, pago); err == nil || !strings.Contains(err.Error(), "MES_CERRADO 2026-11") {
		t.Errorf("cambiar el total de un pago de un mes cerrado: %v", err)
	}
}

// diezPlacasRecibidas es una recepción de `cantidad` placas a $1.000 + IVA,
// confirmada, y el id de su renglón.
func (e *entorno) diezPlacasRecibidas(t *testing.T, adm *http.Client, cantidad float64) (string, string) {
	t.Helper()
	c, b := pedir(t, adm, "POST", e.u+"recepciones", map[string]any{"supplierId": e.proveedor, "branchId": e.central,
		"lineas": []any{map[string]any{"variantId": e.placa, "cantidad": cantidad, "costoUnitario": 1000, "alicuotaIva": 21}}})
	if c != 200 {
		t.Fatalf("recepción: %d %s", c, b)
	}
	rec := idDe(t, b)
	if c, b := pedir(t, adm, "POST", e.u+"recepciones/"+rec+"/confirmar", nil); c != 200 {
		t.Fatalf("confirmar: %d %s", c, b)
	}
	var item string
	if err := e.pool.QueryRow(context.Background(), `SELECT id FROM goods_receipt_items WHERE receipt_id = $1`, rec).Scan(&item); err != nil {
		t.Fatal(err)
	}
	return rec, item
}

func (e *entorno) stockDePlacas(t *testing.T) float64 {
	return e.numero(t, `SELECT coalesce(sum(qty), 0)::float8 FROM inventory WHERE variant_id = $1`, e.placa)
}

// Revisión del 29/12: anular una recepción después de una devolución sacaba
// del stock y de la deuda lo ya devuelto otra vez. 10 placas, una nota que
// devuelve 4 y anular: stock −4 y deuda −4.840. Ahora se anula primero la
// nota.
func TestAnularRecepcionConDevolucionFrena(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", "admin")
	rec, item := e.diezPlacasRecibidas(t, adm, 10)
	nota := e.facturaDeCompra(t, adm, 88, map[string]any{"tipo": "nota_credito_a", "neto": 4000, "iva21": 840,
		"devoluciones": []any{map[string]any{"itemId": item, "cantidad": 4}}})
	if s, d := e.stockDePlacas(t), e.saldo(t); s != 6 || d != 7260 {
		t.Fatalf("después de devolver 4: stock %v, deuda %v", s, d)
	}
	c, b := pedir(t, adm, "POST", e.u+"recepciones/"+rec+"/anular", map[string]string{"motivo": "Se cargó mal"})
	if c != 422 || !strings.Contains(b, "Primero anulá la nota de crédito 0003-00000088") {
		t.Errorf("anular con una devolución viva: %d %s", c, b)
	}
	if s, d := e.stockDePlacas(t), e.saldo(t); s != 6 || d != 7260 {
		t.Errorf("la anulación frenada movió algo: stock %v, deuda %v", s, d)
	}
	// Con la nota anulada, la recepción se anula y todo vuelve a cero.
	if c, b := pedir(t, adm, "POST", e.u+"compras/facturas/"+nota+"/anular", map[string]string{"motivo": "error"}); c != 200 {
		t.Fatalf("anular la nota: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "POST", e.u+"recepciones/"+rec+"/anular", map[string]string{"motivo": "Se cargó mal"}); c != 204 {
		t.Fatalf("anular: %d %s", c, b)
	}
	if s, d := e.stockDePlacas(t), e.saldo(t); s != 0 || d != 0 {
		t.Errorf("anuladas las dos: stock %v, deuda %v", s, d)
	}
}

// La devolución y la anulación de la recepción a la vez, en los dos
// órdenes: la segunda ve a la primera.
func TestDevolucionYAnulacionALaVez(t *testing.T) {
	for _, anularPrimero := range []bool{false, true} {
		t.Run(map[bool]string{false: "la nota primero", true: "la anulación primero"}[anularPrimero], func(t *testing.T) {
			e := armar(t)
			adm := e.staff(t, "admin@prueba.test", "admin")
			rec, item := e.diezPlacasRecibidas(t, adm, 10)
			nota := func() int {
				c, _ := pedir(t, adm, "POST", e.u+"compras/facturas", map[string]any{"supplierId": e.proveedor, "tipo": "nota_credito_a", "puntoVenta": 3,
					"numero": 88, "fechaEmision": "2026-10-20", "neto": 4000, "iva21": 840, "iva105": 0, "iva27": 0, "exento": 0, "percepciones": 0,
					"devoluciones": []any{map[string]any{"itemId": item, "cantidad": 4}}})
				return c
			}
			anular := func() int {
				c, _ := pedir(t, adm, "POST", e.u+"recepciones/"+rec+"/anular", map[string]string{"motivo": "Se cargó mal"})
				return c
			}
			ops := []func() int{nota, anular}
			if anularPrimero {
				ops = []func() int{anular, nota}
			}
			codigos := e.enFila(t, "goods_receipts", rec, ops...)
			if codigos[0] >= 300 || codigos[1] != 422 {
				t.Errorf("la primera pasa y la segunda se frena: %v", codigos)
			}
			s, d := e.stockDePlacas(t), e.saldo(t)
			if anularPrimero && (s != 0 || d != 0) || !anularPrimero && (s != 6 || d != 7260) {
				t.Errorf("stock %v, deuda %v", s, d)
			}
		})
	}
}

// Dos notas que devuelven del mismo renglón a la vez no devuelven más de lo
// que llegó: lo devuelto se leía en la misma sentencia que tomaba el renglón.
func TestDosDevolucionesALaVezNoPasanLoRecibido(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", "admin")
	_, item := e.diezPlacasRecibidas(t, adm, 10)
	nota := func(numero int) func() int {
		return func() int {
			c, _ := pedir(t, adm, "POST", e.u+"compras/facturas", map[string]any{"supplierId": e.proveedor, "tipo": "nota_credito_a", "puntoVenta": 3,
				"numero": numero, "fechaEmision": "2026-10-20", "neto": 6000, "iva21": 1260, "iva105": 0, "iva27": 0, "exento": 0, "percepciones": 0,
				"devoluciones": []any{map[string]any{"itemId": item, "cantidad": 6}}})
			return c
		}
	}
	codigos := e.enFila(t, "goods_receipt_items", item, nota(88), nota(89))
	if codigos[0] != 200 || codigos[1] != 422 {
		t.Errorf("la primera pasa y la segunda se frena: %v", codigos)
	}
	if s := e.stockDePlacas(t); s != 4 {
		t.Errorf("stock: %v", s)
	}
}

// Revisión del 29/12: anular la recepción y después su factura dejaba una
// deuda sin comprobante ni mercadería (la recepción no devolvía nada porque
// la deuda era de la factura, y la factura solo devolvía lo suyo). Ahora la
// recepción con factura viva no se anula: primero la factura.
func TestAnularRecepcionConFacturaFrena(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", "admin")
	rec, _ := e.diezPlacasRecibidas(t, adm, 10)
	factura := e.facturaDeCompra(t, adm, 1, map[string]any{"neto": 10000, "iva21": 2100, "receiptId": rec})
	if d := e.saldo(t); d != 12100 {
		t.Fatalf("deuda: %v", d)
	}
	c, b := pedir(t, adm, "POST", e.u+"recepciones/"+rec+"/anular", map[string]string{"motivo": "Se cargó mal"})
	if c != 422 || !strings.Contains(b, "Anulá primero la factura 0003-00000001") {
		t.Errorf("anular con la factura viva: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "POST", e.u+"compras/facturas/"+factura+"/anular", map[string]string{"motivo": "error"}); c != 200 {
		t.Fatalf("anular la factura: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "POST", e.u+"recepciones/"+rec+"/anular", map[string]string{"motivo": "Se cargó mal"}); c != 204 {
		t.Fatalf("anular: %d %s", c, b)
	}
	if s, d := e.stockDePlacas(t), e.saldo(t); s != 0 || d != 0 {
		t.Errorf("anuladas las dos: stock %v, deuda %v", s, d)
	}
}
