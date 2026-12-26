package email

import (
	"encoding/json"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"

	"mjbj/internal/formato"
	"mjbj/internal/jsmath"
)

// Number() de JS sobre lo que el golden trae como número o texto.
func numeroJS(t *testing.T, crudo json.RawMessage) *float64 {
	if len(crudo) == 0 || string(crudo) == "null" {
		return nil
	}
	var v any
	if err := json.Unmarshal(crudo, &v); err != nil {
		t.Fatal(err)
	}
	switch x := v.(type) {
	case float64:
		return &x
	case string:
		n, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		if err != nil {
			n = math.NaN()
		}
		return &n
	}
	t.Fatalf("número raro: %s", crudo)
	return nil
}

func textoJS(crudo json.RawMessage) string {
	var v any
	_ = json.Unmarshal(crudo, &v)
	if n, ok := v.(float64); ok {
		return jsmath.Texto(n)
	}
	s, _ := v.(string)
	return s
}

func TestEnvolverComoElTS(t *testing.T) {
	ComoElTS(t)
	crudo, err := os.ReadFile("../../testdata/golden/email/envolver.json")
	if err != nil {
		t.Fatal(err)
	}
	var g struct {
		Sitio    string
		Envolver []struct {
			Opciones struct {
				Titulo, Adelanto, Saludo, Cierre string
				Parrafos                         []string
				Datos                            []Bloque
				Lineas                           []struct {
					Descripcion string
					Cantidad    json.RawMessage
					Unidad      *string
					Importe     json.RawMessage
				}
				Total  json.RawMessage
				CTA    *Enlace `json:"cta"`
				Imagen *Imagen
				Pie    *Pie
			}
			HTML, Texto string
		}
		Escapar []struct{ T, R string }
		Precios []struct {
			V json.RawMessage
			R string
		}
	}
	if err := json.Unmarshal(crudo, &g); err != nil {
		t.Fatal(err)
	}
	for i, c := range g.Envolver {
		o := Opciones{
			Titulo: c.Opciones.Titulo, Adelanto: c.Opciones.Adelanto, Saludo: c.Opciones.Saludo, CierreHTML: HTML(c.Opciones.Cierre),
			ParrafosHTML: comoHTML(c.Opciones.Parrafos), Datos: c.Opciones.Datos, Total: numeroJS(t, c.Opciones.Total),
			CTA: c.Opciones.CTA, Imagen: c.Opciones.Imagen, Pie: c.Opciones.Pie,
		}
		for _, l := range c.Opciones.Lineas {
			u := ""
			if l.Unidad != nil {
				u = *l.Unidad
			}
			o.Lineas = append(o.Lineas, LineaCorreo{Descripcion: l.Descripcion, Cantidad: textoJS(l.Cantidad), Unidad: u, Importe: numeroJS(t, l.Importe)})
		}
		html, texto := Envolver(g.Sitio, o)
		if html != c.HTML {
			t.Errorf("caso %d: el HTML difiere\n--- go\n%s\n--- ts\n%s", i, html, c.HTML)
		}
		if texto != c.Texto {
			t.Errorf("caso %d: el texto difiere\n--- go\n%q\n--- ts\n%q", i, texto, c.Texto)
		}
	}
	for _, c := range g.Escapar {
		if r := Escapar(c.T); r != c.R {
			t.Errorf("Escapar(%q) = %q, el TS da %q", c.T, r, c.R)
		}
	}
	for _, c := range g.Precios {
		if r := formato.PrecioONulo(numeroJS(t, c.V)); r != c.R {
			t.Errorf("Precio(%s) = %q, el TS da %q", c.V, r, c.R)
		}
	}
}

// Los importes con centavos van con centavos (mes simulado, H034); sin
// centavos, igual que antes.
func TestImporteDelCorreoConCentavos(t *testing.T) {
	for v, quiere := range map[float64]string{84500.5: "$\u00a084.500,50", 3500: "$\u00a03.500", 0: "A consultar"} {
		if got := importeDelCorreo(v); got != quiere {
			t.Errorf("%v: %q, quería %q", v, got, quiere)
		}
	}
}

// La cantidad del renglón concuerda con su unidad (la tienda encendida,
// 26/12/2026): el pedido recibido decía «(5 pasada)».
func TestUnidadDelCorreoConcuerda(t *testing.T) {
	casos := []struct{ u, cant, quiere string }{
		{"pasada", "5", "cortes"}, {"pasada", "1", "corte"}, {"placa", "2", "placas"}, {"placa", "1", "placa"},
		{"unidad", "3", "unidades"}, {"metro_lineal", "12.5", "m"}, {"rollo", "2", "rollos"}, {"u.", "4", "u."},
	}
	for _, c := range casos {
		if got := UnidadDelCorreo(c.u, c.cant); got != c.quiere {
			t.Errorf("UnidadDelCorreo(%q, %q) = %q, quiere %q", c.u, c.cant, got, c.quiere)
		}
	}
}

// comoHTML: en el TS los párrafos y el cierre eran HTML; el golden los
// compara como tales.
func comoHTML(xs []string) []HTML {
	out := make([]HTML, len(xs))
	for i, x := range xs {
		out[i] = HTML(x)
	}
	return out
}
