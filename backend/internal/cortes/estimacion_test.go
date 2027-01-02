package cortes

import (
	"math"
	"testing"
	"time"
)

// La fecha estimada del corte (2/1/2027): trabajo real contra lo que corta
// el aserradero, estable con poco historial. Todos con el horario de
// siempre (lunes a viernes de 8 a 16, sábado de 8 a 12) y la regla en 5
// horas: 300 minutos de máquina en un día completo, 150 el sábado.

func aca(anio int, mes time.Month, dia, hora, minuto int) time.Time {
	return time.Date(anio, mes, dia, hora, minuto, 0, 0, zonaArgentina)
}

func diaDe(t time.Time) string { return t.Format("2006-01-02") }

// muchos son n trabajos iguales, en minutos.
func muchos(n int, t Trabajo) float64 { return float64(n) * t.Minutos() }

// Lo típico del mostrador: dos placas con 24 pasadas, 35 minutos.
var despiece = Trabajo{Placas: 2, Pasadas: 24}

func TestLoQuePesaUnTrabajo(t *testing.T) {
	if m := despiece.Minutos(); m != 35 {
		t.Errorf("dos placas y 24 pasadas: %v", m)
	}
	// Cortar a la mitad: una placa, una pasada.
	if m := (Trabajo{Placas: 1, Pasadas: 1}).Minutos(); m != 9 {
		t.Errorf("una media: %v", m)
	}
	// Uno de antes sin las pasadas guardadas: una por pieza y una por placa.
	if m := (Trabajo{Placas: 2, Piezas: 10}).Minutos(); m != 23 {
		t.Errorf("sin pasadas: %v", m)
	}
}

func TestColaVacia(t *testing.T) {
	cal := NuevoCalendario("", nil)
	uno := Trabajo{Placas: 1, Pasadas: 10}.Minutos()
	// Miércoles 16/12/2026.
	for _, c := range []struct {
		ahora  time.Time
		quiere string
	}{
		{aca(2026, 12, 16, 10, 0), "2026-12-16"},
		{aca(2026, 12, 16, 7, 0), "2026-12-16"},
		// Cinco minutos antes de cerrar no entran los 18 minutos.
		{aca(2026, 12, 16, 15, 55), "2026-12-17"},
		{aca(2026, 12, 16, 19, 0), "2026-12-17"},
		// El domingo, el lunes.
		{aca(2026, 12, 20, 10, 0), "2026-12-21"},
	} {
		if d := diaDe(DiaEstimado(uno, c.ahora, cal, 300)); d != c.quiere {
			t.Errorf("desde %v: %s, quería %s", c.ahora, d, c.quiere)
		}
	}
}

// Tres trabajos en la cola salen hoy, y la fecha no salta mientras pasa la
// mañana (con la cuenta de antes dijo «jueves 14/01» y al rato «viernes
// 08/01»).
func TestTresTrabajos(t *testing.T) {
	cal := NuevoCalendario("", nil)
	m := muchos(3, despiece)
	for h := 8; h <= 12; h++ {
		if d := diaDe(DiaEstimado(m, aca(2027, 1, 4, h, 0), cal, 300)); d != "2027-01-04" {
			t.Errorf("a las %d: %s", h, d)
		}
	}
	// A las 14 quedan dos horas de ocho (75 minutos): el martes.
	if d := diaDe(DiaEstimado(m, aca(2027, 1, 4, 14, 0), cal, 300)); d != "2027-01-05" {
		t.Errorf("a las 14: %s", d)
	}
}

// Cuarenta trabajos son 1400 minutos: hoy desde las 10 (225), jueves y
// viernes (300 cada uno), el sábado medio día (150), el lunes (300) y el
// martes.
func TestCuarentaTrabajos(t *testing.T) {
	cal := NuevoCalendario("", nil)
	if d := diaDe(DiaEstimado(muchos(40, despiece), aca(2026, 12, 16, 10, 0), cal, 300)); d != "2026-12-22" {
		t.Errorf("cuarenta: %s, quería el martes 22", d)
	}
}

// Un día raro no mueve la fecha: ni el que marcaron una semana de trabajos
// juntos ni el que casi no se cortó.
func TestHistorialRaro(t *testing.T) {
	cal := NuevoCalendario("", nil)
	miercoles := aca(2026, 12, 9, 0, 0)
	base := diaDe(DiaEstimado(muchos(40, despiece), aca(2026, 12, 16, 10, 0), cal, Ritmo(300, nil, cal)))
	for _, raro := range []float64{3000, 10} {
		r := Ritmo(300, []DiaMedido{{Dia: miercoles, Minutos: raro}}, cal)
		if math.Abs(r-300) > 30 {
			t.Errorf("un día de %v minutos lleva el ritmo a %v", raro, r)
		}
		if d := diaDe(DiaEstimado(muchos(40, despiece), aca(2026, 12, 16, 10, 0), cal, r)); d != base {
			t.Errorf("un día de %v minutos mueve la fecha: %s, era %s", raro, d, base)
		}
	}
	// Con cuatro semanas de un taller que corta el doble, el ritmo sube
	// hacia ahí, sin pasarse del doble de lo configurado.
	var rapido, lento []DiaMedido
	for d := aca(2026, 11, 16, 0, 0); d.Before(aca(2026, 12, 12, 0, 0)); d = d.AddDate(0, 0, 1) {
		if p := cal.parteDelDia(d); p > 0 {
			rapido = append(rapido, DiaMedido{Dia: d, Minutos: 600 * p})
			lento = append(lento, DiaMedido{Dia: d, Minutos: 10})
		}
	}
	if r := Ritmo(300, rapido, cal); r < 450 || r > 600 {
		t.Errorf("rápido: %v", r)
	}
	// Uno que casi no corta baja hasta la mitad, no a cero.
	if r := Ritmo(300, lento, cal); r != 150 {
		t.Errorf("lento: %v", r)
	}
}

// Solo miden los días en que quedó trabajo de antes: un día sin cola mide
// que no hubo pedidos, no lo que puede el taller.
func TestDiasMedidos(t *testing.T) {
	cal := NuevoCalendario("", nil)
	ptr := func(t time.Time) *time.Time { return &t }
	hechos := []TrabajoHecho{
		// El lunes 14 entraron dos; uno sale el martes y el otro el miércoles.
		{Trabajo: Trabajo{Placas: 5, Pasadas: 20}, Entro: aca(2026, 12, 14, 9, 0), Terminado: ptr(aca(2026, 12, 15, 14, 0))},
		{Trabajo: Trabajo{Placas: 5, Pasadas: 20}, Entro: aca(2026, 12, 14, 9, 0), Terminado: ptr(aca(2026, 12, 16, 11, 0))},
		// Uno del jueves 10 sale el lunes 14, sin nada esperando detrás.
		{Trabajo: Trabajo{Placas: 5, Pasadas: 20}, Entro: aca(2026, 12, 10, 9, 0), Terminado: ptr(aca(2026, 12, 14, 10, 0))},
	}
	m := DiasMedidos(hechos, aca(2026, 12, 10, 0, 0), aca(2026, 12, 16, 0, 0), cal)
	if len(m) != 1 || diaDe(m[0].Dia) != "2026-12-15" || m[0].Minutos != 40 {
		t.Errorf("medidos: %+v", m)
	}
}

// La víspera de Navidad con horario reducido hasta las 13 corta la parte
// que abre; el 25 no se corta; el feriado del 8/12 tampoco.
func TestVisperaDeFeriado(t *testing.T) {
	reducido := NuevoCalendario("", []CierreDelTaller{{Desde: aca(2026, 12, 24, 0, 0), Hasta: aca(2026, 12, 24, 0, 0), CierraA: 13 * 60}})
	// Jueves 24 de 8 a 13: 187,5 minutos. 250 pasan al sábado 26.
	if d := diaDe(DiaEstimado(250, aca(2026, 12, 24, 8, 0), reducido, 300)); d != "2026-12-26" {
		t.Errorf("víspera reducida: %s", d)
	}
	if d := diaDe(DiaEstimado(150, aca(2026, 12, 24, 8, 0), reducido, 300)); d != "2026-12-24" {
		t.Errorf("víspera, lo que entra: %s", d)
	}
	// A las 14 del 24 ya cerró.
	if d := diaDe(DiaEstimado(10, aca(2026, 12, 24, 14, 0), reducido, 300)); d != "2026-12-26" {
		t.Errorf("víspera después de cerrar: %s", d)
	}
	// Sin el horario reducido, el 24 es un día completo.
	if d := diaDe(DiaEstimado(250, aca(2026, 12, 24, 8, 0), NuevoCalendario("", nil), 300)); d != "2026-12-24" {
		t.Errorf("víspera completa: %s", d)
	}
	// Lunes 7/12: 400 minutos, el martes 8 es feriado, sale el miércoles 9.
	if d := diaDe(DiaEstimado(400, aca(2026, 12, 7, 8, 0), NuevoCalendario("", nil), 300)); d != "2026-12-09" {
		t.Errorf("feriado del 8: %s", d)
	}
	// Cerrado por vacaciones del 28/12 al 2/1: lo del lunes 28 sale el
	// lunes 4 (el 2 es sábado, pero está cerrado).
	vacaciones := NuevoCalendario("", []CierreDelTaller{{Desde: aca(2026, 12, 28, 0, 0), Hasta: aca(2027, 1, 2, 0, 0)}})
	if d := diaDe(DiaEstimado(35, aca(2026, 12, 28, 9, 0), vacaciones, 300)); d != "2027-01-04" {
		t.Errorf("vacaciones: %s", d)
	}
}

// El sábado de 8 a 12 es medio día; el domingo no se corta. Si el horario
// editado no dice sábado, no se corta.
func TestSabado(t *testing.T) {
	cal := NuevoCalendario("", nil)
	sabado := aca(2026, 12, 19, 8, 0)
	if d := diaDe(DiaEstimado(140, sabado, cal, 300)); d != "2026-12-19" {
		t.Errorf("entra el sábado: %s", d)
	}
	if d := diaDe(DiaEstimado(200, sabado, cal, 300)); d != "2026-12-21" {
		t.Errorf("no entra el sábado: %s", d)
	}
	if d := diaDe(DiaEstimado(10, aca(2026, 12, 19, 12, 30), cal, 300)); d != "2026-12-21" {
		t.Errorf("sábado después de las 12: %s", d)
	}
	sinSabado := NuevoCalendario("Lunes a viernes de 8:00 a 17:00", nil)
	if _, _, ok := sinSabado.Abierto(sabado); ok {
		t.Error("sin sábado en el horario, el sábado abre")
	}
	// Viernes a las 16: queda una hora de nueve (33 minutos); el resto, el
	// lunes.
	if d := diaDe(DiaEstimado(100, aca(2026, 12, 18, 16, 0), sinSabado, 300)); d != "2026-12-21" {
		t.Errorf("sin sábado: %s", d)
	}
	// Un horario que no se entiende es el de siempre.
	if desde, hasta, ok := NuevoCalendario("a convenir", nil).Abierto(sabado); !ok || desde != 480 || hasta != 720 {
		t.Errorf("horario ilegible: %d %d %v", desde, hasta, ok)
	}
}

func TestPorque(t *testing.T) {
	if p := porque(5, 88, 140, 300); p != "Hasta este, 5 placas y 88 pasadas: 2 h 20 min de máquina. El aserradero corta 5 h por día." {
		t.Errorf("%q", p)
	}
	if p := porque(1, 1, 9, 300); p != "Hasta este, 1 placa y 1 pasada: 10 min de máquina. El aserradero corta 5 h por día." {
		t.Errorf("%q", p)
	}
}
