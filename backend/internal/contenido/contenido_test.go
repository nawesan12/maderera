package contenido

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"mjbj/internal/api/contenidoapi"
	"mjbj/internal/auth"
	"mjbj/internal/email"
	"mjbj/internal/limites"
	"mjbj/internal/plataforma"
	"mjbj/internal/pruebas"
	reglasdel "mjbj/internal/reglas"
	"mjbj/internal/sqlc"
	"mjbj/internal/subidas"
)

var silencio = slog.New(slog.NewTextHandler(io.Discard, nil))

// correoFalso guarda lo que se mandó; Simular hace de proveedor «demo».
type correoFalso struct {
	Simular  bool
	Enviados []email.Mensaje
}

func (*correoFalso) Nombre() string { return "falso" }
func (c *correoFalso) Real() bool   { return !c.Simular }
func (c *correoFalso) Enviar(_ context.Context, m email.Mensaje) email.Resultado {
	if c.Simular {
		return email.Resultado{Simulado: true}
	}
	c.Enviados = append(c.Enviados, m)
	return email.Resultado{Enviado: true, ID: "msg-1"}
}

type entorno struct {
	correo  *correoFalso
	srv     *httptest.Server
	pool    *pgxpool.Pool
	carpeta string
	privada string
	ses     *auth.Servicio
}

func armar(t *testing.T) *entorno { return armarCon(t, ConfigGoogle{}) }

func armarCon(t *testing.T, google ConfigGoogle) *entorno {
	t.Helper()
	pool := pruebas.Base(t)
	carpeta, privada := t.TempDir(), t.TempDir()
	e := &entorno{correo: &correoFalso{}, privada: privada}
	ses := auth.Nuevo(auth.Config{Secreto: "secreto-de-prueba-de-contenido-32-caracteres", URL: "http://localhost"}, pool)
	m := http.NewServeMux()
	api := NuevaAPI(Nuevo(pool, subidas.Nuevo(subidas.Config{Carpeta: carpeta, CarpetaPrivada: privada}), silencio), google, ConfigContacto{Casilla: "info@prueba.test", Sitio: "https://mjbj.com.ar"}, e.correo, limites.Nuevo(sqlc.New(pool), silencio))
	api.Rutas(m)
	contenidoapi.HandlerWithOptions(
		contenidoapi.NewStrictHandlerWithOptions(api,
			[]contenidoapi.StrictMiddlewareFunc{plataforma.ConPedido[contenidoapi.StrictHandlerFunc]},
			contenidoapi.StrictHTTPServerOptions{RequestErrorHandlerFunc: plataforma.ErrorDePedido, ResponseErrorHandlerFunc: plataforma.ErrorDeRespuesta(silencio)}),
		contenidoapi.StdHTTPServerOptions{BaseRouter: m},
	)
	spec, err := contenidoapi.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	validar, err := plataforma.ValidarContra(spec)
	if err != nil {
		t.Fatal(err)
	}
	spec2, _ := contenidoapi.GetSwagger()
	srv := httptest.NewServer(pruebas.ConContrato(t, spec2, ses.Middleware(validar(m))))
	t.Cleanup(srv.Close)
	e.srv, e.pool, e.carpeta, e.ses = srv, pool, carpeta, ses
	return e
}

// cliente entra como alguien y devuelve un http.Client con su cookie.
func (e *entorno) cliente(t *testing.T, correo string, rol string) *http.Client {
	t.Helper()
	ctx := context.Background()
	if rol == "admin" || rol == "deposito" || rol == "contador" {
		if _, err := e.ses.AltaDeStaff(ctx, correo, "una clave larga", "Persona", sqlc.StaffRole(rol)); err != nil {
			t.Fatal(err)
		}
	} else if _, err := e.ses.AltaDeCliente(ctx, correo, "una clave larga", "Juan Cliente"); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	if _, err := e.ses.Entrar(ctx, w, correo, "una clave larga", "", "", true); err != nil {
		t.Fatal(err)
	}
	jar, _ := cookiejar.New(nil)
	u, _ := http.NewRequest("GET", e.srv.URL, nil)
	jar.SetCookies(u.URL, w.Result().Cookies())
	return &http.Client{Jar: jar}
}

func pedir(t *testing.T, c *http.Client, metodo, url string, cuerpo any) (int, []byte) {
	t.Helper()
	var r io.Reader
	tipo := ""
	switch b := cuerpo.(type) {
	case nil:
	case *multipart.Writer:
		t.Fatal("usar formulario()")
	case formulario:
		r, tipo = bytes.NewReader(b.datos), b.tipo
	default:
		crudo, _ := json.Marshal(b)
		r, tipo = bytes.NewReader(crudo), "application/json"
	}
	req, _ := http.NewRequest(metodo, url, r)
	if tipo != "" {
		req.Header.Set("Content-Type", tipo)
	}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, out
}

type formulario struct {
	datos []byte
	tipo  string
}

func armarFormulario(campos map[string]string, imagen []byte) formulario {
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for k, v := range campos {
		_ = w.WriteField(k, v)
	}
	if imagen != nil {
		h := make(map[string][]string)
		h["Content-Disposition"] = []string{`form-data; name="imagen"; filename="foto.png"`}
		h["Content-Type"] = []string{"image/png"}
		p, _ := w.CreatePart(h)
		_, _ = p.Write(imagen)
	}
	_ = w.Close()
	return formulario{b.Bytes(), w.FormDataContentType()}
}

var png = append([]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}, make([]byte, 64)...)

// sinBannersSembrados borra la portada que siembra la 00478 (la del galpón,
// si no había ninguna al aire): estas pruebas cuentan banners desde cero.
func sinBannersSembrados(t *testing.T, e *entorno) {
	t.Helper()
	if _, err := e.pool.Exec(context.Background(), `DELETE FROM banners`); err != nil {
		t.Fatal(err)
	}
}

func TestBannersYPromos(t *testing.T) {
	e := armar(t)
	sinBannersSembrados(t, e)
	adm := e.cliente(t, "admin@prueba.test", "admin")
	dep := e.cliente(t, "deposito@prueba.test", "deposito")
	anon := &http.Client{}
	u := e.srv.URL + "/api/v1/"

	// Solo el admin edita el contenido (ACCESO de /admin/contenido).
	if c, _ := pedir(t, dep, "GET", u+"admin/contenido/banners", nil); c != 403 {
		t.Errorf("depósito vio los banners del panel: %d", c)
	}
	if c, _ := pedir(t, anon, "GET", u+"admin/contenido/banners", nil); c != 401 {
		t.Errorf("sin sesión: %d", c)
	}

	// Un banner con imagen, al aire desde hoy.
	hoy := time.Now().In(argentina).Format("2006-01-02")
	if c, b := pedir(t, adm, "POST", u+"admin/contenido/banners", armarFormulario(map[string]string{
		"ubicacion": "portada", "titulo": "Liquidación de fenólicos", "etiqueta": "Oferta", "desde": hoy, "activo": "on", "orden": "1",
	}, png)); c != 201 {
		t.Fatalf("crear banner: %d %s", c, b)
	}
	c, b := pedir(t, anon, "GET", u+"contenido/banners?ubicacion=portada", nil)
	var publicados []Banner
	_ = json.Unmarshal(b, &publicados)
	if c != 200 || len(publicados) != 1 || publicados[0].ImagenURL == nil || !strings.HasPrefix(*publicados[0].ImagenURL, "/subidas/banner-") {
		t.Fatalf("banners publicados: %d %s", c, b)
	}
	foto := filepath.Join(e.carpeta, strings.TrimPrefix(*publicados[0].ImagenURL, "/subidas/"))
	if _, err := os.Stat(foto); err != nil {
		t.Fatal("la imagen no quedó en disco")
	}
	// Con fecha de fin antes del inicio: no.
	if c, b := pedir(t, adm, "PUT", u+"admin/contenido/banners/"+publicados[0].ID, armarFormulario(map[string]string{
		"ubicacion": "portada", "titulo": "Liquidación", "desde": hoy, "hasta": "2020-01-01", "activo": "on",
	}, nil)); c != 422 || !strings.Contains(string(b), "anterior a la de inicio") {
		t.Errorf("fechas al revés: %d %s", c, b)
	}
	// Apagarlo: sale del sitio, la imagen se conserva.
	if c, b := pedir(t, adm, "PUT", u+"admin/contenido/banners/"+publicados[0].ID, armarFormulario(map[string]string{
		"ubicacion": "portada", "titulo": "Liquidación de fenólicos",
	}, nil)); c != 204 {
		t.Fatalf("apagar: %d %s", c, b)
	}
	if _, b := pedir(t, anon, "GET", u+"contenido/banners?ubicacion=portada", nil); string(b) != "[]\n" {
		t.Errorf("un banner apagado sigue al aire: %s", b)
	}
	if _, err := os.Stat(foto); err != nil {
		t.Error("editar sin imagen nueva borró la que tenía")
	}
	// Borrarlo borra la imagen.
	if c, _ := pedir(t, adm, "DELETE", u+"admin/contenido/banners/"+publicados[0].ID, nil); c != 204 {
		t.Fatal("borrar")
	}
	if _, err := os.Stat(foto); !os.IsNotExist(err) {
		t.Error("la imagen quedó en disco después de borrar el banner")
	}
	var anotadas int
	_ = e.pool.QueryRow(context.Background(), `select count(*) from audit_log where entidad = 'banner'`).Scan(&anotadas)
	if anotadas != 3 {
		t.Errorf("la bitácora tiene %d acciones sobre banners, tenían que ser 3", anotadas)
	}

	// Una promo que vence hoy: vale todo el día, y la fecha va en hora de acá.
	if c, b := pedir(t, adm, "POST", u+"admin/contenido/promos", armarFormulario(map[string]string{
		"medio": "Banco Provincia", "titulo": "30 % los jueves", "quienPaga": "banco", "vigenciaHasta": hoy, "activo": "on",
	}, nil)); c != 204 {
		t.Fatalf("crear promo: %d %s", c, b)
	}
	_, b = pedir(t, anon, "GET", u+"contenido/promos", nil)
	var promos []PromoVigente
	_ = json.Unmarshal(b, &promos)
	if len(promos) != 1 || promos[0].VigenciaHasta != time.Now().In(argentina).Format("02/01/06") {
		t.Errorf("promos: %s", b)
	}
	if c, b := pedir(t, adm, "POST", u+"admin/contenido/promos", armarFormulario(map[string]string{
		"medio": "Naranja X", "titulo": "Cuotas", "quienPaga": "el vecino",
	}, nil)); c != 422 || !strings.Contains(string(b), "quién pone el descuento") {
		t.Errorf("quién paga inválido: %d %s", c, b)
	}
}

func TestAjustesYResenas(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	adm := e.cliente(t, "admin@prueba.test", "admin")
	juan := e.cliente(t, "juan@prueba.test", "cliente")
	anon := &http.Client{}
	u := e.srv.URL + "/api/v1/"

	_, _ = e.pool.Exec(ctx, `insert into site_settings (clave, valor) values ('telefono', '223 000')`)
	if c, _ := pedir(t, adm, "PUT", u+"admin/contenido/ajustes/telefono", map[string]string{"valor": "223 590-3118"}); c != 204 {
		t.Fatal("guardar ajuste")
	}
	// El contador también: su Inicio lee la etiqueta del circuito.
	if c, _ := pedir(t, e.cliente(t, "contador@prueba.test", "contador"), "GET", u+"panel/ajustes", nil); c != 200 {
		t.Errorf("ajustes del panel para el contador: %d", c)
	}
	// El personal ve todos; la consulta pública, solo los que usa el sitio.
	if _, b := pedir(t, adm, "GET", u+"panel/ajustes", nil); !strings.Contains(string(b), `"telefono":"223 590-3118"`) {
		t.Errorf("ajustes del panel: %s", b)
	}
	if _, b := pedir(t, anon, "GET", u+"contenido/ajustes", nil); strings.Contains(string(b), `"telefono"`) {
		t.Errorf("la consulta pública muestra un ajuste interno: %s", b)
	}
	for _, c := range []struct {
		quien *http.Client
		donde string
		esp   int
	}{{anon, "sin sesión", 401}, {juan, "un cliente", 403}} {
		if got, _ := pedir(t, c.quien, "GET", u+"panel/ajustes", nil); got != c.esp {
			t.Errorf("ajustes del panel para %s: %d, quería %d", c.donde, got, c.esp)
		}
	}
	if c, _ := pedir(t, adm, "PUT", u+"admin/contenido/ajustes/no-existe", map[string]string{"valor": "x"}); c != 404 {
		t.Errorf("ajuste inexistente: %d", c)
	}
	// El tope de mensajes de WhatsApp es un número, y no sale entre los textos.
	if c, _ := pedir(t, adm, "PUT", u+"admin/contenido/ajustes/whatsapp_tope_mensajes", map[string]string{"valor": "mil"}); c != 422 {
		t.Errorf("tope de mensajes con letras: %d", c)
	}
	if c, _ := pedir(t, adm, "PUT", u+"admin/contenido/ajustes/whatsapp_tope_mensajes", map[string]string{"valor": "800"}); c != 204 {
		t.Errorf("tope de mensajes: %d", c)
	}
	if _, b := pedir(t, adm, "GET", u+"admin/contenido/ajustes", nil); strings.Contains(string(b), "whatsapp_tope_mensajes") {
		t.Errorf("el tope de mensajes tiene su pantalla: %s", b)
	}
	// El bot, el número humano y el umbral de candidatos se cambian en su
	// pantalla, no como un texto del sitio (M2S1-043, M2S2-093).
	_, _ = e.pool.Exec(ctx, `insert into site_settings (clave, valor) values ('whatsapp_bot', 'no'), ('whatsapp_numero_humano', ''), ('catalogo.meses_sin_vender_baja', '12') on conflict (clave) do nothing`)
	if _, b := pedir(t, adm, "GET", u+"admin/contenido/ajustes", nil); strings.Contains(string(b), "whatsapp_bot") ||
		strings.Contains(string(b), "whatsapp_numero_humano") || strings.Contains(string(b), "meses_sin_vender_baja") || !strings.Contains(string(b), "telefono") {
		t.Errorf("los textos del sitio traen ajustes de otra pantalla: %s", b)
	}
	// Los de la tienda sí: la tarjeta «Qué muestra el sitio» los lee de acá, y
	// sin ellos los daba por encendidos (mes 23).
	_, _ = e.pool.Exec(ctx, `insert into site_settings (clave, valor) values ('tienda_activa', 'no'), ('stock_visible', 'no') on conflict (clave) do update set valor = 'no'`)
	if _, b := pedir(t, adm, "GET", u+"admin/contenido/ajustes", nil); !strings.Contains(string(b), "tienda_activa") || !strings.Contains(string(b), "stock_visible") {
		t.Errorf("los ajustes no traen los interruptores de la tienda: %s", b)
	}
	_, _ = e.pool.Exec(ctx, `update site_settings set valor = 'si' where clave in ('tienda_activa', 'stock_visible')`)

	// Juan compró un fenólico y el pedido se entregó.
	var producto, variante, categoria, orderID, clienteID string
	_ = e.pool.QueryRow(ctx, `insert into categories (slug, name, description) values ('placas', 'Placas', '') returning id`).Scan(&categoria)
	_ = e.pool.QueryRow(ctx, `insert into products (slug, name, category_id, description) values ('fenolico', 'Fenólico', $1, '') returning id`, categoria).Scan(&producto)
	_ = e.pool.QueryRow(ctx, `insert into product_variants (product_id, sku, label) values ($1, 'FEN18', '18 mm') returning id`, producto).Scan(&variante)
	_ = e.pool.QueryRow(ctx, `select id from customers where email = 'juan@prueba.test'`).Scan(&clienteID)
	_ = e.pool.QueryRow(ctx, `insert into orders (numero, contacto_nombre, customer_id, estado) values ('PED-1', 'Juan', $1, 'entregado') returning id`, clienteID).Scan(&orderID)
	_, _ = e.pool.Exec(ctx, `insert into order_items (order_id, variant_id, descripcion, cantidad, precio_unitario, subtotal) values ($1, $2, 'Fenólico 18', 1, 100, 100)`, orderID, variante)

	// Con el retiro sin firmar todavía no se lo llevó: no se reseña (mes 23).
	_, _ = e.pool.Exec(ctx, `insert into deliveries (numero, order_id, tipo, estado, firma_token) values ('REM-1', $1, 'retiro', 'preparada', 'tok-resena')`, orderID)
	if _, b := pedir(t, juan, "GET", u+"contenido/mis-resenas", nil); strings.Contains(string(b), `"numeroPedido":"PED-1"`) {
		t.Errorf("ofrece reseñar con el remito sin firmar: %s", b)
	}
	if c, _ := pedir(t, juan, "POST", u+"contenido/mis-resenas", map[string]any{"productId": producto, "orderId": orderID, "estrellas": 5, "texto": "Antes"}); c == 201 {
		t.Errorf("reseñó con el remito sin firmar")
	}
	_, _ = e.pool.Exec(ctx, `update deliveries set estado = 'entregada' where numero = 'REM-1'`)

	_, b := pedir(t, juan, "GET", u+"contenido/mis-resenas", nil)
	if !strings.Contains(string(b), `"yaResenado":false`) || !strings.Contains(string(b), `"numeroPedido":"PED-1"`) {
		t.Fatalf("lo reseñable: %s", b)
	}
	resena := map[string]any{"productId": producto, "orderId": orderID, "estrellas": 5, "texto": "Excelente"}
	if c, b := pedir(t, juan, "POST", u+"contenido/mis-resenas", resena); c != 201 || !strings.Contains(string(b), `"slug":"fenolico"`) {
		t.Fatalf("dejar reseña: %d %s", c, b)
	}
	if c, _ := pedir(t, juan, "POST", u+"contenido/mis-resenas", resena); c != 409 {
		t.Errorf("la segunda reseña de la misma compra: %d", c)
	}
	// M3S4-032 y M2S3-077: la medida que compró y el estado de la reseña.
	if _, b := pedir(t, juan, "GET", u+"contenido/mis-resenas", nil); !strings.Contains(string(b), `"estadoResena":"pendiente"`) ||
		strings.Contains(string(b), `"medida":""`) {
		t.Errorf("la medida y el estado: %s", b)
	}
	_, _ = e.pool.Exec(ctx, `update product_reviews set estado = 'rechazada' where order_id = $1`, orderID)
	if _, b := pedir(t, juan, "GET", u+"contenido/mis-resenas", nil); !strings.Contains(string(b), `"estadoResena":"rechazada"`) {
		t.Errorf("la rechazada: %s", b)
	}
	_, _ = e.pool.Exec(ctx, `update product_reviews set estado = 'pendiente' where order_id = $1`, orderID)
	if c, _ := pedir(t, juan, "POST", u+"contenido/mis-resenas", map[string]any{"productId": producto, "orderId": orderID, "estrellas": 9}); c != 422 {
		t.Errorf("nueve estrellas: %d", c)
	}
	// Pendiente: no se ve en el sitio.
	if _, b := pedir(t, anon, "GET", u+"contenido/productos/"+producto+"/resenas", nil); string(b) != "[]\n" {
		t.Errorf("una reseña pendiente ya se ve: %s", b)
	}
	if _, b := pedir(t, anon, "GET", u+"contenido/productos/"+producto+"/resumen", nil); string(b) != "null\n" {
		t.Errorf("resumen sin reseñas: %s", b)
	}
	// El admin la publica.
	_, b = pedir(t, adm, "GET", u+"admin/contenido/resenas", nil)
	var paraModerar []struct{ ID, Estado string }
	_ = json.Unmarshal(b, &paraModerar)
	if len(paraModerar) != 1 || paraModerar[0].Estado != "pendiente" {
		t.Fatalf("para moderar: %s", b)
	}
	if c, _ := pedir(t, adm, "POST", u+"admin/contenido/resenas/"+paraModerar[0].ID+"/moderar", map[string]string{"estado": "publicada"}); c != 200 {
		t.Fatal("publicar")
	}
	if _, b := pedir(t, anon, "GET", u+"contenido/productos/"+producto+"/resumen", nil); !strings.Contains(string(b), `"promedio":5`) || !strings.Contains(string(b), `"5":1`) {
		t.Errorf("resumen: %s", b)
	}
	// Alguien que no compró no puede reseñar.
	otro := e.cliente(t, "otro@prueba.test", "cliente")
	if c, _ := pedir(t, otro, "POST", u+"contenido/mis-resenas", resena); c != 422 {
		t.Errorf("reseñó sin haber comprado: %d", c)
	}
}

func TestResenasDelNegocio(t *testing.T) {
	// Google falso: en Casa Central dos reseñas, una sin texto (no entra); en
	// el aserradero, una.
	falso := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Goog-Api-Key") != "clave" {
			w.WriteHeader(403)
			return
		}
		switch r.URL.Path {
		case "/lugar-1":
			_, _ = w.Write([]byte(`{"reviews":[
			{"name":"places/1/reviews/a","rating":4.6,"originalText":{"text":" Muy buena atención "},"publishTime":"2026-09-01T10:00:00Z","authorAttribution":{"displayName":"Ana","photoUri":"https://foto"}},
			{"name":"places/1/reviews/b","rating":5,"text":{"text":""}}]}`))
		case "/lugar-2":
			_, _ = w.Write([]byte(`{"reviews":[
			{"name":"places/2/reviews/c","rating":3,"text":{"text":"Cortan bien pero hay que esperar"},"publishTime":"2026-08-01T10:00:00Z"}]}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer falso.Close()
	// El GOOGLE_PLACE_ID de antes vale como Casa Central.
	e := armarCon(t, ConfigGoogle{Clave: "clave", Lugar: "lugar-1", LugarAserradero: "lugar-2", URL: falso.URL + "/"})
	adm := e.cliente(t, "admin@prueba.test", "admin")
	anon := &http.Client{}
	u := e.srv.URL + "/api/v1/"

	if _, b := pedir(t, anon, "GET", u+"contenido/negocio/resumen", nil); string(b) != "null\n" {
		t.Errorf("resumen vacío: %s", b)
	}
	for vuelta, nuevas := range []string{`"nuevas":2`, `"nuevas":0`} {
		c, b := pedir(t, adm, "POST", u+"admin/contenido/negocio/google", nil)
		if c != 200 || !strings.Contains(string(b), `"traidas":3`) || !strings.Contains(string(b), nuevas) {
			t.Fatalf("vuelta %d de Google: %d %s", vuelta, c, b)
		}
	}
	// Entró sin publicar.
	if _, b := pedir(t, anon, "GET", u+"contenido/negocio/resenas", nil); string(b) != "[]\n" {
		t.Errorf("una reseña de Google sin revisar ya se ve: %s", b)
	}
	if c, b := pedir(t, adm, "POST", u+"admin/contenido/negocio", map[string]any{"autor": "Carlos", "estrellas": 3, "texto": "Corto", "publicada": true}); c != 422 {
		t.Errorf("texto corto: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "POST", u+"admin/contenido/negocio", map[string]any{"autor": "Carlos", "estrellas": 5, "texto": "Excelente madera y buen precio", "publicada": true, "sucursal": "otra"}); c == 200 {
		t.Errorf("una sucursal que no existe: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "POST", u+"admin/contenido/negocio", map[string]any{"autor": "Carlos", "estrellas": 5, "texto": "Excelente madera y buen precio", "fecha": "2026-10-01", "publicada": true, "sucursal": "aserradero"}); c != 200 || !strings.Contains(string(b), `"publicada":true`) {
		t.Fatalf("cargar a mano: %d %s", c, b)
	}
	_, b := pedir(t, adm, "GET", u+"admin/contenido/negocio", nil)
	var todas []struct {
		ID, Autor, Origen string
		Estrellas         int
		Fecha             time.Time
		Sucursal          *string
	}
	_ = json.Unmarshal(b, &todas)
	if len(todas) != 3 {
		t.Fatalf("todas: %s", b)
	}
	deSucursal := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	for _, r := range todas {
		if r.Origen == "google" && r.Autor != "Ana" {
			if deSucursal(r.Sucursal) != "aserradero" {
				t.Errorf("la del lugar del aserradero quedó en %q", deSucursal(r.Sucursal))
			}
			continue
		}
		if deSucursal(r.Sucursal) == "" {
			t.Errorf("%s quedó sin sucursal", r.Autor)
		}
		if r.Autor == "Ana" {
			if r.Estrellas != 5 || r.Origen != "google" || deSucursal(r.Sucursal) != "casa-central" {
				t.Errorf("la de Google: %+v", r)
			}
			if c, _ := pedir(t, adm, "POST", u+"admin/contenido/negocio/"+r.ID+"/publicar", map[string]bool{"publicada": true}); c != 204 {
				t.Error("publicar")
			}
		} else if got := r.Fecha.In(argentina).Format("2006-01-02 15"); got != "2026-10-01 12" {
			t.Errorf("la fecha cargada a mano quedó %s, tenía que ser el mediodía de acá", got)
		}
	}
	_, b = pedir(t, anon, "GET", u+"contenido/negocio/resumen", nil)
	for _, quiero := range []string{
		`"promedio":5`, `"cuantas":2`,
		`{"sucursal":"aserradero","promedio":5,"cuantas":1}`,
		`{"sucursal":"casa-central","promedio":5,"cuantas":1}`,
		`{"sucursal":"casa-central","placeId":"lugar-1"}`, `{"sucursal":"aserradero","placeId":"lugar-2"}`,
	} {
		if !strings.Contains(string(b), quiero) {
			t.Errorf("resumen sin %s: %s", quiero, b)
		}
	}
	if _, b := pedir(t, anon, "GET", u+"contenido/negocio/resenas", nil); !strings.Contains(string(b), `"texto":"Muy buena atención"`) {
		t.Errorf("publicadas: %s", b)
	}

	sinClave := armar(t)
	adm2 := sinClave.cliente(t, "admin@prueba.test", "admin")
	if c, b := pedir(t, adm2, "POST", sinClave.srv.URL+"/api/v1/admin/contenido/negocio/google", nil); c != 422 || !strings.Contains(string(b), "GOOGLE_PLACES_API_KEY") {
		t.Errorf("sin clave: %d %s", c, b)
	}
}

// Con la base vacía, toda lista sale `[]` y no `null` (la pantalla hace .map).
func TestListasVacias(t *testing.T) {
	e := armar(t)
	sinBannersSembrados(t, e)
	// La 00499 siembra a quién le llega el reporte del catálogo: es el único
	// ajuste de texto que trae la base, y acá se mira la lista vacía.
	if _, err := e.pool.Exec(context.Background(), `DELETE FROM site_settings WHERE clave = $1`, ClaveMailsDelReporte); err != nil {
		t.Fatal(err)
	}
	// Y la 00720, las tres zonas de envío del brief.
	if _, err := e.pool.Exec(context.Background(), `DELETE FROM shipping_zones`); err != nil {
		t.Fatal(err)
	}
	adm := e.cliente(t, "admin@prueba.test", "admin")
	for _, ruta := range []string{
		"contenido/promos", "contenido/banners?ubicacion=portada", "contenido/negocio/resenas",
		"contenido/productos/00000000-0000-0000-0000-000000000000/resenas", "contenido/mis-resenas",
		"admin/contenido/ajustes", "admin/contenido/resenas", "admin/contenido/banners",
		"admin/contenido/promos", "admin/contenido/negocio",
		"contenido/sucursales", "contenido/zonas-envio", "contenido/escalas-pago",
		"contenido/eventos", "contenido/documentos",
	} {
		if c, b := pedir(t, adm, "GET", e.srv.URL+"/api/v1/"+ruta, nil); c != 200 || string(b) != "[]\n" {
			t.Errorf("%s: %d %s", ruta, c, b)
		}
	}
}

func TestSitio(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	anon := &http.Client{}
	u := e.srv.URL + "/api/v1/contenido/"
	// La ficha técnica arranca apagada (00483): estas pruebas son del sitio
	// que la muestra. Apagada, en TestFichaTecnicaApagada.
	if err := reglasdel.Fijar(ctx, e.pool, reglasdel.FichaTecnica, "si"); err != nil {
		t.Fatal(err)
	}

	// Documentos: los reservados solo los ve un profesional activo.
	// Con archivo subido (tamaño): sin él no se listan (M2S1-025).
	_, _ = e.pool.Exec(ctx, `insert into technical_documents (titulo, url, solo_profesionales, orden, tamano_bytes) values
		('Ficha del fenólico', '/d/1.pdf', false, 1, 100), ('Tabla de cargas', '/d/2.pdf', true, 2, 100), ('Viejo', '/d/3.pdf', false, 0, 100)`)
	_, _ = e.pool.Exec(ctx, `update technical_documents set activo = false where titulo = 'Viejo'`)
	juan := e.cliente(t, "juan@prueba.test", "cliente")
	for _, c := range []struct {
		quien  *http.Client
		cuenta int
	}{{anon, 1}, {juan, 1}} {
		_, b := pedir(t, c.quien, "GET", u+"documentos", nil)
		var docs []DocumentoTecnico
		_ = json.Unmarshal(b, &docs)
		if len(docs) != c.cuenta || docs[0].Titulo != "Ficha del fenólico" {
			t.Errorf("documentos sin ser profesional: %s", b)
		}
	}
	_, _ = e.pool.Exec(ctx, `update customers set tipo = 'profesional' where email = 'juan@prueba.test'`)
	if _, b := pedir(t, juan, "GET", u+"documentos", nil); !strings.Contains(string(b), "Tabla de cargas") {
		t.Errorf("el profesional no ve los reservados: %s", b)
	}
	_, _ = e.pool.Exec(ctx, `update customers set estado = 'inactivo' where email = 'juan@prueba.test'`)
	if _, b := pedir(t, juan, "GET", u+"documentos", nil); strings.Contains(string(b), "Tabla de cargas") {
		t.Errorf("un profesional inactivo ve los reservados: %s", b)
	}
	if _, b := pedir(t, anon, "GET", u+"documentos/reservados", nil); string(b) != "1\n" {
		t.Errorf("reservados: %s", b)
	}

	// Eventos: el borrador no existe, el que pasó no está entre los próximos.
	var evento string
	_ = e.pool.QueryRow(ctx, `insert into events (slug, titulo, inicia, cupo, precio, estado) values
		('taller-de-melamina', 'Taller de melamina', now() + interval '7 days', 10, 1500.50, 'publicado') returning id`).Scan(&evento)
	_, _ = e.pool.Exec(ctx, `insert into events (slug, titulo, inicia, estado) values
		('borrador', 'Todavía no', now() + interval '1 day', 'borrador'), ('el-de-ayer', 'Ayer', now() - interval '1 day', 'publicado')`)
	_, _ = e.pool.Exec(ctx, `insert into event_registrations (event_id, nombre, email, estado, user_id) values
		($1, 'A', 'a@x.com', 'confirmada', null), ($1, 'B', 'b@x.com', 'cancelada', null),
		($1, 'Juan', 'juan@prueba.test', 'reservada', (select id from "user" where email = 'juan@prueba.test'))`, evento)
	_, b := pedir(t, anon, "GET", u+"eventos", nil)
	var prox []EventoPublico
	_ = json.Unmarshal(b, &prox)
	if len(prox) != 1 || prox[0].Slug != "taller-de-melamina" || prox[0].Inscriptos != 2 || prox[0].Precio != 1500.5 {
		t.Errorf("próximos: %s", b)
	}
	if c, _ := pedir(t, anon, "GET", u+"eventos/borrador", nil); c != 404 {
		t.Errorf("un borrador se ve: %d", c)
	}
	if _, b := pedir(t, anon, "GET", u+"eventos/borrador/visible", nil); string(b) != "false\n" {
		t.Errorf("visible borrador: %s", b)
	}
	if _, b := pedir(t, anon, "GET", u+"eventos/el-de-ayer", nil); !strings.Contains(string(b), `"yaPaso":true`) || !strings.Contains(string(b), `"miInscripcion":null`) {
		t.Errorf("el de ayer: %s", b)
	}
	if _, b := pedir(t, juan, "GET", u+"eventos/taller-de-melamina", nil); !strings.Contains(string(b), `"estado":"reservada"`) {
		t.Errorf("la inscripción de quien mira: %s", b)
	}
	// Desde el 8/12/2026 los que ya pasaron se muestran («Así fueron», con
	// sus fotos): entran a la muestra del build y al sitemap. El borrador,
	// nunca.
	if _, b := pedir(t, anon, "GET", u+"eventos-visibles?limite=5", nil); string(b) != `["taller-de-melamina","el-de-ayer"]`+"\n" {
		t.Errorf("slugs: %s", b)
	}
	if _, b := pedir(t, anon, "GET", u+"sitemap/eventos", nil); !strings.Contains(string(b), `"ruta":"/eventos/taller-de-melamina"`) ||
		!strings.Contains(string(b), "el-de-ayer") || strings.Contains(string(b), "/eventos/borrador") {
		t.Errorf("sitemap de eventos: %s", b)
	}

	// La galería del de ayer: la primera foto es la portada, en la lista, en
	// la ficha y en el sitemap. La crónica no pide la foto que se borró.
	var ayer string
	_ = e.pool.QueryRow(ctx, `select id from events where slug = 'el-de-ayer'`).Scan(&ayer)
	_, _ = e.pool.Exec(ctx, `insert into event_photos (event_id, url, alt, orden) values
		($1, '/subidas/evento-b.webp', null, 1), ($1, '/subidas/evento-a.webp', 'El taller', 0)`, ayer)
	_, _ = e.pool.Exec(ctx, `update events set cronica = $2 where id = $1`, ayer,
		`[{"id":"a","tipo":"parrafo","texto":"Vinieron muchos."},{"id":"b","tipo":"foto","url":"/subidas/borrada.webp"},
		  {"id":"c","tipo":"galeria","fotos":["/subidas/borrada.webp","/subidas/evento-b.webp"]}]`)
	_, b = pedir(t, anon, "GET", u+"eventos/pasados", nil)
	var pasados []EventoPasado
	_ = json.Unmarshal(b, &pasados)
	if len(pasados) != 1 || pasados[0].Slug != "el-de-ayer" || pasados[0].Fotos != 2 || !pasados[0].ConCronica ||
		pasados[0].ImagenURL == nil || *pasados[0].ImagenURL != "/subidas/evento-a.webp" {
		t.Errorf("pasados: %s", b)
	}
	_, b = pedir(t, anon, "GET", u+"eventos/el-de-ayer", nil)
	var ficha EventoConDetalle
	_ = json.Unmarshal(b, &ficha)
	if len(ficha.Fotos) != 2 || ficha.Fotos[0].URL != "/subidas/evento-a.webp" || *ficha.ImagenURL != "/subidas/evento-a.webp" {
		t.Errorf("la galería de la ficha: %s", b)
	}
	if len(ficha.Cronica) != 2 || ficha.Cronica[1].Tipo != "galeria" || len(ficha.Cronica[1].Fotos) != 1 {
		t.Errorf("la crónica con una foto borrada: %s", b)
	}
	if _, b := pedir(t, anon, "GET", u+"sitemap/eventos", nil); !strings.Contains(string(b), `"imagenes":["/subidas/evento-a.webp","/subidas/evento-b.webp"]`) {
		t.Errorf("las fotos en el sitemap: %s", b)
	}

	// «Agregar a mi calendario»: el .ics del publicado; el borrador no.
	c, ics := pedir(t, anon, "GET", u+"eventos/taller-de-melamina/calendario", nil)
	if c != 200 || !strings.Contains(string(ics), "BEGIN:VEVENT\r\n") || !strings.Contains(string(ics), "SUMMARY:Taller de melamina\r\n") ||
		!strings.Contains(string(ics), "/eventos/taller-de-melamina") {
		t.Errorf("ics: %d %q", c, ics)
	}
	if c, _ := pedir(t, anon, "GET", u+"eventos/borrador/calendario", nil); c != 404 {
		t.Errorf("el ics de un borrador: %d", c)
	}
	for _, sec := range []string{"catalogo", "categorias"} {
		if c, b := pedir(t, anon, "GET", u+"sitemap/"+sec, nil); c != 200 || string(b) != "[]\n" {
			t.Errorf("sitemap %s vacío: %d %s", sec, c, b)
		}
	}
}

func TestContacto(t *testing.T) {
	e := armar(t)
	anon := &http.Client{}
	u := e.srv.URL + "/api/v1/contenido/contacto"
	consulta := map[string]string{"nombre": "Ana <b>", "email": "ana@cliente.com", "motivo": "presupuesto", "mensaje": "Necesito 10 placas\n<script>x</script>"}

	if c, b := pedir(t, anon, "POST", u, map[string]string{"nombre": "Ana", "email": "ana@", "motivo": "presupuesto", "mensaje": "Necesito 10 placas"}); c != 422 || !strings.Contains(string(b), "es por donde te contestamos") {
		t.Errorf("correo inválido: %d %s", c, b)
	}
	if c, b := pedir(t, anon, "POST", u, consulta); c != 200 || !strings.Contains(string(b), `"resultado":"enviada"`) {
		t.Fatalf("consulta: %d %s", c, b)
	}
	m := e.correo.Enviados[0]
	if m.Para != "info@prueba.test" || m.ResponderA != "ana@cliente.com" || m.Asunto != "Pedido de presupuesto — Ana <b>" {
		t.Errorf("el correo: %+v", m)
	}
	if strings.Contains(m.HTML, "<script>") || !strings.Contains(m.HTML, "Necesito 10 placas<br>&lt;script&gt;") || !strings.Contains(m.HTML, "Ana &lt;b&gt;") {
		t.Errorf("lo que escribió alguien de afuera no se escapó:\n%s", m.HTML)
	}
	var estado string
	_ = e.pool.QueryRow(context.Background(), `select estado::text from notifications_log where evento = 'consulta_web'`).Scan(&estado)
	if estado != "enviada" {
		t.Errorf("notifications_log: %q", estado)
	}
	// Sin correo conectado la consulta igual llega: queda en el panel
	// (Consultas del sitio) y no se le dice al cliente que use WhatsApp.
	e.correo.Simular = true
	if _, b := pedir(t, anon, "POST", u, consulta); !strings.Contains(string(b), `"resultado":"guardada"`) {
		t.Errorf("sin correo conectado: %s", b)
	}
	var enLaBandeja int
	_ = e.pool.QueryRow(context.Background(), `select count(*) from consultas_web where tipo = 'contacto' and email = 'ana@cliente.com'`).Scan(&enLaBandeja)
	if enLaBandeja != 2 {
		t.Errorf("en la bandeja del panel: %d, quería 2 (la enviada y la guardada)", enLaBandeja)
	}
	// Tres por hora por correo; la cuarta espera.
	_, _ = pedir(t, anon, "POST", u, consulta)
	if c, b := pedir(t, anon, "POST", u, consulta); c != 429 || !strings.Contains(string(b), "volvé a intentar") {
		t.Errorf("la cuarta: %d %s", c, b)
	}
}

// Con WhatsApp y sin correo (hallazgo 47): sale, sin Responder-A de quien
// escribió y con el botón para contestarle por WhatsApp. Sin ninguno de los
// dos, o con un teléfono de juguete, no sale.
func TestContactoSoloWhatsapp(t *testing.T) {
	e := armar(t)
	u := e.srv.URL + "/api/v1/contenido/contacto"
	// Cada pedido desde otra IP, para probar la cuenta por teléfono sin que
	// la de IP la tape (el servidor de prueba escucha en loopback y por eso
	// confía en X-Forwarded-For, como detrás de Caddy).
	desde := func(ip string, cuerpo map[string]string) (int, string) {
		t.Helper()
		crudo, _ := json.Marshal(cuerpo)
		req, _ := http.NewRequest("POST", u, bytes.NewReader(crudo))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", ip)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	base := func(tel string) map[string]string {
		return map[string]string{"nombre": "Raúl Pérez", "telefono": tel, "motivo": "presupuesto", "mensaje": "12 placas de fenólico de 18"}
	}

	if c, b := desde("10.0.0.1", map[string]string{"nombre": "Raúl", "motivo": "presupuesto", "mensaje": "12 placas de fenólico"}); c != 422 || !strings.Contains(b, `"contacto"`) || !strings.Contains(b, "WhatsApp o un correo") {
		t.Errorf("sin WhatsApp ni correo: %d %s", c, b)
	}
	// Lo que no se puede contestar con un toque se rechaza, aunque tenga
	// ocho dígitos o más: un número de Buenos Aires con uno de menos.
	for _, tel := range []string{"1234", "12345678", "11 2345 678"} {
		if c, b := desde("10.0.0.1", base(tel)); c != 422 || !strings.Contains(b, `"telefono"`) {
			t.Errorf("%q pasó y no tiene a quién contestar: %d %s", tel, c, b)
		}
	}
	if c, b := desde("10.0.0.2", base("0223 15-590-3118")); c != 200 || !strings.Contains(b, `"resultado":"enviada"`) {
		t.Fatalf("solo WhatsApp: %d %s", c, b)
	}
	m := e.correo.Enviados[0]
	if m.ResponderA != "" {
		t.Errorf("sin correo no hay a quién responder, y salió con %q", m.ResponderA)
	}
	if !strings.Contains(m.HTML, "https://wa.me/5492235903118?text=Hola%20Ra%C3%BAl") || !strings.Contains(m.Texto, "Contestar por WhatsApp: https://wa.me/5492235903118") {
		t.Errorf("el correo no trae el enlace para contestar:\n%s", m.Texto)
	}
	if strings.Contains(m.Texto, "Correo") {
		t.Errorf("sin correo, el renglón «Correo» sobra:\n%s", m.Texto)
	}

	// La cuenta por teléfono: tres por hora, aunque cada una venga de otra
	// IP; el mismo número escrito de otra forma es el mismo número.
	_, _ = desde("10.0.0.3", base("223 590 3118"))
	_, _ = desde("10.0.0.4", base("2235903118"))
	if c, b := desde("10.0.0.5", base("(0223) 590-3118")); c != 429 {
		t.Errorf("la cuarta del mismo teléfono: %d %s", c, b)
	}
	// Y la IP sigue contando aunque el teléfono cambie.
	for _, tel := range []string{"223 111 2222", "223 111 3333"} {
		_, _ = desde("10.0.0.9", base(tel))
	}
	_, _ = desde("10.0.0.9", base("223 111 4444"))
	if c, b := desde("10.0.0.9", base("223 111 5555")); c != 429 {
		t.Errorf("la cuarta desde la misma IP con otro teléfono: %d %s", c, b)
	}
}

// El número local de siete dígitos, como lo dice la gente de acá, pasa: el
// normalizador le pone el 223.
func TestTelefonoDeLaConsulta(t *testing.T) {
	casos := map[string]bool{
		"590-3118":           true,
		"15 590-3118":        true,
		"0223 15-590-3118":   true,
		"+54 9 11 2345-6789": true,
		"12345678":           false,
		"11 2345 678":        false,
		"1234":               false,
	}
	for tel, vale := range casos {
		c := Consulta{Nombre: "Raúl Pérez", Telefono: tel, Motivo: "presupuesto", Mensaje: "12 placas de fenólico de 18"}
		if err := c.validar(); (err == nil) != vale {
			t.Errorf("%q: se esperaba válido=%v y dio %v", tel, vale, err)
		}
	}
}

func TestClaveDelLimite(t *testing.T) {
	casos := []struct {
		c             Consulta
		nombre, valor string
	}{
		{Consulta{Email: "ana@cliente.com", Telefono: "223 590-3118"}, "correo", "ana@cliente.com"},
		{Consulta{Telefono: "+54 9 223 590-3118"}, "telefono", "5492235903118"},
	}
	for _, k := range casos {
		if n, v := k.c.ClaveDelLimite(); n != k.nombre || v != k.valor {
			t.Errorf("%+v: %s %s", k.c, n, v)
		}
	}
}

func TestSucursalesEnviosYEscalas(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	anon := &http.Client{}
	u := e.srv.URL + "/api/v1/contenido/"
	_, _ = e.pool.Exec(ctx, `insert into branches (slug, name, sort_order, active) values ('aserradero', 'Aserradero', 2, true), ('casa-central', 'Casa Central', 1, true), ('vieja', 'Vieja', 0, false)`)
	if _, b := pedir(t, anon, "GET", u+"sucursales", nil); !strings.HasPrefix(b2s(b), `[{"id":`) || strings.Index(b2s(b), "casa-central") > strings.Index(b2s(b), "aserradero") || strings.Contains(b2s(b), "vieja") {
		t.Errorf("sucursales: %s", b)
	}
	_, _ = e.pool.Exec(ctx, `insert into shipping_zones (nombre, costo, envio_gratis_desde, orden, activa) values ('Mar del Plata', 5000.5, 300000, 1, true)`)
	if _, b := pedir(t, anon, "GET", u+"zonas-envio", nil); !strings.Contains(b2s(b), `"costo":5000.5`) || !strings.Contains(b2s(b), `"envioGratisDesde":300000`) {
		t.Errorf("zonas: %s", b)
	}
	_, _ = e.pool.Exec(ctx, `insert into payment_discounts (medio, desde_monto, porcentaje, etiqueta, activo) values ('efectivo', 0, 10, 'Contado', true)`)
	if _, b := pedir(t, anon, "GET", u+"escalas-pago", nil); b2s(b) != `[{"medio":"efectivo","desdeMonto":0,"porcentaje":10,"etiqueta":"Contado"}]`+"\n" {
		t.Errorf("escalas: %s", b)
	}
}

func b2s(b []byte) string { return string(b) }

func TestPanelDeDocumentacion(t *testing.T) {
	e := armar(t)
	adm := e.cliente(t, "vendedor@prueba.test", "admin")
	dep := e.cliente(t, "deposito@prueba.test", "deposito")
	u := e.srv.URL + "/api/v1/admin/documentos"
	pdf := append([]byte("%PDF-1.7\n"), make([]byte, 200)...)
	if err := reglasdel.Fijar(context.Background(), e.pool, reglasdel.FichaTecnica, "si"); err != nil {
		t.Fatal(err)
	}
	form := func(tipo string, datos []byte) formulario {
		var b bytes.Buffer
		w := multipart.NewWriter(&b)
		_ = w.WriteField("titulo", "Tabla de cargas")
		_ = w.WriteField("soloProfesionales", "on")
		p, _ := w.CreatePart(map[string][]string{
			"Content-Disposition": {`form-data; name="archivo"; filename="x"`}, "Content-Type": {tipo},
		})
		_, _ = p.Write(datos)
		_ = w.Close()
		return formulario{b.Bytes(), w.FormDataContentType()}
	}
	if c, _ := pedir(t, dep, "GET", u, nil); c != 403 {
		t.Errorf("depósito entró al panel de documentación: %d", c)
	}
	// Un .exe que dice ser PDF no pasa.
	if c, b := pedir(t, adm, "POST", u, form("application/pdf", []byte("MZ\x90\x00"))); c != 422 || !strings.Contains(string(b), "Subí un PDF") {
		t.Errorf("un ejecutable disfrazado: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "POST", u, form("application/pdf", pdf)); c != 204 {
		t.Fatalf("subir: %d %s", c, b)
	}
	_, b := pedir(t, adm, "GET", u, nil)
	var docs []struct {
		ID, URL, Formato, Categoria string
		TamanoBytes                 int
		SoloProfesionales, Activo   bool
	}
	_ = json.Unmarshal(b, &docs)
	if len(docs) != 1 || docs[0].Formato != "pdf" || docs[0].Categoria != "general" || docs[0].TamanoBytes != len(pdf) || !docs[0].SoloProfesionales || docs[0].URL != URLDelDocumento(docs[0].ID) {
		t.Fatalf("el documento: %s", b)
	}
	// El archivo queda en la carpeta privada (Caddy no la sirve), no en
	// /subidas/: un documento reservado no lo baja quien tenga el enlace.
	var ref string
	if err := e.pool.QueryRow(context.Background(), `select url from technical_documents`).Scan(&ref); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(ref, subidas.PrefijoPrivado) {
		t.Fatalf("quedó en %q", ref)
	} else if _, err := os.Stat(filepath.Join(e.privada, strings.TrimPrefix(ref, subidas.PrefijoPrivado))); err != nil {
		t.Error("el archivo no quedó en la carpeta privada")
	}
	archivo := e.srv.URL + docs[0].URL
	anon := &http.Client{}
	cli := e.cliente(t, "cliente@prueba.test", "cliente")
	pro := e.cliente(t, "pro@prueba.test", "cliente")
	if _, err := e.pool.Exec(context.Background(), `update customers set tipo = 'profesional' where user_id = (select id from "user" where email = 'pro@prueba.test')`); err != nil {
		t.Fatal(err)
	}
	baja := func(quien string, c *http.Client, quiero int) {
		t.Helper()
		code, b := pedir(t, c, "GET", archivo, nil)
		if code != quiero || (quiero == 200 && string(b) != string(pdf)) {
			t.Errorf("%s: %d, quería %d", quien, code, quiero)
		}
	}
	// Reservado: el profesional y el panel; nadie más.
	baja("anónimo, reservado", anon, 404)
	baja("cliente, reservado", cli, 404)
	baja("profesional, reservado", pro, 200)
	baja("admin, reservado", adm, 200)
	// Abrirlo a todos y darlo de baja: el público lo ve y después no.
	if c, _ := pedir(t, adm, "POST", u+"/"+docs[0].ID+"/visibilidad", map[string]bool{"soloProfesionales": false}); c != 204 {
		t.Fatal("visibilidad")
	}
	if _, b := pedir(t, anon, "GET", e.srv.URL+"/api/v1/contenido/documentos", nil); !strings.Contains(string(b), "Tabla de cargas") {
		t.Errorf("abierto a todos y no se ve: %s", b)
	}
	baja("anónimo, abierto", anon, 200)
	// M2S1-171: se guarda con el nombre del documento, no «archivo.pdf».
	if r, err := anon.Get(archivo); err != nil {
		t.Fatal(err)
	} else {
		_ = r.Body.Close()
		if d := r.Header.Get("Content-Disposition"); d != `inline; filename="tabla-de-cargas.pdf"` {
			t.Errorf("el nombre al bajarlo: %q", d)
		}
	}
	// M2S1-025: uno sin archivo subido (los de la semilla, tamaño nulo) no
	// se lista ni cuenta: daba 404 al tocarlo.
	if _, err := e.pool.Exec(context.Background(), `insert into technical_documents (titulo, categoria, url, formato, solo_profesionales)
		values ('Placa OSB estructural', 'Placas', '/fichas/ficha-tecnica-osb.pdf', 'pdf', false),
		       ('Tirantería de pino', 'Estructura', '/fichas/tabla-de-cargas-tirantes.pdf', 'pdf', true)`); err != nil {
		t.Fatal(err)
	}
	if _, b := pedir(t, anon, "GET", e.srv.URL+"/api/v1/contenido/documentos", nil); strings.Contains(string(b), "OSB") {
		t.Errorf("se lista un documento sin archivo: %s", b)
	}
	if _, b := pedir(t, pro, "GET", e.srv.URL+"/api/v1/contenido/documentos", nil); strings.Contains(string(b), "Tirantería") {
		t.Errorf("se lista al profesional un documento sin archivo: %s", b)
	}
	if _, b := pedir(t, anon, "GET", e.srv.URL+"/api/v1/contenido/documentos/reservados", nil); string(b) != "0\n" {
		t.Errorf("cuenta un reservado sin archivo: %s", b)
	}
	// Subirle el archivo que le falta lo pone en el sitio (recorrido, M4-052).
	var osb string
	_ = e.pool.QueryRow(context.Background(), `select id from technical_documents where titulo = 'Placa OSB estructural'`).Scan(&osb)
	soloArchivo := func(tipo string, datos []byte) formulario {
		var b bytes.Buffer
		w := multipart.NewWriter(&b)
		p, _ := w.CreatePart(map[string][]string{
			"Content-Disposition": {`form-data; name="archivo"; filename="x"`}, "Content-Type": {tipo},
		})
		_, _ = p.Write(datos)
		_ = w.Close()
		return formulario{b.Bytes(), w.FormDataContentType()}
	}
	if c, _ := pedir(t, dep, "POST", u+"/"+osb+"/archivo", soloArchivo("application/pdf", pdf)); c != 403 {
		t.Errorf("el depósito subió un archivo: %d", c)
	}
	if c, b := pedir(t, adm, "POST", u+"/"+osb+"/archivo", soloArchivo("application/pdf", []byte("MZ"))); c != 422 {
		t.Errorf("un ejecutable como archivo nuevo: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "POST", u+"/00000000-0000-0000-0000-000000000000/archivo", soloArchivo("application/pdf", pdf)); c != 404 {
		t.Errorf("documento inexistente: %d %s", c, b)
	}
	if c, b := pedir(t, adm, "POST", u+"/"+osb+"/archivo", soloArchivo("application/pdf", pdf)); c != 204 {
		t.Fatalf("subir el archivo que faltaba: %d %s", c, b)
	}
	if _, b := pedir(t, anon, "GET", e.srv.URL+"/api/v1/contenido/documentos", nil); !strings.Contains(string(b), "OSB") {
		t.Errorf("con el archivo y no se lista: %s", b)
	}
	if c, b := pedir(t, anon, "GET", e.srv.URL+URLDelDocumento(osb), nil); c != 200 || string(b) != string(pdf) {
		t.Errorf("el archivo subido: %d", c)
	}
	if _, err := e.pool.Exec(context.Background(), `delete from technical_documents where tamano_bytes is null or id = $1`, osb); err != nil {
		t.Fatal(err)
	}
	if c, _ := pedir(t, adm, "POST", u+"/"+docs[0].ID+"/activo", map[string]bool{"activo": false}); c != 204 {
		t.Fatal("baja")
	}
	if _, b := pedir(t, anon, "GET", e.srv.URL+"/api/v1/contenido/documentos", nil); string(b) != "[]\n" {
		t.Errorf("dado de baja y se ve: %s", b)
	}
	baja("anónimo, de baja", anon, 404)
	baja("admin, de baja", adm, 200)
	if _, b := pedir(t, adm, "GET", u+"/categorias", nil); string(b) != "[]\n" {
		t.Errorf("categorías con todo de baja: %s", b)
	}
}

// Un banner con «Desde» y «Hasta» de hoy está al aire todo el día, como una
// promoción que vence hoy (mes simulado, M2S2-027).
func TestBannerQueVenceHoySeVe(t *testing.T) {
	e := armar(t)
	adm := e.cliente(t, "admin@prueba.test", "admin")
	u := e.srv.URL + "/api/v1/"
	hoy := time.Now().In(argentina).Format("2006-01-02")
	if c, b := pedir(t, adm, "POST", u+"admin/contenido/banners", armarFormulario(map[string]string{
		"ubicacion": "catalogo", "titulo": "Vence hoy", "desde": hoy, "hasta": hoy, "activo": "on",
	}, nil)); c != 201 {
		t.Fatalf("crear banner: %d %s", c, b)
	}
	_, b := pedir(t, &http.Client{}, "GET", u+"contenido/banners?ubicacion=catalogo", nil)
	var publicados []Banner
	_ = json.Unmarshal(b, &publicados)
	if len(publicados) != 1 {
		t.Fatalf("un banner que vence hoy no se ve: %s", b)
	}
}

// La ficha técnica apagada (la clienta, 8/12/2026; arranca así): la
// biblioteca no lista nada, no cuenta reservados y el archivo no se baja
// sin entrar al panel.
func TestFichaTecnicaApagada(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	anon := &http.Client{}
	var id string
	if err := e.pool.QueryRow(ctx, `insert into technical_documents (titulo, url, solo_profesionales, orden, tamano_bytes)
		values ('Ficha del fenólico', '/d/1.pdf', false, 1, 100), ('Tabla de cargas', '/d/2.pdf', true, 2, 100)
		returning id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	u := e.srv.URL + "/api/v1/contenido/"
	for _, valor := range []string{"", "no"} {
		if valor != "" {
			if err := reglasdel.Fijar(ctx, e.pool, reglasdel.FichaTecnica, valor); err != nil {
				t.Fatal(err)
			}
		}
		if _, b := pedir(t, anon, "GET", u+"documentos", nil); string(b) != "[]\n" {
			t.Errorf("con la regla en %q se listan: %s", valor, b)
		}
		if _, b := pedir(t, anon, "GET", u+"documentos/reservados", nil); string(b) != "0\n" {
			t.Errorf("con la regla en %q se cuentan: %s", valor, b)
		}
		if c, _ := pedir(t, anon, "GET", e.srv.URL+URLDelDocumento(id), nil); c != 404 {
			t.Errorf("con la regla en %q se baja: %d", valor, c)
		}
	}
	if err := reglasdel.Fijar(ctx, e.pool, reglasdel.FichaTecnica, "si"); err != nil {
		t.Fatal(err)
	}
	if _, b := pedir(t, anon, "GET", u+"documentos", nil); !strings.Contains(string(b), "Ficha del fenólico") {
		t.Errorf("prendida no se lista: %s", b)
	}
}

// El editor de banners del 8/12/2026: «Solo imagen» exige la imagen y vacía
// el texto, el texto se puede correr de lugar, y el enlace es del sitio o
// una dirección completa de afuera.
func TestBannerSoloImagenPosicionYEnlace(t *testing.T) {
	e := armar(t)
	sinBannersSembrados(t, e)
	adm := e.cliente(t, "admin@prueba.test", "admin")
	anon := &http.Client{}
	u := e.srv.URL + "/api/v1/"

	// Solo imagen, sin imagen: no.
	if c, b := pedir(t, adm, "POST", u+"admin/contenido/banners", armarFormulario(map[string]string{
		"ubicacion": "portada", "modo": "imagen", "activo": "on",
	}, nil)); c != 422 || !strings.Contains(string(b), "Subí la imagen") {
		t.Errorf("solo imagen sin imagen: %d %s", c, b)
	}
	// Con texto, sin título: no, aunque traiga imagen.
	if c, b := pedir(t, adm, "POST", u+"admin/contenido/banners", armarFormulario(map[string]string{
		"ubicacion": "portada", "modo": "texto", "activo": "on",
	}, png)); c != 422 || !strings.Contains(string(b), "Poné el título") {
		t.Errorf("con texto sin título: %d %s", c, b)
	}
	// Una posición que no está en la grilla: no.
	if c, b := pedir(t, adm, "POST", u+"admin/contenido/banners", armarFormulario(map[string]string{
		"ubicacion": "portada", "modo": "texto", "titulo": "Fenólicos", "posicionTexto": "afuera", "activo": "on",
	}, nil)); c != 422 {
		t.Errorf("posición inválida: %d %s", c, b)
	}
	for _, malo := range []string{"javascript:alert(1)", "//otro.sitio/x", "/\\otro.sitio", "catalogo", "https://", "ftp://a.com/x", "https://a b.com", "https://usuario:clave@a.com"} {
		if c, b := pedir(t, adm, "POST", u+"admin/contenido/banners", armarFormulario(map[string]string{
			"ubicacion": "portada", "modo": "texto", "titulo": "Fenólicos", "enlace": malo, "activo": "on",
		}, nil)); c != 422 || !strings.Contains(string(b), "dirección") {
			t.Errorf("enlace %q: %d %s", malo, c, b)
		}
	}

	// Solo imagen con enlace de afuera: lo que se tipeó de texto no se guarda,
	// la bajada queda como lo que dice la imagen.
	if c, b := pedir(t, adm, "POST", u+"admin/contenido/banners", armarFormulario(map[string]string{
		"ubicacion": "portada", "modo": "imagen", "titulo": "Quedó de antes", "etiqueta": "Oferta", "textoEnlace": "Ver",
		"bajada": "15 % en placas de yeso", "enlace": "www.ejemplo.com.ar/promo", "orden": "1", "activo": "on",
	}, png)); c != 201 {
		t.Fatalf("solo imagen: %d %s", c, b)
	}
	// Con texto a la derecha y abajo, al sitio.
	if c, b := pedir(t, adm, "POST", u+"admin/contenido/banners", armarFormulario(map[string]string{
		"ubicacion": "portada", "modo": "texto", "titulo": "Fenólicos", "posicionTexto": "derecha-abajo",
		"enlace": "/catalogo?cat=placas", "orden": "2", "activo": "on",
	}, nil)); c != 201 {
		t.Fatalf("con texto: %d %s", c, b)
	}
	// Sin modo ni posición (un formulario de antes): a la izquierda y al medio.
	if c, b := pedir(t, adm, "POST", u+"admin/contenido/banners", armarFormulario(map[string]string{
		"ubicacion": "portada", "titulo": "Como siempre", "orden": "3", "activo": "on",
	}, nil)); c != 201 {
		t.Fatalf("sin modo: %d %s", c, b)
	}
	_, b := pedir(t, anon, "GET", u+"contenido/banners?ubicacion=portada", nil)
	var publicados []Banner
	_ = json.Unmarshal(b, &publicados)
	if len(publicados) != 3 {
		t.Fatalf("publicados: %s", b)
	}
	imagen, texto, antes := publicados[0], publicados[1], publicados[2]
	if imagen.Titulo != "" || imagen.Etiqueta != "" || imagen.TextoEnlace != "" || imagen.Bajada != "15 % en placas de yeso" ||
		imagen.Enlace == nil || *imagen.Enlace != "https://www.ejemplo.com.ar/promo" {
		t.Errorf("solo imagen guardó: %+v", imagen)
	}
	if texto.PosicionTexto != "derecha-abajo" || texto.Enlace == nil || *texto.Enlace != "/catalogo?cat=placas" {
		t.Errorf("con texto guardó: %+v", texto)
	}
	if antes.PosicionTexto != "izquierda-medio" {
		t.Errorf("sin posición quedó en %q", antes.PosicionTexto)
	}

	// Editar el de solo imagen sin subir otra: la que tenía alcanza.
	if c, b := pedir(t, adm, "PUT", u+"admin/contenido/banners/"+imagen.ID, armarFormulario(map[string]string{
		"ubicacion": "portada", "modo": "imagen", "enlace": "", "orden": "1", "activo": "on",
	}, nil)); c != 204 {
		t.Fatalf("editar solo imagen: %d %s", c, b)
	}
}
