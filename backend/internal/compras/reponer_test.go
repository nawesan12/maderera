package compras

import (
	"context"
	"strings"
	"testing"
)

func TestCantidadPropuesta(t *testing.T) {
	casos := []struct{ disponible, minimo, porLlegar, propuesta float64 }{
		{0, 6, 0, 12},    // al doble del mínimo
		{8, 10, 0, 12},   // 20 − 8
		{8, 10, 12, 0},   // ya viene lo que falta
		{8, 10, 5, 7},    // 20 − 8 − 5
		{-3, 0, 0, 3},    // vendido de más, sin mínimo: volver a cero
		{2.5, 3, 0, 4},   // entero hacia arriba
		{10.01, 5, 0, 0}, // por encima del objetivo
	}
	for _, c := range casos {
		if p := CantidadPropuesta(c.disponible, c.minimo, c.porLlegar); p != c.propuesta {
			t.Errorf("%+v: %v", c, p)
		}
	}
}

// Casos de la cuarta tanda, 79: lo que está por debajo del mínimo, agrupado
// por proveedor habitual y sucursal, con lo que ya viene descontado. Solo
// el admin.
func TestParaReponer(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", "admin")
	dep := e.staff(t, "deposito@prueba.test", "deposito")
	ctx := context.Background()
	ex := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	ex(`insert into inventory (variant_id, branch_id, qty, min_qty) values ($1, $2, 3, 10), ($3, $2, 50, 10), ($1, $4, -2, 0)`,
		e.placa, e.central, e.tornillo, e.aserradero)
	ex(`insert into supplier_variant_codes (supplier_id, variant_id, codigo) values ($1, $2, 'F18')`, e.proveedor, e.placa)
	// Una orden enviada con 5 placas que todavía no llegaron a Casa Central.
	var orden string
	if err := e.pool.QueryRow(ctx, `insert into purchase_orders (numero, supplier_id, branch_id, estado) values ('OC-9', $1, $2, 'enviada') returning id`,
		e.proveedor, e.central).Scan(&orden); err != nil {
		t.Fatal(err)
	}
	ex(`insert into purchase_order_items (purchase_order_id, variant_id, descripcion, cantidad, costo_unitario) values ($1, $2, 'Fenólico', 5, 100)`, orden, e.placa)

	if c, _ := pedir(t, dep, "GET", e.u+"compras/para-reponer", nil); c != 403 {
		t.Errorf("el depósito no arma órdenes: %d", c)
	}
	c, b := pedir(t, adm, "GET", e.u+"compras/para-reponer", nil)
	if c != 200 {
		t.Fatalf("%d %s", c, b)
	}
	// Casa Central: 20 − 3 − 5 = 12; el Aserradero, en −2 sin mínimo: 2.
	// El tornillo, con 50, no está.
	if !strings.Contains(b, `"proveedor":"Maderas del Sur"`) || !strings.Contains(b, `"porLlegar":5,"propuesta":12`) ||
		!strings.Contains(b, `"propuesta":2`) || strings.Contains(b, "Tornillo") {
		t.Fatalf("grupos: %s", b)
	}
	if strings.Index(b, "Casa Central") > strings.Index(b, "Aserradero") {
		t.Errorf("los dos grupos, el de Casa Central primero: %s", b)
	}
	// Quinta tanda, 97: cambiamos de proveedor. Con la lista del nuevo
	// cargada y el viejo dado de baja, la orden se arma al nuevo.
	ex(`insert into suppliers (nombre) values ('Placas Nuevas SA')`)
	ex(`insert into supplier_variant_codes (supplier_id, variant_id, codigo, created_at)
		select id, $1, 'PN-18', now() - interval '1 day' from suppliers where nombre = 'Placas Nuevas SA'`, e.placa)
	ex(`update suppliers set estado = 'inactivo' where id = $1`, e.proveedor)
	if _, b := pedir(t, adm, "GET", e.u+"compras/para-reponer", nil); !strings.Contains(b, `"proveedor":"Placas Nuevas SA"`) || strings.Contains(b, "Maderas del Sur") {
		t.Fatalf("con el proveedor viejo dado de baja: %s", b)
	}
}

// Casos de la cuarta tanda, 80: el flete de afuera del viaje se anota en
// Gastos una sola vez, y el viaje queda con su gasto.
func TestGastoDelFleteDelViaje(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", "admin")
	ctx := context.Background()
	var viaje, propio string
	if err := e.pool.QueryRow(ctx, `insert into viajes_de_reparto (fecha, flete, fletero, costo_flete) values (current_date, 'tercerizado', 'Fletes Pérez', 45000) returning id`).Scan(&viaje); err != nil {
		t.Fatal(err)
	}
	if err := e.pool.QueryRow(ctx, `insert into viajes_de_reparto (fecha) values (current_date) returning id`).Scan(&propio); err != nil {
		t.Fatal(err)
	}
	gasto := map[string]any{"fecha": "2026-12-20", "categoria": "flete", "descripcion": "Flete del viaje", "importe": 45000,
		"medio": "transferencia", "branchId": e.central, "viajeId": viaje}
	if c, b := pedir(t, adm, "POST", e.u+"compras/gastos", gasto); c != 200 {
		t.Fatalf("anotar: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "POST", e.u+"compras/gastos", gasto); c != 422 || !strings.Contains(b, "ya está anotado") {
		t.Errorf("dos veces: %d %s", c, b)
	}
	if n := e.numero(t, `select count(*)::float8 from expenses where categoria = 'flete'`); n != 1 {
		t.Errorf("un solo gasto: %v", n)
	}
	if n := e.numero(t, `select count(*)::float8 from viajes_de_reparto v join expenses x on x.id = v.gasto_id where v.id = $1 and x.importe = 45000`, viaje); n != 1 {
		t.Errorf("el viaje con su gasto: %v", n)
	}
	gasto["viajeId"] = propio
	if c, _ := pedir(t, adm, "POST", e.u+"compras/gastos", gasto); c != 422 {
		t.Errorf("un viaje con camión propio no lleva gasto de flete: %d", c)
	}
}
