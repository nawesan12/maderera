package contenido

import (
	"encoding/json"
	"net/http"
	"testing"
)

// Los textos del sitio (17/12/2026): se cambian, vuelven al original con
// vacío, el enlace se valida, la foto se sube y la clave tiene que ser una
// clave.
func TestTextosDelSitio(t *testing.T) {
	e := armar(t)
	adm := e.cliente(t, "admin@prueba.test", "admin")
	anon := &http.Client{}
	u := e.srv.URL + "/api/v1/"
	leer := func() map[string]string {
		_, b := pedir(t, anon, "GET", u+"contenido/textos", nil)
		m := map[string]string{}
		_ = json.Unmarshal(b, &m)
		return m
	}
	if c, _ := pedir(t, anon, "PUT", u+"admin/contenido/textos/portada.corte.titulo", map[string]any{"valor": "x"}); c != 401 && c != 403 {
		t.Errorf("sin sesión: %d", c)
	}
	if c, b := pedir(t, adm, "PUT", u+"admin/contenido/textos/portada.corte.titulo", map[string]any{"valor": "  Cortes al toque  "}); c != 204 {
		t.Fatalf("guardar: %d %s", c, b)
	}
	if leer()["portada.corte.titulo"] != "Cortes al toque" {
		t.Errorf("no quedó: %v", leer())
	}
	if c, _ := pedir(t, adm, "PUT", u+"admin/contenido/textos/portada.corte.titulo", map[string]any{"valor": ""}); c != 204 {
		t.Fatalf("volver al original: %d", c)
	}
	if _, hay := leer()["portada.corte.titulo"]; hay {
		t.Errorf("vacío tiene que volver al original")
	}
	if c, _ := pedir(t, adm, "PUT", u+"admin/contenido/textos/portada.corte.enlace", map[string]any{"valor": "javascript:alert(1)"}); c != 422 {
		t.Errorf("enlace malo: %d", c)
	}
	if c, _ := pedir(t, adm, "PUT", u+"admin/contenido/textos/Portada%20mal", map[string]any{"valor": "x"}); c != 404 {
		t.Errorf("clave mala: %d", c)
	}
	if c, _ := pedir(t, adm, "PUT", u+"admin/contenido/textos/portada.corte.imagen", map[string]any{"valor": "https://otro.sitio/x.jpg"}); c != 422 {
		t.Errorf("foto de afuera: %d", c)
	}
	c, b := pedir(t, adm, "POST", u+"admin/contenido/textos/portada.corte.imagen/imagen", armarFormulario(nil, png))
	if c != 200 {
		t.Fatalf("subir foto: %d %s", c, b)
	}
	if v := leer()["portada.corte.imagen"]; len(v) < 10 || v[:9] != "/subidas/" {
		t.Errorf("la foto: %q", v)
	}
	if c, _ := pedir(t, adm, "POST", u+"admin/contenido/textos/portada.corte.titulo/imagen", armarFormulario(nil, png)); c != 422 {
		t.Errorf("foto en un texto: %d", c)
	}
}
