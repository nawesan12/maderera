package contenido

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mjbj/internal/sqlc"
)

// El editor del carrusel (9/12/2026): las diapositivas se ordenan con la
// lista entera, se prenden y apagan solas, y la copia sale apagada después
// del original, compartiendo la imagen sin que borrar uno deje al otro sin
// foto.
func TestCarruselOrdenDuplicarYPrender(t *testing.T) {
	e := armar(t)
	sinBannersSembrados(t, e)
	adm := e.cliente(t, "admin@prueba.test", "admin")
	dep := e.cliente(t, "deposito@prueba.test", "deposito")
	anon := &http.Client{}
	u := e.srv.URL + "/api/v1/"

	crear := func(titulo string, imagen []byte) string {
		t.Helper()
		c, b := pedir(t, adm, "POST", u+"admin/contenido/banners", armarFormulario(map[string]string{
			"ubicacion": "portada", "modo": "texto", "titulo": titulo, "activo": "on",
		}, imagen))
		var r struct{ ID string }
		_ = json.Unmarshal(b, &r)
		if c != 201 || r.ID == "" {
			t.Fatalf("crear %q: %d %s", titulo, c, b)
		}
		return r.ID
	}
	a, b, c := crear("Primero", png), crear("Segundo", nil), crear("Tercero", nil)
	titulos := func() string {
		t.Helper()
		_, crudo := pedir(t, anon, "GET", u+"contenido/banners?ubicacion=portada", nil)
		var pub []Banner
		_ = json.Unmarshal(crudo, &pub)
		var out []string
		for _, p := range pub {
			out = append(out, p.Titulo)
		}
		return strings.Join(out, ",")
	}
	ordenar := func(cliente *http.Client, ids ...string) (int, []byte) {
		t.Helper()
		return pedir(t, cliente, "PUT", u+"admin/contenido/orden-de-banners", map[string]any{"ubicacion": "portada", "ids": ids})
	}

	// Ordenar: el depósito no; una lista que no es la de la base, tampoco.
	if s, _ := ordenar(dep, c, a, b); s != 403 {
		t.Errorf("el depósito ordenó: %d", s)
	}
	if s, cuerpo := ordenar(adm, c, a); s != 409 {
		t.Errorf("con uno de menos: %d %s", s, cuerpo)
	}
	if s, cuerpo := ordenar(adm, c, a, a); s != 409 {
		t.Errorf("con uno repetido: %d %s", s, cuerpo)
	}
	if s, cuerpo := ordenar(adm, c, a, b); s != 204 {
		t.Fatalf("ordenar: %d %s", s, cuerpo)
	}
	if got := titulos(); got != "Tercero,Primero,Segundo" {
		t.Errorf("el sitio quedó en %s", got)
	}

	// Apagar uno: sale del sitio y lo demás no cambia.
	if s, cuerpo := pedir(t, adm, "POST", u+"admin/contenido/banners/"+a+"/activo", map[string]any{"activo": false}); s != 204 {
		t.Fatalf("apagar: %d %s", s, cuerpo)
	}
	if got := titulos(); got != "Tercero,Segundo" {
		t.Errorf("apagado, el sitio quedó en %s", got)
	}
	if s, _ := pedir(t, adm, "POST", u+"admin/contenido/banners/00000000-0000-0000-0000-000000000000/activo", map[string]any{"activo": true}); s != 404 {
		t.Errorf("prender uno que no existe: %d", s)
	}
	if s, _ := pedir(t, adm, "POST", u+"admin/contenido/banners/"+a+"/activo", map[string]any{"activo": true}); s != 204 {
		t.Fatal("prender")
	}

	// Duplicar: la copia va apagada, pegada al original.
	s, crudo := pedir(t, adm, "POST", u+"admin/contenido/banners/"+a+"/duplicar", nil)
	var copia struct{ ID string }
	_ = json.Unmarshal(crudo, &copia)
	if s != 201 || copia.ID == "" {
		t.Fatalf("duplicar: %d %s", s, crudo)
	}
	filas, err := sqlc.New(e.pool).BannersTodos(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var orden []string
	for _, f := range filas {
		orden = append(orden, f.ID)
		if f.ID == copia.ID && (f.Activo || f.Titulo != "Primero" || f.ImagenUrl == nil) {
			t.Errorf("la copia quedó: %+v", f)
		}
	}
	if strings.Join(orden, ",") != strings.Join([]string{c, a, copia.ID, b}, ",") {
		t.Errorf("después de duplicar el orden es %v", orden)
	}
	if got := titulos(); got != "Tercero,Primero,Segundo" {
		t.Errorf("la copia salió al aire: %s", got)
	}

	// Borrar el original no le borra la foto a la copia; borrar la copia sí.
	var imagen string
	_ = e.pool.QueryRow(context.Background(), `SELECT imagen_url FROM banners WHERE id = $1`, a).Scan(&imagen)
	foto := filepath.Join(e.carpeta, strings.TrimPrefix(imagen, "/subidas/"))
	if s, _ := pedir(t, adm, "DELETE", u+"admin/contenido/banners/"+a, nil); s != 204 {
		t.Fatal("borrar el original")
	}
	if _, err := os.Stat(foto); err != nil {
		t.Error("borrar el original le sacó la foto a la copia")
	}
	if s, _ := pedir(t, adm, "DELETE", u+"admin/contenido/banners/"+copia.ID, nil); s != 204 {
		t.Fatal("borrar la copia")
	}
	if _, err := os.Stat(foto); !os.IsNotExist(err) {
		t.Error("sin nadie que la use, la foto quedó en disco")
	}
}
