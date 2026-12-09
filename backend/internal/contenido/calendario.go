package contenido

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// «Agregar a mi calendario» en la ficha de un evento próximo: un .ics
// (RFC 5545) que abre Google Calendar, el de Apple o Outlook. Las horas van
// en UTC («…Z»): así no hace falta mandar la zona de Buenos Aires con sus
// reglas, y cada calendario la muestra en la hora de quien lo abre.

// ArchivoDeCalendario es el .ics de un evento y su nombre de archivo.
type ArchivoDeCalendario struct {
	Nombre string
	Datos  []byte
}

// CalendarioDeEvento arma el .ics de un evento publicado; nil si no existe o
// no está publicado (un borrador o un cancelado no se agendan).
func (s *Servicio) CalendarioDeEvento(ctx context.Context, slug, sitio string) (*ArchivoDeCalendario, error) {
	f, err := s.q.EventoParaCalendario(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	termina := f.Inicia.Add(2 * time.Hour)
	if f.Termina != nil && f.Termina.After(f.Inicia) {
		termina = *f.Termina
	}
	enlace := strings.TrimRight(sitio, "/") + "/eventos/" + f.Slug
	descripcion := enlace
	if f.Resumen != nil && strings.TrimSpace(*f.Resumen) != "" {
		descripcion = strings.TrimSpace(*f.Resumen) + "\n\n" + enlace
	}
	lineas := []string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//Maderera Juan B. Justo//Eventos//ES",
		"CALSCALE:GREGORIAN",
		"METHOD:PUBLISH",
		"BEGIN:VEVENT",
		"UID:" + f.Slug + "@mjbj.com.ar",
		"DTSTAMP:" + fechaICS(f.UpdatedAt),
		"DTSTART:" + fechaICS(f.Inicia),
		"DTEND:" + fechaICS(termina),
		"SUMMARY:" + escaparICS(f.Titulo),
		"DESCRIPTION:" + escaparICS(descripcion),
		"URL:" + enlace,
	}
	if f.Lugar != nil && strings.TrimSpace(*f.Lugar) != "" {
		lineas = append(lineas, "LOCATION:"+escaparICS(strings.TrimSpace(*f.Lugar)))
	}
	lineas = append(lineas, "END:VEVENT", "END:VCALENDAR")
	var b strings.Builder
	for _, l := range lineas {
		b.WriteString(plegarICS(l))
	}
	return &ArchivoDeCalendario{Nombre: f.Slug + ".ics", Datos: []byte(b.String())}, nil
}

func fechaICS(t time.Time) string { return t.UTC().Format("20060102T150405Z") }

// escaparICS es el escape de un TEXT de RFC 5545: barra, punto y coma, coma
// y los saltos de línea.
func escaparICS(v string) string {
	v = strings.ReplaceAll(v, "\r\n", "\n")
	r := strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\n", `\n`, "\r", "")
	return r.Replace(v)
}

// plegarICS corta una línea en renglones de hasta 75 bytes, sin partir una
// letra con tilde, y cierra cada uno con CRLF (lo pide la norma).
func plegarICS(l string) string {
	var b strings.Builder
	limite := 75
	for len(l) > limite {
		corte := limite
		for corte > 0 && !utf8.RuneStart(l[corte]) {
			corte--
		}
		b.WriteString(l[:corte])
		b.WriteString("\r\n ")
		l = l[corte:]
		limite = 74 // el espacio del renglón que sigue cuenta
	}
	b.WriteString(l)
	b.WriteString("\r\n")
	return b.String()
}
