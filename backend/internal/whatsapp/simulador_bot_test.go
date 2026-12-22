package whatsapp

import (
	"testing"
	"time"
)

// El simulador no tiene login: el tope por IP es lo que lo cuida.
func TestTopeDelSimulador(t *testing.T) {
	tope := &topeSimulador{limite: 3}
	ahora := time.Date(2026, 12, 21, 10, 0, 0, 0, argentina)
	for i := 0; i < 3; i++ {
		if !tope.permite("1.2.3.4", ahora) {
			t.Fatalf("el pedido %d tenía que pasar", i+1)
		}
	}
	if tope.permite("1.2.3.4", ahora) {
		t.Error("el cuarto en el mismo minuto no pasa")
	}
	if !tope.permite("5.6.7.8", ahora) {
		t.Error("otra IP tiene su propio tope")
	}
	if !tope.permite("1.2.3.4", ahora.Add(61*time.Second)) {
		t.Error("pasado el minuto vuelve a pasar")
	}
}
