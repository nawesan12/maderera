package productos

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
)

// **El producto nuevo que se vuelve a guardar (revisión del 23/12).** La
// señal se corta después de que Go creó la ficha; la pantalla decía «no se
// guardó» y el segundo toque daba «El código FEN18 ya es de Fenólico» (el
// que se acababa de crear) o, sin códigos, otra ficha igual. Con la clave
// del formulario, cinco envíos a la vez son un producto y todos devuelven el
// mismo; la misma clave con otros datos se rechaza.
func TestElMismoProductoCincoVecesEsUno(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", "admin")
	u := e.srv.URL + "/api/v1/admin/productos"
	const clave = "2a3b4c5d-6e7f-4a8b-9c0d-1e2f3a4b5c6d"
	cuerpo := e.ficha("Fenólico", map[string]string{})
	cuerpo["clave"] = clave
	const n = 5
	ids := make([]string, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, b := pedir(t, adm, "POST", u, cuerpo)
			if c != 201 {
				t.Errorf("producto %d: %d %s", i, c, b)
				return
			}
			var r struct{ ID string }
			_ = json.Unmarshal([]byte(b), &r)
			ids[i] = r.ID
		}()
	}
	wg.Wait()
	contar := func() int {
		var x int
		if err := e.pool.QueryRow(context.Background(), `select count(*)::int from products`).Scan(&x); err != nil {
			t.Fatal(err)
		}
		return x
	}
	if x := contar(); x != 1 {
		t.Fatalf("productos: %d", x)
	}
	for _, id := range ids {
		if id != ids[0] || id == "" {
			t.Fatalf("ids distintos: %v", ids)
		}
	}

	// La misma clave con otro nombre: no es el reintento.
	otro := e.ficha("Fenólico 18", map[string]string{})
	otro["clave"] = clave
	if c, b := pedir(t, adm, "POST", u, otro); c != 409 || !strings.Contains(b, "ya se creó como «Fenólico» con otros datos") {
		t.Fatalf("otros datos: %d %s", c, b)
	}
	// Sin clave, como antes: otra ficha.
	if c, b := pedir(t, adm, "POST", u, e.ficha("Fenólico", map[string]string{"sku": "FEN25"})); c != 201 {
		t.Fatalf("sin clave: %d %s", c, b)
	}
	if x := contar(); x != 2 {
		t.Fatalf("sin clave: %d", x)
	}
}
