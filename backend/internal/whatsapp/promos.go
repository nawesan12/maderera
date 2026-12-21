package whatsapp

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"mjbj/internal/asistente"
)

// Las promociones bancarias en el bot (banco de conversaciones, 21/12/2026).
// «¿Hay promo con el Provincia?» se contestaba con la lista de medios de
// pago, y la promo cargada en Tienda y contenido › Promociones no salía. Se
// dicen las vigentes y las que empiezan en la semana, con sus fechas; sin
// ninguna, que ahora no hay. Lo que dice cada una lo carga la clienta: el
// bot no inventa porcentajes ni bancos.

// PromoBot es una promoción bancaria cargada.
type PromoBot struct {
	Medio, Titulo, Detalle, Dias string
	// Desde y Hasta son la vigencia; cero, sin límite.
	Desde, Hasta time.Time
}

// rePromo: pregunta por una promoción, un reintegro o las cuotas sin
// interés. «Banco» solo no: un banco de carpintero es un mueble.
var rePromo = regexp.MustCompile(`\b(promo|promos|promocion|promociones|reintegro|reintegros|bancari[oa]s?|cuotas sin interes|sin interes|con (?:el )?banco|banco (?:nacion|provincia|galicia|santander|macro|frances|bbva|hsbc|ciudad|patagonia|credicoop|supervielle|icbc|hipotecario|comafi|columbia)|naranja|con modo|pagando con modo)\b`)

func preguntaPromo(texto string) bool {
	return rePromo.MatchString(asistente.Corregir(asistente.Normalizar(texto)))
}

// textoDePromos es la respuesta a «¿hay promos?»: las cargadas, o que no hay
// y cómo se puede pagar.
func textoDePromos(ps []PromoBot, ahora time.Time) string {
	if len(ps) == 0 {
		return "Ahora no tenemos promociones bancarias vigentes.\n\n" + textoPagos
	}
	var b strings.Builder
	b.WriteString("Las promociones bancarias:")
	for _, p := range ps {
		fmt.Fprintf(&b, "\n\n*%s* — %s", strings.TrimSpace(p.Medio), strings.TrimSpace(p.Titulo))
		if d := strings.TrimSpace(p.Detalle); d != "" {
			b.WriteString(". " + d)
		}
		if d := strings.TrimSpace(p.Dias); d != "" {
			b.WriteString("\n" + d)
		}
		var cuando []string
		if !p.Desde.IsZero() && p.Desde.After(ahora) {
			cuando = append(cuando, "desde "+fechaDicha(p.Desde.In(argentina)))
		}
		if !p.Hasta.IsZero() {
			cuando = append(cuando, "hasta "+fechaDicha(p.Hasta.In(argentina)))
		}
		if len(cuando) > 0 {
			c := strings.Join(cuando, " ")
			b.WriteString("\n" + strings.ToUpper(c[:1]) + c[1:])
		}
	}
	return b.String()
}

// promosDelBot son las promociones activas que no vencieron y las que
// empiezan en la semana, en el orden del panel.
func (s *Servicio) promosDelBot(ctx context.Context) []PromoBot {
	ahora := s.ahora()
	filas, err := s.pool.Query(ctx, `select medio, titulo, detalle, dias, vigencia_desde, vigencia_hasta from bank_promotions
		where activo and (vigencia_hasta is null or vigencia_hasta >= $1) and (vigencia_desde is null or vigencia_desde <= $1 + interval '7 days')
		order by orden, created_at limit 6`, ahora)
	if err != nil {
		s.log.Warn("whatsapp: no se pudieron leer las promociones", "error", err)
		return nil
	}
	defer filas.Close()
	out := []PromoBot{}
	for filas.Next() {
		var p PromoBot
		var desde, hasta *time.Time
		if err := filas.Scan(&p.Medio, &p.Titulo, &p.Detalle, &p.Dias, &desde, &hasta); err != nil {
			s.log.Warn("whatsapp: no se pudieron leer las promociones", "error", err)
			return nil
		}
		if desde != nil {
			p.Desde = *desde
		}
		if hasta != nil {
			p.Hasta = *hasta
		}
		out = append(out, p)
	}
	if filas.Err() != nil {
		return nil
	}
	return out
}
