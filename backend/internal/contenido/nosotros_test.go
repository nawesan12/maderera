package contenido

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
)

// conArchivoEn es armarFormulario con el archivo en otro campo.
func conArchivoEn(campos map[string]string, campo string, datos []byte) formulario {
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for k, v := range campos {
		_ = w.WriteField(k, v)
	}
	if datos != nil {
		h := make(map[string][]string)
		h["Content-Disposition"] = []string{`form-data; name="` + campo + `"; filename="foto.png"`}
		h["Content-Type"] = []string{"image/png"}
		p, _ := w.CreatePart(h)
		_, _ = p.Write(datos)
	}
	_ = w.Close()
	return formulario{b.Bytes(), w.FormDataContentType()}
}

// Nosotros se edita entero desde el panel (17/12/2026): el encabezado sale
// al guardar, el relato pasa al sitio recién al publicar y solo acepta fotos
// subidas para la página, y las marcas se agregan, editan, ordenan y borran.
func TestNosotrosEditable(t *testing.T) {
	e := armar(t)
	adm := e.cliente(t, "admin@prueba.test", "admin")
	anon := &http.Client{}
	u := e.srv.URL + "/api/v1/"

	// Arranca con el texto de la migración y las nueve marcas (00570 y 00740, menos las seis que sacó 01350).
	c, b := pedir(t, anon, "GET", u+"contenido/nosotros", nil)
	var pub PaginaNosotros
	_ = json.Unmarshal(b, &pub)
	if c != 200 || pub.Titulo != "Nosotros" || len(pub.Bloques) == 0 || len(pub.Partners) != 9 {
		t.Fatalf("arranque: %d %s", c, b)
	}
	if strings.ContainsAny(string(b), "0123456789") && strings.Contains(string(b), "años de trabajo") {
		t.Errorf("el relato de arranque trae números: %s", b)
	}

	// El panel es solo del admin.
	if c, _ := pedir(t, anon, "GET", u+"admin/contenido/nosotros", nil); c != 401 && c != 403 {
		t.Errorf("panel sin sesión: %d", c)
	}

	// Encabezado: título obligatorio; guardado, sale en el sitio.
	if c, b := pedir(t, adm, "PUT", u+"admin/contenido/nosotros/encabezado", conArchivoEn(map[string]string{"titulo": " "}, "foto", nil)); c != 422 {
		t.Errorf("sin título: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "PUT", u+"admin/contenido/nosotros/encabezado", conArchivoEn(map[string]string{"titulo": "Quiénes somos", "bajada": "Familia y madera."}, "foto", png)); c != 204 {
		t.Fatalf("encabezado: %d %s", c, b)
	}
	_, b = pedir(t, anon, "GET", u+"contenido/nosotros", nil)
	_ = json.Unmarshal(b, &pub)
	if pub.Titulo != "Quiénes somos" || pub.FotoURL == nil {
		t.Errorf("el encabezado no salió: %s", b)
	}

	// Una foto de afuera en el relato: no.
	if c, b := pedir(t, adm, "PUT", u+"admin/contenido/nosotros/relato", map[string]any{
		"publicar": true, "bloques": []map[string]any{{"id": "a", "tipo": "foto", "url": "https://otro.sitio/x.jpg"}},
	}); c != 422 {
		t.Errorf("foto de afuera: %d %s", c, b)
	}

	// Subida, va en el relato; el borrador no sale hasta publicar.
	c, b = pedir(t, adm, "POST", u+"admin/contenido/nosotros/fotos", conArchivoEn(map[string]string{"alt": "El galpón"}, "archivo", png))
	var foto FotoDePagina
	_ = json.Unmarshal(b, &foto)
	if c != 201 || foto.URL == "" {
		t.Fatalf("subir foto: %d %s", c, b)
	}
	relato := []map[string]any{
		{"id": "a", "tipo": "titulo", "nivel": 2, "texto": "Nuestra historia"},
		{"id": "b", "tipo": "parrafo", "texto": "Empezamos **con un camión**."},
		{"id": "c", "tipo": "foto", "url": foto.URL, "epigrafe": "El galpón"},
	}
	c, b = pedir(t, adm, "PUT", u+"admin/contenido/nosotros/relato", map[string]any{"publicar": false, "bloques": relato})
	var panel NosotrosDelPanel
	_ = json.Unmarshal(b, &panel)
	if c != 200 || !panel.SinPublicar || len(panel.Borrador) != 3 {
		t.Fatalf("borrador: %d %s", c, b)
	}
	_, b = pedir(t, anon, "GET", u+"contenido/nosotros", nil)
	if strings.Contains(string(b), "con un camión") {
		t.Errorf("el borrador salió en el sitio: %s", b)
	}
	if c, b := pedir(t, adm, "PUT", u+"admin/contenido/nosotros/relato", map[string]any{"publicar": true, "bloques": relato}); c != 200 {
		t.Fatalf("publicar: %d %s", c, b)
	}
	_, b = pedir(t, anon, "GET", u+"contenido/nosotros", nil)
	_ = json.Unmarshal(b, &pub)
	if len(pub.Bloques) != 3 {
		t.Errorf("publicado: %s", b)
	}
	// Borrada la foto, el sitio deja de mostrarla.
	if c, b := pedir(t, adm, "DELETE", u+"admin/contenido/nosotros/fotos/"+foto.ID, nil); c != 204 {
		t.Fatalf("borrar foto: %d %s", c, b)
	}
	_, b = pedir(t, anon, "GET", u+"contenido/nosotros", nil)
	_ = json.Unmarshal(b, &pub)
	if len(pub.Bloques) != 2 {
		t.Errorf("sin la foto borrada: %s", b)
	}

	// Marcas: crear, apagar, ordenar y borrar.
	if c, b := pedir(t, adm, "POST", u+"admin/contenido/partners", conArchivoEn(map[string]string{"nombre": "X"}, "logo", nil)); c != 422 {
		t.Errorf("marca sin nombre: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "POST", u+"admin/contenido/partners", conArchivoEn(map[string]string{"nombre": "Fibraplac", "enlace": "javascript:alert(1)", "activa": "on"}, "logo", nil)); c != 422 {
		t.Errorf("enlace malo: %d %s", c, b)
	}
	c, b = pedir(t, adm, "POST", u+"admin/contenido/partners", conArchivoEn(map[string]string{"nombre": "Fibraplac", "enlace": "https://fibraplac.com", "activa": "on"}, "logo", png))
	var nueva struct{ ID string }
	_ = json.Unmarshal(b, &nueva)
	if c != 201 || nueva.ID == "" {
		t.Fatalf("crear marca: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "PUT", u+"admin/contenido/partners/"+nueva.ID, conArchivoEn(map[string]string{"nombre": "Fibraplac"}, "logo", nil)); c != 204 {
		t.Fatalf("apagar marca: %d %s", c, b)
	}
	_, b = pedir(t, anon, "GET", u+"contenido/nosotros", nil)
	if strings.Contains(string(b), "Fibraplac") {
		t.Errorf("la marca apagada sale en el sitio")
	}
	_, b = pedir(t, adm, "GET", u+"admin/contenido/nosotros", nil)
	_ = json.Unmarshal(b, &panel)
	ids := make([]string, 0, len(panel.Partners))
	ids = append(ids, nueva.ID)
	for _, m := range panel.Partners {
		if m.ID != nueva.ID {
			ids = append(ids, m.ID)
		}
	}
	if c, b := pedir(t, adm, "PUT", u+"admin/contenido/orden-de-partners", map[string]any{"ids": ids[1:]}); c != 409 {
		t.Errorf("orden incompleto: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "PUT", u+"admin/contenido/orden-de-partners", map[string]any{"ids": ids}); c != 204 {
		t.Fatalf("ordenar: %d %s", c, b)
	}
	_, b = pedir(t, adm, "GET", u+"admin/contenido/nosotros", nil)
	_ = json.Unmarshal(b, &panel)
	if panel.Partners[0].ID != nueva.ID {
		t.Errorf("el orden no quedó: %s", b)
	}
	if c, b := pedir(t, adm, "DELETE", u+"admin/contenido/partners/"+nueva.ID, nil); c != 204 {
		t.Errorf("borrar marca: %d %s", c, b)
	}
}
