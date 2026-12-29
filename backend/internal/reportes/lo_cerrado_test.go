package reportes

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"mjbj/internal/cobros"
)

// Revisión del 29/12/2026: el motor del reparto cambió (el cobro sin recibo
// antes que la factura del mismo instante) y un mes ya cerrado se armaba
// distinto en silencio. Agosto cierra con la regla de antes: un saldo a
// favor de 30.000 el 5/8, un pedido de 100.000 pagado sin recibo y
// facturado el 20/8 (el cobro toma la fecha de la factura), y en septiembre
// una factura de 50.000. Con la regla de antes, agosto aplica los 30.000 a
// la factura del pedido (Deudores −30.000); con la de ahora, la aplicación
// cae en septiembre.
//
// Cambiado el motor, lo de agosto sale de lo congelado (los asientos, el
// paquete entero con sus deudores y anticipos, lo acumulado), el cierre
// avisa con la diferencia por cuenta y septiembre, el primer mes abierto,
// lleva el ajuste: termina donde terminaría recalculando todo, sin
// aplicar dos veces. Cerrado septiembre, octubre no repite el ajuste.
func TestUnCambioDelMotorNoReescribeUnMesCerrado(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	s := e.s
	e.staff(t, "admin@prueba.test", "admin")
	admin := e.id(t, `select id from "user" where email = 'admin@prueba.test'`)
	cliente := e.id(t, `insert into customers (nombre) values ('Obra Norte') returning id`)

	e.recibir(t, &cliente, "REC-0001", time.Date(2026, 8, 5, 11, 0, 0, 0, Argentina).Format(time.RFC3339), [2]any{"transferencia", 30000.0})
	veinte := time.Date(2026, 8, 20, 11, 0, 0, 0, Argentina)
	pedido := e.pedido(t, "PED-0820", e.central, "entregado", "presupuesto", veinte.Add(-time.Hour), &cliente)
	e.exec(t, `insert into payments (order_id, customer_id, tipo, proveedor, medio, monto, estado, acreditado_at, created_at)
		values ($1, $2, 'pedido', 'mercado_pago', 'transferencia', 100000, 'aprobado', $3, $3)`, pedido, cliente, veinte.Add(-time.Hour))
	e.facturaConCae(t, &cliente, 820, 100000, veinte.Format(time.RFC3339), &pedido)
	e.exec(t, `insert into account_movements (customer_id, tipo, monto, referencia, created_at) values ($1, 'compra', 50000, 'F-0910', $2)`,
		cliente, time.Date(2026, 9, 10, 11, 0, 0, 0, Argentina))
	e.facturaConCae(t, &cliente, 910, 50000, time.Date(2026, 9, 10, 11, 0, 0, 0, Argentina).Format(time.RFC3339), nil)

	agosto := PeriodoDelCierre("2026-08", ahoraDePrueba)
	septiembre := PeriodoDelCierre("2026-09", ahoraDePrueba)
	cerrar := func(mes string) {
		t.Helper()
		if _, err := s.CerrarElMes(ctx, mes, true, admin, "Marta"); err != nil {
			t.Fatal(mes, err)
		}
	}
	foto := func() (asientos, paquete string, saldos SaldosDeLaHistoria) {
		t.Helper()
		v, congelados, err := s.AsientosDelMes(ctx, agosto)
		if err != nil || !congelados {
			t.Fatalf("los asientos de agosto: %v %v", congelados, err)
		}
		archivos, err := s.archivosDelPaquete(ctx, agosto, ahoraDePrueba)
		if err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		for _, a := range archivos {
			fmt.Fprintf(&b, "== %s\n%s\n", a.nombre, a.csv)
		}
		if saldos, _, err = s.RevisarElAtajo(ctx, "2026-08"); err != nil {
			t.Fatal(err)
		}
		return CsvAsientos(v, "blanco") + CsvAsientos(v, CircuitoNegro), b.String(), saldos
	}

	// Agosto cierra con la regla de antes.
	actual := cobros.OrdenDelInstante
	t.Cleanup(func() { cobros.OrdenDelInstante = actual })
	cobros.OrdenDelInstante = cobros.OrdenAntesDel2912
	cerrar("2026-08")
	asientosAlCerrar, paqueteAlCerrar, saldosAlCerrar := foto()
	if v, _, _ := s.AsientosDelMes(ctx, agosto); cuenta(DelCircuito(v, "blanco"), Cuentas.Deudores) != -30000 {
		t.Fatalf("con la regla de antes, agosto aplica el saldo a favor a la factura del pedido: Deudores %v",
			cuenta(DelCircuito(v, "blanco"), Cuentas.Deudores))
	}
	if saldosAlCerrar.Deudores != -30000 {
		t.Fatalf("lo acumulado al cierre de agosto: %+v", saldosAlCerrar)
	}
	if !strings.Contains(paqueteAlCerrar, "== 7-deudores") {
		t.Fatalf("el paquete trae los deudores: %s", paqueteAlCerrar)
	}

	// Cambia el motor: la regla de ahora. Como al desplegar otro binario,
	// lo guardado de los saldos se arma de nuevo.
	cobros.OrdenDelInstante = actual
	e.exec(t, `delete from saldos_de_apertura`)

	// Recalculado, agosto ya no aplica nada: el cobro canceló la factura.
	_, ih := instantes(agosto.Hasta, agosto.Hasta)
	rep, err := s.repartoHasta(ctx, ih)
	if err != nil {
		t.Fatal(err)
	}
	recalculado, err := s.asientosRecalculados(ctx, agosto.Desde, agosto.Hasta, rep, 0)
	if err != nil {
		t.Fatal(err)
	}
	if d := cuenta(DelCircuito(recalculado, "blanco"), Cuentas.Deudores); d != 0 {
		t.Fatalf("con la regla de ahora agosto da Deudores 0, no %v: la prueba no cambia el motor", d)
	}

	// 1. Lo de agosto sale igual que el día que se cerró.
	asientos, paquete, saldos := foto()
	if asientos != asientosAlCerrar {
		t.Errorf("los asientos de agosto cambiaron:\n%s\n---\n%s", asientosAlCerrar, asientos)
	}
	if paquete != paqueteAlCerrar {
		t.Errorf("el paquete de agosto cambió:\n%s\n---\n%s", paqueteAlCerrar, paquete)
	}
	if saldos != saldosAlCerrar {
		t.Errorf("lo acumulado al cierre de agosto cambió: %+v, al cerrar %+v", saldos, saldosAlCerrar)
	}

	// 2. El aviso, con la diferencia por cuenta.
	pendientes, err := s.PendientesDelCierre(ctx, septiembre.Desde, septiembre.Hasta)
	if err != nil {
		t.Fatal(err)
	}
	var aviso *PendienteDelCierre
	for i, p := range pendientes {
		if p.Clave == "mes-cerrado-distinto" {
			aviso = &pendientes[i]
		}
		if p.Clave == "deudores-mayor" {
			t.Errorf("con el ajuste en septiembre, Deudores coincide con el listado: %+v", p)
		}
	}
	if aviso == nil {
		t.Fatalf("no avisa que agosto cerró distinto: %+v", pendientes)
	}
	if want := "El mes de agosto de 2026 cerró distinto de cómo lo calcula esta versión: revisalo con el contador"; aviso.Titulo != want {
		t.Errorf("el título: %q", aviso.Titulo)
	}
	// Dice en qué mes y con qué nombre entra el ajuste, para buscarlo en
	// el diario.
	if !strings.HasSuffix(aviso.Detalle, "la diferencia entra en septiembre de 2026 como el asiento «Ajuste de lo cerrado» del día 1.") {
		t.Errorf("el detalle no dice dónde entra el ajuste: %q", aviso.Detalle)
	}
	casos := map[string]float64{}
	for _, c := range aviso.Casos {
		casos[c.Nombre] = *c.Importe
	}
	if casos["agosto de 2026 · 1.1.03 Deudores por ventas"] != 30000 || casos["agosto de 2026 · 2.1.06 Anticipos de clientes"] != -30000 || len(casos) != 2 {
		t.Errorf("la diferencia por cuenta: %v", casos)
	}

	// 3. Septiembre empieza desde lo congelado y lleva el ajuste.
	sep, err := s.AsientosDelPeriodo(ctx, septiembre.Desde, septiembre.Hasta)
	if err != nil {
		t.Fatal(err)
	}
	var ajustes []Asiento
	for _, a := range sep {
		if strings.HasPrefix(a.Concepto, "Ajuste de lo cerrado") {
			ajustes = append(ajustes, a)
		}
	}
	if len(ajustes) != 1 || !ajustes[0].Balancea || cuenta(ajustes, Cuentas.Deudores) != 30000 || cuenta(ajustes, Cuentas.AnticiposDeClientes) != -30000 ||
		ajustes[0].Concepto != "Ajuste de lo cerrado: agosto de 2026 cerró distinto de cómo lo calcula esta versión" {
		t.Fatalf("el ajuste de septiembre: %+v", ajustes)
	}
	if !sep[0].ajuste {
		t.Errorf("el ajuste va primero en el diario de septiembre: %+v", sep[0])
	}
	// Agosto congelado y septiembre con el ajuste dan lo mismo que
	// recalcular todo con la regla de ahora: la aplicación una sola vez.
	con, sin, err := s.RevisarElAtajo(ctx, "2026-09")
	if err != nil {
		t.Fatal(err)
	}
	if redondear(con.Deudores) != 20000 || redondear(sin.Deudores) != 20000 {
		t.Errorf("Deudores a fin de septiembre: con lo congelado %v, recalculado %v (quiere 20.000)", con.Deudores, sin.Deudores)
	}

	// 4. Cerrado septiembre, el ajuste queda en él y octubre no lo repite;
	// el aviso de agosto sigue a la vista.
	cerrar("2026-09")
	octubre := PeriodoDelCierre("2026-10", ahoraDePrueba)
	oct, err := s.AsientosDelPeriodo(ctx, octubre.Desde, octubre.Hasta)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range oct {
		if a.ajuste {
			t.Errorf("octubre repite el ajuste: %+v", a)
		}
	}
	if v, _, _ := s.AsientosDelMes(ctx, septiembre); len(conConcepto(v, "Ajuste de lo cerrado")) != 1 {
		t.Errorf("septiembre se congela con su ajuste: %+v", v)
	}
	con, sin, err = s.RevisarElAtajo(ctx, "2026-10")
	if err != nil {
		t.Fatal(err)
	}
	if redondear(con.Deudores) != redondear(sin.Deudores) {
		t.Errorf("a fin de octubre: con lo congelado %+v, recalculado %+v", con, sin)
	}
	pendientes, err = s.PendientesDelCierre(ctx, octubre.Desde, octubre.Hasta)
	if err != nil {
		t.Fatal(err)
	}
	visto := false
	for _, p := range pendientes {
		if p.Clave == "mes-cerrado-distinto" {
			visto = true
			if len(p.Casos) != 2 || !strings.HasPrefix(p.Titulo, "El mes de agosto de 2026 ") {
				t.Errorf("solo agosto cerró distinto (septiembre cerró con su ajuste): %+v", p)
			}
			// El ajuste ya quedó congelado en septiembre: no dice octubre.
			if !strings.HasSuffix(p.Detalle, "la diferencia entró en septiembre de 2026 como el asiento «Ajuste de lo cerrado» del día 1.") {
				t.Errorf("cerrado septiembre, el aviso dice dónde entró el ajuste: %q", p.Detalle)
			}
		}
	}
	if !visto {
		t.Errorf("el aviso de agosto sigue en octubre: %+v", pendientes)
	}
}

// La jornada del contador (29/12/2026): entraba al mes anterior y lo
// cerraba con los de antes abiertos, y lo congelado no servía (lo acumulado
// vale desde el primer mes con movimientos y sin huecos). El cierre avisa,
// primero y con el enlace a cada mes, hasta que se cierran en orden.
func TestElCierreAvisaDeLosMesesDeAntesAbiertos(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	s := e.s
	e.staff(t, "admin@prueba.test", "admin")
	admin := e.id(t, `select id from "user" where email = 'admin@prueba.test'`)
	cliente := e.id(t, `insert into customers (nombre) values ('Obra Norte') returning id`)
	e.recibir(t, &cliente, "REC-0001", time.Date(2026, 8, 5, 11, 0, 0, 0, Argentina).Format(time.RFC3339), [2]any{"transferencia", 30000.0})

	octubre := PeriodoDelCierre("2026-10", ahoraDePrueba)
	aviso := func() *PendienteDelCierre {
		t.Helper()
		ps, err := s.PendientesDelCierre(ctx, octubre.Desde, octubre.Hasta)
		if err != nil {
			t.Fatal(err)
		}
		for i, p := range ps {
			if p.Clave == "meses-abiertos" {
				if i != 0 {
					t.Errorf("el aviso de los meses abiertos va primero: está en el lugar %d", i)
				}
				return &ps[i]
			}
		}
		return nil
	}

	p := aviso()
	if p == nil {
		t.Fatal("con agosto y septiembre abiertos, el cierre de octubre no avisa")
	}
	if p.Titulo != "Agosto de 2026 y septiembre de 2026 siguen abiertos" || p.Cantidad != 2 || len(p.Casos) != 2 ||
		p.Casos[0].Nombre != "Cerrar agosto de 2026" || p.Casos[0].Donde != "/admin/cierre?periodo=2026-08" ||
		p.Donde != "/admin/cierre?periodo=2026-08" {
		t.Errorf("el aviso: %+v", p)
	}

	if _, err := s.CerrarElMes(ctx, "2026-08", true, admin, "Marta"); err != nil {
		t.Fatal(err)
	}
	if p = aviso(); p == nil || p.Titulo != "Septiembre de 2026 sigue abierto" || p.Cantidad != 1 {
		t.Errorf("cerrado agosto, queda septiembre: %+v", p)
	}

	if _, err := s.CerrarElMes(ctx, "2026-09", true, admin, "Marta"); err != nil {
		t.Fatal(err)
	}
	if p = aviso(); p != nil {
		t.Errorf("cerrados en orden, no queda aviso: %+v", p)
	}
	// Agosto es el primero con movimientos: su propio cierre no avisa.
	agosto := PeriodoDelCierre("2026-08", ahoraDePrueba)
	ps, err := s.PendientesDelCierre(ctx, agosto.Desde, agosto.Hasta)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range ps {
		if x.Clave == "meses-abiertos" {
			t.Errorf("el primer mes con movimientos no tiene meses de antes: %+v", x)
		}
	}
}

func conConcepto(v []Asiento, prefijo string) []Asiento {
	var out []Asiento
	for _, a := range v {
		if strings.HasPrefix(a.Concepto, prefijo) {
			out = append(out, a)
		}
	}
	return out
}
