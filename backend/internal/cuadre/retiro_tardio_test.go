package cuadre

import (
	"fmt"
	"testing"
	"time"

	"mjbj/internal/mostrador"
	"mjbj/internal/reportes"
	"mjbj/internal/ventas"
)

// **El retiro sin conexión que llega con su turno ya arqueado se cuenta una
// sola vez** (docs/volumen.md, «Un mes cerrado no cambia», lo que no se
// cubrió). El turno abre, vende en efectivo y saca plata sin conexión (al
// banco, a la caja fuerte u «otro»); se cierra contando lo que de verdad hay
// en el cajón, sin el retiro todavía en el servidor, y después la cola lo
// sincroniza. El arqueo no cambia (T3, hallazgo 9: un retiro con fecha vieja
// no borra un faltante), pero el faltante que muestra lo explica el retiro:
// los libros no pueden sacarlo de Caja dos veces (el faltante y su asiento),
// ni una vez cuando fue a la caja fuerte (que es la misma Caja).
func TestElRetiroTardioSeCuentaUnaVez(t *testing.T) {
	const retiro = 30000.0
	for _, destino := range []string{"banco", "caja_fuerte", "otro"} {
		t.Run(destino, func(t *testing.T) {
			s := armarSemana(t)
			turno := s.abrir(t, s.ana, s.central, 20000, "")
			s.vender(t, s.ana, mostrador.VentaPedida{MedioPago: ventas.Efectivo, Lineas: []ventas.LineaDeVenta{s.placas(1)}})
			hecho := time.Now()
			esp := s.esperadoDelTurno(t, turno)
			// Lo contado es lo que quedó: la plata del retiro ya no está.
			contado := r2(esp - retiro)
			time.Sleep(10 * time.Millisecond)
			if _, err := s.mos.CerrarCaja(s.ctx, s.ana, turno, contado, "faltan, hubo un retiro sin conexión", &esp); err != nil {
				fallo(t, err)
			}

			// La cola sincroniza el retiro.
			d := destino
			r, err := s.mos.MovimientoDiferido(s.ctx, s.ana, mostrador.MovimientoDiferido{Clave: clave(), BranchID: s.central,
				Tipo: "retiro", Monto: retiro, Motivo: "Retiro sin conexión", HechoAt: hecho, Destino: &d})
			if err != nil || r["sessionId"] != turno {
				t.Fatalf("el retiro sin conexión: %v %v", r, err)
			}

			// La pantalla de Caja: el arqueo como se contó, con el retiro aparte.
			ts, _, err := s.pan.TurnosCerrados(s.ctx, time.Now().AddDate(0, 0, -1), time.Now().Add(time.Hour), 10, 0, "")
			if err != nil || len(ts) != 1 {
				t.Fatalf("turnos: %v %v", ts, err)
			}
			pantalla := r2(contado - ts[0].Esperado)
			if pantalla != -retiro || ts[0].Tardios != 1 || ts[0].TardiosMonto != -retiro {
				t.Errorf("el arqueo en la pantalla: diferencia %v, %d tarde por %v", pantalla, ts[0].Tardios, ts[0].TardiosMonto)
			}
			llego := 0
			for _, m := range ts[0].Movimientos {
				if m.LlegoDespues && m.Monto == -retiro {
					llego++
				}
			}
			if llego != 1 {
				t.Errorf("la pantalla tiene que decir que el retiro llegó después de cerrar: %+v", ts[0].Movimientos)
			}

			// La caja fuerte lo recibe una vez (si fue ahí).
			fuerte, err := s.pan.CajasFuertes(s.ctx)
			if err != nil {
				fallo(t, err)
			}
			enLaFuerte := 0.0
			for _, f := range fuerte {
				if f.BranchID == s.central {
					enLaFuerte = f.Saldo
				}
			}
			quiere := 0.0
			if destino == "caja_fuerte" {
				quiere = retiro
			}
			if enLaFuerte != quiere {
				t.Errorf("la caja fuerte tiene %v y tendría que tener %v", enLaFuerte, quiere)
			}

			// Los libros, los dos circuitos desde el principio.
			todos, err := s.rep.AsientosDelPeriodo(s.ctx, time.Date(2000, 1, 1, 0, 0, 0, 0, reportes.Argentina), time.Now().Add(24*time.Hour))
			if err != nil {
				fallo(t, err)
			}
			saldo := map[string]float64{}
			for _, a := range todos {
				for _, x := range a.Renglones {
					saldo[x.Cuenta] = r2(saldo[x.Cuenta] + x.Debe - x.Haber)
				}
			}
			banco := 0.0
			aImputar := 0.0
			switch destino {
			case "banco":
				banco = retiro
			case "otro":
				aImputar = retiro
			}
			if c := saldo[reportes.Cuentas.Caja]; !cerca(c, r2(contado+enLaFuerte)) {
				t.Errorf("la Caja de los libros es %v y hay %v (contado %v + caja fuerte %v)", c, r2(contado+enLaFuerte), contado, enLaFuerte)
			}
			if b := saldo[reportes.Cuentas.Banco]; !cerca(b, banco) {
				t.Errorf("el Banco de los libros es %v y tendría que ser %v", b, banco)
			}
			if m := saldo[reportes.Cuentas.MovimientosAImputar]; !cerca(m, aImputar) {
				t.Errorf("Movimientos a imputar es %v y tendría que ser %v", m, aImputar)
			}
			if dc := saldo[reportes.Cuentas.DiferenciasDeCaja]; !cerca(dc, 0) {
				t.Errorf("Diferencias de caja es %v: el faltante lo explica el retiro", dc)
			}
		})
	}
}

// El gasto en efectivo que se carga después desde Gastos con la fecha de un
// turno ya arqueado (el flete que se pagó del cajón y nadie anotó): sale de
// ese turno, pero no cambia su arqueo, como el retiro de la cola. Antes
// entraba con la hora del turno y borraba el faltante de una caja ya
// contada. Los libros lo cuentan una vez: el gasto, y el faltante dado
// vuelta.
func TestElGastoTardioNoCambiaElArqueo(t *testing.T) {
	const gasto = 12000.0
	s := armarSemana(t)
	turno := s.abrir(t, s.ana, s.central, 20000, "")
	s.vender(t, s.ana, mostrador.VentaPedida{MedioPago: ventas.Efectivo, Lineas: []ventas.LineaDeVenta{s.placas(1)}})
	esp := s.esperadoDelTurno(t, turno)
	contado := r2(esp - gasto)
	if _, err := s.mos.CerrarCaja(s.ctx, s.ana, turno, contado, "faltan, se pagó un flete", &esp); err != nil {
		fallo(t, err)
	}
	// El turno fue ayer al mediodía. El día 1 no hay «ayer» en el mes: el
	// turno caería en el mes anterior y su ajuste en este, y el paquete de
	// un solo mes no los junta.
	hoy := time.Now().In(reportes.Argentina)
	if hoy.Day() == 1 {
		t.Skip("el día 1 el turno de ayer es del mes anterior")
	}
	mediodia := time.Date(hoy.Year(), hoy.Month(), hoy.Day()-1, 12, 0, 0, 0, reportes.Argentina)
	antes := fmt.Sprintf("%d seconds", int(time.Since(mediodia).Seconds()))
	s.exec(t, `update cash_sessions set abierta_at = abierta_at - $2::interval, cerrada_at = cerrada_at - $2::interval where id = $1`, turno, antes)
	s.exec(t, `update cash_movements set created_at = created_at - $2::interval where session_id = $1`, turno, antes)
	ayer := s.id(t, `select to_char(cerrada_at at time zone 'America/Argentina/Buenos_Aires', 'YYYY-MM-DD') from cash_sessions where id = $1`, turno)

	if _, _, err := s.com.CargarGasto(s.ctx, s.admin, mapa(t, map[string]any{"fecha": ayer, "categoria": "flete", "descripcion": "Flete pagado del cajón",
		"importe": gasto, "medio": "efectivo", "branchId": s.central})); err != nil {
		fallo(t, err)
	}
	if n := s.num(t, `select count(*)::float8 from cash_movements where session_id = $1 and tipo = 'gasto'`, turno); n != 1 {
		t.Fatalf("el gasto sale del turno de ayer: %v", n)
	}

	ts, _, err := s.pan.TurnosCerrados(s.ctx, time.Now().AddDate(0, 0, -3), time.Now().Add(time.Hour), 10, 0, "")
	if err != nil || len(ts) != 1 {
		t.Fatalf("turnos: %v %v", ts, err)
	}
	if d := r2(contado - ts[0].Esperado); d != -gasto || ts[0].Gastos != 0 || ts[0].Tardios != 1 {
		t.Errorf("el arqueo cambió: diferencia %v, gastos %v, %d tarde", d, ts[0].Gastos, ts[0].Tardios)
	}

	todos, err := s.rep.AsientosDelPeriodo(s.ctx, time.Date(2000, 1, 1, 0, 0, 0, 0, reportes.Argentina), time.Now().Add(24*time.Hour))
	if err != nil {
		fallo(t, err)
	}
	saldo := map[string]float64{}
	for _, a := range todos {
		for _, x := range a.Renglones {
			saldo[x.Cuenta] = r2(saldo[x.Cuenta] + x.Debe - x.Haber)
		}
	}
	if c := saldo[reportes.Cuentas.Caja]; !cerca(c, contado) {
		t.Errorf("la Caja de los libros es %v y en el cajón hay %v", c, contado)
	}
	if dc := saldo[reportes.Cuentas.DiferenciasDeCaja]; !cerca(dc, 0) {
		t.Errorf("Diferencias de caja es %v: el faltante lo explica el gasto", dc)
	}
	// Y el paquete del contador dice lo mismo que sus asientos: el turno con
	// su faltante como se contó, y en los libros, explicado (tres meses
	// simulados: la planilla de cajas no daba Diferencias de caja).
	paq, err := s.paquete(t, reportes.PeriodoDelCierre("", time.Now()))
	if err != nil {
		fallo(t, err)
	}
	cajas := paq["5-cajas"]
	total := cajas[len(cajas)-1]
	if len(total) < 7 || total[5] != "-12000" || total[6] != "0" {
		t.Errorf("la planilla de cajas: %v", cajas)
	}
}

// El gasto de un turno ya contado no lo frena «no alcanza el cajón»: al
// cerrar, la plata pasó a la caja fuerte y la suma del turno da casi cero,
// pero ese gasto ya se había pagado del cajón antes de contar (23/12/2026).
func TestElGastoDeUnTurnoContadoNoLoFrenaElCajon(t *testing.T) {
	const gasto = 12000.0
	s := armarSemana(t)
	turno := s.abrir(t, s.ana, s.central, 20000, "")
	s.vender(t, s.ana, mostrador.VentaPedida{MedioPago: ventas.Efectivo, Lineas: []ventas.LineaDeVenta{s.placas(1)}})
	esp := s.esperadoDelTurno(t, turno)
	// Todo lo del cajón a la caja fuerte antes de contar.
	s.exec(t, `insert into cash_movements (session_id, tipo, monto, motivo, destino) values ($1, 'retiro', $2::numeric, 'A la caja fuerte', 'caja_fuerte')`, turno, -esp)
	cero := 0.0
	if _, err := s.mos.CerrarCaja(s.ctx, s.ana, turno, 0, "", &cero); err != nil {
		fallo(t, err)
	}
	s.exec(t, `update cash_sessions set abierta_at = abierta_at - interval '26 hours', cerrada_at = cerrada_at - interval '26 hours' where id = $1`, turno)
	s.exec(t, `update cash_movements set created_at = created_at - interval '26 hours' where session_id = $1`, turno)
	ayer := s.id(t, `select to_char(cerrada_at at time zone 'America/Argentina/Buenos_Aires', 'YYYY-MM-DD') from cash_sessions where id = $1`, turno)
	if _, motivo, err := s.com.CargarGasto(s.ctx, s.admin, mapa(t, map[string]any{"fecha": ayer, "categoria": "flete", "descripcion": "Flete pagado del cajón",
		"importe": gasto, "medio": "efectivo", "branchId": s.central})); err != nil || motivo != "" {
		t.Fatalf("el gasto del turno contado se frenó: %v %q", err, motivo)
	}
	if n := s.num(t, `select count(*)::float8 from cash_movements where session_id = $1 and tipo = 'gasto'`, turno); n != 1 {
		t.Fatalf("el gasto sale del turno de ayer: %v", n)
	}
}
