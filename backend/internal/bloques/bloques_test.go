package bloques

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"mjbj/internal/plataforma"
)

func fotos(urls ...string) FotoValida {
	return func(u string) bool {
		for _, v := range urls {
			if v == u {
				return true
			}
		}
		return false
	}
}

func mensaje(t *testing.T, err error) string {
	t.Helper()
	var p *plataforma.Problema
	if !errors.As(err, &p) {
		t.Fatalf("esperaba un problema, vino %v", err)
	}
	return p.Errores["bloques"]
}

func TestLeerLimpiaYNormaliza(t *testing.T) {
	crudo := json.RawMessage(`[
		{"id":"a","tipo":"titulo","nivel":7,"texto":"  Cómo   fue\n la jornada "},
		{"id":"b","tipo":"parrafo","texto":"Vinieron **cuarenta** personas. Mirá [el catálogo](www.mjbj.com.ar/catalogo) y [esto](/catalogo?cat=seco).\u0007"},
		{"id":"c","tipo":"parrafo","texto":"   "},
		{"id":"d","tipo":"foto","url":"/subidas/evento-1.webp","ancho":"enorme","epigrafe":"El taller"},
		{"id":"e","tipo":"galeria","fotos":["/subidas/evento-1.webp","","/subidas/evento-2.webp"]},
		{"id":"f","tipo":"boton","texto":"Ver el catálogo","enlace":"/catalogo"},
		{"id":"g","tipo":"video","youtube":"https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=10"},
		{"id":"h","tipo":"separador","texto":"se ignora"},
		{"id":"i","tipo":"cita","texto":"Una frase","autor":"Juan"},
		{"id":"j","tipo":"boton","texto":"","enlace":""}
	]`)
	bs, err := Leer(crudo, fotos("/subidas/evento-1.webp", "/subidas/evento-2.webp"))
	if err != nil {
		t.Fatal(err)
	}
	if len(bs) != 8 {
		t.Fatalf("quedaron %d bloques: %+v", len(bs), bs)
	}
	if bs[0].Texto != "Cómo fue la jornada" || bs[0].Nivel != 2 {
		t.Errorf("título: %+v", bs[0])
	}
	if !strings.Contains(bs[1].Texto, "(https://www.mjbj.com.ar/catalogo)") || strings.ContainsRune(bs[1].Texto, '\u0007') {
		t.Errorf("párrafo: %q", bs[1].Texto)
	}
	if bs[2].Ancho != "texto" {
		t.Errorf("ancho: %q", bs[2].Ancho)
	}
	if len(bs[3].Fotos) != 2 {
		t.Errorf("galería: %v", bs[3].Fotos)
	}
	if bs[5].Youtube != "dQw4w9WgXcQ" {
		t.Errorf("video: %q", bs[5].Youtube)
	}
	if bs[6].Texto != "" {
		t.Errorf("el separador guardó texto")
	}
}

func TestLeerRechaza(t *testing.T) {
	casos := map[string]struct{ json, quiere string }{
		"tipo desconocido":       {`[{"id":"a","tipo":"html","texto":"<b>x</b>"}]`, "tipo que no conocemos"},
		"enlace javascript":      {`[{"id":"a","tipo":"parrafo","texto":"[clic](javascript:alert(1))"}]`, "el enlace de «clic» no sirve"},
		"botón a otro protocolo": {`[{"id":"a","tipo":"boton","texto":"Ir","enlace":"//otro.sitio"}]`, "el enlace no sirve"},
		"botón sin enlace":       {`[{"id":"a","tipo":"boton","texto":"Ir"}]`, "falta a dónde lleva"},
		"foto ajena":             {`[{"id":"a","tipo":"foto","url":"https://otro.sitio/x.jpg"}]`, "esa foto ya no está"},
		"galería ajena":          {`[{"id":"a","tipo":"galeria","fotos":["/subidas/otra.webp"]}]`, "una de las fotos ya no está"},
		"video que no es":        {`[{"id":"a","tipo":"video","youtube":"https://vimeo.com/123"}]`, "YouTube"},
		"título largo":           {`[{"id":"a","tipo":"titulo","texto":"` + strings.Repeat("x", 141) + `"}]`, "el máximo son 140"},
		"ids repetidos":          {`[{"id":"a","tipo":"separador"},{"id":"a","tipo":"separador"}]`, "No pudimos leer"},
		"no es un arreglo":       {`{"tipo":"parrafo"}`, "No pudimos leer"},
	}
	for nombre, c := range casos {
		t.Run(nombre, func(t *testing.T) {
			_, err := Leer(json.RawMessage(c.json), fotos("/subidas/evento-1.webp"))
			if m := mensaje(t, err); !strings.Contains(m, c.quiere) {
				t.Errorf("dijo %q, quería algo con %q", m, c.quiere)
			}
		})
	}
	// El número del bloque, para encontrarlo en la pantalla.
	_, err := Leer(json.RawMessage(`[{"id":"a","tipo":"separador"},{"id":"b","tipo":"boton","texto":"Ir"}]`), nil)
	if m := mensaje(t, err); !strings.HasPrefix(m, "El bloque 2 (botón)") {
		t.Errorf("dijo %q", m)
	}
}

func TestDemasiadosBloques(t *testing.T) {
	bs := make([]Bloque, MaxBloques+1)
	for i := range bs {
		bs[i] = Bloque{ID: "b" + strings.Repeat("x", i%30) + string(rune('a'+i%26)) + string(rune('a'+i/26)), Tipo: Separador}
	}
	if _, err := Validar(bs, nil); err == nil {
		t.Fatal("aceptó más del máximo")
	}
}

func TestLimpiarSacaFotosBorradas(t *testing.T) {
	bs := []Bloque{
		{ID: "a", Tipo: Foto, URL: "/subidas/borrada.webp"},
		{ID: "b", Tipo: Galeria, Fotos: []string{"/subidas/borrada.webp", "/subidas/queda.webp"}},
		{ID: "c", Tipo: Galeria, Fotos: []string{"/subidas/borrada.webp"}},
		{ID: "d", Tipo: Parrafo, Texto: "Sigue"},
	}
	out := Limpiar(bs, fotos("/subidas/queda.webp"))
	if len(out) != 2 || out[0].ID != "b" || len(out[0].Fotos) != 1 || out[1].ID != "d" {
		t.Fatalf("%+v", out)
	}
}

func TestIDDeYoutube(t *testing.T) {
	for entrada, quiere := range map[string]string{
		"dQw4w9WgXcQ":                                  "dQw4w9WgXcQ",
		"https://youtu.be/dQw4w9WgXcQ":                 "dQw4w9WgXcQ",
		"youtube.com/shorts/dQw4w9WgXcQ":               "dQw4w9WgXcQ",
		"https://m.youtube.com/watch?v=dQw4w9WgXcQ":    "dQw4w9WgXcQ",
		"https://www.youtube.com/embed/dQw4w9WgXcQ":    "dQw4w9WgXcQ",
		"https://www.youtube.com/watch?v=corto":        "",
		"https://evil.com/watch?v=dQw4w9WgXcQ":         "",
		"https://youtube.com/watch?v=dQw4w9WgXcQ\"><x": "",
	} {
		id, ok := IDDeYoutube(entrada)
		if (quiere == "") == ok || id != quiere {
			t.Errorf("%q: %q %v", entrada, id, ok)
		}
	}
}
