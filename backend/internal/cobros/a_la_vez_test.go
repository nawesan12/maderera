package cobros

import (
	"errors"
	"sync"
	"testing"
)

// **El cobro de la cuenta corriente, tocado dos veces (casos sin señal y a
// la vez, 19).** La pantalla tardó, se tocó «Cobrar» otra vez, o la señal se
// cortó después de guardarse y se volvió a mandar: diez envíos con la misma
// clave del diálogo son un solo recibo, y todos devuelven ese. La misma
// clave con otro importe no cobra a ciegas.
func TestElMismoCobroDiezVecesEsUnRecibo(t *testing.T) {
	b := armarBase(t)
	cobro := Cobro{CustomerID: &b.cliente, Origen: "panel", Clave: "8a7b6c5d-4e3f-4a1b-9c8d-7e6f5a4b3c2d",
		Partes: []Parte{{Medio: "transferencia", Importe: 25000}}}
	var wg sync.WaitGroup
	var mu sync.Mutex
	numeros := map[string]int{}
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := emitir(t, b, cobro)
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			numeros[r.Numero]++
			mu.Unlock()
		}()
	}
	wg.Wait()
	if len(numeros) != 1 {
		t.Fatalf("recibos: %v", numeros)
	}
	otro := cobro
	otro.Partes = []Parte{{Medio: "transferencia", Importe: 30000}}
	if _, err := emitir(t, b, otro); !errors.Is(err, ErrClaveDeOtroCobro) {
		t.Errorf("la misma clave con otro importe: %v", err)
	}
}
