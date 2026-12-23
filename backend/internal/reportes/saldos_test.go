package reportes

import (
	"context"
	"encoding/json"
	"math"
	"strconv"
	"testing"
	"time"
)

// Lo acumulado de la historia (historia, saldos_de_apertura) da lo mismo,
// con los mismos bits, que sumar desde el principio como antes: con meses
// abiertos, con meses cerrados en el medio de un hueco, para un mes con
// historia previa y para el mes en curso. Y deja de servir cuando cambia lo
// que lo mueve: una liquidación cargada después con fecha vieja, un mes
// reabierto y vuelto a cerrar con algo nuevo, la regla de los depósitos.
func TestSaldosDeAperturaDanLoMismo(t *testing.T) {
	// El atajo está apagado en producción; la prueba lo prende para que no se
	// rompa mientras tanto.
	usarSaldosGuardados = true
	t.Cleanup(func() { usarSaldosGuardados = false })
	e := armar(t)
	ctx := context.Background()
	s := e.s
	carp := e.id(t, `insert into customers (nombre) values ('Carpintería Sur') returning id`)
	// Seis meses con ventas con CAE, cobros en efectivo y por transferencia,
	// un depósito de la caja fuerte al banco y un gasto: Deudores, Caja,
	// Banco y, con «lo_que_hay», depósitos que salen de lo que hay.
	n := 0
	for mes := 4; mes <= 10; mes++ {
		for dia := 3; dia <= 27; dia += 8 {
			n++
			cuando := time.Date(2026, time.Month(mes), dia, 11, 0, 0, 0, Argentina)
			if cuando.After(ahoraDePrueba) {
				continue
			}
			total := 1000.10 + float64(n)*37.33
			e.facturaConCae(t, &carp, 100+n, total, cuando.Format(time.RFC3339), nil)
			e.recibir(t, &carp, "REC-"+strconv.Itoa(n), cuando.Add(2*time.Hour).Format(time.RFC3339),
				[2]any{"efectivo", redondear(total * 0.6)}, [2]any{"transferencia", redondear(total * 0.3)})
			e.exec(t, `insert into caja_fuerte_movimientos (branch_id, tipo, monto, motivo, clave) values ($1, 'deposito', $2, 'Al banco', $3)`,
				e.central, redondear(total*0.9), "cf-"+cuando.Format(time.RFC3339))
			e.exec(t, `update caja_fuerte_movimientos set created_at = $2 where clave = $1`, "cf-"+cuando.Format(time.RFC3339), cuando.Add(5*time.Hour))
			e.exec(t, `insert into expenses (fecha, descripcion, importe, medio, circuito) values ($1, 'Flete', 120.55, 'efectivo', 'blanco')`,
				time.Date(2026, time.Month(mes), dia, 0, 0, 0, 0, time.UTC))
		}
	}
	e.staff(t, "admin@prueba.test", "admin")
	admin := e.id(t, `select id from "user" where email = 'admin@prueba.test'`)

	// La cuenta de antes: todo desde el principio, sin nada guardado.
	desdeElPrincipio := func(hasta time.Time, loQueHay bool) acumulado {
		t.Helper()
		_, ihasta := instantes(hasta, hasta)
		rep, err := s.repartoHasta(ctx, ihasta)
		if err != nil {
			t.Fatal(err)
		}
		a, err := s.sumar(ctx, acumulado{}, inicioDeLaHistoria, hasta, rep, loQueHay)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	comparar := func(paso, mes string, loQueHay bool) {
		t.Helper()
		hasta := PeriodoDelCierre(mes, ahoraDePrueba).Hasta
		_, ihasta := instantes(hasta, hasta)
		rep, err := s.repartoHasta(ctx, ihasta)
		if err != nil {
			t.Fatal(err)
		}
		for vuelta := 0; vuelta < 2; vuelta++ {
			h, err := s.historia(ctx, hasta, rep)
			if err != nil {
				t.Fatal(err)
			}
			if antes := desdeElPrincipio(hasta, loQueHay); h != antes {
				t.Fatalf("%s, %s (vuelta %d): con lo guardado %+v, desde el principio %+v", paso, mes, vuelta, h, antes)
			}
			if h.Caja == 0 || h.Deudores == 0 || h.Banco == 0 {
				t.Fatalf("%s: la historia no tiene movimientos: %+v", paso, h)
			}
		}
	}
	guardados := func() map[string]acumulado {
		t.Helper()
		rs, err := e.pool.Query(ctx, `SELECT mes, saldos::text FROM saldos_de_apertura`)
		if err != nil {
			t.Fatal(err)
		}
		defer rs.Close()
		out := map[string]acumulado{}
		for rs.Next() {
			var mes, j string
			if err := rs.Scan(&mes, &j); err != nil {
				t.Fatal(err)
			}
			var a acumulado
			if err := json.Unmarshal([]byte(j), &a); err != nil {
				t.Fatal(err)
			}
			out[mes] = a
		}
		return out
	}
	cerrar := func(cerrar bool, meses ...string) {
		t.Helper()
		for _, m := range meses {
			if _, err := s.CerrarElMes(ctx, m, cerrar, admin, "Admin"); err != nil {
				t.Fatal(m, err)
			}
		}
	}

	// Sin meses cerrados no se guarda nada.
	comparar("sin cerrar", "2026-08", false)
	comparar("sin cerrar", "2026-10", false)
	if g := guardados(); len(g) != 0 {
		t.Fatalf("sin meses cerrados no se guarda nada: %v", g)
	}

	// Abril, mayo y junio cerrados, julio abierto, agosto cerrado: sirve
	// hasta junio; agosto (después del hueco) no.
	cerrar(true, "2026-04", "2026-05", "2026-06", "2026-08")
	comparar("con un hueco", "2026-06", false) // el mismo mes guardado
	comparar("con un hueco", "2026-08", false) // un mes con historia previa
	comparar("con un hueco", "2026-09", false)
	comparar("con un hueco", "2026-10", false) // el mes en curso
	g := guardados()
	if _, ok := g["2026-06"]; !ok || len(g) != 1 {
		t.Fatalf("se guarda solo hasta junio (el hueco de julio corta): %v", g)
	}
	if _, ok := g["2026-08"]; ok {
		t.Fatal("agosto está después de un mes abierto: no se guarda")
	}
	// Y se usa: con lo guardado tocado a mano (la misma huella), septiembre
	// sale corrido en lo mismo.
	e.exec(t, `update saldos_de_apertura set saldos = json_build_object('deudores', 1000000, 'caja', 0, 'banco', 0, 'valores', 0, 'cajaLoQueHay', 0)`)
	sep := PeriodoDelCierre("2026-09", ahoraDePrueba).Hasta
	_, isep := instantes(sep, sep)
	rep, err := s.repartoHasta(ctx, isep)
	if err != nil {
		t.Fatal(err)
	}
	if h, err := s.historia(ctx, sep, rep); err != nil || math.Abs(h.Deudores-1000000-(desdeElPrincipio(sep, false).Deudores-g["2026-06"].Deudores)) > 0.001 {
		t.Fatalf("septiembre no salió de lo guardado: %+v %v", h, err)
	}
	e.exec(t, `delete from saldos_de_apertura`)
	comparar("vuelto a armar", "2026-09", false)

	// Cerrado julio, la cadena llega a agosto, armada desde junio.
	cerrar(true, "2026-07")
	comparar("sin hueco", "2026-09", false)
	if _, ok := guardados()["2026-08"]; !ok {
		t.Fatal("con julio cerrado se guarda agosto")
	}

	// Una liquidación de la tarjeta cargada hoy con fecha de mayo (ningún
	// trigger la frena): lo guardado deja de servir y la cuenta la incluye.
	e.exec(t, `insert into liquidaciones_tarjeta (fecha, bruto, comision) values ('2026-05-20T15:00:00Z', 5000, 150)`)
	antes := guardados()["2026-08"]
	comparar("liquidación con fecha vieja", "2026-09", false)
	if despues := guardados()["2026-08"]; despues == antes || math.Abs(despues.Banco-antes.Banco-4850) > 0.001 {
		t.Fatalf("la liquidación de mayo mueve lo guardado: antes %+v, después %+v", antes, despues)
	}

	// Julio reabierto, un gasto nuevo y vuelto a cerrar: otra huella.
	cerrar(false, "2026-07")
	comparar("julio reabierto", "2026-09", false)
	e.exec(t, `insert into expenses (fecha, descripcion, importe, medio, circuito) values ('2026-07-15', 'Luz de julio', 777.77, 'efectivo', 'blanco')`)
	cerrar(true, "2026-07")
	comparar("julio vuelto a cerrar", "2026-09", false)
	comparar("julio vuelto a cerrar", "2026-10", false)

	// La regla de los depósitos: «lo_que_hay» cambia las sumas de la Caja y
	// del Banco de toda la historia.
	conEstudio := guardados()["2026-08"]
	e.exec(t, `insert into site_settings (clave, valor) values ('deposito_de_efectivo', 'lo_que_hay')
		on conflict (clave) do update set valor = excluded.valor`)
	comparar("lo que hay", "2026-08", true)
	comparar("lo que hay", "2026-10", true)
	if h := guardados()["2026-08"]; h.Caja == conEstudio.Caja {
		t.Fatalf("con la regla, lo guardado es otro: antes %+v, ahora %+v", conEstudio, h)
	}

	// Y los asientos del mes con la regla: la Caja de antes sale de lo
	// guardado, igual que de la historia entera.
	p := PeriodoDelCierre("2026-09", ahoraDePrueba)
	conGuardado, err := s.AsientosDelPeriodo(ctx, p.Desde, p.Hasta)
	if err != nil {
		t.Fatal(err)
	}
	e.exec(t, `delete from saldos_de_apertura`)
	e.exec(t, `delete from meses_cerrados`)
	sinGuardado, err := s.AsientosDelPeriodo(ctx, p.Desde, p.Hasta)
	if err != nil {
		t.Fatal(err)
	}
	if a, b := CsvAsientos(conGuardado, "blanco")+CsvAsientos(conGuardado, CircuitoNegro),
		CsvAsientos(sinGuardado, "blanco")+CsvAsientos(sinGuardado, CircuitoNegro); a != b {
		t.Fatalf("los asientos de septiembre con «lo_que_hay» cambian con lo guardado:\n%s\n---\n%s", a, b)
	}
}
