package catalogo

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// Casos de la dueña, 2: un producto «para consultar» sigue a la vista en el
// sitio pero sin precio —ni en el listado, ni en la ficha, ni en el mapa de
// precios—, y los demás no cambian.
func TestProductoSoloConsulta(t *testing.T) {
	e := armar(t)
	pro := e.sembrar(t)
	anon := &http.Client{}
	u := e.srv.URL + "/api/v1/catalogo/"
	if _, err := e.pool.Exec(context.Background(), `update products set solo_consulta = true where slug = 'fenolico'`); err != nil {
		t.Fatal(err)
	}
	_, b := pedir(t, anon, u+"productos")
	var ps []struct {
		Slug        string
		PrecioDesde *string
	}
	_ = json.Unmarshal([]byte(b), &ps)
	vistos := map[string]*string{}
	for _, p := range ps {
		vistos[p.Slug] = p.PrecioDesde
	}
	if p, ok := vistos["fenolico"]; !ok || p != nil {
		t.Errorf("el fenólico tiene que verse sin precio: %s", b)
	}
	if p := vistos["melamina"]; p == nil || *p != "50000.55" {
		t.Errorf("la melamina sigue con precio: %s", b)
	}
	if _, b := pedir(t, anon, u+"productos/fenolico"); strings.Contains(b, `"precio":"`) {
		t.Errorf("la ficha trae precio: %s", b)
	}
	if _, b := pedir(t, anon, u+"productos/melamina"); !strings.Contains(b, `"precio":"50000.55"`) {
		t.Errorf("la ficha de la melamina sin precio: %s", b)
	}
	juan := e.cliente(t, "juan-consulta@prueba.test")
	_, _ = e.pool.Exec(context.Background(), `update customers set price_list_id = $1 where email = 'juan-consulta@prueba.test'`, pro)
	_, b = pedir(t, juan, u+"precios-por-variante")
	var precios map[string]string
	_ = json.Unmarshal([]byte(b), &precios)
	if len(precios) != 1 {
		t.Errorf("el mapa de precios trae los del fenólico: %s", b)
	}
}
