package whatsapp

import (
	"strings"
	"testing"
	"time"
)

// Hallazgos de la revisión fresca del 21/12/2026, antes de desplegar.
func TestRevisionDel21De12(t *testing.T) {
	horario := "Lun a Vie 8:00-16:00 · Sáb 8:00-12:00"
	lunes := time.Date(2026, 12, 21, 10, 0, 0, 0, argentina)
	d := DatosBot{Ahora: lunes, Sitio: "https://mjbj.test"}

	// 1. «Paso mañana, ¿a qué hora abren?» pregunta: no es dejar la consulta.
	for _, txt := range []string{"Paso mañana, a qué hora abren?", "mañana paso, hasta que hora estan"} {
		if r := Responder(txt, EstadoBot{}, d, true); strings.TrimSpace(r.Texto) == "" {
			t.Errorf("%q: se calló", txt)
		}
	}
	if !esCancelacion("bueno mañana paso") {
		t.Error("«bueno mañana paso» sigue siendo dejar la consulta")
	}

	// 2. «¿Es un bot?» dentro de un reclamo: gana la persona.
	for _, txt := range []string{"Hace 3 semanas que espero mi pedido, estoy hablando con un bot?", "esto es una vergüenza, me contesta una máquina?"} {
		if r := Responder(txt, EstadoBot{}, d, true); !r.Derivar {
			t.Errorf("%q: tenía que pasar a una persona, dijo %q", txt, r.Texto)
		}
	}
	if r := Responder("sos un bot?", EstadoBot{}, d, true); r.Derivar || !strings.Contains(r.Texto, "asistente automático") {
		t.Errorf("«sos un bot?» solo: %q", r.Texto)
	}

	// 3. Con el pedido propio, un cambio lo lee una persona.
	for _, txt := range []string{"mi pedido 1234 ya salió? necesito cambiar la dirección de entrega", "pedido 1234: agreguen 2 placas más", "el pedido 1234, me lo pueden mandar a otra dirección?"} {
		if !pideCambioDelPedido(txt) {
			t.Errorf("%q pide un cambio", txt)
		}
	}
	if pideCambioDelPedido("ya esta mi pedido? es el 1234") {
		t.Error("preguntar el estado no es pedir un cambio")
	}

	// 5. Con el horario reducido cargado, no se duda del horario del 24.
	dia := func(m time.Month, dd int) time.Time { return time.Date(2026, m, dd, 0, 0, 0, 0, argentina) }
	noche := CierreDelLocal{Desde: dia(12, 24), Hasta: dia(12, 24), Motivo: "por Nochebuena", CierraA: 13 * 60}
	d.Sucursales = []Sucursal{
		{Slug: "casa-central", Nombre: "Casa Central", Horario: horario, Cierres: []CierreDelLocal{noche}},
		{Slug: "aserradero", Nombre: "Aserradero", Horario: horario, Cierres: []CierreDelLocal{noche}},
	}
	r := Responder("abren el 24 de diciembre? hasta que hora?", EstadoBot{}, d, true)
	if !strings.Contains(r.Texto, "13") || strings.Contains(r.Texto, "puede cambiar") {
		t.Errorf("el 24 con horario reducido: %q", r.Texto)
	}
	if strings.Count(r.Texto, "Nochebuena") > 1 {
		t.Errorf("el aviso sale repetido: %q", r.Texto)
	}
}
