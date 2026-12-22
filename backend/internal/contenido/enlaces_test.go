package contenido

import (
	"context"
	"strings"
	"testing"
)

func TestRutaDelEnlace(t *testing.T) {
	casos := map[string]string{
		"/":                          "/",
		"/catalogo?buscar=fenolico":  "/catalogo",
		"/catalogo/Fenolico/#fotos":  "/catalogo/fenolico",
		"/?s=x":                      "/",
		"https://www.ejemplo.com/a":  "",
		"/mi-cuenta/pedidos?estado=": "/mi-cuenta/pedidos",
	}
	for en, quiere := range casos {
		if r := rutaDelEnlace(en); r != quiere {
			t.Errorf("rutaDelEnlace(%q) = %q, quería %q", en, r, quiere)
		}
	}
	for _, r := range []string{"/", "/catalogo", "/corte", "/mi-cuenta", "/mi-cuenta/pedidos", "/carrito/confirmar"} {
		if !paginaFija(r) {
			t.Errorf("%s es del sitio", r)
		}
	}
	for _, r := range []string{"/catalgo", "/promos", "/catalogo/x/y", "/admin"} {
		if paginaFija(r) {
			t.Errorf("%s no es una página fija", r)
		}
	}
}

// Casos del contenido, 14 (22/12/2026): el enlace de un banner, de un texto
// del sitio o del botón del «No te vayas» tiene que llevar a una página que
// existe. Las de afuera no se controlan.
func TestEnlaceAUnaPaginaQueNoExiste(t *testing.T) {
	e := armar(t)
	sinBannersSembrados(t, e)
	adm := e.cliente(t, "admin@prueba.test", "admin")
	u := e.srv.URL + "/api/v1/"
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `
		WITH c AS (INSERT INTO categories (slug, name, description) VALUES ('placas-enlace', 'Placas', '') RETURNING id)
		INSERT INTO products (slug, name, category_id, description, unit, active)
		SELECT 'fenolico-enlace', 'Fenólico', id, '', 'placa'::unit_of_sale, true FROM c UNION ALL
		SELECT 'apagado-enlace', 'Apagado', id, '', 'placa'::unit_of_sale, false FROM c`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO branches (slug, name, sort_order) VALUES ('sucursal-enlace', 'Centro', 9)`); err != nil {
		t.Fatal(err)
	}

	banner := func(enlace string) (int, []byte) {
		return pedir(t, adm, "POST", u+"admin/contenido/banners", armarFormulario(map[string]string{
			"ubicacion": "portada", "modo": "texto", "titulo": "Fenólicos", "enlace": enlace, "activo": "on",
		}, nil))
	}
	for _, malo := range []string{"/catalgo", "/catalogo/no-existe", "/catalogo/apagado-enlace", "/sucursales/otra", "/promos"} {
		if c, b := banner(malo); c != 422 || !strings.Contains(string(b), "no existe") {
			t.Errorf("banner a %q: %d %s", malo, c, b)
		}
	}
	for _, bueno := range []string{"/catalogo/fenolico-enlace?medida=18", "/catalogo?buscar=melamina", "/sucursales/sucursal-enlace", "/corte", "https://www.modo.com.ar/promos", ""} {
		if c, b := banner(bueno); c >= 300 {
			t.Errorf("banner a %q: %d %s", bueno, c, b)
		}
	}

	// Los textos del sitio.
	if c, b := pedir(t, adm, "PUT", u+"admin/contenido/textos/portada.corte.enlace", map[string]any{"valor": "/cortes"}); c != 422 || !strings.Contains(string(b), "no existe") {
		t.Errorf("texto a /cortes: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "PUT", u+"admin/contenido/textos/portada.corte.enlace", map[string]any{"valor": "/corte"}); c != 204 {
		t.Errorf("texto a /corte: %d %s", c, b)
	}

	// El botón del «No te vayas», cuando lleva a una página.
	cupon := func(enlace string) (int, []byte) {
		return pedir(t, adm, "PUT", u+"admin/contenido/cupon-de-salida", map[string]any{
			"activo": true, "titulo": "No te vayas", "texto": "Beneficio por {horas} h.",
			"codigo": "MADERERA2026", "porcentaje": 20, "horas": 24, "mensaje": "Hola! Tengo el código {codigo}",
			"boton": "Ver el catálogo", "destino": "pagina", "enlace": enlace, "cerrar": "Después",
		})
	}
	if c, b := cupon("/catalgo"); c != 422 || !strings.Contains(string(b), "no existe") {
		t.Errorf("cupón a /catalgo: %d %s", c, b)
	}
	if c, b := cupon("/catalogo"); c >= 300 {
		t.Errorf("cupón a /catalogo: %d %s", c, b)
	}
}
