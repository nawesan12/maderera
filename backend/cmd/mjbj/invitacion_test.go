package main

import (
	"strings"
	"testing"

	"mjbj/internal/portal"
)

// Quien invita a su propia cuenta no se nombra dos veces (la tienda
// encendida, 26/12/2026).
func TestInvitacionASuPropiaCuenta(t *testing.T) {
	c := correoDeInvitacion("https://mjbj.com.ar", portal.Invitacion{Nombre: "Pedro", InvitadoPor: "Carlos Carpintero", Cuenta: "Carlos Carpintero", Token: "x"})
	if c.Asunto != "Carlos Carpintero te invitó a su cuenta en Maderera Juan B. Justo" {
		t.Errorf("asunto: %q", c.Asunto)
	}
	c = correoDeInvitacion("https://mjbj.com.ar", portal.Invitacion{Nombre: "Pedro", InvitadoPor: "Carlos", Cuenta: "Carpintería CC", Token: "x"})
	if c.Asunto != "Carlos te invitó a la cuenta de Carpintería CC en Maderera Juan B. Justo" {
		t.Errorf("asunto: %q", c.Asunto)
	}
}

// El nombre de quien invita y el de la cuenta son texto libre: en el correo
// van escapados y el asunto sale en un renglón (revisión de seguridad,
// 22/12/2026). Y el correo no promete acceso: hay que aceptar.
func TestCorreoDeInvitacionEscapaLosNombres(t *testing.T) {
	c := correoDeInvitacion("https://mjbj.com.ar/", portal.Invitacion{
		Correo: "ana@prueba.test", Nombre: "Ana",
		InvitadoPor: "<a href=\"https://malo.test\">Banco</a>\r\nBcc: todos@malo.test",
		Cuenta:      "<img src=x onerror=alert(1)>",
		Token:       "abc",
	})
	for _, crudo := range []string{"<a href=\"https://malo", "<img", "onerror=alert(1)>"} {
		if strings.Contains(c.HTML, crudo) {
			t.Errorf("el HTML lleva %q sin escapar", crudo)
		}
	}
	if strings.ContainsAny(c.Asunto, "\r\n") {
		t.Errorf("el asunto tiene saltos de línea: %q", c.Asunto)
	}
	if !strings.Contains(c.HTML, "https://mjbj.com.ar/entrar/abc") || !strings.Contains(c.HTML, "Aceptar y entrar") {
		t.Error("falta el botón para aceptar")
	}
	if strings.Contains(c.Asunto+c.Texto, "te dio acceso") {
		t.Errorf("el correo dice que ya tiene acceso: %q", c.Asunto)
	}
}
