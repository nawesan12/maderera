package profesionales

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"testing"

	"mjbj/internal/sqlc"
	"mjbj/internal/subidas"
)

// Un PNG de un píxel: alcanza para que el disco lo reconozca como imagen.
var pixel = []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0, 0, 0, 0x0d, 'I', 'H', 'D', 'R', 0, 0, 0, 1, 0, 0, 0, 1, 8, 6, 0, 0, 0, 0x1f, 0x15, 0xc4, 0x89}

func subir(t *testing.T, c *http.Client, ruta string, datos []byte) (int, map[string]any) {
	t.Helper()
	var cuerpo bytes.Buffer
	w := multipart.NewWriter(&cuerpo)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="archivo"; filename="foto.png"`)
	h.Set("Content-Type", "image/png")
	p, _ := w.CreatePart(h)
	_, _ = p.Write(datos)
	_ = w.Close()
	req, _ := http.NewRequest("POST", ruta, &cuerpo)
	req.Header.Set("Content-Type", w.FormDataContentType())
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var m map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&m)
	return resp.StatusCode, m
}

// La galería de un evento: se suben varias, se ordenan (la primera es la
// portada), se describen y se borran también del disco. El depósito, que no
// entra a la pantalla de eventos, no puede.
func TestGaleriaDeEvento(t *testing.T) {
	e := armar(t)
	carpeta := t.TempDir()
	e.s.ConDisco(subidas.Nuevo(subidas.Config{Carpeta: carpeta, CarpetaPrivada: t.TempDir()}))
	ctx := context.Background()
	admin := e.staff(t, "admin@prueba.test", sqlc.StaffRoleAdmin)
	deposito := e.staff(t, "deposito@prueba.test", sqlc.StaffRoleDeposito)
	var ev string
	if err := e.pool.QueryRow(ctx, `insert into events (slug, titulo, inicia, estado) values ('jornada', 'Jornada', now() - interval '3 days', 'publicado') returning id`).Scan(&ev); err != nil {
		t.Fatal(err)
	}
	base := e.srv.URL + "/api/v1/admin/eventos/" + ev + "/fotos"

	if c, _ := subir(t, deposito, base, pixel); c != http.StatusForbidden {
		t.Fatalf("el depósito subió una foto: %d", c)
	}
	var ids []string
	for range 3 {
		c, m := subir(t, admin, base, pixel)
		if c != http.StatusCreated {
			t.Fatalf("subir: %d %v", c, m)
		}
		ids = append(ids, m["id"].(string))
	}
	if c, m := subir(t, admin, base, []byte("no soy una foto")); c != 422 || primerError(m) == "" {
		t.Errorf("un archivo que no es foto: %d %v", c, m)
	}

	// La última pasa a ser la portada.
	orden := []string{ids[2], ids[0], ids[1]}
	if c, m := pedir(t, admin, "PUT", base, map[string]any{"ids": orden}); c != 200 {
		t.Fatalf("ordenar: %d %v", c, m)
	}
	if c, m := pedir(t, admin, "PUT", base, map[string]any{"ids": orden[:2]}); c != 422 {
		t.Errorf("un orden con fotos de menos se aceptó: %d %v", c, m)
	}
	_, m := pedir(t, admin, "GET", base, nil)
	lista := m["_lista"]
	if l, _ := lista.([]any); len(l) != 3 || l[0].(map[string]any)["id"] != ids[2] {
		t.Fatalf("el orden: %v", lista)
	}

	if c, m := pedir(t, admin, "PUT", e.srv.URL+"/api/v1/admin/eventos-fotos/"+ids[2], map[string]any{"alt": "  La mesa   de corte "}); c != 200 || m["eventId"] != ev {
		t.Fatalf("describir: %d %v", c, m)
	}
	var alt string
	_ = e.pool.QueryRow(ctx, `select alt from event_photos where id = $1`, ids[2]).Scan(&alt)
	if alt != "La mesa de corte" {
		t.Errorf("la descripción quedó %q", alt)
	}

	var url string
	_ = e.pool.QueryRow(ctx, `select url from event_photos where id = $1`, ids[0]).Scan(&url)
	archivo := filepath.Join(carpeta, filepath.Base(url))
	if _, err := os.Stat(archivo); err != nil {
		t.Fatalf("la foto no está en el disco: %v", err)
	}
	if c, m := pedir(t, admin, "DELETE", e.srv.URL+"/api/v1/admin/eventos-fotos/"+ids[0], nil); c != 200 || m["eventId"] != ev {
		t.Fatalf("borrar: %d %v", c, m)
	}
	if _, err := os.Stat(archivo); !os.IsNotExist(err) {
		t.Error("la foto borrada sigue en el disco")
	}
	if c, _ := pedir(t, admin, "DELETE", e.srv.URL+"/api/v1/admin/eventos-fotos/"+ids[0], nil); c != 404 {
		t.Errorf("borrar dos veces: %d", c)
	}
}

// La crónica: el borrador se guarda sin tocar lo que ve el sitio; publicar
// lo pasa. Solo valen fotos de la galería del evento y enlaces seguros.
func TestCronicaDeEvento(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	admin := e.staff(t, "admin@prueba.test", sqlc.StaffRoleAdmin)
	var ev string
	_ = e.pool.QueryRow(ctx, `insert into events (slug, titulo, inicia, estado) values ('jornada', 'Jornada', now() - interval '3 days', 'publicado') returning id`).Scan(&ev)
	_, _ = e.pool.Exec(ctx, `insert into event_photos (event_id, url, orden) values ($1, '/subidas/evento-1.webp', 0)`, ev)
	ruta := e.srv.URL + "/api/v1/admin/eventos/" + ev + "/cronica"

	bloques := []map[string]any{
		{"id": "a", "tipo": "titulo", "texto": "Cómo fue"},
		{"id": "b", "tipo": "foto", "url": "/subidas/evento-1.webp", "ancho": "completo"},
		{"id": "c", "tipo": "video", "youtube": "https://youtu.be/dQw4w9WgXcQ"},
	}
	c, m := pedir(t, admin, "PUT", ruta, map[string]any{"bloques": bloques, "publicar": false})
	if c != 200 || m["sinPublicar"] != true || len(m["publicada"].([]any)) != 0 {
		t.Fatalf("borrador: %d %v", c, m)
	}
	if v := m["borrador"].([]any)[2].(map[string]any)["youtube"]; v != "dQw4w9WgXcQ" {
		t.Errorf("el video quedó %v", v)
	}
	var publicada *string
	_ = e.pool.QueryRow(ctx, `select cronica::text from events where id = $1`, ev).Scan(&publicada)
	if publicada != nil {
		t.Errorf("el borrador llegó al sitio: %s", *publicada)
	}

	c, m = pedir(t, admin, "PUT", ruta, map[string]any{"bloques": bloques, "publicar": true})
	if c != 200 || m["sinPublicar"] != false || len(m["publicada"].([]any)) != 3 || m["actualizada"] == nil {
		t.Fatalf("publicar: %d %v", c, m)
	}

	ajena := []map[string]any{{"id": "a", "tipo": "foto", "url": "/subidas/de-otro-evento.webp"}}
	if c, m := pedir(t, admin, "PUT", ruta, map[string]any{"bloques": ajena, "publicar": true}); c != 422 || primerError(m) == "" {
		t.Errorf("una foto de otro evento: %d %v", c, m)
	}
	peligroso := []map[string]any{{"id": "a", "tipo": "boton", "texto": "Clic", "enlace": "javascript:alert(1)"}}
	if c, _ := pedir(t, admin, "PUT", ruta, map[string]any{"bloques": peligroso, "publicar": false}); c != 422 {
		t.Errorf("un botón a javascript: %d", c)
	}
	_, m = pedir(t, admin, "GET", ruta, nil)
	if len(m["publicada"].([]any)) != 3 {
		t.Errorf("lo rechazado pisó lo publicado: %v", m)
	}
}
