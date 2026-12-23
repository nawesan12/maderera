package cortes

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
)

// **El corte que se vuelve a cargar (revisión del 23/12).** La señal se
// corta después de que Go guardó el corte; la pantalla decía «no se guardó»
// y el segundo toque mandaba otro a la cola del taller. Con la clave del
// formulario, cinco envíos a la vez son un solo corte, con un solo número;
// la misma clave con otro despiece se rechaza.
func TestElMismoCorteCincoVecesEsUno(t *testing.T) {
	e := armar(t)
	ven := e.staff(t, "vendedor@prueba.test", "vendedor")
	u := e.srv.URL + "/api/v1/admin/cortes"
	const clave = "7e8f9a0b-1c2d-4e3f-8a4b-5c6d7e8f9a0b"
	cuerpo := melamina(e, "clave", clave)
	const n = 5
	numeros := make([]string, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			code, b := pedir(t, ven, "POST", u, cuerpo)
			if code != 200 {
				t.Errorf("corte %d: %d %s", i, code, b)
				return
			}
			var r struct{ Numero string }
			_ = json.Unmarshal([]byte(b), &r)
			numeros[i] = r.Numero
		}()
	}
	wg.Wait()
	if c := e.txt(t, `select count(*)::text from cutting_orders`); c != "1" {
		t.Fatalf("cortes: %s", c)
	}
	if c := e.txt(t, `select count(*)::text from cutting_items`); c != "2" {
		t.Errorf("piezas: %s", c)
	}
	for _, x := range numeros {
		if x != numeros[0] || x == "" {
			t.Fatalf("números distintos: %v", numeros)
		}
	}

	// La misma clave con otra pieza: no es el reintento.
	otro := melamina(e, "clave", clave, "piezas", []any{pieza(1800, 1500, 2)})
	if code, b := pedir(t, ven, "POST", u, otro); code != 409 || !strings.Contains(b, "ya se cargó como "+numeros[0]+" con otros datos") {
		t.Fatalf("otros datos: %d %s", code, b)
	}
	// Sin clave, como antes: otro corte.
	if code, b := pedir(t, ven, "POST", u, melamina(e)); code != 200 {
		t.Fatalf("sin clave: %d %s", code, b)
	}
	if c := e.txt(t, `select count(*)::text from cutting_orders`); c != "2" {
		t.Fatalf("sin clave: %s", c)
	}
}
