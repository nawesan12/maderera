package facturacion

import (
	"context"
	"strings"
	"testing"

	"mjbj/internal/fiscal"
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
