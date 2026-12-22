package whatsapp

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"mjbj/internal/asistente"
)

// El día del mes por el que preguntan (banco, dur-12 y dur-60): «¿el 24 y
// el 31 trabajan?» no se contestaba, y «¿mañana abren?» la víspera de un
// cierre decía el cierre y, abajo, «de lunes a viernes abrimos de 8 a 16».

// reFechaDelMes es un día del mes nombrado: «el 24», «el 31 de diciembre»,
// «el 2/1», «el 24 y el 31», «el 24 y 31».
var reFechaDelMes = regexp.MustCompile(`\b(?:el|dia|los dias|y)\s+(\d{1,2})\b(?:\s*(?:/|de)\s*(\d{1,2}|enero|febrero|marzo|abril|mayo|junio|julio|agosto|septiembre|setiembre|octubre|noviembre|diciembre)\b)?`)

// rePreguntaDeDia: con un día del mes, pregunta si abren.
var rePreguntaDeDia = regexp.MustCompile(`\b(abren|abris|abre|abierto|abiertos|trabajan|trabajas|trabaja|atienden|atendes|atiende|cierran|cierra|horario|horarios|estan|abrimos)\b`)

var mesesDichos = map[string]time.Month{"enero": 1, "febrero": 2, "marzo": 3, "abril": 4, "mayo": 5, "junio": 6, "julio": 7,
	"agosto": 8, "septiembre": 9, "setiembre": 9, "octubre": 10, "noviembre": 11, "diciembre": 12}

// preguntaPorFecha: pregunta si abren un día del mes («¿trabajan el 24?»).
func preguntaPorFecha(texto string) bool {
	t := asistente.Corregir(asistente.Normalizar(texto))
	return rePreguntaDeDia.MatchString(t) && reFechaDelMes.MatchString(t)
}

// fechasDichas son los días del mes que nombró, ya en el calendario: el
// próximo que cae ese día desde hoy (el «31» dicho el 18/12 es el 31/12; el
// «2» dicho el 28/12, el 2/1).
func fechasDichas(texto string, ahora time.Time) []time.Time {
	if ahora.IsZero() {
		return nil
	}
	hoy := diaAca(ahora)
	var out []time.Time
	for _, g := range reFechaDelMes.FindAllStringSubmatch(asistente.Normalizar(texto), -1) {
		dia, _ := strconv.Atoi(g[1])
		if dia < 1 || dia > 31 {
			continue
		}
		mes, anio := hoy.Month(), hoy.Year()
		dijoMes := g[2] != ""
		if dijoMes {
			if m, ok := mesesDichos[g[2]]; ok {
				mes = m
			} else if n, _ := strconv.Atoi(g[2]); n >= 1 && n <= 12 {
				mes = time.Month(n)
			} else {
				continue
			}
		}
		f := time.Date(anio, mes, dia, 0, 0, 0, 0, argentina)
		if f.Before(hoy) {
			if dijoMes {
				f = f.AddDate(1, 0, 0)
			} else {
				f = time.Date(anio, mes+1, dia, 0, 0, 0, 0, argentina)
			}
		}
		// «el 31» de un mes de 30, o algo de dentro de medio año: no es una
		// fecha que se pueda contestar.
		if f.Day() != dia || f.After(hoy.AddDate(0, 6, 0)) {
			continue
		}
		out = append(out, f)
	}
	return out
}

// respuestaDeFechas es la línea de cada día nombrado, con los cierres
// cargados: «El jueves 24/12 abrimos de 8 a 16.», «El viernes 25/12
// cerramos por Navidad.».
func respuestaDeFechas(texto string, ahora time.Time, ss []Sucursal) string {
	var lineas []string
	for _, f := range fechasDichas(texto, ahora) {
		cuando := "El " + strings.TrimPrefix(fechaDicha(f), "el ")
		type deUna struct {
			nombre       string
			desde, hasta int
			abre         bool
		}
		var cada []deUna
		iguales := true
		motivo := ""
		for i, s := range ss {
			desde, hasta, ok := horarioDelDia(s, f)
			if c, cerrada := cerradaEl(s, f); cerrada && c.Motivo != "" {
				motivo = " " + c.Motivo
			}
			cada = append(cada, deUna{s.Nombre, desde, hasta, ok})
			if i > 0 && (cada[i].abre != cada[0].abre || cada[i].desde != cada[0].desde || cada[i].hasta != cada[0].hasta) {
				iguales = false
			}
		}
		if len(cada) == 0 {
			continue
		}
		cerrada := cierranTodasEl(f, ss)
		if !cerrada && esFeriadoFijo(f) {
			// Sin un cierre cargado, un feriado nacional de fecha fija: los
			// feriados cerramos (lo mismo que «¿atienden los feriados?»).
			lineas = append(lineas, cuando+" es feriado: los feriados cerramos.")
			continue
		}
		vispera := ""
		// Con el horario reducido cargado ya se sabe: no se duda de lo que
		// se acaba de decir (revisión del 21/12/2026).
		conReducido := false
		for _, s := range ss {
			if _, ok := reducidoEl(s, f); ok {
				conReducido = true
			}
		}
		if !cerrada && !conReducido && f.Month() == time.December && (f.Day() == 24 || f.Day() == 31) {
			// La víspera de las fiestas el horario puede cambiar y no está
			// cargado: no se promete el de siempre.
			vispera = " En las fiestas el horario puede cambiar: si querés confirmarlo, escribí *persona*."
		}
		if iguales {
			if !cada[0].abre {
				lineas = append(lineas, cuando+" cerramos"+motivo+".")
			} else {
				lineas = append(lineas, fmt.Sprintf("%s abrimos de %s a %s.%s", cuando, horaDicha(cada[0].desde), horaDicha(cada[0].hasta), vispera))
			}
			continue
		}
		var partes []string
		for _, c := range cada {
			if c.abre {
				partes = append(partes, fmt.Sprintf("%s abre de %s a %s", conArticulo(c.nombre), horaDicha(c.desde), horaDicha(c.hasta)))
			} else {
				partes = append(partes, conArticulo(c.nombre)+" cierra")
			}
		}
		lineas = append(lineas, cuando+" "+strings.Join(partes, " y ")+"."+vispera)
	}
	return strings.Join(lineas, "\n")
}

// cierranTodasEl: ese día cierran todas las sucursales por un cierre
// cargado.
func cierranTodasEl(dia time.Time, ss []Sucursal) bool {
	if len(ss) == 0 {
		return false
	}
	for _, s := range ss {
		if _, ok := cerradaEl(s, dia); !ok {
			return false
		}
	}
	return true
}

// feriadosFijos son los feriados nacionales de fecha fija (mes, día). Los
// trasladables no van: su fecha cambia cada año y la carga la clienta en
// «Cierres y feriados».
var feriadosFijos = [][2]int{{1, 1}, {3, 24}, {4, 2}, {5, 1}, {5, 25}, {6, 20}, {7, 9}, {12, 8}, {12, 25}}

func esFeriadoFijo(f time.Time) bool {
	for _, x := range feriadosFijos {
		if int(f.Month()) == x[0] && f.Day() == x[1] {
			return true
		}
	}
	return false
}
