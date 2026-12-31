package conector

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// Lo que pasa el tope sale recortado sin romper el JSON y diciendo cuánto
// quedó afuera (recorrido del 31/12: con un año de datos, el asiento del
// mes, los cheques, el libro IVA y «para reponer» salían cortados al medio
// de un objeto).
func TestRecortarSinRomperElJSON(t *testing.T) {
	renglon := func(i int) map[string]any {
		return map[string]any{"id": fmt.Sprintf("%05d", i), "detalle": strings.Repeat("x", 200), "importe": 1234.56}
	}
	lista := func(n int) []any {
		out := make([]any, n)
		for i := range out {
			out[i] = renglon(i)
		}
		return out
	}
	casos := map[string]any{
		"lista de afuera":   lista(2000),
		"lista en objeto":   map[string]any{"filas": lista(2000), "totales": map[string]any{"total": 99}},
		"un grupo enorme":   []any{map[string]any{"proveedor": "A", "renglones": lista(2000)}},
		"grupos medianos":   []any{map[string]any{"proveedor": "A", "renglones": lista(600)}, map[string]any{"proveedor": "B", "renglones": lista(600)}},
		"listas anidadas":   map[string]any{"grupos": []any{lista(900), lista(900)}},
		"montos con muchos": map[string]any{"filas": lista(1500), "neto": json.Number("594123.9700000001")},
	}
	// Por respuesta, que es por donde pasa todo.
	b, _ := json.Marshal(casos["un grupo enorme"])
	if r := respuesta(http.StatusOK, http.Header{"Content-Type": {"application/json"}}, b); r.IsError {
		t.Error("respuesta marcó error")
	}
	for nombre, v := range casos {
		b, _ := json.Marshal(v)
		out, ok := recortarJSON(b, tope)
		if !ok {
			t.Errorf("%s: no recortó", nombre)
			continue
		}
		if len(out) > tope {
			t.Errorf("%s: %d bytes, más que el tope", nombre, len(out))
		}
		cuerpo, nota, _ := strings.Cut(out, "\n…(recortado")
		var x any
		if err := json.Unmarshal([]byte(cuerpo), &x); err != nil {
			t.Errorf("%s: el JSON quedó roto: %v", nombre, err)
			continue
		}
		if obj, ok := x.(map[string]any); ok {
			if obj["_recortado"] == nil {
				t.Errorf("%s: no dice qué recortó", nombre)
			}
			if nombre == "montos con muchos" && !strings.Contains(cuerpo, `"neto":594123.9700000001`) {
				t.Errorf("%s: cambió un número: %s", nombre, cuerpo[len(cuerpo)-200:])
			}
		} else if l, _ := x.([]any); nombre == "grupos medianos" && len(l) != 2 {
			t.Errorf("%s: tiró grupos enteros en vez de achicar sus renglones (%d)", nombre, len(l))
		} else if !strings.Contains(nota, " de ") {
			t.Errorf("%s: no dice cuánto quedó afuera: %q", nombre, nota)
		}
	}
	// Un CSV se corta en un renglón entero.
	csv := "a;b\n" + strings.Repeat("1;"+strings.Repeat("y", 100)+"\n", 2000)
	out := recortarRenglones(csv, tope)
	if !strings.Contains(out, "renglones") || !strings.Contains(out, "y\n…") || len(out) > tope+200 {
		t.Errorf("csv: %q", out[len(out)-200:])
	}
}

func TestInstanteDelDia(t *testing.T) {
	casos := []struct{ v, modo, quiere string }{
		{"2026-11-01", diaGuardado, "2026-11-01T00:00:00Z"},
		{"2026-11-01", desdeAR, "2026-11-01T00:00:00-03:00"},
		{"2026-11-30", hastaIncluidoAR, "2026-11-30T23:59:59.999-03:00"},
		{"2026-11-30", hastaAR, "2026-12-01T00:00:00-03:00"},
		{"2026-11-01T10:00:00Z", desdeAR, "2026-11-01T10:00:00Z"},
	}
	for _, c := range casos {
		if got := instanteDelDia(c.v, c.modo); got != c.quiere {
			t.Errorf("%s %s: %s, quería %s", c.v, c.modo, got, c.quiere)
		}
	}
}

// La lista de un proveedor sin perfil: las columnas de nombre obvio se
// toman solas.
func TestColumnasObviasDeLaLista(t *testing.T) {
	cols := columnasDeLaPlanilla("\ufeff\"Código\";\"Descripción\";\"Precio Lista\"\r\nA1;Placa;100\n")
	if len(cols) != 3 || cols[0] != "Código" {
		t.Fatalf("%q", cols)
	}
	if c := columnaParecida(cols, "codigo", "art"); c != "Código" {
		t.Errorf("código: %q", c)
	}
	if c := columnaParecida(cols, "precio", "precio lista"); c != "Precio Lista" {
		t.Errorf("precio: %q", c)
	}
	if c := columnaParecida([]string{"art", "importe"}, "precio", "importe"); c != "importe" {
		t.Errorf("importe: %q", c)
	}
}

func TestErrorDeParametros(t *testing.T) {
	got := errorDeParametros(`parameter "desde" in query has an error: value is required but missing; parameter "meses" in query has an error: number must be at most 24`)
	if got != "Revisá los parámetros: «desde» falta; «meses» tiene que ser como mucho 24." {
		t.Errorf("%q", got)
	}
}
