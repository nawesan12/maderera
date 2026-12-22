package cortes

import (
	"context"
	"strings"
	"testing"

	"mjbj/internal/sqlc"
)

// Casos del aserradero, 13: a mitad del corte la melamina salta. El
// operario toca «Se falló una placa» en la ficha: el stock de la sucursal
// baja una, como rotura y al costo (va a Pérdidas), el corte lo dice en sus
// notas y sigue en la máquina. La placa del cliente no sale del stock, un
// corte terminado ya no se toca y sin placas en el sistema se le dice que
// avise al depósito.
func TestPlacaFallada(t *testing.T) {
	e := armar(t)
	ven := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	ase := e.staff(t, "aserradero@prueba.test", sqlc.StaffRoleAserradero)
	ctx := context.Background()
	u := e.srv.URL + "/api/v1/admin/cortes"
	if _, err := e.pool.Exec(ctx, `insert into inventory (variant_id, branch_id, qty) values ($1, $2, 3)`, e.melamina, e.central); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `insert into variant_costs (variant_id, cantidad_base, costo_promedio) values ($1, 1, 40000)`, e.melamina); err != nil {
		t.Fatal(err)
	}
	alta := map[string]any{"contactoNombre": "Gómez", "materialDescripcion": "Melamina Blanca — 2750 x 1830 — 18mm",
		"variantId": e.melamina, "piezas": []any{pieza(900, 600, 4)}}
	if c, b := pedir(t, ven, "POST", u, alta); c != 200 {
		t.Fatalf("alta: %d %s", c, b)
	}
	var id string
	_ = e.pool.QueryRow(ctx, `select id::text from cutting_orders where numero = 'CRT-1'`).Scan(&id)
	if c, b := pedir(t, ase, "POST", u+"/"+id+"/avanzar", nil); c != 200 {
		t.Fatalf("empezar: %d %s", c, b)
	}

	c, b := pedir(t, ase, "POST", u+"/"+id+"/placa-fallada", nil)
	if c != 200 || !strings.Contains(b, "una placa menos en Casa Central") {
		t.Fatalf("placa fallada: %d %s", c, b)
	}
	var qty float64
	_ = e.pool.QueryRow(ctx, `select qty::float8 from inventory where variant_id = $1 and branch_id = $2`, e.melamina, e.central).Scan(&qty)
	if qty != 2 {
		t.Errorf("stock: %v", qty)
	}
	var nota string
	var costo float64
	_ = e.pool.QueryRow(ctx, `select note, coalesce(costo_unitario, 0)::float8 from inventory_movements where variant_id = $1 order by created_at desc limit 1`, e.melamina).Scan(&nota, &costo)
	if !strings.HasPrefix(nota, NotaDePlacaFallada) || !strings.HasSuffix(nota, "(3 → 2) · Placa fallada en CRT-1") || costo != 40000 {
		t.Errorf("movimiento: %q a %v", nota, costo)
	}
	var estado, notas string
	_ = e.pool.QueryRow(ctx, `select estado::text, coalesce(notas, '') from cutting_orders where id = $1`, id).Scan(&estado, &notas)
	if estado != "en-proceso" || !strings.Contains(notas, "Placa fallada") {
		t.Errorf("el corte: %s %q", estado, notas)
	}
	// Dos veces, dos renglones en las notas.
	if c, b := pedir(t, ase, "POST", u+"/"+id+"/placa-fallada", nil); c != 200 {
		t.Fatalf("otra: %d %s", c, b)
	}
	_ = e.pool.QueryRow(ctx, `select coalesce(notas, '') from cutting_orders where id = $1`, id).Scan(&notas)
	if strings.Count(notas, "Placa fallada") != 2 {
		t.Errorf("notas: %q", notas)
	}
	// Sin placas en el sistema: se le dice que avise.
	_, _ = e.pool.Exec(ctx, `update inventory set qty = 0 where variant_id = $1`, e.melamina)
	if c, b := pedir(t, ase, "POST", u+"/"+id+"/placa-fallada", nil); c != 422 || !strings.Contains(b, "avisale al depósito") {
		t.Errorf("sin stock: %d %s", c, b)
	}

	// Terminado ya no.
	_, _ = e.pool.Exec(ctx, `update cutting_orders set estado = 'terminado' where id = $1`, id)
	if c, _ := pedir(t, ase, "POST", u+"/"+id+"/placa-fallada", nil); c != 409 {
		t.Errorf("terminado: %d", c)
	}

	// La placa del cliente no sale del stock.
	suelto := map[string]any{"contactoNombre": "Pérez", "materialDescripcion": "MDF que trajo", "piezas": []any{pieza(900, 600, 1)}}
	if c, b := pedir(t, ven, "POST", u, suelto); c != 200 {
		t.Fatalf("alta suelta: %d %s", c, b)
	}
	var otro string
	_ = e.pool.QueryRow(ctx, `select id::text from cutting_orders where numero = 'CRT-2'`).Scan(&otro)
	if c, b := pedir(t, ase, "POST", u+"/"+otro+"/placa-fallada", nil); c != 422 || !strings.Contains(b, "la trajo el cliente") {
		t.Errorf("del cliente: %d %s", c, b)
	}
}
