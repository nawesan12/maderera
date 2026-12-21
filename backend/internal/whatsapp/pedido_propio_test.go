package whatsapp

import (
	"strings"
	"testing"
)

// «¿Ya está mi pedido? Es el 1234»: el estado sale solo si el pedido es del
// teléfono que escribe. El de otro teléfono no se muestra: pasa a una persona.
func TestEstadoDelPedidoPropio(t *testing.T) {
	b := armarBot(t)
	if _, err := b.pool.Exec(b.ctx, `insert into orders (numero, contacto_nombre, contacto_telefono, estado, total, subtotal)
		values ('PED-1234', 'Ana', '+54 9 223 555-0101', 'preparando', 100, 100),
		       ('PED-1235', 'Otro', '+54 9 223 555-0999', 'en-camino', 100, 100)`); err != nil {
		t.Fatal(err)
	}
	casos := []struct{ jid, texto, contiene string }{
		{"5492235550101@s.whatsapp.net", "ya esta mi pedido? es el 1234", "lo estamos preparando"},
		{"5492235550101@s.whatsapp.net", "como viene mi pedido PED-1235?", ""},
		{"5492235550101@s.whatsapp.net", "ya esta mi pedido? es el 9999", ""},
	}
	for _, c := range casos {
		got, err := b.wa.estadoDelPedidoPropio(b.ctx, c.jid, c.texto)
		if err != nil {
			t.Fatal(err)
		}
		if c.contiene == "" && got != "" || c.contiene != "" && !strings.Contains(got, c.contiene) {
			t.Errorf("«%s»: %q", c.texto, got)
		}
	}
	// Por el webhook: el suyo lo contesta el bot, sin pasarlo.
	b.texto("5492235550101@s.whatsapp.net", "ya esta mi pedido? es el 1234")
	if dichos := b.delBot("5492235550101@s.whatsapp.net"); len(dichos) == 0 || !strings.Contains(dichos[len(dichos)-1], "PED-1234") || strings.Contains(strings.Join(dichos, " "), "wa.me") {
		t.Errorf("por el webhook: %q", dichos)
	}
	// El de otro teléfono: pasa a una persona y no dice nada del pedido.
	b.texto("5492235550777@s.whatsapp.net", "ya esta mi pedido? es el 1234")
	if dichos := strings.Join(b.delBot("5492235550777@s.whatsapp.net"), " "); strings.Contains(dichos, "preparando") || !strings.Contains(dichos, "pedido lo busca") {
		t.Errorf("pedido ajeno: %q", dichos)
	}
}
