package facturacion

import (
	"context"
	"strings"
	"testing"

	"mjbj/internal/fiscal"
	"mjbj/internal/reglas"
	"mjbj/internal/sqlc"
)

// Casos, 45: el monto desde el que la B pide el documento se cambia desde ARCA
// e impuestos (solo el admin), rige en la emisión y queda en la bitácora.
func TestUmbralDelConsumidorFinalEditable(t *testing.T) {
	e := armar(t, false)
	ctx := context.Background()
	admin := e.staff(t, "admin@mjbj.test", sqlc.StaffRoleAdmin)
	contador := e.staff(t, "contador@mjbj.test", sqlc.StaffRoleContador)
	url := e.srv.URL + "/api/v1/admin/facturacion/umbral-consumidor-final"

	st, b := pedir(t, contador, "GET", url, nil)
	u := leerJSON[UmbralConsumidorFinal](t, b)
	if st != 200 || u.Monto != 10_000_000 || u.Cambiado {
		t.Fatalf("de arranque: %d %s", st, b)
	}
	if st, _ := pedir(t, contador, "PUT", url, map[string]string{"monto": "20.000.000"}); st != 403 {
		t.Fatalf("el contador no lo cambia: %d", st)
	}
	for _, malo := range []string{"", "abc", "1000", "20.000.000.000"} {
		if st, b := pedir(t, admin, "PUT", url, map[string]string{"monto": malo}); st != 422 || !strings.Contains(string(b), "Escribí el monto") {
			t.Fatalf("%q: %d %s", malo, st, b)
		}
	}
	// Una B a consumidor final por $ 12.000.000 pasa con el de arranque…
	cf := DatosEmision{ReceptorNombre: "Consumidor", ReceptorCondicionIva: fiscal.ConsumidorFinal,
		Lineas: []Linea{{LineaEntrada: fiscal.LineaEntrada{Descripcion: "Placa", Cantidad: 1, PrecioFinalUnitario: 9_000_000}}}}
	if _, err := e.s.EmitirComprobante(ctx, cf); err != nil {
		t.Fatalf("debajo del umbral: %v", err)
	}
	// …y con el monto en $ 8.000.000 se frena antes de numerar.
	if st, b := pedir(t, admin, "PUT", url, map[string]string{"monto": "$ 8.000.000"}); st != 200 || !strings.Contains(string(b), "8.000.000") {
		t.Fatalf("guardar: %d %s", st, b)
	}
	_, err := e.s.EmitirComprobante(ctx, cf)
	if m := Mensaje(err); !strings.Contains(m, "Desde $ 8.000.000 hay que cargar el DNI o CUIT") {
		t.Fatalf("con el monto nuevo: %v", err)
	}
	var numeros int
	e.uno(t, `SELECT count(*) FROM invoices`, &numeros)
	if numeros != 1 {
		t.Fatalf("se quemó un número: %d", numeros)
	}
	dni := "30123456"
	cf.ReceptorCuit = &dni
	if _, err := e.s.EmitirComprobante(ctx, cf); err != nil {
		t.Fatalf("con DNI: %v", err)
	}
	var bit int
	e.uno(t, `SELECT count(*) FROM audit_log WHERE descripcion LIKE 'Cambió el monto desde el que se identifica%'`, &bit)
	if bit != 1 {
		t.Fatalf("bitácora: %d", bit)
	}
	if v, _ := fiscal.UmbralVigente(ctx, e.pool, e.s.ahora()); v != 8_000_000 {
		t.Fatalf("vigente: %v", v)
	}
}

// Casos, 44: cada sucursal factura con su punto de venta, y cada uno numera
// por su lado, sin saltos.
func TestCadaSucursalConSuPuntoDeVenta(t *testing.T) {
	e := armar(t, false)
	ctx := context.Background()
	var central, aserradero string
	e.uno(t, `INSERT INTO branches (slug, name, sort_order) VALUES ('central', 'Central', 1) RETURNING id`, &central)
	e.uno(t, `INSERT INTO branches (slug, name, sort_order) VALUES ('aserradero', 'Aserradero', 2) RETURNING id`, &aserradero)
	// El 3 de armar queda para toda la empresa; el 5 es del Aserradero.
	e.exec(t, `INSERT INTO puntos_venta (numero, nombre, branch_id, numero_inicial) VALUES (5, 'Aserradero', $1, 40)`, aserradero)

	emitir := func(sucursal *string) (int64, int64) {
		t.Helper()
		id, err := e.s.EmitirComprobante(ctx, DatosEmision{ReceptorNombre: "CF", ReceptorCondicionIva: fiscal.ConsumidorFinal, SucursalID: sucursal,
			Lineas: []Linea{{LineaEntrada: fiscal.LineaEntrada{Descripcion: "Tirante", Cantidad: 1, PrecioFinalUnitario: 1000}}}})
		if err != nil {
			t.Fatal(err)
		}
		var pv, n int64
		if err := e.pool.QueryRow(ctx, `SELECT punto_venta, numero FROM invoices WHERE id = $1`, id).Scan(&pv, &n); err != nil {
			t.Fatal(err)
		}
		return pv, n
	}
	if pv, n := emitir(&aserradero); pv != 5 || n != 41 {
		t.Fatalf("aserradero: %d-%d", pv, n)
	}
	if pv, n := emitir(&central); pv != 3 || n != 1 {
		t.Fatalf("central (sin el suyo, el de la empresa): %d-%d", pv, n)
	}
	if pv, n := emitir(nil); pv != 3 || n != 2 {
		t.Fatalf("sin sucursal: %d-%d", pv, n)
	}
	if pv, n := emitir(&aserradero); pv != 5 || n != 42 {
		t.Fatalf("aserradero otra vez: %d-%d", pv, n)
	}
	// Un pedido del Aserradero sale con su punto de venta.
	var pedido string
	e.uno(t, `INSERT INTO orders (numero, branch_id, contacto_nombre, origen, subtotal, total, medio_pago)
		VALUES ('PED-44', $1, 'CF', 'mostrador', 1000, 1000, 'efectivo') RETURNING id`, &pedido, aserradero)
	id, err := e.s.EmitirComprobante(ctx, DatosEmision{OrderID: &pedido, ReceptorNombre: "CF", ReceptorCondicionIva: fiscal.ConsumidorFinal,
		Lineas: []Linea{{LineaEntrada: fiscal.LineaEntrada{Descripcion: "Tirante", Cantidad: 1, PrecioFinalUnitario: 1000}}}})
	if err != nil {
		t.Fatal(err)
	}
	var pv, n int64
	e.uno(t, `SELECT punto_venta FROM invoices WHERE id = '`+id+`'`, &pv)
	e.uno(t, `SELECT numero FROM invoices WHERE id = '`+id+`'`, &n)
	if pv != 5 || n != 43 {
		t.Fatalf("pedido del aserradero: %d-%d", pv, n)
	}
}

// Casos, 41: «me hiciste B y necesitaba A». Desde la B autorizada sale la
// nota de crédito por el total y la A por lo mismo, enlazadas, las dos con
// CAE; la venta queda con la A, la ficha sin CUIT toma el que trajo, lo
// cobrado pasa a la A, y todo queda en la bitácora. La numeración de cada
// serie sigue sin saltos.
func TestRehacerComoA(t *testing.T) {
	e := armar(t, true)
	ctx := context.Background()
	admin := e.staff(t, "admin@mjbj.test", sqlc.StaffRoleAdmin)
	vendedor := e.staff(t, "vendedor@mjbj.test", sqlc.StaffRoleVendedor)
	var cliente, pedido, renglon string
	e.uno(t, `INSERT INTO customers (nombre, condicion_iva) VALUES ('Constructora Sur', 'consumidor_final') RETURNING id`, &cliente)
	e.uno(t, `INSERT INTO orders (numero, contacto_nombre, origen, subtotal, total, medio_pago, customer_id)
		VALUES ('PED-41', 'Constructora Sur', 'mostrador', 36300, 36300, 'efectivo', $1) RETURNING id`, &pedido, cliente)
	e.uno(t, `INSERT INTO order_items (order_id, descripcion, unidad, cantidad, precio_unitario, subtotal)
		VALUES ($1, 'Fenólico 18 mm', 'placa', 3, 12100, 36300) RETURNING id`, &renglon, pedido)
	st, b := pedir(t, admin, "POST", e.srv.URL+"/api/v1/admin/facturacion/pedidos/"+pedido+"/facturar", nil)
	if st != 200 {
		t.Fatalf("facturar: %d %s", st, b)
	}
	idB := leerJSON[map[string]string](t, b)["invoiceId"]
	url := e.srv.URL + "/api/v1/admin/facturacion/comprobantes/" + idB + "/rehacer-como-a"
	datos := map[string]string{"cuit": "30-71234567-1", "condicionIva": "responsable_inscripto", "nombre": "Constructora Sur SA"}

	// Sin CAE todavía: se corrige el receptor, no se rehace.
	if st, b := pedir(t, admin, "POST", url, datos); st != 422 || !strings.Contains(string(b), "Todavía no tiene CAE") {
		t.Fatalf("sin CAE: %d %s", st, b)
	}
	pedir(t, admin, "POST", e.srv.URL+"/api/v1/admin/facturacion/comprobantes/"+idB+"/autorizar", nil)
	e.exec(t, `INSERT INTO invoice_payments (invoice_id, medio, monto) VALUES ($1, 'efectivo', 36300)`, idB)

	if st, _ := pedir(t, vendedor, "POST", url, datos); st != 403 {
		t.Fatalf("el vendedor no rehace: %d", st)
	}
	for campo, mal := range map[string]map[string]string{
		"cuit":         {"cuit": "30-71234567-2", "condicionIva": "responsable_inscripto", "nombre": "X SA"},
		"condicionIva": {"cuit": "30-71234567-1", "condicionIva": "consumidor_final", "nombre": "X SA"},
		"nombre":       {"cuit": "30-71234567-1", "condicionIva": "responsable_inscripto", "nombre": " "},
	} {
		st, b := pedir(t, admin, "POST", url, mal)
		if st != 422 || !strings.Contains(string(b), `"`+campo+`"`) {
			t.Fatalf("%s: %d %s", campo, st, b)
		}
	}
	var antes int
	e.uno(t, `SELECT count(*) FROM invoices`, &antes)

	st, b = pedir(t, admin, "POST", url, datos)
	if st != 200 {
		t.Fatalf("rehacer: %d %s", st, b)
	}
	r := leerJSON[map[string]string](t, b)
	if r["aviso"] != "" {
		t.Fatalf("con ARCA arriba no hay aviso: %s", b)
	}
	b2, _ := e.s.Obtener(ctx, idB)
	nc, _ := e.s.Obtener(ctx, r["notaId"])
	a, _ := e.s.Obtener(ctx, r["invoiceId"])
	if b2.Estado != "anulada" || b2.ReemplazadaPor == nil || b2.ReemplazadaPor.ID != a.ID {
		t.Fatalf("la B: %s %+v", b2.Estado, b2.ReemplazadaPor)
	}
	if nc.Tipo != "nota_credito_b" || nc.Estado != "autorizada" || nc.ComprobanteOrigenID == nil || *nc.ComprobanteOrigenID != idB || nc.Total != "36300.00" {
		t.Fatalf("la nota: %s %s %v %s", nc.Tipo, nc.Estado, nc.ComprobanteOrigenID, nc.Total)
	}
	if a.Tipo != "factura_a" || a.Estado != "autorizada" || a.Total != "36300.00" || a.Neto != b2.Neto || a.Iva21 != b2.Iva21 ||
		a.ReceptorCuit == nil || *a.ReceptorCuit != "30712345671" || a.ReceptorNombre != "Constructora Sur SA" ||
		a.OrderID == nil || *a.OrderID != pedido || a.Reemplaza == nil || a.Reemplaza.ID != idB || len(a.Items) != 1 || a.Items[0].Cantidad != "3.00" {
		t.Fatalf("la A: %+v", a)
	}
	var deLaA *string
	e.uno(t, `SELECT order_item_id::text FROM invoice_items WHERE invoice_id = $1`, &deLaA, a.ID)
	if deLaA == nil || *deLaA != renglon {
		t.Fatalf("el renglón de la A no apunta al del pedido: %v", deLaA)
	}
	if a.Saldo != 0 {
		t.Fatalf("lo cobrado de la B pasó a la A: saldo %v", a.Saldo)
	}
	// La venta queda con la A.
	var viva string
	e.uno(t, `SELECT id::text FROM invoices WHERE order_id = $1 AND tipo::text LIKE 'factura%' AND estado <> 'anulada'`, &viva, pedido)
	if viva != a.ID {
		t.Fatalf("la factura viva del pedido: %s", viva)
	}
	var cuit, condicion string
	e.uno(t, `SELECT cuit FROM customers WHERE id = $1`, &cuit, cliente)
	e.uno(t, `SELECT condicion_iva::text FROM customers WHERE id = $1`, &condicion, cliente)
	if cuit != "30712345671" || condicion != "responsable_inscripto" {
		t.Fatalf("la ficha: %s %s", cuit, condicion)
	}
	var bit int
	e.uno(t, `SELECT count(*) FROM audit_log WHERE descripcion LIKE 'Rehízo la Factura B%como Factura A%'`, &bit)
	if bit != 1 {
		t.Fatalf("bitácora: %d", bit)
	}
	var numeros []int64
	filas, _ := e.pool.Query(ctx, `SELECT numero FROM invoices WHERE punto_venta = 3 ORDER BY tipo, numero`)
	for filas.Next() {
		var n int64
		_ = filas.Scan(&n)
		numeros = append(numeros, n)
	}
	filas.Close()
	if len(numeros) != antes+2 || numeros[0] != 1 || numeros[1] != 1 || numeros[2] != 1 {
		t.Fatalf("numeración: %v", numeros)
	}
	// Otra vez: ya está anulada.
	if st, b := pedir(t, admin, "POST", url, datos); st != 422 || !strings.Contains(string(b), "ya está anulada") {
		t.Fatalf("dos veces: %d %s", st, b)
	}
	// La A no se rehace.
	if st, b := pedir(t, admin, "POST", e.srv.URL+"/api/v1/admin/facturacion/comprobantes/"+a.ID+"/rehacer-como-a", datos); st != 422 ||
		!strings.Contains(string(b), "Solo una factura B") {
		t.Fatalf("la A: %d %s", st, b)
	}
}

// Si la A no se puede numerar, la nota tampoco sale: la B sigue viva.
func TestRehacerComoASinEmisorNoDejaMedioHecho(t *testing.T) {
	e := armar(t, true)
	ctx := context.Background()
	admin := e.staff(t, "admin@mjbj.test", sqlc.StaffRoleAdmin)
	st, b := pedir(t, admin, "POST", e.srv.URL+"/api/v1/admin/facturacion/comprobantes", manual(consumidor(), [4]string{"Tirante", "2", "5000", "21"}))
	if st != 200 {
		t.Fatalf("%d %s", st, b)
	}
	idB := leerJSON[map[string]string](t, b)["invoiceId"]
	pedir(t, admin, "POST", e.srv.URL+"/api/v1/admin/facturacion/comprobantes/"+idB+"/autorizar", nil)
	// Con la regla en «b», al monotributista le corresponde B: no se rehace.
	if err := reglas.Fijar(ctx, e.pool, reglas.FacturaAlMonotributista, "b"); err != nil {
		t.Fatal(err)
	}
	st, b = pedir(t, admin, "POST", e.srv.URL+"/api/v1/admin/facturacion/comprobantes/"+idB+"/rehacer-como-a",
		map[string]string{"cuit": "20-12345678-6", "condicionIva": "monotributista", "nombre": "Paredes"})
	if st != 422 || !strings.Contains(string(b), "no hace falta rehacerla") {
		t.Fatalf("monotributista con B: %d %s", st, b)
	}
	var notas int
	e.uno(t, `SELECT count(*) FROM invoices WHERE comprobante_origen_id = $1`, &notas, idB)
	c, _ := e.s.Obtener(ctx, idB)
	if notas != 0 || c.Estado != "autorizada" {
		t.Fatalf("quedó a medias: %d notas, %s", notas, c.Estado)
	}
}
