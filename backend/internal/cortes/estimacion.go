package cortes

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// La fecha estimada del corte (2/1/2027). Antes contaba trabajos contra los
// terminados de las dos últimas semanas: con poco historial era pesimista y
// saltaba (con 3 en cola dijo «jueves 14/01» y al rato «viernes 08/01»), y
// sin nada terminado no decía nada. Ahora cuenta el trabajo de verdad
// —placas y pasadas— contra lo que corta el aserradero en un día:
//
//   - Cada trabajo son unos minutos de máquina: 5 de preparar y etiquetar,
//     3 por placa (buscarla, subirla, sacar los recortes) y 1 por pasada.
//   - El aserradero corta las horas de la regla «Horas de corte por día» en
//     un día completo; un sábado de medio día o un día de horario reducido,
//     la parte que abre.
//   - Con historial, esas horas se mezclan con lo que de verdad se cortó en
//     los días en que quedó trabajo esperando (un día sin cola no mide lo
//     que puede el taller, mide que no hubo pedidos). Lo configurado pesa
//     como diez días medidos, y un día raro se recorta: ninguno mueve la
//     fecha de golpe.
//   - Los días se cuentan con el horario de la sucursal, los cierres y
//     feriados cargados y los feriados de fecha fija.

const (
	minutosPorTrabajo = 5.0
	minutosPorPlaca   = 3.0
	minutosPorPasada  = 1.0
	// diasDePeso: cuántos días medidos vale lo configurado.
	diasDePeso = 10.0
	// diasDelHistorial es la ventana del ritmo real, en días corridos.
	diasDelHistorial = 28
	// sobraMinima: un día cuenta para el ritmo si al cerrar quedaban por lo
	// menos estos minutos de trabajo que ya esperaban a la mañana.
	sobraMinima = 30.0
	// HorasDeCortePorOmision es el arranque de la regla (ver reglas.HorasDeCorte).
	HorasDeCortePorOmision = 5
)

// Trabajo es lo que pesa un corte en la cola.
type Trabajo struct {
	Placas, Pasadas, Piezas int
}

// Minutos de máquina del trabajo. Sin las pasadas guardadas (un corte de
// antes), una por pieza más una por placa.
func (t Trabajo) Minutos() float64 {
	placas := max(t.Placas, 1)
	pasadas := t.Pasadas
	if pasadas <= 0 {
		pasadas = t.Piezas + placas
	}
	return minutosPorTrabajo + minutosPorPlaca*float64(placas) + minutosPorPasada*float64(pasadas)
}

// franja es un rango de días con su horario: «Lun a Vie 8:00-16:00».
type franja struct {
	dias         [7]bool // por time.Weekday
	desde, hasta int     // minutos desde las 0
}

// CierreDelTaller es un período de Cierres y feriados (00752), los dos días
// incluidos. CierraA es el horario reducido en minutos (00970); cero, el día
// entero cerrado.
type CierreDelTaller struct {
	Desde, Hasta time.Time
	CierraA      int
}

// Calendario son los días y horas en que corta un taller.
type Calendario struct {
	franjas []franja
	cierres []CierreDelTaller
	jornada int // los minutos del día más largo: el «día completo»
}

// horarioPorOmision es el de las dos sucursales (whatsapp.horarioPorOmision,
// lib/sucursales.ts) si el editado no se entiende.
const horarioPorOmision = "Lun a Vie 8:00-16:00 · Sáb 8:00-12:00"

// El mismo patrón que whatsapp.reTramo y horariosJsonLd (lib/seo.ts).
var reFranja = regexp.MustCompile(`(lun|mar|mie|jue|vie|sab|dom)\s*(?:a|-|y)?\s*(lun|mar|mie|jue|vie|sab|dom)?[^\d]*(\d{1,2})[:.](\d{2})\s*(?:a|-|hasta)\s*(\d{1,2})[:.](\d{2})`)

var diasDelHorario = []string{"lun", "mar", "mie", "jue", "vie", "sab", "dom"}

var sinTildesDelHorario = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u")

func leerFranjas(texto string) []franja {
	var out []franja
	indice := func(d string) int {
		for i, x := range diasDelHorario {
			if x == d {
				return i
			}
		}
		return -1
	}
	for _, g := range reFranja.FindAllStringSubmatch(sinTildesDelHorario.Replace(strings.ToLower(texto)), -1) {
		i1, i2 := indice(g[1]), indice(g[1])
		if g[2] != "" {
			i2 = indice(g[2])
		}
		if i1 < 0 || i2 < i1 {
			continue
		}
		h1, _ := strconv.Atoi(g[3])
		m1, _ := strconv.Atoi(g[4])
		h2, _ := strconv.Atoi(g[5])
		m2, _ := strconv.Atoi(g[6])
		f := franja{desde: h1*60 + m1, hasta: h2*60 + m2}
		if f.hasta <= f.desde {
			continue
		}
		for i := i1; i <= i2; i++ {
			f.dias[time.Weekday((i+1)%7)] = true
		}
		out = append(out, f)
	}
	return out
}

// NuevoCalendario arma el calendario con el horario publicado de la
// sucursal (el de siempre si no se entiende) y sus cierres.
func NuevoCalendario(horario string, cierres []CierreDelTaller) Calendario {
	f := leerFranjas(horario)
	if len(f) == 0 {
		f = leerFranjas(horarioPorOmision)
	}
	c := Calendario{franjas: f, cierres: cierres}
	for _, x := range f {
		c.jornada = max(c.jornada, x.hasta-x.desde)
	}
	return c
}

// Abierto es el horario del día d (desde, hasta en minutos), o false si ese
// día no se corta: fuera del horario, un cierre, o un feriado de fecha fija
// sin un horario cargado para ese día.
func (c Calendario) Abierto(d time.Time) (int, int, bool) {
	d = d.In(zonaArgentina)
	dia := d.Format("2006-01-02")
	reducido := 0
	for _, x := range c.cierres {
		if dia < x.Desde.Format("2006-01-02") || dia > x.Hasta.Format("2006-01-02") {
			continue
		}
		if x.CierraA <= 0 {
			return 0, 0, false
		}
		if reducido == 0 || x.CierraA < reducido {
			reducido = x.CierraA
		}
	}
	if feriadoFijo(d) && reducido == 0 {
		return 0, 0, false
	}
	for _, f := range c.franjas {
		if !f.dias[d.Weekday()] {
			continue
		}
		hasta := f.hasta
		if reducido > 0 && reducido < hasta {
			hasta = reducido
		}
		if hasta <= f.desde {
			return 0, 0, false
		}
		return f.desde, hasta, true
	}
	return 0, 0, false
}

// parteDelDia es qué parte de un día completo se corta el día d: 1 de lunes
// a viernes, 0,5 el sábado de 8 a 12, 0 si cierra.
func (c Calendario) parteDelDia(d time.Time) float64 {
	desde, hasta, ok := c.Abierto(d)
	if !ok || c.jornada <= 0 {
		return 0
	}
	return float64(hasta-desde) / float64(c.jornada)
}

// DiaMedido es lo que se terminó (en minutos de máquina) un día en que
// quedó trabajo esperando.
type DiaMedido struct {
	Dia     time.Time
	Minutos float64
}

// TrabajoHecho es un corte de la ventana del historial: cuándo entró a la
// cola y cuándo se terminó (nil si sigue en la cola).
type TrabajoHecho struct {
	Trabajo
	Entro     time.Time
	Terminado *time.Time
}

// DiasMedidos son los días de la ventana (de `desde` a `hasta`, sin
// incluirlo) en que el taller abrió, terminó algo y al cerrar le quedaba
// trabajo de antes: los que miden lo que puede, no lo que le pidieron.
func DiasMedidos(hechos []TrabajoHecho, desde, hasta time.Time, cal Calendario) []DiaMedido {
	var out []DiaMedido
	d := medianoche(desde)
	fin := medianoche(hasta)
	for i := 0; d.Before(fin) && i < 400; i++ {
		manana := d.AddDate(0, 0, 1)
		if cal.parteDelDia(d) > 0 {
			var terminado, sobra float64
			for _, h := range hechos {
				m := h.Minutos()
				if h.Terminado != nil && !h.Terminado.Before(d) && h.Terminado.Before(manana) {
					terminado += m
				}
				if h.Entro.Before(d) && (h.Terminado == nil || !h.Terminado.Before(manana)) {
					sobra += m
				}
			}
			if terminado > 0 && sobra >= sobraMinima {
				out = append(out, DiaMedido{Dia: d, Minutos: terminado})
			}
		}
		d = manana
	}
	return out
}

// Ritmo son los minutos de máquina que corta el taller en un día completo:
// lo configurado, con el peso de diez días, mezclado con los días medidos.
// Cada día se recorta al doble de lo configurado (una tanda marcada junta
// al final de la semana) y el resultado queda entre la mitad y el doble.
func Ritmo(configurado float64, medidos []DiaMedido, cal Calendario) float64 {
	if configurado <= 0 {
		configurado = HorasDeCortePorOmision * 60
	}
	suma, dias := diasDePeso*configurado, diasDePeso
	for _, m := range medidos {
		parte := cal.parteDelDia(m.Dia)
		if parte <= 0 {
			continue
		}
		suma += math.Min(m.Minutos, 2*configurado*parte)
		dias += parte
	}
	r := suma / dias
	return math.Max(configurado/2, math.Min(2*configurado, r))
}

// DiaEstimado es el día en que se terminan `minutos` de máquina empezando
// ahora: de hoy cuenta lo que queda del horario, y después cada día abierto
// suma su parte del ritmo.
func DiaEstimado(minutos float64, ahora time.Time, cal Calendario, ritmo float64) time.Time {
	a := ahora.In(zonaArgentina)
	minuto := a.Hour()*60 + a.Minute()
	d := medianoche(a)
	pendiente := minutos
	for i := 0; i < 800; i++ {
		if desde, hasta, ok := cal.Abierto(d); ok && cal.jornada > 0 {
			puede := ritmo * float64(hasta-desde) / float64(cal.jornada)
			if i == 0 {
				switch {
				case minuto >= hasta:
					puede = 0
				case minuto > desde:
					puede *= float64(hasta-minuto) / float64(hasta-desde)
				}
			}
			if puede > 0 && pendiente <= puede+1e-9 {
				return d
			}
			pendiente -= puede
		}
		d = d.AddDate(0, 0, 1)
	}
	return d
}

func medianoche(t time.Time) time.Time {
	t = t.In(zonaArgentina)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, zonaArgentina)
}

// porque dice de dónde sale el día, para la ficha: «Hasta este, 4 placas y
// 52 pasadas: 1 h 20 min de máquina. El aserradero corta 5 h por
// día.».
func porque(placas, pasadas int, minutos, ritmo float64) string {
	return fmt.Sprintf("Hasta este, %s y %s: %s de máquina. El aserradero corta %s por día.",
		cuantas(placas, "placa", "placas"), cuantas(pasadas, "pasada", "pasadas"), duracion(minutos), duracion(ritmo))
}

func cuantas(n int, uno, varios string) string {
	if n == 1 {
		return "1 " + uno
	}
	return strconv.Itoa(n) + " " + varios
}

// duracion: «40 min», «2 h», «1 h 20 min», redondeado a 10 minutos.
func duracion(minutos float64) string {
	m := int(math.Round(minutos/10) * 10)
	if m < 10 {
		m = 10
	}
	h, r := m/60, m%60
	switch {
	case h == 0:
		return strconv.Itoa(r) + " min"
	case r == 0:
		return strconv.Itoa(h) + " h"
	}
	return fmt.Sprintf("%d h %d min", h, r)
}

var diasDichos = [...]string{"domingo", "lunes", "martes", "miércoles", "jueves", "viernes", "sábado"}

// DiaDicho es el día estimado como lo dicen las pantallas (cuandoSale de
// lib/cortes/cola.ts), para el PDF: «hoy», «mañana», «el jueves 07/01».
func DiaDicho(aaaammdd string, ahora time.Time) string {
	d, err := time.ParseInLocation("2006-01-02", aaaammdd, zonaArgentina)
	if err != nil {
		return ""
	}
	hoy := medianoche(ahora)
	switch {
	case !d.After(hoy):
		return "hoy"
	case d.Equal(hoy.AddDate(0, 0, 1)):
		return "mañana"
	}
	return "el " + diasDichos[d.Weekday()] + " " + d.Format("02/01")
}
