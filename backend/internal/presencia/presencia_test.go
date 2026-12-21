package presencia

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"mjbj/internal/api/presenciaapi"
	"mjbj/internal/auth"
	"mjbj/internal/contenido"
	"mjbj/internal/email"
	"mjbj/internal/limites"
	"mjbj/internal/plataforma"
	"mjbj/internal/pruebas"
	"mjbj/internal/sqlc"
)

var ahoraFijo = time.Date(2026, 12, 20, 12, 0, 30, 0, time.UTC)

func TestLimpiar(t *testing.T) {
	for entra, sale := range map[string]string{
		"/catalogo?q=fenolico": "/catalogo",
		"/Catalogo/MDF-18/":    "/catalogo/mdf-18",
		"/":                    "/",
		"/admin/pedidos":       "",
		"/mi-cuenta":           "",
		"/pedido/PED-1":        "",
		"https://otro.com/":    "",
		"/<script>":            "",
	} {
		if got := LimpiarRuta(entra); got != sale {
			t.Errorf("LimpiarRuta(%q) = %q, quería %q", entra, got, sale)
		}
	}
	for entra, sale := range map[string]string{
		"  Tirantes   de PINO ": "tirantes de pino",
		"ana@correo.com":        "",
		"223 15 555-1234":       "",
		"18":                    "18",
	} {
		if got := LimpiarBusqueda(entra); got != sale {
			t.Errorf("LimpiarBusqueda(%q) = %q, quería %q", entra, got, sale)
		}
	}
	if !EsRobot("Mozilla/5.0 (compatible; Googlebot/2.1)") || !EsRobot("WhatsApp/2.23") || !EsRobot("") ||
		EsRobot("Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 Safari/604.1") {
		t.Error("robots mal detectados")
	}
	f := nuevoFreno(2)
	if !f.permitido("1.1.1.1", ahoraFijo) || !f.permitido("1.1.1.1", ahoraFijo) || f.permitido("1.1.1.1", ahoraFijo) || !f.permitido("2.2.2.2", ahoraFijo) {
		t.Error("el freno por IP no frena")
	}
}

func TestElSitioYLaPresencia(t *testing.T) {
	pool := pruebas.Base(t)
	ctx := context.Background()
	silencio := slog.New(slog.NewTextHandler(io.Discard, nil))
	ses := auth.Nuevo(auth.Config{Secreto: "secreto-de-prueba-de-la-presencia-de-32-caract", URL: "http://localhost"}, pool)
	m := http.NewServeMux()
	presenciaapi.HandlerWithOptions(
		presenciaapi.NewStrictHandlerWithOptions(NuevaAPI(Nuevo(pool, silencio), limites.Nuevo(sqlc.New(pool), silencio), nil, email.Elegir(email.Config{}, silencio), contenido.ConfigContacto{}),
			[]presenciaapi.StrictMiddlewareFunc{plataforma.ConPedido[presenciaapi.StrictHandlerFunc]},
			presenciaapi.StrictHTTPServerOptions{RequestErrorHandlerFunc: plataforma.ErrorDePedido, ResponseErrorHandlerFunc: plataforma.ErrorDeRespuesta(silencio)}),
		presenciaapi.StdHTTPServerOptions{BaseRouter: m},
	)
	spec, _ := presenciaapi.GetSwagger()
	validar, _ := plataforma.ValidarContra(spec)
	spec2, _ := presenciaapi.GetSwagger()
	srv := httptest.NewServer(pruebas.ConContrato(t, spec2, ses.Middleware(validar(m))))
	defer srv.Close()

	navegador := "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) Safari/604.1"
	mandar := func(c *http.Client, metodo, ruta, cuerpo, agente string, cookies ...*http.Cookie) (int, string) {
		t.Helper()
		r, _ := http.NewRequest(metodo, srv.URL+ruta, bytes.NewBufferString(cuerpo))
		if cuerpo != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		r.Header.Set("User-Agent", agente)
		for _, k := range cookies {
			r.AddCookie(k)
		}
		res, err := c.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	anonimo := &http.Client{}
	entrar := func(correo string, rol sqlc.StaffRole) *http.Client {
		if _, err := ses.AltaDeStaff(ctx, correo, "una clave larga", "Persona", rol); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		if _, err := ses.Entrar(ctx, w, correo, "una clave larga", "", "", true); err != nil {
			t.Fatal(err)
		}
		jar, _ := cookiejar.New(nil)
		u, _ := http.NewRequest("GET", srv.URL, nil)
		jar.SetCookies(u.URL, w.Result().Cookies())
		return &http.Client{Jar: jar}
	}
	admin := entrar("dueña@prueba.test", sqlc.StaffRoleAdmin)
	vendedor := entrar("vende@prueba.test", sqlc.StaffRoleVendedor)
	deposito := entrar("depo@prueba.test", sqlc.StaffRoleDeposito)

	// Las visitas: la primera de la pestaña con su origen, otra página, una
	// búsqueda que no dio nada, un robot y el panel (estos dos no cuentan).
	for _, v := range []struct{ cuerpo, agente string }{
		{`{"ruta":"/","nueva":true,"origen":"Instagram"}`, navegador},
		{`{"ruta":"/catalogo?q=tirantes","busqueda":"Tirantes de lapacho","resultados":0}`, navegador},
		{`{"ruta":"/catalogo","busqueda":"fenolico","resultados":12}`, navegador},
		{`{"ruta":"/","nueva":true}`, "Mozilla/5.0 (compatible; Googlebot/2.1)"},
		{`{"ruta":"/admin/pedidos","nueva":true}`, navegador},
	} {
		if s, b := mandar(anonimo, "POST", "/api/v1/sitio/visita", v.cuerpo, v.agente); s != 204 {
			t.Fatalf("visita: %d %s", s, b)
		}
	}
	s, b := mandar(admin, "GET", "/api/v1/admin/sitio/visitas?dias=7", "", navegador)
	var tab Tablero
	_ = json.Unmarshal([]byte(b), &tab)
	if s != 200 || tab.Visitas != 1 || tab.Paginas != 3 || len(tab.PorDia) != 7 || tab.PorDia[6].Paginas != 3 {
		t.Fatalf("tablero: %d %s", s, b)
	}
	if len(tab.MasVistas) != 2 || tab.MasVistas[0] != (PaginaVista{"/catalogo", 2}) {
		t.Errorf("más vistas: %+v", tab.MasVistas)
	}
	if len(tab.SinResultado) != 1 || tab.SinResultado[0].Termino != "tirantes de lapacho" || len(tab.Buscadas) != 2 {
		t.Errorf("búsquedas: %+v / %+v", tab.SinResultado, tab.Buscadas)
	}
	if len(tab.Origenes) != 1 || tab.Origenes[0] != (OrigenDeVisitas{"instagram", 1}) {
		t.Errorf("orígenes: %+v", tab.Origenes)
	}
	if s, _ := mandar(vendedor, "GET", "/api/v1/admin/sitio/visitas", "", navegador); s != 403 {
		t.Errorf("el vendedor ve las visitas: %d", s)
	}

	// «Pedinos que lo consigamos», con la cookie del link de Instagram.
	origen := &http.Cookie{Name: "mjbj_origen", Value: "instagram"}
	if s, b := mandar(anonimo, "POST", "/api/v1/sitio/conseguir", `{"nombre":"Marta","busqueda":"tirantes de lapacho"}`, navegador); s != 422 || !strings.Contains(b, "WhatsApp o un correo") {
		t.Errorf("sin contacto: %d %s", s, b)
	}
	s, b = mandar(anonimo, "POST", "/api/v1/sitio/conseguir", `{"nombre":"Marta Giménez","telefono":"223 15 555-1234","busqueda":"tirantes de lapacho"}`, navegador, origen)
	if s != 200 || !strings.Contains(b, `"numero"`) {
		t.Fatalf("conseguir: %d %s", s, b)
	}
	s, b = mandar(vendedor, "GET", "/api/v1/admin/consultas", "", navegador)
	var lista struct {
		Consultas []ConsultaWeb
		Nuevas    int
	}
	_ = json.Unmarshal([]byte(b), &lista)
	if s != 200 || lista.Nuevas != 1 || len(lista.Consultas) != 1 {
		t.Fatalf("bandeja: %d %s", s, b)
	}
	c := lista.Consultas[0]
	if c.Tipo != "conseguir" || c.VinoDe == nil || *c.VinoDe != "instagram" || c.WhatsApp == nil ||
		!strings.HasPrefix(*c.WhatsApp, "https://wa.me/5492235551234?text=Hola%20Marta") || !strings.Contains(c.Mensaje, "tirantes de lapacho") {
		t.Errorf("la consulta: %+v", c)
	}
	if s, _ := mandar(deposito, "GET", "/api/v1/admin/consultas", "", navegador); s != 403 {
		t.Errorf("el depósito ve las consultas: %d", s)
	}
	s, b = mandar(vendedor, "POST", "/api/v1/admin/consultas/"+c.ID+"/estado", `{"estado":"contestada"}`, navegador)
	if s != 200 || !strings.Contains(b, `"estado":"contestada"`) || !strings.Contains(b, `"atendidaPor":"Persona"`) {
		t.Errorf("contestada: %d %s", s, b)
	}
	if _, b := mandar(vendedor, "GET", "/api/v1/admin/consultas", "", navegador); !strings.Contains(b, `"nuevas":0`) {
		t.Errorf("sigue nueva: %s", b)
	}
	if _, b := mandar(vendedor, "GET", "/api/v1/admin/consultas?estado=todas", "", navegador); !strings.Contains(b, "Marta") {
		t.Errorf("todas: %s", b)
	}

	// De dónde vienen: lo que compró en la tienda quien llegó por Instagram.
	if _, err := pool.Exec(ctx, `INSERT INTO orders (numero, contacto_nombre, origen, estado, total, vino_de) VALUES
		('PED-IG', 'Marta', 'tienda', 'pendiente', 150000, 'instagram'),
		('PED-NO', 'Marta', 'tienda', 'cancelado', 99000, 'instagram'),
		('PED-DI', 'Juan', 'tienda', 'pendiente', 20000, NULL),
		('PED-MO', 'Juan', 'mostrador', 'entregado', 5000, NULL)`); err != nil {
		t.Fatal(err)
	}
	s, b = mandar(admin, "GET", "/api/v1/admin/sitio/origenes", "", navegador)
	var filas []FilaDeOrigen
	_ = json.Unmarshal([]byte(b), &filas)
	if s != 200 || len(filas) != 2 || filas[0] != (FilaDeOrigen{"instagram", 1, 1, 0, 1, 150000}) || filas[1] != (FilaDeOrigen{"directo", 0, 0, 0, 1, 20000}) {
		t.Errorf("por origen: %d %s", s, b)
	}
	if s, _ := mandar(vendedor, "GET", "/api/v1/admin/sitio/origenes", "", navegador); s != 403 {
		t.Errorf("el vendedor ve las ventas por origen: %d", s)
	}

	// La letra del panel, de cada persona.
	if _, b := mandar(deposito, "GET", "/api/v1/admin/mi-letra", "", navegador); b != `{"tamano":"normal"}`+"\n" {
		t.Errorf("letra de arranque: %q", b)
	}
	if s, b := mandar(deposito, "PUT", "/api/v1/admin/mi-letra", `{"tamano":"muy-grande"}`, navegador); s != 200 {
		t.Errorf("cambiar la letra: %d %s", s, b)
	}
	if _, b := mandar(deposito, "GET", "/api/v1/admin/mi-letra", "", navegador); !strings.Contains(b, "muy-grande") {
		t.Errorf("no quedó guardada: %s", b)
	}
	if _, b := mandar(vendedor, "GET", "/api/v1/admin/mi-letra", "", navegador); !strings.Contains(b, `"normal"`) {
		t.Errorf("la del vendedor cambió: %s", b)
	}
	if s, _ := mandar(deposito, "PUT", "/api/v1/admin/mi-letra", `{"tamano":"enorme"}`, navegador); s != 400 && s != 422 {
		t.Errorf("tamaño inventado: %d", s)
	}
}
