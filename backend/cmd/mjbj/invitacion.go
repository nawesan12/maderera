package main

import (
	"strings"
	"unicode"

	"mjbj/internal/avisos"
	"mjbj/internal/email"
	"mjbj/internal/portal"
)

// correoDeInvitacion es el correo a quien el titular invitó a su cuenta.
//
// El nombre de quien invita y el de la cuenta son texto libre de usuarios:
// Envolver los escapa (revisión de seguridad, 22/12/2026: iban crudos en
// los párrafos y el cierre, y una cuenta nueva podía mandar un correo de la
// maderera con el enlace o el formulario que quisiera). En el asunto, que
// no es HTML, se les sacan los caracteres de control.
//
// La invitación no da acceso hasta que la persona toca el botón (la acepta:
// portal.Invitar y auth.UsarEnlace), así que «ignorá este correo» es cierto.
func correoDeInvitacion(sitio string, inv portal.Invitacion) avisos.Correo {
	quien, cuenta := enUnRenglon(inv.InvitadoPor), enUnRenglon(inv.Cuenta)
	url := strings.TrimSuffix(sitio, "/") + "/entrar/" + inv.Token
	// El titular que es una persona tiene la cuenta a su nombre: decía
	// «Carlos Carpintero te invitó a la cuenta de Carlos Carpintero» (la
	// tienda encendida, 26/12/2026).
	laCuenta, susPedidos := "la cuenta de "+cuenta, "los pedidos de "+cuenta
	if strings.EqualFold(quien, cuenta) {
		laCuenta, susPedidos = "su cuenta", "sus pedidos"
	}
	asunto := quien + " te invitó a " + laCuenta + " en Maderera Juan B. Justo"
	html, texto := email.Envolver(sitio, email.Opciones{
		Titulo:   asunto,
		Adelanto: "Aceptá la invitación para seguir " + susPedidos + ".",
		Saludo:   inv.Nombre,
		Parrafos: []string{
			quien + " te invitó a sumarte a " + laCuenta + " en la maderera. Si aceptás, vas a ver sus pedidos y lo que te haya dejado hacer.",
			"Tocá el botón para aceptar y entrar: hasta que no lo toques no quedás sumado a la cuenta. El link sirve una sola vez y vence en 7 días; después entrás con «Mandame un link» y este correo.",
		},
		CTA:    &email.Enlace{Texto: "Aceptar y entrar", URL: url},
		Cierre: "Si no conocés a " + quien + ", ignorá este correo: sin tocar el botón no pasa nada.",
	})
	return avisos.Correo{Asunto: asunto, HTML: html, Texto: texto}
}

// enUnRenglon junta los espacios y saca los caracteres de control: un salto
// de línea en un nombre no tiene que llegar al asunto del correo.
func enUnRenglon(s string) string {
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
}
