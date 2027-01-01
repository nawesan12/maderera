package whatsapp

import (
	"strings"
	"testing"
	"time"
)

// Casos de la dueña, 5: con un cierre cargado el bot dice «estamos cerrados
// hasta…», cuenta esos días como cerrados para cuándo contesta una persona,
// y al terminar vuelve solo al horario de siempre.
func TestElBotConUnCierre(t *testing.T) {
	dia := func(m time.Month, d int) time.Time { return time.Date(2026, m, d, 0, 0, 0, 0, argentina) }
	horario := "Lun a Vie 8:00-16:00 · Sáb 8:00-12:00"
	vacaciones := CierreDelLocal{Desde: dia(12, 24), Hasta: dia(12, 27), Motivo: "por vacaciones"}
	ss := []Sucursal{
		{Slug: "casa-central", Nombre: "Casa Central", Horario: horario, Cierres: []CierreDelLocal{vacaciones}},
		{Slug: "aserradero", Nombre: "Aserradero", Horario: horario, Cierres: []CierreDelLocal{vacaciones}},
	}

	// Jueves 24 a las 10: en horario, pero cerrado por vacaciones.
	jueves := time.Date(2026, 12, 24, 10, 0, 0, 0, argentina)
	if abiertoEn(jueves, ss) {
		t.Error("abierto en vacaciones")
	}
	if p := proximaAperturaEn(jueves, ss); p != "el lunes a las 8" {
		t.Errorf("próxima apertura: %q", p)
	}
	if a := avisoDeCierre(jueves, ss); a != "Estamos cerrados por vacaciones hasta el domingo 27/12. Volvemos el lunes 28/12." {
		t.Errorf("durante: %q", a)
	}
	// El sábado 19, una semana antes: se anuncia.
	sabado := time.Date(2026, 12, 19, 9, 0, 0, 0, argentina)
	if a := avisoDeCierre(sabado, ss); !strings.HasPrefix(a, "Cerramos por vacaciones desde el jueves 24/12 hasta el domingo 27/12") {
		t.Errorf("antes: %q", a)
	}
	if !abiertoEn(sabado, ss) {
		t.Error("el sábado anterior está abierto")
	}
	// Terminado, nada.
	enero := time.Date(2027, 1, 4, 10, 0, 0, 0, argentina)
	if a := avisoDeCierre(enero, ss); a != "" || !abiertoEn(enero, ss) {
		t.Errorf("después: %q", a)
	}

	// Solo el aserradero: Casa Central sigue abierta y el aviso lo nombra.
	solo := []Sucursal{
		{Slug: "casa-central", Nombre: "Casa Central", Horario: horario},
		{Slug: "aserradero", Nombre: "Aserradero", Horario: horario, Cierres: []CierreDelLocal{{Desde: dia(12, 21), Hasta: dia(12, 21), Motivo: "por inventario"}}},
	}
	lunes := time.Date(2026, 12, 21, 10, 0, 0, 0, argentina)
	if !abiertoEn(lunes, solo) {
		t.Error("Casa Central abre igual")
	}
	if a := avisoDeCierre(lunes, solo); a != "El Aserradero está cerrado por inventario hasta el lunes 21/12. Volvemos el martes 22/12." {
		t.Errorf("una sola: %q", a)
	}

	// Un cierre largo: la próxima apertura dice la fecha.
	largo := []Sucursal{{Slug: "casa-central", Nombre: "Casa Central", Horario: horario,
		Cierres: []CierreDelLocal{{Desde: dia(12, 24), Hasta: time.Date(2027, 1, 10, 0, 0, 0, 0, argentina)}}}}
	if p := proximaAperturaEn(jueves, largo); p != "el lunes 11/1 a las 8" {
		t.Errorf("después de un cierre largo: %q", p)
	}
}

// Casos, quinta tanda, 83: el 24 y el 31 se abre hasta las 13. El bot lo
// dice, a las 14 está cerrado y la próxima apertura es el día siguiente.
func TestElBotConHorarioReducido(t *testing.T) {
	dia := func(m time.Month, d int) time.Time { return time.Date(2026, m, d, 0, 0, 0, 0, argentina) }
	horario := "Lun a Vie 8:00-16:00 · Sáb 8:00-12:00"
	noche := CierreDelLocal{Desde: dia(12, 24), Hasta: dia(12, 24), Motivo: "por Nochebuena", CierraA: 13 * 60}
	ss := []Sucursal{
		{Slug: "casa-central", Nombre: "Casa Central", Horario: horario, Cierres: []CierreDelLocal{noche}},
		{Slug: "aserradero", Nombre: "Aserradero", Horario: horario, Cierres: []CierreDelLocal{noche}},
	}
	if !abiertoEn(time.Date(2026, 12, 24, 12, 0, 0, 0, argentina), ss) {
		t.Error("a las 12 del 24 está abierto")
	}
	tarde := time.Date(2026, 12, 24, 14, 0, 0, 0, argentina)
	if abiertoEn(tarde, ss) {
		t.Error("a las 14 del 24 está cerrado")
	}
	// El 25 es feriado fijo: abre el sábado (recorrido del bot, 1/1/2027;
	// antes decía «mañana a las 8», en Navidad).
	if p := proximaAperturaEn(tarde, ss); p != "el sábado a las 8" {
		t.Errorf("próxima apertura: %q", p)
	}
	if a := avisoDeCierre(time.Date(2026, 12, 21, 9, 0, 0, 0, argentina), ss); a != "El jueves 24/12 abrimos hasta las 13 por Nochebuena." {
		t.Errorf("aviso: %q", a)
	}
	// No es un cierre del día entero: no va al final de cada respuesta.
	if a := avisoDeCierreHoy(time.Date(2026, 12, 24, 9, 0, 0, 0, argentina), ss); a != "" {
		t.Errorf("el aviso de hoy: %q", a)
	}
	// Solo el aserradero.
	solo := []Sucursal{
		{Slug: "casa-central", Nombre: "Casa Central", Horario: horario},
		{Slug: "aserradero", Nombre: "Aserradero", Horario: horario, Cierres: []CierreDelLocal{{Desde: dia(12, 31), Hasta: dia(12, 31), CierraA: 12*60 + 30}}},
	}
	if a := avisoDeCierre(time.Date(2026, 12, 28, 9, 0, 0, 0, argentina), solo); a != "El jueves 31/12 el Aserradero abre hasta las 12:30." {
		t.Errorf("una sola: %q", a)
	}
}
