package whatsapp

import (
	"context"
	"regexp"
	"strings"

	"mjbj/internal/asistente"
	"mjbj/internal/cuit"
	"mjbj/internal/fiscal"
)

// «Factura A por WhatsApp» (casos, 31): el cliente pide el precio —por
// escrito o por audio, que llega transcripto— y después manda su CUIT para
// la factura A. El bot lo valida (el dígito verificador), toma la condición
// frente al IVA si la dice, y lo deja anotado en el presupuesto que armó y en
// la ficha del cliente si todavía no tenía. Una persona sigue por este mismo
// número: la factura la hace quien cobra, con los datos ya cargados.

// DatosFiscalesBot es lo que dijo el cliente para su factura.
type DatosFiscalesBot struct {
	Cuit string
	// Condicion es la de customers.condicion_iva, o vacía si no la dijo.
	Condicion string
}

// reCuitEnTexto son once dígitos con o sin guiones, puntos o espacios en los
// lugares del CUIT: «30-71234567-1», «30712345671», «30 71234567 1».
var reCuitEnTexto = regexp.MustCompile(`(?:^|[^\d])(\d{2})[-. ]?(\d{8})[-. ]?(\d)(?:[^\d]|$)`)

// cuitEnTexto devuelve el CUIT (once dígitos) y si es válido; vacío si el
// texto no trae nada con forma de CUIT. Un teléfono no tiene la forma (el
// prefijo de un CUIT es 20, 23, 24, 27, 30, 33 o 34).
func cuitEnTexto(texto string) (string, bool) {
	// Dictado en un audio sale partido: «mi cuit es 30, 71, 2, 3, 4, 5, 6,
	// 7, 1». Si después de «cuit» hay once dígitos, son el CUIT.
	if loc := reDiceCuit.FindStringIndex(asistente.Corregir(asistente.Normalizar(texto))); loc != nil {
		t := asistente.Corregir(asistente.Normalizar(texto))[loc[1]:]
		if d := soloDigitos(t); len(d) == 11 && !reCuitEnTexto.MatchString(t) {
			switch d[:2] {
			case "20", "23", "24", "25", "26", "27", "30", "33", "34":
				return d, cuit.Valido(d)
			}
		}
	}
	for _, m := range reCuitEnTexto.FindAllStringSubmatch(texto, -1) {
		d := m[1] + m[2] + m[3]
		switch d[:2] {
		case "20", "23", "24", "25", "26", "27", "30", "33", "34":
			return d, cuit.Valido(d)
		}
	}
	return "", false
}

var reDiceCuit = regexp.MustCompile(`\b(?:cuit|cuil)\b`)

// condicionDicha es la condición frente al IVA que nombra el texto.
func condicionDicha(texto string) string {
	t := asistente.Normalizar(texto)
	switch {
	case regexp.MustCompile(`\b(responsable inscript[oa]|resp\.? insc|r\.? ?i\.?)\b`).MatchString(t):
		return "responsable_inscripto"
	case strings.Contains(t, "monotribut"):
		return "monotributista"
	case strings.Contains(t, "exent"):
		return "exento"
	case strings.Contains(t, "consumidor final"):
		return "consumidor_final"
	}
	return ""
}

var nombreDeCondicion = map[string]string{
	"responsable_inscripto": "responsable inscripto",
	"monotributista":        "monotributista",
	"exento":                "exento",
	"consumidor_final":      "consumidor final",
}

// letraDe es la letra de la factura que le corresponde a la condición, con
// la regla de siempre (fiscal.LetraQueCorresponde: la maderera es
// responsable inscripta).
func letraDe(condicion string) string {
	if strings.HasPrefix(fiscal.LetraQueCorresponde(fiscal.ResponsableInscripto, condicion), "A") {
		return "A"
	}
	return "B"
}

// responderFiscal es la respuesta a un mensaje con un CUIT, o nil si el
// texto no trae ninguno.
func responderFiscal(texto string, est EstadoBot) *RespuestaBot {
	c, valido := cuitEnTexto(texto)
	if c == "" {
		return nil
	}
	// «¿Me hacen factura A?» / «CUIT 30-…» en la misma ráfaga: la pregunta
	// por el CUIT ya está contestada.
	r := RespuestaBot{Entendio: asistente.Factura, Estado: EstadoBot{Consulta: est.Consulta}, CompletaPendiente: true}
	if !valido {
		r.Texto = "El CUIT " + cuit.FormatearLargo(c) + " no da: revisalo, son 11 números (el último es el verificador)."
		return &r
	}
	cond := condicionDicha(texto)
	r.DatosFiscales = &DatosFiscalesBot{Cuit: cuit.FormatearLargo(c), Condicion: cond}
	if cond == "" {
		r.Texto = "Anotado el CUIT " + cuit.FormatearLargo(c) + ". ¿Sos responsable inscripto o monotributista? Una persona lo revisa y te confirma por acá."
		r.Motivo = "Factura: CUIT " + cuit.FormatearLargo(c) + ", falta la condición frente al IVA."
		return &r
	}
	r.Texto = "Anotado: CUIT " + cuit.FormatearLargo(c) + ", " + nombreDeCondicion[cond] + ". La factura sale " + letraDe(cond) +
		" con esos datos. Una persona lo revisa y te confirma por acá."
	r.Motivo = "Factura " + letraDe(cond) + ": CUIT " + cuit.FormatearLargo(c) + ", " + nombreDeCondicion[cond] + "."
	return &r
}

// nota es cómo queda anotado: «Factura A: CUIT 30-…, responsable inscripto».
func (df DatosFiscalesBot) nota() string {
	if df.Condicion != "" {
		return "Factura " + letraDe(df.Condicion) + ": CUIT " + df.Cuit + ", " + nombreDeCondicion[df.Condicion]
	}
	return "Factura: CUIT " + df.Cuit
}

// conElCarrito: mandó el CUIT con el carrito abierto (banco del 23/12/2026:
// el pase a una persona cortaba la compra y el bot ya no contestaba). Se
// anota en el carrito, va al pedido y el carrito sigue: la factura la hace
// quien cobra, con los datos en el pedido.
func (df DatosFiscalesBot) conElCarrito(c *CarritoBot) string {
	c.Factura, c.Cuit, c.ConCondicion = df.nota(), df.Cuit, df.Condicion != ""
	if df.Condicion == "" {
		return "Anotado el CUIT " + df.Cuit + " para la factura: va con el pedido. ¿Sos responsable inscripto o monotributista?"
	}
	return "Anotado: CUIT " + df.Cuit + ", " + nombreDeCondicion[df.Condicion] + ". Va con el pedido y la factura sale " + letraDe(df.Condicion) + "."
}

// anotarDatosFiscales deja el CUIT en el presupuesto del bot de esta
// conversación (el último, en revisión o mandado) y, si la conversación
// tiene ficha y la ficha todavía no tiene CUIT, en la ficha: la factura toma
// la letra de ahí. Una ficha con CUIT no se pisa: lo resuelve una persona.
func (s *Servicio) anotarDatosFiscales(ctx context.Context, convID, waJid string, df DatosFiscalesBot) error {
	nota := df.nota()
	tel := ""
	if n := soloDigitos(WaIdDeJid(waJid)); len(n) >= 10 && len(n) <= 15 {
		tel = "+" + n
	}
	if _, err := s.pool.Exec(ctx, `
		update quotes set notas = trim(both from coalesce(notas, '') || E'\n' || $3), updated_at = now()
		where id = (select q.id from quotes q
		            where q.origen = 'whatsapp' and q.estado in ('revision', 'pendiente', 'enviado')
		              and q.created_at > now() - interval '15 days'
		              and (q.customer_id = (select customer_id from whatsapp_conversaciones where id = $1)
		                   or ($2 <> '' and q.contacto_telefono = $2))
		            order by q.created_at desc limit 1)
		  and position($3 in coalesce(notas, '')) = 0`, convID, tel, nota); err != nil {
		return err
	}
	if df.Condicion == "" {
		return nil
	}
	_, err := s.pool.Exec(ctx, `
		update customers c set cuit = $2, condicion_iva = $3::condicion_iva, updated_at = now()
		from whatsapp_conversaciones w
		where w.id = $1 and c.id = w.customer_id and coalesce(trim(c.cuit), '') = ''`, convID, df.Cuit, df.Condicion)
	return err
}
