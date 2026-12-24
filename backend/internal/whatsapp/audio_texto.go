package whatsapp

import (
	"regexp"
	"strconv"
	"strings"
)

// Lo que whisper escribe distinto de como se tipea (audios reales del
// 21/12/2026, transcriptos por el whisper de producción): los números en
// palabras («diez placas de dieciocho»), «por» en vez de «x» («50 por 30»),
// «milímetros», y las siglas deletreadas («eme de efe», «o ese be»). Se pasa
// a como se escribe antes de entenderlo; un texto que no trae nada de eso
// queda igual.

var numerosEnPalabras = map[string]int{
	"uno": 1, "dos": 2, "tres": 3, "cuatro": 4, "cinco": 5, "seis": 6, "siete": 7, "ocho": 8, "nueve": 9,
	"diez": 10, "once": 11, "doce": 12, "trece": 13, "catorce": 14, "quince": 15, "dieciseis": 16,
	"diecisiete": 17, "dieciocho": 18, "diecinueve": 19, "veinte": 20, "veintiuno": 21, "veintidos": 22,
	"veintitres": 23, "veinticuatro": 24, "veinticinco": 25, "veintiseis": 26, "veintisiete": 27,
	"veintiocho": 28, "veintinueve": 29, "treinta": 30, "cuarenta": 40, "cincuenta": 50, "sesenta": 60,
	"setenta": 70, "ochenta": 80, "noventa": 90, "cien": 100,
}

var (
	reNumeroEnPalabras = regexp.MustCompile(`(?i)\b(treinta|cuarenta|cincuenta|sesenta|setenta|ochenta|noventa)\s+y\s+(uno|dos|tres|cuatro|cinco|seis|siete|ocho|nueve)\b|\b([a-z]+)\b`)
	rePorEntreNumeros  = regexp.MustCompile(`(\d)\s+por\s+(\d)`)
	reMilimetros       = regexp.MustCompile(`(?i)\bmil[ií]metros?\b`)
	reCentimetros      = regexp.MustCompile(`(?i)\bcent[ií]metros?\b`)
	reEmeDeEfe         = regexp.MustCompile(`(?i)\be\s?me\s+de\s+e\s?fe\b`)
	reOEseBe           = regexp.MustCompile(`(?i)\bo\s+ese\s+be\b`)
	reDeAudio          = regexp.MustCompile(`(?i)\b(uno|dos|tres|cuatro|cinco|seis|siete|ocho|nueve|diez|once|doce|trece|catorce|quince|diecis[eé]is|diecisiete|dieciocho|diecinueve|veinte|veinti\w+|treinta|cuarenta|cincuenta|sesenta|setenta|ochenta|noventa|cien|mil[ií]metros?|cent[ií]metros?|por|ese|efe)\b`)
)

// Las cantidades que se dicen con palabras (banco del 23/12/2026): «un par
// de bisagras» son dos, «una docena de tirantes» doce, «media docena» seis.
var (
	reUnPar       = regexp.MustCompile(`(?i)\bun par de\b`)
	reMediaDocena = regexp.MustCompile(`(?i)\bmedia docena\b`)
	reDocenas     = regexp.MustCompile(`(?i)\b(?:(\d{1,2}|dos|tres|cuatro|cinco)\s+docenas|(?:una\s+)?docena)\b`)
)

// cantidadesDichas pasa «un par de», «una docena de» y «media docena de» a
// números («la de» queda: «12 de tirantes» es la cantidad del producto).
func cantidadesDichas(t string) string {
	t = reUnPar.ReplaceAllString(t, "2")
	t = reMediaDocena.ReplaceAllString(t, "6")
	return reDocenas.ReplaceAllStringFunc(t, func(m string) string {
		g := reDocenas.FindStringSubmatch(m)
		n := 1
		if g[1] != "" {
			if v, err := strconv.Atoi(g[1]); err == nil {
				n = v
			} else {
				n = numerosEnPalabras[strings.ToLower(g[1])]
			}
		}
		return strconv.Itoa(12 * n)
	})
}

// comoSeEscribe pasa lo dicho en un audio a como se tipea.
func comoSeEscribe(texto string) string {
	texto = cantidadesDichas(texto)
	if !reDeAudio.MatchString(texto) {
		return texto
	}
	t := reEmeDeEfe.ReplaceAllString(texto, "MDF")
	t = reOEseBe.ReplaceAllString(t, "OSB")
	t = reNumeroEnPalabras.ReplaceAllStringFunc(t, func(m string) string {
		g := reNumeroEnPalabras.FindStringSubmatch(m)
		if g[1] != "" {
			return strconv.Itoa(numerosEnPalabras[strings.ToLower(g[1])] + numerosEnPalabras[strings.ToLower(g[2])])
		}
		if n, ok := numerosEnPalabras[sinTildes(strings.ToLower(g[3]))]; ok {
			return strconv.Itoa(n)
		}
		return m
	})
	// «veintiséis», «dieciséis» llevan tilde: \b no las toma enteras con
	// [a-z]; se prueban sin tildes.
	for _, w := range []string{"dieciséis", "veintidós", "veintitrés", "veintiséis"} {
		t = regexp.MustCompile(`(?i)\b`+w).ReplaceAllString(t, strconv.Itoa(numerosEnPalabras[sinTildes(w)]))
	}
	t = reMilimetros.ReplaceAllString(t, "mm")
	t = reCentimetros.ReplaceAllString(t, "cm")
	return rePorEntreNumeros.ReplaceAllString(t, "${1}x${2}")
}
