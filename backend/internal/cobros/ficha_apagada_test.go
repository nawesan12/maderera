package cobros

import (
	"context"
	"errors"
	"testing"

	"mjbj/internal/fichas"
)

// 31/12/2026: una ficha apagada (unida con otra o inactiva) no cobra. El
// recibo quedaba en una cuenta que nadie mira.
func TestLaFichaApagadaNoCobra(t *testing.T) {
	b := armarBase(t)
	if _, err := b.pool.Exec(context.Background(), `update customers set active = false where id = $1`, b.cliente); err != nil {
		t.Fatal(err)
	}
	_, err := emitir(t, b, Cobro{CustomerID: &b.cliente, BranchID: &b.sucursal, Origen: "panel", Partes: []Parte{{Medio: "efectivo", Importe: 1000}}})
	if !errors.Is(err, fichas.ErrApagada) {
		t.Fatalf("cobró en una ficha apagada: %v", err)
	}
	var n int
	_ = b.pool.QueryRow(context.Background(), `select count(*) from receipts`).Scan(&n)
	if n != 0 {
		t.Fatalf("quedaron %d recibos", n)
	}
}
