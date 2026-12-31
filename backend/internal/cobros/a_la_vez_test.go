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

// **La misma deuda, cobrada por dos a la vez (recorrido del mostrador,
// 31/12).** Dos vendedores abren el cobro de la cuenta con «Debe $ 300.000»
// y los dos tocan «Cobrar» juntos, con claves distintas: salía un recibo
// cada uno y el cliente quedaba con $ 300.000 a favor. Ahora el segundo ve
// la deuda que dejó el primero y no cobra. Dos cobros parciales que entran
// juntos y no pasan la deuda salen los dos.
func TestLaMismaDeudaCobradaPorDosALaVezSeCobraUnaVez(t *testing.T) {
	b := armarBase(t)
	if _, err := b.pool.Exec(t.Context(), `insert into account_movements (customer_id, tipo, monto) values ($1, 'compra', 300000)`, b.cliente); err != nil {
		t.Fatal(err)
	}
	visto := 300000.0
	cobro := func(clave string, importe float64) Cobro {
		v := visto
		return Cobro{CustomerID: &b.cliente, Origen: "mostrador", Clave: clave, DebeVisto: &v,
			Partes: []Parte{{Medio: "transferencia", Importe: importe}}}
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	bien, frenados := 0, 0
	for _, clave := range []string{"1b2c3d4e-0000-4000-8000-000000000001", "1b2c3d4e-0000-4000-8000-000000000002"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := emitir(t, b, cobro(clave, 300000))
			mu.Lock()
			defer mu.Unlock()
			var ec *ErrorDeCobro
			switch {
			case err == nil:
				bien++
			case errors.As(err, &ec):
				frenados++
			default:
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if bien != 1 || frenados != 1 {
		t.Fatalf("cobrados %d, frenados %d: la deuda se cobró dos veces", bien, frenados)
	}
	if s := saldo(t, b); s != 0 {
		t.Fatalf("el saldo quedó en %v", s)
	}

	// Dos parciales juntos que entran en lo que debe: los dos salen.
	if _, err := b.pool.Exec(t.Context(), `insert into account_movements (customer_id, tipo, monto) values ($1, 'compra', 300000)`, b.cliente); err != nil {
		t.Fatal(err)
	}
	for i, clave := range []string{"1b2c3d4e-0000-4000-8000-000000000003", "1b2c3d4e-0000-4000-8000-000000000004"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := emitir(t, b, cobro(clave, float64(100000+i*50000))); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if s := saldo(t, b); s != 50000 {
		t.Fatalf("dos parciales que entraban: saldo %v", s)
	}

	// Lo de más confirmado con la deuda a la vista sigue quedando a favor, y
	// el que está a favor (la pantalla dice «debe $ 0») puede dejar más.
	visto = 50000
	if _, err := emitir(t, b, cobro("1b2c3d4e-0000-4000-8000-000000000005", 80000)); err != nil {
		t.Fatalf("lo de más confirmado: %v", err)
	}
	visto = 0
	if _, err := emitir(t, b, cobro("1b2c3d4e-0000-4000-8000-000000000006", 10000)); err != nil {
		t.Fatalf("a favor que deja más: %v", err)
	}
	if s := saldo(t, b); s != -40000 {
		t.Fatalf("saldo final %v", s)
	}
}
