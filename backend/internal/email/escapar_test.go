package email

import (
	"strings"
	"testing"
)

// Todo lo que es texto en Opciones se escapa; solo ParrafosHTML va crudo
// (revisión de seguridad, 22/12/2026: los párrafos y el cierre iban crudos y
// el correo de invitación metía ahí el nombre que escribe cualquier usuario).
func TestEnvolverEscapaElTexto(t *testing.T) {
	malo := `<a href="https://malo.test">Entrá acá</a><img src=x onerror=alert(1)>`
	html, texto := Envolver("https://mjbj.com.ar", Opciones{
		Titulo: malo, Adelanto: malo, Saludo: malo,
		Parrafos:     []string{malo, "Fulano & Cía"},
		ParrafosHTML: []HTML{"<strong>Propio</strong>"},
		Datos:        []Bloque{{Etiqueta: malo, Valor: malo}},
		Lineas:       []LineaCorreo{{Descripcion: malo, Cantidad: "1"}},
		CTA:          &Enlace{Texto: malo, URL: "https://mjbj.com.ar/x"},
		Cierre:       malo,
		Tabla:        &Tabla{Columnas: []string{malo}, Filas: [][]string{{malo}}},
	})
	for _, crudo := range []string{"<a href=\"https://malo", "<img", "onerror=alert(1)>"} {
		if strings.Contains(html, crudo) {
			t.Errorf("el HTML lleva %q sin escapar", crudo)
		}
	}
	if n := strings.Count(html, "&lt;a href=&quot;https://malo.test&quot;&gt;"); n < 9 {
		t.Errorf("el texto escapado aparece %d veces, tendría que estar en cada campo", n)
	}
	if !strings.Contains(html, "Fulano &amp; Cía") || !strings.Contains(html, "<strong>Propio</strong>") {
		t.Error("el ampersand se escapa y el HTML propio va tal cual")
	}
	// El texto plano lleva el texto como es, sin entidades.
	if !strings.Contains(texto, malo) || !strings.Contains(texto, "Fulano & Cía") || !strings.Contains(texto, "Propio") {
		t.Errorf("texto plano: %q", texto)
	}
}
