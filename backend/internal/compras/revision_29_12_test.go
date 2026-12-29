package compras

import (
	"context"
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
