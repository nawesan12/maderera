package cuentas

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"mjbj/internal/auth"
)

// La dueña maneja sola las cuentas (panel sin objeciones, 17/12/2026): ve
// quién no eligió todavía su contraseña y qué admin no tiene PIN, blanquea la
// clave de alguien (la vieja deja de servir y se le cierran las sesiones),
// le borra el PIN a otro admin y vuelve a habilitar a alguien dado de baja
// con el puesto que tenía. Lo propio no se toca desde acá. El cambio de
// puesto vale en el pedido siguiente de la sesión abierta.
func TestPersonalLaDuenaManejaLasCuentas(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	adm := e.staff(t, "duena@prueba.test", "admin")
	otro := e.staff(t, "socio@prueba.test", "admin")
	ven := e.staff(t, "vende@prueba.test", "vendedor")
	e.staff(t, "conta@prueba.test", "contador")
	u := e.srv.URL + "/api/v1/admin/personal"

	ids := map[string]auth.Persona{}
	leer := func() {
		t.Helper()
		_, cuerpo := pedir(t, adm, "GET", u, nil)
		var lista []auth.Persona
		if err := json.Unmarshal([]byte(cuerpo), &lista); err != nil {
			t.Fatal(cuerpo)
		}
		for _, p := range lista {
			ids[p.Correo] = p
		}
		if lista[len(lista)-1].Rol != "contador" {
			t.Errorf("el contador va al final: %s", cuerpo)
		}
	}
	leer()
	if !ids["vende@prueba.test"].ConClave || ids["socio@prueba.test"].ConPIN {
		t.Fatalf("estado inicial: %+v", ids)
	}

	// El cambio de puesto vale enseguida en la sesión abierta.
	if c, _ := pedir(t, ven, "GET", u, nil); c != 403 {
		t.Fatalf("el vendedor no entra: %d", c)
	}
	if c, _ := pedir(t, adm, "POST", u+"/"+ids["vende@prueba.test"].ID+"/puesto", map[string]string{"rol": "admin"}); c != 200 {
		t.Fatal("a admin")
	}
	if c, _ := pedir(t, ven, "GET", u, nil); c != 200 {
		t.Fatalf("con la misma sesión, ya es admin: %d", c)
	}
	if c, _ := pedir(t, adm, "POST", u+"/"+ids["vende@prueba.test"].ID+"/puesto", map[string]string{"rol": "vendedor"}); c != 200 {
		t.Fatal("de vuelta")
	}
	if c, _ := pedir(t, ven, "GET", u, nil); c != 403 {
		t.Fatalf("y deja de serlo enseguida: %d", c)
	}

	// Blanquear: la clave vieja no sirve, la sesión se cierra y el link pone
	// una nueva.
	c, cuerpo := pedir(t, adm, "POST", u+"/"+ids["vende@prueba.test"].ID+"/clave", nil)
	var r struct{ Ok, Enlace, Nombre string }
	if err := json.Unmarshal([]byte(cuerpo), &r); err != nil || c != 200 || !strings.Contains(r.Enlace, "/entrar/clave/") {
		t.Fatalf("blanquear: %d %s", c, cuerpo)
	}
	if c, _ := pedir(t, ven, "GET", u, nil); c != 401 {
		t.Errorf("la sesión del blanqueado sigue abierta: %d", c)
	}
	if _, err := e.ses.Entrar(ctx, httptest.NewRecorder(), "vende@prueba.test", "una clave larga", "", "", true); err == nil {
		t.Error("la clave vieja sigue entrando")
	}
	leer()
	if ids["vende@prueba.test"].ConClave {
		t.Error("figura con clave")
	}
	token := r.Enlace[strings.LastIndex(r.Enlace, "/")+1:]
	if _, err := e.ses.PonerClaveConEnlace(ctx, token, "la clave nueva"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ses.Entrar(ctx, httptest.NewRecorder(), "vende@prueba.test", "la clave nueva", "", "", true); err != nil {
		t.Errorf("no entra con la nueva: %v", err)
	}
	if c, _ := pedir(t, adm, "POST", u+"/"+ids["duena@prueba.test"].ID+"/clave", nil); c != 422 {
		t.Errorf("la propia se blanquea desde acá: %d", c)
	}

	// El PIN de otro admin: se borra, no se ve.
	hash, _ := auth.HashearPIN("123456")
	_, _ = e.pool.Exec(ctx, `UPDATE "user" SET pin_autorizacion = $2 WHERE id = $1`, ids["socio@prueba.test"].ID, hash)
	leer()
	if !ids["socio@prueba.test"].ConPIN {
		t.Fatal("no figura el PIN")
	}
	if c, cuerpo := pedir(t, adm, "DELETE", u+"/"+ids["socio@prueba.test"].ID+"/pin", nil); c != 200 {
		t.Fatalf("borrar PIN: %d %s", c, cuerpo)
	}
	if c, _ := pedir(t, adm, "DELETE", u+"/"+ids["socio@prueba.test"].ID+"/pin", nil); c != 422 {
		t.Errorf("borrar un PIN que no hay: %d", c)
	}
	if c, _ := pedir(t, otro, "DELETE", u+"/"+ids["socio@prueba.test"].ID+"/pin", nil); c != 422 {
		t.Errorf("el propio se borra desde acá: %d", c)
	}

	// Baja y vuelta, con el puesto que tenía.
	if c, _ := pedir(t, adm, "POST", u+"/"+ids["conta@prueba.test"].ID+"/baja", nil); c != 200 {
		t.Fatal("baja del contador")
	}
	_, cuerpo = pedir(t, adm, "GET", u+"/bajas", nil)
	var bajas []auth.ExPersona
	if err := json.Unmarshal([]byte(cuerpo), &bajas); err != nil || len(bajas) != 1 || bajas[0].RolAnterior != "contador" {
		t.Fatalf("bajas: %s", cuerpo)
	}
	c, cuerpo = pedir(t, adm, "POST", u+"/"+bajas[0].ID+"/reactivar", nil)
	if c != 200 || !strings.Contains(cuerpo, "/entrar/clave/") {
		t.Fatalf("reactivar: %d %s", c, cuerpo)
	}
	leer()
	if ids["conta@prueba.test"].Rol != "contador" {
		t.Errorf("vuelve con otro puesto: %+v", ids["conta@prueba.test"])
	}
	_, cuerpo = pedir(t, adm, "GET", u+"/bajas", nil)
	if strings.TrimSpace(cuerpo) != "[]" {
		t.Errorf("sigue entre las bajas: %s", cuerpo)
	}
	if c, _ := pedir(t, adm, "POST", u+"/"+bajas[0].ID+"/reactivar", nil); c != 404 {
		t.Errorf("reactivar dos veces: %d", c)
	}

	// Nadie deja a la empresa sin admins: la dueña se va y el socio, que
	// queda solo, no se puede dar de baja ni sacarse el puesto.
	if c, _ := pedir(t, otro, "POST", u+"/"+ids["duena@prueba.test"].ID+"/baja", nil); c != 200 {
		t.Fatal("baja de la dueña")
	}
	if c, _ := pedir(t, otro, "POST", u+"/"+ids["socio@prueba.test"].ID+"/baja", nil); c != 422 {
		t.Errorf("su propia baja: %d", c)
	}
	if c, _ := pedir(t, otro, "POST", u+"/"+ids["socio@prueba.test"].ID+"/puesto", map[string]string{"rol": "vendedor"}); c != 422 {
		t.Errorf("su propio puesto: %d", c)
	}
}
