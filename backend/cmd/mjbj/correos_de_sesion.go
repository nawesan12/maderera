package main

import (
	"mjbj/internal/auth"
	"mjbj/internal/avisos"
	"mjbj/internal/email"
)

// Los correos con un link para entrar: el de ingreso sin contraseña, el de
// confirmar el correo, el de la clave olvidada del personal, la invitación al
// portal de un cliente del panel y el alta del personal. Estaban armados
// adentro de los handlers; acá se pueden renderizar en una prueba
// (salientes_test.go) sin mandar nada.

// correoDeEnlace es el correo del link que pide alguien desde /ingresar
// (tipo auth.Enlace*), con el evento con el que se registra.
func correoDeEnlace(sitio, tipo, nombre, url string) (string, avisos.Correo) {
	evento, asunto := "enlace_ingreso", "Tu link para entrar"
	opciones := email.Opciones{
		Titulo:   "Tu link para entrar",
		Adelanto: "Entrá a tu cuenta sin contraseña.",
		Saludo:   nombre,
		Parrafos: []string{"Tocá el botón para entrar. El link sirve una sola vez y vence en 15 minutos."},
		CTA:      &email.Enlace{Texto: "Entrar a mi cuenta", URL: url},
		Cierre:   "Si no lo pediste vos, ignorá este correo: nadie puede entrar sin abrirlo.",
	}
	if tipo == auth.EnlaceClavePersonal {
		// «¿Te la olvidaste?» de alguien del personal (casos de la
		// dueña, 17): no entra con el link, elige una clave nueva.
		evento, asunto = "clave_personal", "Elegí una contraseña nueva"
		opciones = email.Opciones{
			Titulo:   "Elegí una contraseña nueva",
			Adelanto: "Para volver a entrar al panel de la maderera.",
			Saludo:   nombre,
			Parrafos: []string{"Tocá el botón y elegí una contraseña nueva. La de antes deja de servir. El link sirve una vez y vence en una hora."},
			CTA:      &email.Enlace{Texto: "Elegir mi contraseña", URL: url},
			Cierre:   "Si no lo pediste vos, ignorá este correo: tu contraseña sigue igual.",
		}
	}
	if tipo == auth.EnlaceVerificar {
		evento, asunto = "verificar_correo", "Confirmá tu correo"
		opciones = email.Opciones{
			Titulo:   "Confirmá tu correo",
			Adelanto: "Un toque y tu cuenta queda lista.",
			Saludo:   nombre,
			Parrafos: []string{
				"Tocá el botón para confirmar que este correo es tuyo. Si hiciste pedidos sin cuenta con este mismo correo, pasan a tu cuenta.",
				"El link sirve una sola vez y vence en una semana.",
			},
			CTA:    &email.Enlace{Texto: "Confirmar mi correo", URL: url},
			Cierre: "Si no creaste una cuenta, ignorá este correo: sin abrirlo no pasa nada.",
		}
	}
	html, texto := email.Envolver(sitio, opciones)
	return evento, avisos.Correo{Asunto: asunto, HTML: html, Texto: texto}
}

// correoDeInvitacionAlPortal es la invitación al portal de un cliente del
// panel (M2S1-097): el link de activación.
func correoDeInvitacionAlPortal(sitio, nombre, url string) avisos.Correo {
	html, texto := email.Envolver(sitio, email.Opciones{
		Titulo:   "Tu cuenta en la maderera",
		Adelanto: "Mirá tus pedidos y tu cuenta corriente desde el sitio.",
		Saludo:   nombre,
		Parrafos: []string{"Te abrimos una cuenta para que veas tus pedidos, tus presupuestos y tu cuenta corriente. Tocá el botón para entrar; el link vence en 7 días."},
		CTA:      &email.Enlace{Texto: "Entrar a mi cuenta", URL: url},
	})
	return avisos.Correo{Asunto: "Tu cuenta en la maderera", HTML: html, Texto: texto}
}

// correoDeClaveDelPersonal es el alta del personal sin contraseña
// (recorrido, M4-006): el link para que la elija la persona.
func correoDeClaveDelPersonal(sitio, nombre, url string) avisos.Correo {
	html, texto := email.Envolver(sitio, email.Opciones{
		Titulo:   "Elegí tu contraseña",
		Adelanto: "Tu usuario del panel de la maderera.",
		Saludo:   nombre,
		// Sirve para el alta, la vuelta y el blanqueo: no dice cuál.
		Parrafos: []string{"Para entrar al panel de la maderera, tocá el botón y elegí tu contraseña. El link sirve una vez y vence en 3 días."},
		CTA:      &email.Enlace{Texto: "Elegir mi contraseña", URL: url},
	})
	return avisos.Correo{Asunto: "Elegí tu contraseña", HTML: html, Texto: texto}
}
