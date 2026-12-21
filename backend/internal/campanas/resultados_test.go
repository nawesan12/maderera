package campanas

import (
	"context"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"mjbj/internal/sqlc"
)

// Después de mandar una oferta (casos de la dueña, 48): el píxel anota quién
// la abrió (sin IP ni navegador, y nada a quien se dio de baja), las ventas
// de los catorce días siguientes se atribuyen a la campaña y se cuentan las
// bajas.
func TestResultadosDeUnaCampana(t *testing.T) {
	e := armar(t)
	adm := e.staff(t, "admin@prueba.test", sqlc.StaffRoleAdmin)
	ven := e.staff(t, "vendedor@prueba.test", sqlc.StaffRoleVendedor)
	ctx := context.Background()
	e.cliente(t, "Carpintería Ruiz", "ruiz@prueba.test", "profesional", true)
	e.cliente(t, "Constructora Sur", "sur@prueba.test", "profesional", true)
	e.cliente(t, "Muebles Olmos", "olmos@prueba.test", "profesional", true)

	form := map[string]any{"asunto": "Fenólico 18 mm en oferta", "cuerpo": "Hola {{nombre}}\n\nEsta semana, 10 % menos.",
		"tipo": "profesional", "rubros": []string{}, "actividad": "", "meses": "6"}
	_, p := pedir(t, adm, "POST", e.srv.URL+"/api/v1/admin/campanas", form)
	id, _ := p["id"].(string)
	// La vista previa no lleva píxel.
	_, vp := pedir(t, adm, "POST", e.srv.URL+"/api/v1/admin/campanas/vista-previa", form)
	if html, _ := vp["html"].(string); html == "" || strings.Contains(html, "/abierto") {
		t.Fatalf("la vista previa: %v", vp)
	}
	if st, _ := pedir(t, adm, "POST", e.srv.URL+"/api/v1/admin/campanas/"+id+"/envio", nil); st != 200 {
		t.Fatalf("enviar: %d", st)
	}
	for i := 0; i < 2; i++ {
		if err := e.s.ProcesarTanda(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	if len(e.buzon.mensajes) != 3 {
		t.Fatalf("salieron %d", len(e.buzon.mensajes))
	}
	pixel := map[string]string{}
	re := regexp.MustCompile(`https://mjbj\.com\.ar/api/v1/campanas/([0-9a-f-]{36})/abierto`)
	for _, m := range e.buzon.mensajes {
		x := re.FindStringSubmatch(m.HTML)
		if x == nil || strings.Contains(m.Texto, "/abierto") {
			t.Fatalf("el correo a %s no lleva su píxel (o lo lleva el texto)", m.Para)
		}
		pixel[m.Para] = x[1]
	}

	// Ruiz lo abre dos veces (cuenta una); Olmos se da de baja y después lo
	// abre: no se anota.
	anon := &http.Client{}
	for _, para := range []string{"ruiz@prueba.test", "ruiz@prueba.test", "olmos@prueba.test"} {
		if para == "olmos@prueba.test" {
			if err := e.s.DarDeBaja(ctx, para, "enlace"); err != nil {
				t.Fatal(err)
			}
		}
		resp, err := anon.Get(e.srv.URL + "/api/v1/campanas/" + pixel[para] + "/abierto")
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/gif" || !strings.HasPrefix(string(b), "GIF89a") ||
			!strings.Contains(resp.Header.Get("Cache-Control"), "no-store") {
			t.Fatalf("píxel: %d %v", resp.StatusCode, resp.Header)
		}
	}
	// Un id que no es de nadie contesta igual.
	if resp, _ := anon.Get(e.srv.URL + "/api/v1/campanas/00000000-0000-4000-8000-000000000000/abierto"); resp.StatusCode != 200 {
		t.Fatalf("un id cualquiera: %d", resp.StatusCode)
	}

	// Ruiz compra a los tres días; Sur compra a los veinte (fuera) y un
	// pedido cancelado no cuenta.
	var ruiz, sur string
	_ = e.pool.QueryRow(ctx, `select id from customers where email = 'ruiz@prueba.test'`).Scan(&ruiz)
	_ = e.pool.QueryRow(ctx, `select id from customers where email = 'sur@prueba.test'`).Scan(&sur)
	for _, x := range []struct {
		numero, cliente, estado, dias string
		total                         float64
	}{{"C-1", ruiz, "entregado", "3", 120000}, {"C-2", ruiz, "cancelado", "4", 50000}, {"C-3", sur, "entregado", "20", 90000}} {
		if _, err := e.pool.Exec(ctx, `insert into orders (numero, contacto_nombre, customer_id, estado, total, created_at)
			values ($1, 'x', $2, $3::estado_pedido, $4, (select enviado_at from campana_envios where customer_id = $2) + ($5 || ' days')::interval)`,
			x.numero, x.cliente, x.estado, x.total, x.dias); err != nil {
			t.Fatal(err)
		}
	}

	if st, _ := pedir(t, ven, "GET", e.srv.URL+"/api/v1/admin/campanas/"+id+"/resultados", nil); st != http.StatusForbidden {
		t.Fatalf("el vendedor vio los resultados: %d", st)
	}
	st, r := pedir(t, adm, "GET", e.srv.URL+"/api/v1/admin/campanas/"+id+"/resultados", nil)
	if st != 200 || r["enviados"] != 3.0 || r["abrieron"] != 1.0 || r["compraron"] != 1.0 || r["vendido"] != 120000.0 || r["bajas"] != 1.0 || r["dias"] != 14.0 {
		t.Fatalf("resultados: %d %v", st, r)
	}
	ventas := r["ventas"].([]any)
	if len(ventas) != 1 || ventas[0].(map[string]any)["numero"] != "C-1" || ventas[0].(map[string]any)["abrio"] != true {
		t.Fatalf("ventas: %v", ventas)
	}
	ap := r["aperturas"].([]any)
	if len(ap) != 1 || ap[0].(map[string]any)["email"] != "ruiz@prueba.test" {
		t.Fatalf("aperturas: %v", ap)
	}
}
