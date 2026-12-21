package cuentas

import (
	"context"
	"strings"
	"testing"

	"mjbj/internal/sqlc"
)

// «Se va el vendedor de calle» (casos, quinta tanda, 87): sus clientes pasan
// a otro activo; lo que vendió sigue a su nombre.
func TestPasarClientesDeVendedor(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	adm := e.staff(t, "admin@prueba.test", sqlc.StaffRoleAdmin)
	dep := e.staff(t, "deposito@prueba.test", sqlc.StaffRoleDeposito)
	uno := func(sql string, args ...any) string {
		t.Helper()
		var s string
		if err := e.pool.QueryRow(ctx, sql, args...).Scan(&s); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return s
	}
	juan := uno(`insert into sellers (nombre, tipo) values ('Juan', 'calle') returning id::text`)
	ana := uno(`insert into sellers (nombre) values ('Ana') returning id::text`)
	viejo := uno(`insert into sellers (nombre, activo) values ('Pedro', false) returning id::text`)
	for _, n := range []string{"Uno", "Dos"} {
		uno(`insert into customers (nombre, seller_id) values ($1, $2) returning id::text`, n, juan)
	}
	u := e.srv.URL + "/api/v1/admin/vendedores/" + juan + "/pasar-clientes"
	if c, _ := pedir(t, dep, "POST", u, map[string]any{"a": ana}); c != 403 {
		t.Fatalf("el depósito: %d", c)
	}
	if c, b := pedir(t, adm, "POST", u, map[string]any{"a": viejo}); c != 422 || !strings.Contains(b, "activo") {
		t.Fatalf("a uno inactivo: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "POST", u, map[string]any{"a": juan}); c != 422 {
		t.Fatalf("a él mismo: %d %s", c, b)
	}
	c, b := pedir(t, adm, "POST", u, map[string]any{"a": ana})
	if c != 200 || !strings.Contains(b, "Los 2 clientes de Juan pasaron a Ana") {
		t.Fatalf("pasar: %d %s", c, b)
	}
	if n := uno(`select count(*)::text from customers where seller_id = $1`, ana); n != "2" {
		t.Fatalf("Ana tiene %s", n)
	}
}
