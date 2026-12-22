package whatsapp

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"mjbj/internal/asistente"
)

// Las sucursales y su horario como los publica el sitio (17/12/2026: la
// clienta edita la dirección, el teléfono y el horario desde el panel, en
// textos_del_sitio con las claves `sucursal.<slug>.<campo>`). El bot los
// tenía fijos: con el horario cambiado decía el de antes, y «ahora estamos
// cerrados» salía a una hora en que estaba abierto.

// horarioPorOmision es el de las dos sucursales si el editado no se entiende.
const horarioPorOmision = "Lun a Vie 8:00-16:00 · Sáb 8:00-12:00"

// tramo es un rango de días con su horario: «Lun a Vie 8:00-16:00».
type tramo struct {
	dias         [7]bool // por time.Weekday
	desde, hasta int     // minutos desde las 0
}

// El mismo patrón que horariosJsonLd (lib/seo.ts), que traduce el horario
// editado para Google: «lun a vie 8:00-16:00» y «sab 8:00-12:00».
var reTramo = regexp.MustCompile(`(lun|mar|mie|jue|vie|sab|dom)\s*(?:a|-|y)?\s*(lun|mar|mie|jue|vie|sab|dom)?[^\d]*(\d{1,2})[:.](\d{2})\s*(?:a|-|hasta)\s*(\d{1,2})[:.](\d{2})`)

var ordenDias = []string{"lun", "mar", "mie", "jue", "vie", "sab", "dom"}

// diaDe pasa el índice de ordenDias a time.Weekday.
func diaDe(i int) time.Weekday { return time.Weekday((i + 1) % 7) }

// leerHorario entiende el horario escrito; vacío si no se entiende nada.
func leerHorario(texto string) []tramo {
	var out []tramo
	// Sin tildes y en minúscula, pero con los «:» de las horas (Normalizar
	// los borra).
	t := sinTildes(strings.ToLower(texto))
	for _, g := range reTramo.FindAllStringSubmatch(t, -1) {
		iDesde := indiceDia(g[1])
		iHasta := iDesde
		if g[2] != "" {
			iHasta = indiceDia(g[2])
		}
		if iDesde < 0 || iHasta < iDesde {
			continue
		}
		h1, _ := strconv.Atoi(g[3])
		m1, _ := strconv.Atoi(g[4])
		h2, _ := strconv.Atoi(g[5])
		m2, _ := strconv.Atoi(g[6])
		t := tramo{desde: h1*60 + m1, hasta: h2*60 + m2}
		if t.hasta <= t.desde {
			continue
		}
		for i := iDesde; i <= iHasta; i++ {
			t.dias[diaDe(i)] = true
		}
		out = append(out, t)
	}
	return out
}

func indiceDia(d string) int {
	for i, x := range ordenDias {
		if x == d {
			return i
		}
	}
	return -1
}

// horarioDe es el horario de una sucursal; si el editado no se entiende, el
// de siempre (mejor eso que decir que está cerrada todo el día).
func horarioDe(s Sucursal) []tramo {
	if t := leerHorario(s.Horario); len(t) > 0 {
		return t
	}
	return leerHorario(horarioPorOmision)
}

// delDia es el horario de un día (desde, hasta), o false si cierra.
func delDia(ts []tramo, d time.Weekday) (int, int, bool) {
	for _, t := range ts {
		if t.dias[d] {
			return t.desde, t.hasta, true
		}
	}
	return 0, 0, false
}

// abiertoEn: alguna sucursal está abierta a esa hora.
func abiertoEn(t time.Time, ss []Sucursal) bool {
	t = t.In(argentina)
	minuto := t.Hour()*60 + t.Minute()
	for _, s := range ss {
		if desde, hasta, ok := horarioDelDia(s, t); ok && minuto >= desde && minuto < hasta {
			return true
		}
	}
	return false
}

// aperturaSiguienteEn es el instante en que abre la primera sucursal y en
// cuántos días; cero si ya hay una abierta.
func aperturaSiguienteEn(t time.Time, ss []Sucursal) (time.Time, int) {
	t = t.In(argentina)
	if abiertoEn(t, ss) {
		return time.Time{}, 0
	}
	var mejor time.Time
	dias := 0
	// Con un cierre cargado (vacaciones) la próxima apertura puede estar
	// semanas adelante: se mira hasta tres meses.
	for d := 0; d < 100; d++ {
		dia := t.AddDate(0, 0, d)
		for _, s := range ss {
			desde, _, ok := horarioDelDia(s, dia)
			if !ok {
				continue
			}
			a := time.Date(dia.Year(), dia.Month(), dia.Day(), desde/60, desde%60, 0, 0, argentina)
			if a.After(t) && (mejor.IsZero() || a.Before(mejor)) {
				mejor, dias = a, d
			}
		}
		if !mejor.IsZero() {
			break
		}
	}
	return mejor, dias
}

// proximaAperturaEn dice cuándo abre, si ahora está cerrado: «hoy a las 8»,
// «mañana a las 7:30», «el lunes a las 8». Vacío si está abierto.
func proximaAperturaEn(t time.Time, ss []Sucursal) string {
	a, d := aperturaSiguienteEn(t, ss)
	if a.IsZero() {
		return ""
	}
	hora := "a las " + horaDicha(a.Hour()*60+a.Minute())
	switch d {
	case 0:
		return "hoy " + hora
	case 1:
		return "mañana " + hora
	}
	if d >= 7 {
		// Pasada la semana el día solo no alcanza: «el lunes 4/1».
		return fechaDicha(a) + " " + hora
	}
	return "el " + nombreDelDia(a.Weekday()) + " " + hora
}

func nombreDelDia(d time.Weekday) string {
	return [...]string{"domingo", "lunes", "martes", "miércoles", "jueves", "viernes", "sábado"}[d]
}

// horaDicha: «8», «7:30», «16».
func horaDicha(minutos int) string {
	if minutos%60 == 0 {
		return strconv.Itoa(minutos / 60)
	}
	return fmt.Sprintf("%d:%02d", minutos/60, minutos%60)
}

// respuestaDelDiaEn es la primera línea de la respuesta al horario cuando
// preguntaron por un día: «El domingo cerramos.», «El sábado abrimos de 8 a
// 13.». Si las sucursales tienen horarios distintos ese día, va cada una.
func respuestaDelDiaEn(texto string, ss []Sucursal) string {
	g := reDia.FindStringSubmatch(asistente.Normalizar(texto))
	if g == nil {
		return ""
	}
	dicho := strings.TrimSuffix(g[1], "s")
	if dicho == "feriado" {
		return "Los feriados cerramos."
	}
	dia := map[string]time.Weekday{"domingo": time.Sunday, "lune": time.Monday, "lunes": time.Monday, "marte": time.Tuesday,
		"martes": time.Tuesday, "miercole": time.Wednesday, "miercoles": time.Wednesday, "jueve": time.Thursday, "jueves": time.Thursday,
		"vierne": time.Friday, "viernes": time.Friday, "sabado": time.Saturday}[dicho]
	return respuestaParaDia(dia, ss)
}

var (
	// reAhoraHoy: pregunta si está abierto ahora o qué horario tiene hoy.
	reAhoraHoy = regexp.MustCompile(`\b(ahora|hoy|en este momento|ahorita|abiertos|abierto|abierta)\b`)
	// reManana: «¿abren mañana?»; «a la mañana» es la hora, no el día.
	reManana   = regexp.MustCompile(`\bmanana\b`)
	reDeManana = regexp.MustCompile(`\b(?:a la|por la|de la|las|la|de) manana\b`)
)

// respuestaDeAhora es la primera línea a «¿están abiertos?», «¿hasta qué
// hora abren hoy?»: si está abierto, hasta cuándo; si no, cuándo abre. Con
// otro día nombrado («¿abren los sábados?») no va.
func respuestaDeAhora(texto string, ahora time.Time, ss []Sucursal) string {
	t := asistente.Normalizar(texto)
	if ahora.IsZero() || !reAhoraHoy.MatchString(t) {
		return ""
	}
	if reDia.MatchString(t) && !strings.Contains(t, "hoy") {
		return ""
	}
	a := ahora.In(argentina)
	if !abiertoEn(a, ss) {
		return "Ahora estamos cerrados: abrimos " + proximaAperturaEn(a, ss) + "."
	}
	minuto, hasta := a.Hour()*60+a.Minute(), 0
	for _, s := range ss {
		if desde, h, ok := horarioDelDia(s, a); ok && minuto >= desde && minuto < h && h > hasta {
			hasta = h
		}
	}
	return "Sí, ahora estamos abiertos hasta las " + horaDicha(hasta) + "."
}

// respuestaDeManana es la del día de mañana: «¿a qué hora abren mañana?».
func respuestaDeManana(texto string, ahora time.Time, ss []Sucursal) string {
	t := asistente.Normalizar(texto)
	// «paso mañana a la mañana»: una «mañana» es el día y la otra, la hora.
	dias := len(reManana.FindAllString(t, -1)) - len(reDeManana.FindAllString(t, -1))
	if ahora.IsZero() || dias < 1 || reDia.MatchString(t) {
		return ""
	}
	return respuestaParaDia(ahora.In(argentina).AddDate(0, 0, 1).Weekday(), ss)
}

// respuestaParaDia es el horario de un día de la semana.
func respuestaParaDia(dia time.Weekday, ss []Sucursal) string {
	type deUna struct {
		nombre       string
		desde, hasta int
		abre         bool
	}
	var cada []deUna
	iguales := true
	for i, s := range ss {
		desde, hasta, ok := delDia(horarioDe(s), dia)
		cada = append(cada, deUna{s.Nombre, desde, hasta, ok})
		if i > 0 && (cada[i].abre != cada[0].abre || cada[i].desde != cada[0].desde || cada[i].hasta != cada[0].hasta) {
			iguales = false
		}
	}
	if len(cada) == 0 {
		return ""
	}
	if iguales {
		c := cada[0]
		if !c.abre {
			return "El " + nombreDelDia(dia) + " cerramos."
		}
		if dia >= time.Monday && dia <= time.Friday && deLunesAViernes(ss, c.desde, c.hasta) {
			return fmt.Sprintf("De lunes a viernes abrimos de %s a %s.", horaDicha(c.desde), horaDicha(c.hasta))
		}
		return fmt.Sprintf("El %s abrimos de %s a %s.", nombreDelDia(dia), horaDicha(c.desde), horaDicha(c.hasta))
	}
	var partes []string
	for _, c := range cada {
		if c.abre {
			partes = append(partes, fmt.Sprintf("%s abre de %s a %s", conArticulo(c.nombre), horaDicha(c.desde), horaDicha(c.hasta)))
		} else {
			partes = append(partes, conArticulo(c.nombre)+" cierra")
		}
	}
	return "El " + nombreDelDia(dia) + " " + strings.Join(partes, " y ") + "."
}

// deLunesAViernes: todas abren igual de lunes a viernes.
func deLunesAViernes(ss []Sucursal, desde, hasta int) bool {
	for _, s := range ss {
		for d := time.Monday; d <= time.Friday; d++ {
			if a, b, ok := delDia(horarioDe(s), d); !ok || a != desde || b != hasta {
				return false
			}
		}
	}
	return true
}

// sucursalesDelBot son las sucursales con lo que la clienta editó en el
// panel (lib/sitio/sucursales.ts, conLoEditado): el nombre, la dirección, el
// teléfono y el horario. Sin nada editado, o si la base falla, las de siempre.
func (s *Servicio) sucursalesDelBot(ctx context.Context) []Sucursal {
	out := make([]Sucursal, len(Sucursales))
	copy(out, Sucursales)
	filas, err := s.pool.Query(ctx, `select clave, valor from textos_del_sitio where clave like 'sucursal.%'`)
	if err != nil {
		s.log.Warn("whatsapp: no se pudieron leer las sucursales editadas", "error", err)
		return out
	}
	defer filas.Close()
	for filas.Next() {
		var clave, valor string
		if filas.Scan(&clave, &valor) != nil || strings.TrimSpace(valor) == "" {
			continue
		}
		partes := strings.SplitN(clave, ".", 3)
		if len(partes) != 3 {
			continue
		}
		for i := range out {
			if out[i].Slug != partes[1] {
				continue
			}
			switch partes[2] {
			case "nombre":
				out[i].Nombre = valor
			case "direccion":
				out[i].Direccion = valor
			case "telefono":
				out[i].Telefono = valor
			case "horario":
				out[i].Horario = valor
			}
		}
	}
	filas.Close()
	s.cargarCierres(ctx, out)
	return out
}
