package cuentas

import (
	"context"
	"strings"
	"testing"

	"mjbj/internal/sqlc"
)

// «Un cliente cerró / falleció» (casos, quinta tanda, 89): se da de baja sin
// borrar nada, no se le vende a cuenta, sale de Al día (si debe, sigue en Por
// cobrar) y se vuelve a activar con el bloqueo que tenía antes.
func TestBajaDelCliente(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	adm := e.staff(t, "admin@prueba.test", sqlc.StaffRoleAdmin)
	ven := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	u := e.srv.URL + "/api/v1/admin/clientes/"
	uno := func(sql string, args ...any) string {
		t.Helper()
		var s string
		if err := e.pool.QueryRow(ctx, sql, args...).Scan(&s); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return s
	}
	cerro := uno(`insert into customers (nombre) values ('Carpintería Gómez') returning id::text`)
	debe := uno(`insert into customers (nombre, estado, cuenta_bloqueada, motivo_bloqueo) values ('Don Pérez', 'moroso', true, 'No paga') returning id::text`)
	if _, err := e.pool.Exec(ctx, `insert into account_movements (customer_id, tipo, monto, detalle) values ($1, 'ajuste', 5000, 'Saldo')`, debe); err != nil {
		t.Fatal(err)
	}

	if c, _ := pedir(t, ven, "PUT", u+cerro+"/baja", map[string]any{"baja": true, "motivo": "cerro"}); c != 403 {
		t.Fatalf("el vendedor dio de baja: %d", c)
	}
	if c, b := pedir(t, adm, "PUT", u+cerro+"/baja", map[string]any{"baja": true}); c != 422 {
		t.Fatalf("sin motivo: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "PUT", u+cerro+"/baja", map[string]any{"baja": true, "motivo": "cerro"}); c != 200 || !strings.Contains(b, "dado de baja") {
		t.Fatalf("baja: %d %s", c, b)
	}
	if c, _ := pedir(t, adm, "PUT", u+cerro+"/baja", map[string]any{"baja": true, "motivo": "cerro"}); c != 409 {
		t.Fatalf("dos veces: %d", c)
	}
	if c, b := pedir(t, adm, "PUT", u+debe+"/baja", map[string]any{"baja": true, "motivo": "fallecio"}); c != 200 || !strings.Contains(b, "Por cobrar") {
		t.Fatalf("el que debe: %d %s", c, b)
	}
	if e := uno(`select estado::text || '|' || cuenta_bloqueada::text || '|' || coalesce(baja_motivo, '') from customers where id = $1`, cerro); e != "inactivo|true|Cerró" {
		t.Fatalf("estado: %s", e)
	}
	// La cartera: el que cerró no está en Al día; el que debe, en Por cobrar.
	_, b := pedir(t, adm, "GET", strings.TrimSuffix(u, "/"), nil)
	if strings.Contains(b, "Carpintería Gómez") || !strings.Contains(b, "Don Pérez") {
		t.Fatalf("cartera: %s", b)
	}
	// Buscándolo por su nombre, aparece.
	if _, b := pedir(t, adm, "GET", strings.TrimSuffix(u, "/")+"?busqueda=Gómez", nil); !strings.Contains(b, "Carpintería Gómez") {
		t.Fatalf("búsqueda: %s", b)
	}
	// Volver a activar levanta solo el bloqueo de la baja.
	if c, b := pedir(t, adm, "PUT", u+cerro+"/baja", map[string]any{"baja": false}); c != 200 {
		t.Fatalf("activar: %d %s", c, b)
	}
	if c, _ := pedir(t, adm, "PUT", u+debe+"/baja", map[string]any{"baja": false}); c != 200 {
		t.Fatal("activar al que debe")
	}
	if e := uno(`select estado::text || '|' || cuenta_bloqueada::text from customers where id = $1`, cerro); e != "activo|false" {
		t.Errorf("activado: %s", e)
	}
	// Vuelve moroso, como estaba: no «activo» (revisión del 21/12/2026).
	if e := uno(`select estado::text from customers where id = $1`, debe); e != "moroso" {
		t.Errorf("el estado de antes se perdió: %s", e)
	}
	if e := uno(`select cuenta_bloqueada::text || '|' || coalesce(motivo_bloqueo, '') from customers where id = $1`, debe); e != "true|No paga" {
		t.Errorf("el bloqueo de antes se perdió: %s", e)
	}
}
