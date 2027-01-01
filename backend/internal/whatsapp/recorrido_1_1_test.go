package whatsapp

import (
	"testing"
	"time"
)

// Recorrido del bot, 1/1/2027: las partes de la placa como las escribe la
// gente, sin decir «placa», y el sentido del corte.
func TestFraccionSinDecirPlaca(t *testing.T) {
	casos := map[string]string{
		"cuanto sale 2/3 de melamina blanca 18?": "2/3",
		"3/4 de mdf de 15 porfa":                 "3/4",
		"cuanto sale medio fenolico de 15?":      "1/2",
		"necesito media de aglomerado 18":        "1/2",
		"la quiero a mitad, melamina roble":      "1/2",
		"cortamela por la mitad":                 "1/2",
		"media placa de mdf":                     "1/2",
		"un tercio de fenolico":                  "1/3",
		// En plural, con el número: tantas partes.
		"2 medias placas de melamina blanca 18": "1/2",
		"2 medias de fenolico 18":               "1/2",
		"quiero 3 tercios de mdf de 15":         "1/3",
		"2 cuartos de melamina blanca 18":       "1/4",
		"dos tercios de placa de mdf":           "2/3",
		"tres cuartos de melamina":              "3/4",
		// No son partes de placa.
		"quiero 3 placas y media de mdf de 18": "",
		"tirante de media":                     "",
		"machimbre 1/2 x 4":                    "",
		"clavos de 2 1/2":                      "",
		"paso a medio dia":                     "",
	}
	for frase, quiere := range casos {
		if got := fraccionPedida(frase); got != quiere {
			t.Errorf("fraccionPedida(%q) = %q, quería %q", frase, got, quiere)
		}
	}
}

func TestSentidoDeLaFraccion(t *testing.T) {
	casos := []struct{ f, texto, quiere string }{
		{"1/4", "un cuarto de melamina en cruz", "1/4-cruz"},
		{"1/4", "un cuarto de melamina", "1/4-largo"},
		{"1/3", "un tercio de mdf al ancho", "1/3-ancho"},
		{"1/2", "media placa a lo ancho", "media_ancho"},
		{"1/2", "media placa", "media_largo"},
		// Los tres cuartos no se cortan en cruz: a lo largo.
		{"3/4", "tres cuartos en cruz", "3/4-largo"},
	}
	for _, c := range casos {
		p := presentacionDeFraccion(c.f, c.texto)
		if p == nil || *p != c.quiere {
			t.Errorf("presentacionDeFraccion(%q, %q) = %v, quería %q", c.f, c.texto, p, c.quiere)
		}
	}
}

// Un feriado nacional de fecha fija cierra aunque no esté cargado en
// «Cierres y feriados»: la madrugada del 1/1 no abre «hoy a las 8».
func TestFeriadoFijoCierra(t *testing.T) {
	ss := append([]Sucursal(nil), Sucursales...)
	for _, c := range []struct {
		ahora  time.Time
		quiere string
	}{
		{time.Date(2027, 1, 1, 2, 56, 0, 0, argentina), "mañana a las 8"},
		{time.Date(2026, 12, 8, 10, 0, 0, 0, argentina), "mañana a las 8"},
		{time.Date(2026, 12, 24, 20, 0, 0, 0, argentina), "el sábado a las 8"},
	} {
		if abiertoEn(c.ahora, ss) {
			t.Errorf("%v: abierto un feriado", c.ahora)
		}
		if got := proximaAperturaEn(c.ahora, ss); got != c.quiere {
			t.Errorf("%v: %q, quería %q", c.ahora, got, c.quiere)
		}
	}
}
