package reportes

import (
	"context"
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Lo acumulado de la historia (historia, saldos_de_apertura) da lo mismo,
// con los mismos bits, que sumar desde el principio como antes: con meses
// abiertos, con meses cerrados en el medio de un hueco, para un mes con
// historia previa y para el mes en curso. Y deja de servir cuando cambia lo
// que lo mueve (la liquidación con fecha vieja ya no entra), un mes
// reabierto y vuelto a cerrar con algo nuevo. Una regla cambiada después del
// cierre no mueve lo cerrado: va como ajuste al primer mes abierto (01290).
func TestSaldosDeAperturaDanLoMismo(t *testing.T) {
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
	// Abril y mayo pueden estar: cerrar un mes arma sus avisos, que suman
	// la historia hasta el anterior (CerrarElMes, 01300).
	if _, ok := g["2026-06"]; !ok {
		t.Fatalf("se guarda hasta junio: %v", g)
	}
	for mes := range g {
		if mes > "2026-06" {
			t.Fatalf("se guarda solo hasta junio (el hueco de julio corta): %v", g)
		}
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

	// Una liquidación de la tarjeta cargada hoy con fecha de mayo: el mes
	// está cerrado y no entra (01180, como un gasto); lo guardado sigue
	// sirviendo.
	antes := guardados()["2026-08"]
	if _, err := e.pool.Exec(ctx, `insert into liquidaciones_tarjeta (fecha, bruto, comision) values ('2026-05-20T15:00:00Z', 5000, 150)`); err == nil ||
		!strings.Contains(err.Error(), "MES_CERRADO 2026-05") {
		t.Fatalf("la liquidación de un mes cerrado entró: %v", err)
	}
	comparar("liquidación con fecha vieja", "2026-09", false)
	if despues := guardados()["2026-08"]; despues != antes {
		t.Fatalf("lo guardado cambió sin que cambie nada: antes %+v, después %+v", antes, despues)
	}

	// Julio reabierto, un gasto nuevo y vuelto a cerrar: otra huella.
	cerrar(false, "2026-07")
	comparar("julio reabierto", "2026-09", false)
	e.exec(t, `insert into expenses (fecha, descripcion, importe, medio, circuito) values ('2026-07-15', 'Luz de julio', 777.77, 'efectivo', 'blanco')`)
	cerrar(true, "2026-07")
	comparar("julio vuelto a cerrar", "2026-09", false)
	comparar("julio vuelto a cerrar", "2026-10", false)

	// La regla de los depósitos cambiada con los meses ya cerrados:
	// «lo_que_hay» cambia la Caja y el Banco de toda la historia, pero lo
	// cerrado sale de lo congelado (01290) y no cambia. La diferencia entra
	// como ajuste en septiembre, el primer mes abierto: desde ahí da lo
	// mismo, al centavo, que recalcular todo con la regla.
	conEstudio := guardados()["2026-08"]
	e.exec(t, `insert into site_settings (clave, valor) values ('deposito_de_efectivo', 'lo_que_hay')
		on conflict (clave) do update set valor = excluded.valor`)
	ago := PeriodoDelCierre("2026-08", ahoraDePrueba).Hasta
	_, iago := instantes(ago, ago)
	if rep, err = s.repartoHasta(ctx, iago); err != nil {
		t.Fatal(err)
	}
	if h, err := s.historia(ctx, ago, rep); err != nil || h.Caja != conEstudio.Caja || h.Banco != conEstudio.Banco || h.Deudores != conEstudio.Deudores {
		t.Fatalf("con la regla cambiada, lo cerrado es lo congelado: %+v, al cerrar %+v (%v)", h, conEstudio, err)
	}
	if h := desdeElPrincipio(ago, true); h.Caja == conEstudio.Caja {
		t.Fatalf("recalculada con la regla, la Caja es otra: %+v", h)
	}
	for _, mes := range []string{"2026-09", "2026-10"} {
		hasta := PeriodoDelCierre(mes, ahoraDePrueba).Hasta
		_, ihasta := instantes(hasta, hasta)
		if rep, err = s.repartoHasta(ctx, ihasta); err != nil {
			t.Fatal(err)
		}
		h, err := s.historia(ctx, hasta, rep)
		if err != nil {
			t.Fatal(err)
		}
		antes := desdeElPrincipio(hasta, true)
		if redondear(h.Caja) != redondear(antes.Caja) || redondear(h.Banco) != redondear(antes.Banco) || redondear(h.Deudores) != redondear(antes.Deudores) {
			t.Fatalf("%s con el ajuste: %+v, recalculado %+v", mes, h, antes)
		}
	}
	// Reabiertos y vueltos a cerrar con la regla, se congelan con ella: lo
	// guardado da lo mismo, con los mismos bits, que sumar desde el principio.
	cerrar(false, "2026-04", "2026-05", "2026-06", "2026-07", "2026-08")
	cerrar(true, "2026-04", "2026-05", "2026-06", "2026-07", "2026-08")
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
