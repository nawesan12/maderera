package reportes

import (
	"context"
	"testing"
	"time"

	"mjbj/internal/auth"
	"mjbj/internal/clientes"
	"mjbj/internal/sqlc"
)

// Decisión de Nahuel (31/12/2026): unir dos fichas no toca un mes cerrado.
// En agosto (cerrado) una ficha tiene un saldo a favor y la otra una
// factura; unirlas en octubre muda los dos a la misma cuenta, pero lo de
// agosto sigue saliendo de lo congelado: los asientos, el CSV del estudio y
// las fechas de los movimientos son los de antes.
func TestUnirFichasNoTocaUnMesCerrado(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	e.staff(t, "admin@prueba.test", sqlc.StaffRoleAdmin)
	admin := e.id(t, `select id from "user" where email = 'admin@prueba.test'`)
	rol := sqlc.StaffRoleAdmin
	ses := &auth.Sesion{UserID: admin, Nombre: "Marta", Rol: sqlc.UserRoleStaff, RolStaff: &rol}

	aFavor := e.id(t, `insert into customers (nombre) values ('Obra Norte (mostrador)') returning id`)
	conDeuda := e.id(t, `insert into customers (nombre) values ('Obra Norte') returning id`)
	cinco := time.Date(2026, 8, 5, 11, 0, 0, 0, Argentina)
	veinte := time.Date(2026, 8, 20, 11, 0, 0, 0, Argentina)
	e.recibir(t, &aFavor, "REC-0001", cinco.Format(time.RFC3339), [2]any{"transferencia", 30000.0})
	e.exec(t, `insert into account_movements (customer_id, tipo, monto, referencia, created_at) values ($1, 'pago', -30000, 'REC-0001', $2)`, aFavor, cinco)
	e.exec(t, `insert into account_movements (customer_id, tipo, monto, referencia, created_at) values ($1, 'compra', 50000, 'F-0820', $2)`, conDeuda, veinte)
	e.facturaConCae(t, &conDeuda, 820, 50000, veinte.Format(time.RFC3339), nil)

	if _, err := e.s.CerrarElMes(ctx, "2026-08", true, admin, "Marta"); err != nil {
		t.Fatal(err)
	}
	agosto := PeriodoDelCierre("2026-08", ahoraDePrueba)
	foto := func() (string, string, string) {
		t.Helper()
		v, congelados, err := e.s.AsientosDelMes(ctx, agosto)
		if err != nil || !congelados {
			t.Fatalf("agosto: %v %v", congelados, err)
		}
		return CsvAsientos(v, "blanco") + CsvAsientos(v, CircuitoNegro),
			e.id(t, `select asientos::text from asientos_congelados where mes = '2026-08'`),
			e.id(t, `select string_agg(created_at::text || ' ' || monto::text, ',' order by created_at) from account_movements`)
	}
	csv, congelado, fechas := foto()
	if len(congelado) < 50 || csv == "" {
		t.Fatalf("agosto cerró sin asientos: %s", congelado)
	}

	if _, err := clientes.Nuevo(e.pool, silencio).UnirFichas(ctx, ses, conDeuda, aFavor); err != nil {
		t.Fatal(err)
	}
	csv2, congelado2, fechas2 := foto()
	if csv2 != csv || congelado2 != congelado {
		t.Fatalf("unir cambió agosto:\n%s\n---\n%s", csv, csv2)
	}
	if fechas2 != fechas {
		t.Fatalf("unir movió las fechas de los movimientos:\n%s\n---\n%s", fechas, fechas2)
	}
	// Agosto sigue cerrado, y la cuenta junta da lo que tiene que dar.
	if n := e.id(t, `select count(*)::text from meses_cerrados where mes = '2026-08'`); n != "1" {
		t.Fatal("agosto se abrió")
	}
	if v := e.id(t, `select sum(monto)::text from account_movements where customer_id = $1`, conDeuda); v != "20000.00" && v != "20000" {
		t.Fatalf("el saldo junto: %s", v)
	}
}
