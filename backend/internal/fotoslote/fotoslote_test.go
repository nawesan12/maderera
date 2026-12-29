package fotoslote

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/x509"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"mjbj/internal/auth"
	"mjbj/internal/pruebas"
	"mjbj/internal/sqlc"
	"mjbj/internal/subidas"
)

var silencio = slog.New(slog.NewTextHandler(io.Discard, nil))

// unaFoto es un PNG de verdad de w × h.
func unaFoto(t testing.TB, w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 120, 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestPublica(t *testing.T) {
	for ip, quiero := range map[string]bool{
		"127.0.0.1": false, "10.1.2.3": false, "172.16.0.1": false, "192.168.1.1": false, "169.254.169.254": false,
		"100.64.0.1": false, "0.0.0.0": false, "::1": false, "fe80::1": false, "fd00::1": false, "::ffff:127.0.0.1": false,
		"224.0.0.1": false, "8.8.8.8": true, "142.250.1.1": true, "2606:4700::1111": true,
	} {
		if got := Publica(netip.MustParseAddr(ip)); got != quiero {
			t.Errorf("Publica(%s) = %v", ip, got)
		}
	}
}

// servidorDePrueba sirve fotos y redirecciones por https en 127.0.0.1, y un
// bajador que deja entrar solo a esa dirección (lo demás privado, rechazado).
func servidorDePrueba(t *testing.T) (*httptest.Server, *Bajador) {
	foto := unaFoto(t, 800, 600)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/FEN18.png", "/foto.png":
			_, _ = w.Write(foto)
		case "/pagina":
			w.Header().Set("Content-Type", "image/jpeg") // miente: es HTML
			_, _ = w.Write([]byte("<!DOCTYPE html><html><body>Iniciar sesión</body></html>"))
		case "/a-privada":
			http.Redirect(w, r, "https://10.0.0.7/secreto", http.StatusFound)
		case "/a-metadatos":
			http.Redirect(w, r, "https://169.254.169.254/latest/meta-data/", http.StatusFound)
		case "/a-http":
			http.Redirect(w, r, "http://example.com/x.png", http.StatusFound)
		case "/enorme":
			w.Header().Set("Content-Length", "999999999")
			_, _ = w.Write([]byte("x"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	raices := x509.NewCertPool()
	raices.AddCert(srv.Certificate())
	b := NuevoBajador(raices).ConPermitida(func(ip netip.Addr) bool { return ip == netip.MustParseAddr("127.0.0.1") })
	return srv, b
}

func TestSSRF(t *testing.T) {
	srv, b := servidorDePrueba(t)
	ctx := context.Background()
	if _, _, err := b.Bajar(ctx, srv.URL+"/foto.png", TopeFoto, TiempoPorUno); err != nil {
		t.Fatalf("la buena: %v", err)
	}
	// El bajador de producción no entra a la propia máquina.
	raices := x509.NewCertPool()
	raices.AddCert(srv.Certificate())
	real := NuevoBajador(raices)
	real.puertos = true // el puerto de httptest; las IP, las de producción
	for _, link := range []string{
		srv.URL + "/foto.png", // 127.0.0.1
		"https://localhost:" + srv.URL[strings.LastIndex(srv.URL, ":")+1:] + "/foto.png",
		"https://10.0.0.7/x.png",                    // red privada
		"https://169.254.169.254/latest/meta-data/", // metadatos de la nube
		"https://[::1]/x.png",
	} {
		if _, _, err := real.Bajar(ctx, link, TopeFoto, TiempoPorUno); err == nil || !strings.Contains(err.Error(), "interna") {
			t.Errorf("%s: se bajó o falló por otra cosa: %v", link, err)
		}
	}
	// Redirecciones hacia adentro, también cortadas.
	for _, ruta := range []string{"/a-privada", "/a-metadatos"} {
		if _, _, err := b.Bajar(ctx, srv.URL+ruta, TopeFoto, TiempoPorUno); err == nil || !strings.Contains(err.Error(), "interna") {
			t.Errorf("%s: %v", ruta, err)
		}
	}
	if _, _, err := b.Bajar(ctx, srv.URL+"/a-http", TopeFoto, TiempoPorUno); err == nil || !strings.Contains(err.Error(), "https") {
		t.Errorf("redirección a http: %v", err)
	}
	for _, link := range []string{"http://example.com/x.png", "file:///etc/passwd", "https://usuario:clave@example.com/x.png", "gopher://x"} {
		if _, _, err := b.Bajar(ctx, link, TopeFoto, TiempoPorUno); err == nil {
			t.Errorf("%s: se aceptó", link)
		}
	}
	if _, _, err := b.Bajar(ctx, srv.URL+"/enorme", TopeFoto, TiempoPorUno); err == nil || !strings.Contains(err.Error(), "pesa más") {
		t.Errorf("tope de tamaño: %v", err)
	}
}

func TestDescargaDirecta(t *testing.T) {
	for de, a := range map[string]string{
		"https://drive.google.com/file/d/1AbCdEfGhIjKlMnOp/view?usp=sharing": "https://drive.usercontent.google.com/download?id=1AbCdEfGhIjKlMnOp&export=download&confirm=t",
		"https://drive.google.com/open?id=1AbCdEfGhIjKlMnOp":                 "https://drive.usercontent.google.com/download?id=1AbCdEfGhIjKlMnOp&export=download&confirm=t",
		"https://www.dropbox.com/scl/fi/abc/FEN18.jpg?rlkey=x&dl=0":          "https://www.dropbox.com/scl/fi/abc/FEN18.jpg?raw=1&rlkey=x",
		"https://example.com/foto.jpg":                                       "https://example.com/foto.jpg",
	} {
		if got := DescargaDirecta(de); got != a {
			t.Errorf("%s → %s", de, got)
		}
	}
	if got := DescargaDirecta("https://1drv.ms/i/s!Abc"); !strings.HasPrefix(got, "https://api.onedrive.com/v1.0/shares/u!") || !strings.HasSuffix(got, "/root/content") {
		t.Errorf("onedrive: %s", got)
	}
	if id := IDDeCarpetaDeDrive("https://drive.google.com/drive/folders/1ZyXwVuTsRqPoN?usp=sharing"); id != "1ZyXwVuTsRqPoN" {
		t.Errorf("carpeta: %s", id)
	}
}

func TestLeerCarpetaDeDrive(t *testing.T) {
	pagina := `<html><div class="flip-entries">
<div class="flip-entry" id="entry-1AAAAAAAAAAA" tabindex="0" role="link"><div class="flip-entry-info"><a href="https://drive.google.com/file/d/1AAAAAAAAAAA/view?usp=drive_web" target="_blank"><div class="flip-entry-visual"></div><div class="flip-entry-list-icon"></div><div class="flip-entry-title">FEN18 frente.jpg</div></a></div></div>
<div class="flip-entry" id="entry-1BBBBBBBBBBB" tabindex="0" role="link"><div class="flip-entry-info"><a href="https://drive.google.com/drive/folders/1BBBBBBBBBBB" target="_blank"><div class="flip-entry-title">Ferretería &amp; herrajes</div></a></div></div>
<div class="flip-entry" id="entry-1CCCCCCCCCCC" tabindex="0" role="link"><div class="flip-entry-info"><a href="https://drive.google.com/file/d/1CCCCCCCCCCC/view" target="_blank"><div class="flip-entry-title">lista.pdf</div></a></div></div>
</div></html>`
	c, err := LeerCarpetaDeDrive(pagina)
	if err != nil || len(c.Archivos) != 2 || len(c.Subcarpetas) != 1 {
		t.Fatalf("%v %+v", err, c)
	}
	if !c.Archivos[0].Imagen || c.Archivos[0].Nombre != "FEN18 frente.jpg" || c.Archivos[0].Link != DescargaDeDrive("1AAAAAAAAAAA") || c.Archivos[1].Imagen {
		t.Fatalf("archivos: %+v", c.Archivos)
	}
	if c.Subcarpetas[0].Nombre != "Ferretería & herrajes" {
		t.Fatalf("subcarpeta: %+v", c.Subcarpetas)
	}
	if _, err := LeerCarpetaDeDrive("<html>Iniciar sesión</html>"); err == nil {
		t.Fatal("una página que no es la carpeta pasó")
	}
}

func TestCodigoEnElNombre(t *testing.T) {
	codigos := map[string]string{"FEN18": "a", "FEN18-ESP": "b", "MDF-15": "c", "OSB": "d"}
	for nombre, quiero := range map[string]string{
		"FEN18.jpg": "FEN18", "fen18-2.jpg": "FEN18", "FEN18 (1).webp": "FEN18", "Fenolico_FEN18 frente.png": "FEN18",
		"FEN18-ESP.jpg": "FEN18-ESP", "placa MDF-15.png": "MDF-15", "IMG_2041.jpg": "", "FEN180.jpg": "", "osb.jpg": "OSB",
	} {
		if got := CodigoEnElNombre(nombre, codigos); got != quiero {
			t.Errorf("%s → %q (quería %q)", nombre, got, quiero)
		}
	}
}

// conOrientacion le mete al JPEG un EXIF que dice «girar 90°» (6).
func conOrientacion(jpg []byte, o byte) []byte {
	tiff := []byte{'M', 'M', 0, 42, 0, 0, 0, 8, 0, 1, 0x01, 0x12, 0, 3, 0, 0, 0, 1, 0, o, 0, 0, 0, 0, 0, 0}
	seg := append([]byte("Exif\x00\x00"), tiff...)
	app1 := append([]byte{0xff, 0xe1, byte((len(seg) + 2) >> 8), byte(len(seg) + 2)}, seg...)
	return append(append([]byte{0xff, 0xd8}, app1...), jpg[2:]...)
}

func TestPreparar(t *testing.T) {
	f, err := Preparar(unaFoto(t, 3000, 1500))
	if err != nil || f.Ancho != LadoMaximo || f.Alto != 1280 || formatoDe(f.Datos) != "jpg" {
		t.Fatalf("achicar: %v %d×%d", err, f.Ancho, f.Alto)
	}
	if _, err := Preparar([]byte("<!DOCTYPE html><html>")); err == nil || !strings.Contains(err.Error(), "página") {
		t.Fatalf("html: %v", err)
	}
	if _, err := Preparar([]byte("MZ\x90\x00 un ejecutable renombrado a .jpg")); err == nil || !strings.Contains(err.Error(), "No es una foto") {
		t.Fatalf("no-imagen: %v", err)
	}
	if _, err := Preparar(unaFoto(t, 200, 150)); err == nil || !strings.Contains(err.Error(), "muy chica") {
		t.Fatalf("chica: %v", err)
	}
	// La del teléfono acostada: sale parada y sin el EXIF.
	img := image.NewRGBA(image.Rect(0, 0, 800, 500))
	var b bytes.Buffer
	_ = jpeg.Encode(&b, img, nil)
	f, err = Preparar(conOrientacion(b.Bytes(), 6))
	if err != nil || f.Ancho != 500 || f.Alto != 800 {
		t.Fatalf("orientación: %v %d×%d", err, f.Ancho, f.Alto)
	}
	if bytes.Contains(f.Datos, []byte("Exif")) {
		t.Fatal("quedaron los metadatos")
	}
}

func TestLeerZip(t *testing.T) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for nombre, datos := range map[string][]byte{
		"fotos/FEN18.png": unaFoto(t, 500, 500), "../../etc/OSB.png": unaFoto(t, 500, 500), "__MACOSX/fotos/._FEN18.png": []byte("x"),
		"notas.txt": []byte("hola"), "fotos/": nil, ".DS_Store": []byte("x"),
	} {
		w, _ := z.Create(nombre)
		_, _ = w.Write(datos)
	}
	_ = z.Close()
	archivos, salteados, err := LeerZip(b.Bytes())
	if err != nil || len(archivos) != 1 || archivos[0].Nombre != "FEN18.png" {
		t.Fatalf("%v %+v %v", err, archivos, salteados)
	}
	if len(salteados) != 2 {
		t.Fatalf("salteados: %v", salteados)
	}
	if _, _, err := LeerZip([]byte("no es un zip")); err == nil {
		t.Fatal("aceptó algo que no es ZIP")
	}
}

type entorno struct {
	s                         *Servicio
	srv                       *httptest.Server
	admin, vendedor, deposito *auth.Sesion
	fen, osb                  string
}

func armar(t *testing.T) *entorno {
	t.Helper()
	pool := pruebas.Base(t)
	ctx := context.Background()
	disco := subidas.Nuevo(subidas.Config{Carpeta: t.TempDir(), CarpetaPrivada: t.TempDir()})
	srv, b := servidorDePrueba(t)
	e := &entorno{s: Nuevo(pool, disco, t.TempDir(), silencio).ConBajador(b), srv: srv}
	q := func(sql string, args ...any) string {
		var id string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return id
	}
	cat := q(`insert into categories (slug, name, description) values ('placas', 'Placas', '') returning id`)
	e.fen = q(`insert into products (slug, name, category_id, description) values ('fenolico', 'Fenólico', $1, '') returning id`, cat)
	q(`insert into product_variants (product_id, sku, label) values ($1, 'FEN18', '18 mm') returning id`, e.fen)
	e.osb = q(`insert into products (slug, name, category_id, description) values ('osb', 'OSB', $1, '') returning id`, cat)
	q(`insert into product_variants (product_id, sku, label) values ($1, 'OSB15', '15 mm') returning id`, e.osb)
	// El OSB ya tiene una foto: la de reemplazar.
	q(`insert into product_images (product_id, url, sort_order) values ($1, '/subidas/vieja.jpg', 0) returning id`, e.osb)
	as := auth.Nuevo(auth.Config{Secreto: "secreto-de-prueba-de-las-fotos-32-caracteres", URL: "http://localhost"}, pool)
	sesion := func(correo string, rol sqlc.StaffRole) *auth.Sesion {
		if _, err := as.AltaDeStaff(ctx, correo, "una clave larga", "Persona "+string(rol), rol); err != nil {
			t.Fatal(err)
		}
		id := q(`select id from "user" where email = $1`, correo)
		s, err := as.SesionDelUsuario(ctx, id)
		if err != nil || s == nil {
			t.Fatal(err)
		}
		return s
	}
	e.admin = sesion("admin@prueba.local", sqlc.StaffRoleAdmin)
	e.vendedor = sesion("vendedor@prueba.local", sqlc.StaffRoleVendedor)
	e.deposito = sesion("deposito@prueba.local", sqlc.StaffRoleDeposito)
	return e
}

func (e *entorno) fotos(t *testing.T, producto string) int {
	var n int
	_ = e.s.pool.QueryRow(context.Background(), `select count(*) from product_images where product_id = $1`, producto).Scan(&n)
	return n
}

func TestUnLoteDeFotos(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	pedidos := []Pedido{
		{Producto: "FEN18", URL: e.srv.URL + "/foto.png"},                   // buena
		{URL: e.srv.URL + "/FEN18.png", Modo: Principal},                    // por el código del nombre
		{Producto: "OSB15", URL: e.srv.URL + "/foto.png", Modo: Reemplazar}, // reemplaza la que tenía
		{Producto: "FEN18", URL: e.srv.URL + "/pagina"},                     // no es una foto
		{Producto: "FEN18", URL: "https://10.0.0.7/foto.png"},               // SSRF
		{Producto: "FEN18", URL: e.srv.URL + "/a-metadatos"},                // SSRF por redirección
		{Producto: "NOEXISTE", URL: e.srv.URL + "/foto.png"},                // producto que no está
		{URL: e.srv.URL + "/IMG_2041.png"},                                  // sin código en el nombre
		{Producto: "FEN18", URL: e.srv.URL + "/foto.png", Modo: "pisar"},    // modo que no existe
	}
	// El depósito no carga fotos (la pantalla de productos no es suya).
	if _, err := e.s.Preparar(ctx, e.deposito, "", "lote", pedidos); err == nil {
		t.Fatal("el depósito armó un lote")
	}
	l, err := e.s.Preparar(ctx, e.vendedor, "", "lote", pedidos)
	if err != nil {
		t.Fatal(err)
	}
	r := l.Resumen()
	if r["listas"] != 3 || r["fallaron"] != 6 || r["reemplazan"] != 1 {
		t.Fatalf("resumen: %v %+v", r, l.Items)
	}
	for i, quiero := range map[int]string{3: "página", 4: "interna", 5: "interna", 6: "NOEXISTE", 7: "código", 8: "modo"} {
		if !strings.Contains(l.Items[i].Motivo, quiero) {
			t.Errorf("item %d: %q (quería %q)", i+1, l.Items[i].Motivo, quiero)
		}
	}
	if l.Items[0].Miniatura == nil || l.Items[1].ProductoID != e.fen {
		t.Fatalf("miniatura o reparto: %+v", l.Items[:2])
	}
	// La vista previa no tocó el catálogo.
	if e.fotos(t, e.fen) != 0 || e.fotos(t, e.osb) != 1 {
		t.Fatal("la vista previa cargó algo")
	}
	// Otro no lo confirma.
	if _, err := e.s.Aplicar(ctx, e.admin, "", l.ID); err == nil {
		t.Fatal("confirmó otra persona")
	}
	res, err := e.s.Aplicar(ctx, e.vendedor, "", l.ID)
	if err != nil || res.Cargadas != 3 || res.Productos != 2 || res.Reemplazos != 1 || len(res.NoSePudieron) != 0 {
		t.Fatalf("aplicar: %v %+v", err, res)
	}
	if e.fotos(t, e.fen) != 2 || e.fotos(t, e.osb) != 1 {
		t.Fatalf("fotos: fen %d osb %d", e.fotos(t, e.fen), e.fotos(t, e.osb))
	}
	// La principal del fenólico es la del modo «principal» (la segunda).
	var principal string
	_ = e.s.pool.QueryRow(ctx, `select url from product_images where product_id = $1 order by sort_order limit 1`, e.osb).Scan(&principal)
	if principal == "/subidas/vieja.jpg" {
		t.Fatal("no se reemplazó la principal del OSB")
	}
	var sacadas int
	_ = e.s.pool.QueryRow(ctx, `select count(*) from fotos_sacadas where url = '/subidas/vieja.jpg'`).Scan(&sacadas)
	if sacadas != 1 {
		t.Fatal("la reemplazada no quedó para recuperar")
	}
	// Una vez sola.
	if _, err := e.s.Aplicar(ctx, e.vendedor, "", l.ID); err == nil {
		t.Fatal("se aplicó dos veces")
	}
	var bit int
	_ = e.s.pool.QueryRow(ctx, `select count(*) from audit_log where entidad = 'fotos' and entidad_id = $1`, l.ID).Scan(&bit)
	if bit != 1 {
		t.Fatalf("bitácora: %d", bit)
	}
}

func TestElLinkParaSubirDesdeElCelular(t *testing.T) {
	e := armar(t)
	ctx := context.Background()
	if _, _, err := e.s.CrearEnlace(ctx, e.deposito, "", "https://mjbj.test", []string{"FEN18"}); err == nil {
		t.Fatal("el depósito sacó un link")
	}
	if _, _, err := e.s.CrearEnlace(ctx, e.admin, "", "https://mjbj.test", []string{"NOEXISTE"}); err == nil {
		t.Fatal("link para un producto que no está")
	}
	en, prods, err := e.s.CrearEnlace(ctx, e.admin, "", "https://mjbj.test", []string{"FEN18", "OSB15", "fenolico"})
	if err != nil || len(prods) != 2 || !strings.HasPrefix(en.Link, "https://mjbj.test/subir-fotos/") {
		t.Fatalf("%v %+v %v", err, en, prods)
	}
	ruta := strings.TrimPrefix(en.Link, "https://mjbj.test")
	sesiones := func(ctx context.Context, id string) (*auth.Sesion, error) {
		for _, s := range []*auth.Sesion{e.admin, e.vendedor, e.deposito} {
			if s.UserID == id {
				return s, nil
			}
		}
		return nil, nil
	}
	h := e.s.ManejadorDeSubida(sesiones)
	pedir := func(metodo string, cuerpo io.Reader, tipo string) (int, string) {
		r := httptest.NewRequest(metodo, ruta, cuerpo)
		if tipo != "" {
			r.Header.Set("Content-Type", tipo)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	if c, b := pedir("GET", nil, ""); c != 200 || !strings.Contains(b, "Fenólico") || !strings.Contains(b, `name="p_`+e.fen+`"`) || !strings.Contains(b, "multiple") {
		t.Fatalf("la página: %d %s", c, b)
	}
	formulario := func(fotos map[string][][]byte) (io.Reader, string) {
		var b bytes.Buffer
		m := multipart.NewWriter(&b)
		for campo, lista := range fotos {
			for i, f := range lista {
				w, _ := m.CreateFormFile(campo, "foto"+string(rune('a'+i))+".png")
				_, _ = w.Write(f)
			}
		}
		_ = m.Close()
		return &b, m.FormDataContentType()
	}
	// Sin fotos no se gasta.
	cuerpo, tipo := formulario(nil)
	if c, b := pedir("POST", cuerpo, tipo); c != 200 || !strings.Contains(b, "Elegí al menos una foto") {
		t.Fatalf("vacío: %d %s", c, b)
	}
	cuerpo, tipo = formulario(map[string][][]byte{"p_" + e.fen: {unaFoto(t, 900, 900), unaFoto(t, 700, 900)}, "p_" + e.osb: {[]byte("no es foto")}})
	if c, b := pedir("POST", cuerpo, tipo); c != 200 || !strings.Contains(b, "se subieron 2 fotos") || !strings.Contains(b, "No es una foto") {
		t.Fatalf("subir: %d %s", c, b)
	}
	if e.fotos(t, e.fen) != 2 {
		t.Fatalf("fotos del fenólico: %d", e.fotos(t, e.fen))
	}
	// De un solo uso.
	if c, _ := pedir("GET", nil, ""); c != http.StatusGone {
		t.Fatalf("reusado: %d", c)
	}
	// Vencido.
	en2, _, _ := e.s.CrearEnlace(ctx, e.admin, "", "https://mjbj.test", []string{"FEN18"})
	_, _ = e.s.pool.Exec(ctx, `update fotos_enlaces set vence_at = now() - interval '1 minute' where usado_at is null`)
	ruta = strings.TrimPrefix(en2.Link, "https://mjbj.test")
	if c, _ := pedir("GET", nil, ""); c != http.StatusGone {
		t.Fatalf("vencido: %d", c)
	}
	// Uno que no existe.
	ruta = RutaSubida + "inventado"
	if c, _ := pedir("GET", nil, ""); c != http.StatusGone {
		t.Fatalf("inventado: %d", c)
	}
}

func TestProductosSinFoto(t *testing.T) {
	e := armar(t)
	filas, total, err := e.s.ProductosSinFoto(context.Background(), "", "", 1, 50)
	if err != nil || total != 1 || len(filas) != 1 || filas[0].Codigo != "FEN18" || filas[0].Rubro != "Placas" || filas[0].Medidas != "18 mm" {
		t.Fatalf("%v %d %+v", err, total, filas)
	}
}
