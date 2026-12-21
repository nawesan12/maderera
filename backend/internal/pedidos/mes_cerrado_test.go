package pedidos

import (
	"context"
	"strings"
	"testing"

	"mjbj/internal/sqlc"
)

// Casos, 43: un pedido de un mes que el contador ya cerró no se cancela ni se
// corrige; el error dice por qué en una línea y el camino (la devolución con
// nota de crédito de hoy), y la ficha lo trae para no ofrecer esos botones.
// En un mes abierto todo sigue como antes.
func TestPedidoDeUnMesCerrado(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	_, ven := e.staff(t, "vende@mjbj.test", sqlc.StaffRoleVendedor)
	viejo := e.pedido(t, ven, 1)
	abierto := e.pedido(t, ven, 1)
	e.exec(t, `UPDATE orders SET created_at = '2026-10-15 15:00:00+00' WHERE id = $1`, viejo)
	e.exec(t, `INSERT INTO meses_cerrados (mes) VALUES ('2026-10')`)

	f, err := e.s.Pedido(ctx, viejo, false)
	if err != nil {
		t.Fatal(err)
	}
	if f.MesCerrado == nil || !strings.Contains(*f.MesCerrado, "octubre de 2026") || !strings.Contains(*f.MesCerrado, "devolución con fecha de hoy") {
		t.Fatalf("la ficha: %v", f.MesCerrado)
	}
	motivo := "Se equivocó"
	if _, err := e.s.Cancelar(ctx, ven, viejo, &motivo); err == nil || !strings.Contains(err.Error(), "ya está cerrado") {
		t.Fatalf("cancelar: %v", err)
	}
	if _, err := e.s.Corregir(ctx, ven, viejo, Correccion{Motivo: "Otra medida"}); err == nil || !strings.Contains(err.Error(), "ya está cerrado") {
		t.Fatalf("corregir: %v", err)
	}
	var estado string
	if err := e.pool.QueryRow(ctx, `SELECT estado::text FROM orders WHERE id = $1`, viejo).Scan(&estado); err != nil || estado == "cancelado" {
		t.Fatalf("se tocó: %s %v", estado, err)
	}
	f, _ = e.s.Pedido(ctx, abierto, false)
	if f.MesCerrado != nil {
		t.Fatalf("el de este mes: %v", *f.MesCerrado)
	}
	if _, err := e.s.Cancelar(ctx, ven, abierto, &motivo); err != nil {
		t.Fatalf("el de este mes se cancela: %v", err)
	}
}
