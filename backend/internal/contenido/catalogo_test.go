package contenido

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// La clienta (28/11/2026): bajar el catálogo de Moldava pide nombre y
// WhatsApp, avisa a la casilla y queda en el panel aunque el correo no salga.
// El depósito no lo ve; marcarlo atendido lo pasa al final.
func TestCatalogoDeMoldava(t *testing.T) {
	e := armar(t)
	anon := &http.Client{}
	u := e.srv.URL + "/api/v1/contenido/catalogo-moldava"
	// Sin mails cargados, todo va a la casilla. La 00590 siembra el Gmail de
	// la maderera; acá se prueba el caso de la lista vacía.
	sinMailsDelReporte(t, e)

	if c, b := pedir(t, anon, "POST", u, map[string]string{"nombre": "Ana", "telefono": "123"}); c != 422 || !strings.Contains(string(b), "Revisá el WhatsApp") {
		t.Errorf("teléfono de juguete: %d %s", c, b)
	}
	c, b := pedir(t, anon, "POST", u, map[string]string{"nombre": "Ana Pérez", "telefono": "223 15 123-4567"})
	if c != 200 || !strings.Contains(string(b), `"url":"/moldava/catalogo-moldava-2026.pdf"`) {
		t.Fatalf("pedido: %d %s", c, b)
	}
	if n := len(e.correo.Enviados); n != 1 || e.correo.Enviados[0].Para != "info@prueba.test" || !strings.Contains(e.correo.Enviados[0].HTML, "wa.me/") {
		t.Fatalf("el aviso: %d %+v", n, e.correo.Enviados)
	}
	// Sin correo conectado, el pedido igual queda.
	e.correo.Simular = true
	if c, b := pedir(t, anon, "POST", u, map[string]string{"nombre": "Beto Gómez", "telefono": "+54 9 223 555-1234"}); c != 200 {
		t.Fatalf("sin correo: %d %s", c, b)
	}

	panel := e.srv.URL + "/api/v1/admin/contenido/catalogo-moldava"
	if c, _ := pedir(t, e.cliente(t, "deposito@prueba.test", "deposito"), "GET", panel, nil); c != 403 {
		t.Errorf("el depósito: %d", c)
	}
	adm := e.cliente(t, "admin@prueba.test", "admin")
	c, b = pedir(t, adm, "GET", panel, nil)
	var lista []PedidoDelCatalogo
	if c != 200 || json.Unmarshal(b, &lista) != nil || len(lista) != 2 || lista[0].Nombre != "Beto Gómez" || lista[0].WhatsApp == "" {
		t.Fatalf("panel: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "PUT", panel+"/"+lista[0].ID, map[string]bool{"atendido": true}); c != 204 {
		t.Fatalf("atender: %d %s", c, b)
	}
	_, b = pedir(t, adm, "GET", panel, nil)
	_ = json.Unmarshal(b, &lista)
	if lista[0].Nombre != "Ana Pérez" || lista[1].AtendidoAt == nil {
		t.Errorf("atendido al final: %s", b)
	}
}

// sinMailsDelReporte deja vacía la lista de mails del catálogo.
func sinMailsDelReporte(t *testing.T, e *entorno) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), `UPDATE site_settings SET valor = '' WHERE clave = $1`, ClaveMailsDelReporte); err != nil {
		t.Fatal(err)
	}
}
