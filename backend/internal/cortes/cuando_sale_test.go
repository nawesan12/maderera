package cortes

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Qué día saldría un corte que se encarga ahora (2/1/2027): /corte lo pide
// con lo que suma el pedido, el mostrador con el plano y el PDF de la
// consulta lo escribe. Es la misma cuenta que la cola (SiEntraAhora), y el
// porqué —cuánto trabajo hay en la cola— queda para el personal.
func TestCuandoSaleDelSitioYDelMostrador(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	// Cinco trabajos en la cola de Casa Central.
	if _, err := e.pool.Exec(ctx, `insert into cutting_orders (numero, contacto_nombre, material_descripcion, estado, branch_id, placas, pasadas)
		select 'CRT-C' || g, 'Otro', 'MDF', 'en-cola', $1, 2, 24 from generate_series(1, 5) g`, e.central); err != nil {
		t.Fatal(err)
	}
	var sitio EnLaCola
	code, b := pedir(t, http.DefaultClient, "GET", e.srv.URL+"/api/v1/cortes/cuando-sale?placas=2&pasadas=24&piezas=6&sucursal=casa-central", nil)
	if code != 200 || json.Unmarshal([]byte(b), &sitio) != nil || sitio.SaleAprox == nil || sitio.Antes != 5 {
		t.Fatalf("el sitio: %d %s", code, b)
	}
	if strings.Contains(b, "porque") {
		t.Errorf("al sitio le llega el porqué: %s", b)
	}
	directo, err := Nuevo(e.pool, silencio).SiEntraAhora(ctx, e.central, Trabajo{Placas: 2, Pasadas: 24, Piezas: 6}, time.Now())
	if err != nil || *directo.SaleAprox != *sitio.SaleAprox {
		t.Errorf("la API y la cuenta no dan lo mismo: %+v %v, %s", directo, err, *sitio.SaleAprox)
	}

	ven := e.staff(t, "vendedor@prueba.test", "vendedor")
	var panel EnLaCola
	if code, b := pedir(t, ven, "GET", e.srv.URL+"/api/v1/cortes/cuando-sale?placas=2&pasadas=24&sucursal="+e.central, nil); code != 200 ||
		json.Unmarshal([]byte(b), &panel) != nil || !strings.Contains(panel.Porque, "12 placas") {
		t.Errorf("el panel: %d %s", code, b)
	}

	// El mostrador: el plano con `cola` trae el día; sin `cola`, no.
	var plano struct {
		Cola *EnLaCola `json:"cola"`
	}
	code, b = pedir(t, ven, "POST", e.srv.URL+"/api/v1/cortes/plano", planoPedido(4, map[string]any{"cola": map[string]any{"sucursalId": e.central}}))
	if code != 200 || json.Unmarshal([]byte(b), &plano) != nil || plano.Cola == nil || plano.Cola.SaleAprox == nil || plano.Cola.Antes != 5 || plano.Cola.Porque == "" {
		t.Errorf("el plano del mostrador: %d %s", code, b)
	}
	if _, b := pedir(t, ven, "POST", e.srv.URL+"/api/v1/cortes/plano", planoPedido(4, nil)); strings.Contains(b, `"cola"`) {
		t.Errorf("sin pedirlo, el plano trae la cola: %s", b)
	}
	if _, b := pedir(t, http.DefaultClient, "POST", e.srv.URL+"/api/v1/cortes/plano", planoPedido(4, map[string]any{"cola": map[string]any{}})); !strings.Contains(b, `"saleAprox"`) || strings.Contains(b, "porque") {
		t.Errorf("el plano del sitio: %s", b)
	}

	// El PDF de la consulta sale con el día (y no se rompe por pedirlo).
	code, b = pedir(t, http.DefaultClient, "POST", e.srv.URL+"/api/v1/cortes/consulta", map[string]any{"variantId": e.melamina, "sucursal": "casa-central",
		"piezas": []any{map[string]any{"largoMm": 900, "anchoMm": 600, "cantidad": 1, "respetaVeta": 0, "cantoLargo": 0, "cantoAncho": 0}}})
	var r struct{ Token string }
	if code != 200 || json.Unmarshal([]byte(b), &r) != nil {
		t.Fatalf("consulta: %d %s", code, b)
	}
	if code, b := pedir(t, http.DefaultClient, "GET", e.srv.URL+"/api/v1/cortes/consulta/"+r.Token+"/pdf", nil); code != 200 || !strings.HasPrefix(b, "%PDF") {
		t.Errorf("pdf: %d %.80s", code, b)
	}
}

func TestDiaDicho(t *testing.T) {
	ahora := time.Date(2027, 1, 4, 13, 0, 0, 0, time.UTC) // lunes 4/1, 10 h
	for dia, quiere := range map[string]string{"2027-01-04": "hoy", "2027-01-05": "mañana", "2027-01-07": "el jueves 07/01", "x": ""} {
		if got := DiaDicho(dia, ahora); got != quiere {
			t.Errorf("%s: %q, quería %q", dia, got, quiere)
		}
	}
}
