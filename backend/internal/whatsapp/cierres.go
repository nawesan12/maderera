package whatsapp

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Los cierres del local (00752, casos de la dueña 5): «cerramos por
// vacaciones del 24 al 2». Se cargan en Tienda y contenido › Cierres y
// feriados; el bot los toma con las sucursales (sucursalesDelBot): esos días
// cuentan como cerrados para «¿están abiertos?», para cuándo contesta una
// persona y para la respuesta del horario, que los dice primero.

// CierreDelLocal es un período cerrado, de un día de acá al otro (los dos
// incluidos).
type CierreDelLocal struct {
	Desde, Hasta time.Time // a medianoche, en argentina
	Motivo       string
	// CierraA es el horario reducido (casos, quinta tanda, 83): esos días se
	// abre como siempre pero se cierra a esa hora, en minutos desde la
	// medianoche. Cero es cerrado el día entero.
	CierraA int
}

// diaAca es la fecha de t en Buenos Aires, a medianoche.
func diaAca(t time.Time) time.Time {
	t = t.In(argentina)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, argentina)
}

// cerradaEl dice si la sucursal está cerrada todo ese día por un cierre.
func cerradaEl(s Sucursal, dia time.Time) (CierreDelLocal, bool) {
	d := diaAca(dia)
	for _, c := range s.Cierres {
		if c.CierraA == 0 && !d.Before(c.Desde) && !d.After(c.Hasta) {
			return c, true
		}
	}
	return CierreDelLocal{}, false
}

// reducidoEl es el horario reducido de ese día, si lo hay.
func reducidoEl(s Sucursal, dia time.Time) (CierreDelLocal, bool) {
	d := diaAca(dia)
	for _, c := range s.Cierres {
		if c.CierraA > 0 && !d.Before(c.Desde) && !d.After(c.Hasta) {
			return c, true
		}
	}
	return CierreDelLocal{}, false
}

// horarioDelDia es delDia con los cierres: un día cerrado no abre, y uno con
// horario reducido cierra a esa hora (si abría después, no abre).
func horarioDelDia(s Sucursal, dia time.Time) (int, int, bool) {
	if _, cerrada := cerradaEl(s, dia); cerrada {
		return 0, 0, false
	}
	desde, hasta, ok := delDia(horarioDe(s), dia.In(argentina).Weekday())
	r, reducido := reducidoEl(s, dia)
	// Un feriado nacional de fecha fija cierra, como dice «¿atienden los
	// feriados?», salvo que se haya cargado un horario para ese día
	// (recorrido del bot, 1/1/2027: a la madrugada del 1/1 decía «abrimos
	// hoy a las 8»).
	if esFeriadoFijo(diaAca(dia)) && !reducido {
		return 0, 0, false
	}
	if ok && reducido && r.CierraA < hasta {
		hasta = r.CierraA
		if hasta <= desde {
			return 0, 0, false
		}
	}
	return desde, hasta, ok
}

// mismoCierre: dos sucursales con el mismo período (el «los dos» cargado una
// vez llega repetido a cada una).
func mismoCierre(s Sucursal, c CierreDelLocal) bool {
	for _, o := range s.Cierres {
		if o.Desde.Equal(c.Desde) && o.Hasta.Equal(c.Hasta) && o.CierraA == c.CierraA {
			return true
		}
	}
	return false
}

// cargarCierres suma a cada sucursal los cierres que no terminaron.
func (s *Servicio) cargarCierres(ctx context.Context, out []Sucursal) {
	// El día de hoy es el del reloj del servicio, no el de la base: con la
	// hora cambiada (las pruebas, el banco de conversaciones) los cierres que
	// cuentan son los de ese día.
	filas, err := s.pool.Query(ctx, `select desde, hasta, sucursal, motivo,
		coalesce(extract(hour from cierra_a)::int * 60 + extract(minute from cierra_a)::int, 0) from cierres_del_local
		where hasta >= $1::date order by desde`, diaAca(s.ahora()).Format("2006-01-02"))
	if err != nil {
		s.log.Warn("whatsapp: no se pudieron leer los cierres del local", "error", err)
		return
	}
	defer filas.Close()
	for filas.Next() {
		var desde, hasta time.Time
		var suc *string
		var motivo string
		var cierraA int
		if filas.Scan(&desde, &hasta, &suc, &motivo, &cierraA) != nil {
			continue
		}
		c := CierreDelLocal{
			Desde:   time.Date(desde.Year(), desde.Month(), desde.Day(), 0, 0, 0, 0, argentina),
			Hasta:   time.Date(hasta.Year(), hasta.Month(), hasta.Day(), 0, 0, 0, 0, argentina),
			Motivo:  strings.TrimSpace(motivo),
			CierraA: cierraA,
		}
		for i := range out {
			if suc == nil || *suc == out[i].Slug {
				out[i].Cierres = append(out[i].Cierres, c)
			}
		}
	}
}

// fechaDicha: «el jueves 24/12».
func fechaDicha(t time.Time) string {
	return "el " + nombreDelDia(t.Weekday()) + " " + t.Format("2/1")
}

// avisoDeCierre es la primera línea del horario cuando hay un cierre
// corriendo o en la semana que viene: «Estamos cerrados por vacaciones hasta
// el viernes 2/1. Volvemos el sábado 3/1.». Si cierra una sola, la nombra.
func avisoDeCierre(ahora time.Time, ss []Sucursal) string {
	hoy := diaAca(ahora)
	limite := hoy.AddDate(0, 0, 7)
	var partes []string
	vistos := map[string]bool{}
	for _, s := range ss {
		for _, c := range s.Cierres {
			if c.Hasta.Before(hoy) || c.Desde.After(limite) {
				continue
			}
			todas := true
			for _, o := range ss {
				if !mismoCierre(o, c) {
					todas = false
				}
			}
			clave := c.Desde.String() + c.Hasta.String() + horaDicha(c.CierraA)
			if !todas {
				clave += s.Slug
			}
			if vistos[clave] {
				continue
			}
			vistos[clave] = true
			quien := "Estamos cerrados"
			cerramos := "Cerramos"
			if !todas {
				quien = articuloMayuscula(s.Nombre) + " está cerrado"
				cerramos = articuloMayuscula(s.Nombre) + " cierra"
			}
			motivo := ""
			if c.Motivo != "" {
				motivo = " " + c.Motivo
			}
			if c.CierraA > 0 {
				// «El jueves 24/12 abrimos hasta las 13 por Nochebuena.»
				abre := "abrimos"
				if !todas {
					abre = conArticulo(s.Nombre) + " abre"
				}
				dias := fechaDicha(c.Desde)
				if !c.Desde.Equal(c.Hasta) {
					dias = "del " + nombreDelDia(c.Desde.Weekday()) + " " + c.Desde.Format("2/1") + " al " + nombreDelDia(c.Hasta.Weekday()) + " " + c.Hasta.Format("2/1")
				}
				frase := dias + " " + abre + " hasta las " + horaDicha(c.CierraA) + motivo + "."
				partes = append(partes, strings.ToUpper(frase[:1])+frase[1:])
				continue
			}
			vuelta := fechaDicha(c.Hasta.AddDate(0, 0, 1))
			switch {
			case !hoy.Before(c.Desde):
				partes = append(partes, fmt.Sprintf("%s%s hasta %s. Volvemos %s.", quien, motivo, fechaDicha(c.Hasta), vuelta))
			case c.Desde.Equal(c.Hasta):
				partes = append(partes, fmt.Sprintf("%s%s %s.", cerramos, motivo, fechaDicha(c.Desde)))
			default:
				partes = append(partes, fmt.Sprintf("%s%s desde %s hasta %s. Volvemos %s.", cerramos, motivo, fechaDicha(c.Desde), fechaDicha(c.Hasta), vuelta))
			}
		}
	}
	return strings.Join(partes, "\n")
}

// avisoDeCierreHoy es el aviso de un cierre de todas las sucursales que
// corre hoy, o vacío: va al final de cualquier respuesta.
func avisoDeCierreHoy(ahora time.Time, ss []Sucursal) string {
	if len(ss) == 0 {
		return ""
	}
	hoy := diaAca(ahora)
	for _, o := range ss {
		if _, ok := cerradaEl(o, hoy); !ok {
			return ""
		}
	}
	var hoyCierres []Sucursal
	for _, s := range ss {
		var cs []CierreDelLocal
		for _, c := range s.Cierres {
			if c.CierraA == 0 && !hoy.Before(c.Desde) && !hoy.After(c.Hasta) {
				cs = append(cs, c)
			}
		}
		s.Cierres = cs
		hoyCierres = append(hoyCierres, s)
	}
	return avisoDeCierre(ahora, hoyCierres)
}
