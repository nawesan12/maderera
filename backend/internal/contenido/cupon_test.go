package contenido

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// El aviso «No te vayas» (00520): arranca prendido con los valores del
// pedido, se guarda entero o no se guarda, el código queda en mayúsculas y
// la bitácora dice qué pasó una sola vez.
func TestCuponDeSalida(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	adm := e.cliente(t, "admin@prueba.test", "admin")
	u := e.srv.URL + "/api/v1/admin/contenido/cupon-de-salida"

	// Lo que siembra la migración, como lo lee el sitio.
	c, b := pedir(t, &http.Client{}, "GET", e.srv.URL+"/api/v1/contenido/ajustes", nil)
	var aj map[string]string
	if c != 200 || json.Unmarshal(b, &aj) != nil {
		t.Fatalf("ajustes: %d %s", c, b)
	}
	if aj[ClaveCuponActivo] != "si" || aj[ClaveCuponCodigo] != "MADERERA2026" || aj[ClaveCuponPorcentaje] != "20" || aj[ClaveCuponHoras] != "24" {
		t.Errorf("sembrado: %v", aj)
	}

	// Nadie de afuera lo cambia.
	if c, _ := pedir(t, &http.Client{}, "PUT", u, map[string]any{}); c != 401 && c != 403 && c != 400 {
		t.Errorf("sin sesión: %d", c)
	}

	bien := func() map[string]any {
		return map[string]any{
			"activo": true, "titulo": "No te vayas", "texto": "Beneficio por {horas} h.",
			"codigo": "  maderera2026 ", "porcentaje": 15, "horas": 48,
			"mensaje": "Hola! Tengo el código {codigo} y quiero consultar por…",
		}
	}

	// Todo lo que está mal sale junto, y no se guarda nada.
	mal := bien()
	mal["porcentaje"], mal["horas"], mal["codigo"], mal["titulo"] = 0, 500, "con espacio", ""
	c, b = pedir(t, adm, "PUT", u, mal)
	if c != 422 {
		t.Fatalf("inválido: %d %s", c, b)
	}
	for _, campo := range []string{"porcentaje", "horas", "codigo", "titulo"} {
		if !strings.Contains(string(b), `"`+campo+`"`) {
			t.Errorf("falta el error de %s: %s", campo, b)
		}
	}
	var pct string
	_ = e.pool.QueryRow(ctx, `select valor from site_settings where clave = $1`, ClaveCuponPorcentaje).Scan(&pct)
	if pct != "20" {
		t.Errorf("guardó a medias: %q", pct)
	}

	// Un mensaje sin el código no le dice a quien atiende a qué viene.
	sinCodigo := bien()
	sinCodigo["mensaje"] = "Hola! Quiero consultar"
	if c, b := pedir(t, adm, "PUT", u, sinCodigo); c != 422 || !strings.Contains(string(b), "mensaje") {
		t.Errorf("mensaje sin código: %d %s", c, b)
	}
	// Con el código escrito a mano, en cualquier caja, vale.
	aMano := bien()
	aMano["mensaje"] = "Hola! Vengo con Maderera2026"
	if c, b := pedir(t, adm, "PUT", u, aMano); c != 204 {
		t.Errorf("mensaje con el código a mano: %d %s", c, b)
	}

	if c, b := pedir(t, adm, "PUT", u, bien()); c != 204 {
		t.Fatalf("guardar: %d %s", c, b)
	}
	var codigo, horas string
	_ = e.pool.QueryRow(ctx, `select valor from site_settings where clave = $1`, ClaveCuponCodigo).Scan(&codigo)
	_ = e.pool.QueryRow(ctx, `select valor from site_settings where clave = $1`, ClaveCuponHoras).Scan(&horas)
	if codigo != "MADERERA2026" || horas != "48" {
		t.Errorf("guardado: %q %q", codigo, horas)
	}
	renglones := func() []string {
		filas, err := e.pool.Query(ctx, `select descripcion from audit_log where entidad_id = 'cupon_salida' order by created_at, id`)
		if err != nil {
			t.Fatal(err)
		}
		defer filas.Close()
		var out []string
		for filas.Next() {
			var d string
			_ = filas.Scan(&d)
			out = append(out, d)
		}
		return out
	}
	if r := renglones(); len(r) != 2 || r[1] != "Cambió el aviso «No te vayas»: MADERERA2026, 15 % por 48 h" {
		t.Errorf("bitácora: %q", r)
	}
	// Guardar lo mismo no deja renglón.
	pedir(t, adm, "PUT", u, bien())
	if r := renglones(); len(r) != 2 {
		t.Errorf("guardar lo mismo dejó renglón: %q", r)
	}
	apagado := bien()
	apagado["activo"] = false
	pedir(t, adm, "PUT", u, apagado)
	if r := renglones(); len(r) != 3 || r[2] != "Apagó el aviso «No te vayas»" {
		t.Errorf("apagar: %q", r)
	}

	// Por la puerta del ajuste suelto valen las mismas reglas.
	a := e.srv.URL + "/api/v1/admin/contenido/ajustes/"
	if c, b := pedir(t, adm, "PUT", a+ClaveCuponPorcentaje, map[string]string{"valor": "veinte"}); c != 422 {
		t.Errorf("porcentaje suelto: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "PUT", a+ClaveCuponCodigo, map[string]string{"valor": "otro-codigo"}); c != 204 {
		t.Errorf("código suelto: %d %s", c, b)
	}
	_ = e.pool.QueryRow(ctx, `select valor from site_settings where clave = $1`, ClaveCuponCodigo).Scan(&codigo)
	if codigo != "OTRO-CODIGO" {
		t.Errorf("código suelto: %q", codigo)
	}

	// Y no aparece en «Textos del sitio»: tiene su tarjeta.
	_, b = pedir(t, adm, "GET", e.srv.URL+"/api/v1/admin/contenido/ajustes", nil)
	if strings.Contains(string(b), "cupon_salida") {
		t.Errorf("el aviso salió en Textos del sitio: %s", b)
	}
}

// Una base a la que le falta una clave (borrada a mano) la recupera al
// guardar, en vez de contestar «Ese ajuste no existe».
func TestCuponDeSalidaSinSembrar(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `delete from site_settings where clave = $1`, ClaveCuponMensaje); err != nil {
		t.Fatal(err)
	}
	adm := e.cliente(t, "admin@prueba.test", "admin")
	c, b := pedir(t, adm, "PUT", e.srv.URL+"/api/v1/admin/contenido/cupon-de-salida", map[string]any{
		"activo": true, "titulo": "No te vayas", "texto": "Texto", "codigo": "MADERERA2026",
		"porcentaje": 20, "horas": 24, "mensaje": "Hola! {codigo}",
	})
	if c != 204 {
		t.Fatalf("%d %s", c, b)
	}
	var m string
	_ = e.pool.QueryRow(ctx, `select valor from site_settings where clave = $1`, ClaveCuponMensaje).Scan(&m)
	if m != "Hola! {codigo}" {
		t.Errorf("mensaje: %q", m)
	}
}
