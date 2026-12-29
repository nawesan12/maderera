// Package fotoslote carga fotos de productos en cantidad: las baja de links
// (sueltos, de Drive, Dropbox, OneDrive, Google Fotos o un ZIP), las
// reparte por el código del producto, arma una vista previa y, con una sola
// confirmación, las aplica (30/12/2026, pedido de Nahuel: «no necesito que
// sea rápido, necesito que sea automático»).
//
// Lo usa el conector de Claude (internal/conector) y lo va a usar la
// pantalla de carga masiva del panel: Repartir, Preparar y Aplicar no saben
// quién las llama, y el permiso es el de la pantalla de productos.
//
// Bajar algo que pide otro es la puerta clásica para que el servidor le
// pegue a lo que tiene adentro (SSRF): la API de la VPS, Postgres, los
// metadatos del proveedor en 169.254.169.254. Por eso Bajador solo habla
// https, resuelve el nombre y se niega a conectar a cualquier dirección que
// no sea pública —la comprobación está en el Control del dialer, así que
// vale también para cada redirección y no hay ventana entre resolver y
// conectar—, y corta por tamaño y por tiempo.
package fotoslote

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"syscall"
	"time"
)

// Los topes de lo que se baja.
const (
	TopeFoto     = 20 << 20 // una foto original (se achica después a lo del panel)
	TopeZip      = 150 << 20
	TopePagina   = 5 << 20 // la página de una carpeta de Drive o de Google Fotos
	TiempoPorUno = 30 * time.Second
	TiempoZip    = 3 * time.Minute
)

// ErrBajar es un link que no se pudo bajar, con el motivo para la persona.
type ErrBajar struct{ Motivo string }

func (e *ErrBajar) Error() string { return e.Motivo }

func motivo(f string, a ...any) error { return &ErrBajar{fmt.Sprintf(f, a...)} }

// Bajador baja de internet sin poder tocar lo de adentro.
type Bajador struct {
	cliente *http.Client
	// permitida decide si se conecta a una IP. Las pruebas la cambian para
	// dejar 127.0.0.1 (su servidor) y seguir rechazando lo demás.
	permitida func(netip.Addr) bool
	// puertos deja cualquier puerto (los de httptest, en las pruebas).
	puertos bool
}

// NuevoBajador arma el bajador de producción. `raices` vacío: las del
// sistema (las pruebas pasan la de su servidor).
func NuevoBajador(raices *x509.CertPool) *Bajador {
	b := &Bajador{permitida: Publica}
	dialer := &net.Dialer{Timeout: 10 * time.Second, Control: func(_, direccion string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(direccion)
		if err != nil {
			return err
		}
		ip, err := netip.ParseAddr(host)
		if err != nil || !b.permitida(ip.Unmap()) {
			return motivo("Ese link apunta a una dirección interna: no se baja.")
		}
		return nil
	}}
	tr := &http.Transport{
		Proxy:                 nil, // nunca un proxy del entorno: iría por afuera del control
		DialContext:           dialer.DialContext,
		TLSClientConfig:       &tls.Config{RootCAs: raices, MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
		MaxIdleConns:          10,
		IdleConnTimeout:       30 * time.Second,
	}
	b.cliente = &http.Client{Transport: tr, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) >= 8 {
			return motivo("El link da demasiadas vueltas.")
		}
		return b.revisarURL(r.URL)
	}}
	return b
}

// ConPermitida cambia la regla de las IP y deja cualquier puerto: solo para
// las pruebas, que sirven en 127.0.0.1 con un puerto al azar.
func (b *Bajador) ConPermitida(f func(netip.Addr) bool) *Bajador {
	b.permitida, b.puertos = f, true
	return b
}

// Publica dice si una IP es de internet: ni la propia máquina, ni una red
// privada, ni link-local (los metadatos de la nube), ni CGNAT, ni
// multicast, ni las reservadas.
func Publica(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	for _, p := range reservadas {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

var reservadas = func() []netip.Prefix {
	var out []netip.Prefix
	for _, s := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24",
		"203.0.113.0/24", "240.0.0.0/4", "255.255.255.255/32", "64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "2001:db8::/32", "fc00::/7"} {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()

// revisarURL: solo https, sin usuario y contraseña, sin puertos raros.
func (b *Bajador) revisarURL(u *url.URL) error {
	if u.Scheme != "https" {
		return motivo("Solo se bajan links https.")
	}
	if u.User != nil {
		return motivo("El link no puede llevar usuario y contraseña.")
	}
	if p := u.Port(); p != "" && p != "443" && !b.puertos {
		return motivo("El link usa un puerto que no es el de la web.")
	}
	if u.Hostname() == "" {
		return motivo("El link no tiene dirección.")
	}
	return nil
}

// Bajar trae un link hasta `tope` bytes, en `tiempo` como mucho. Devuelve
// los bytes y el nombre del archivo, si el servidor lo dijo.
func (b *Bajador) Bajar(ctx context.Context, link string, tope int64, tiempo time.Duration) ([]byte, string, error) {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil {
		return nil, "", motivo("Ese link no se entiende.")
	}
	if err := b.revisarURL(u); err != nil {
		return nil, "", err
	}
	ctx, cancelar := context.WithTimeout(ctx, tiempo)
	defer cancelar()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, "", motivo("Ese link no se entiende.")
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; mjbj-fotos/1.0)")
	req.Header.Set("Accept", "image/*,application/zip,*/*;q=0.5")
	r, err := b.cliente.Do(req)
	if err != nil {
		var e *ErrBajar
		if errors.As(err, &e) {
			return nil, "", e
		}
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, "", motivo("El link tardó demasiado en contestar.")
		}
		return nil, "", motivo("No se pudo bajar el link.")
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		if r.StatusCode == http.StatusUnauthorized || r.StatusCode == http.StatusForbidden || r.StatusCode == http.StatusNotFound {
			return nil, "", motivo("El link no está compartido para cualquiera o ya no existe (%d).", r.StatusCode)
		}
		return nil, "", motivo("El link contestó %d.", r.StatusCode)
	}
	if r.ContentLength > tope {
		return nil, "", motivo("El archivo pesa más de %d MB.", tope>>20)
	}
	datos, err := io.ReadAll(io.LimitReader(r.Body, tope+1))
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, "", motivo("El link tardó demasiado en bajar.")
		}
		return nil, "", motivo("Se cortó la bajada.")
	}
	if int64(len(datos)) > tope {
		return nil, "", motivo("El archivo pesa más de %d MB.", tope>>20)
	}
	return datos, nombreDeLaRespuesta(r), nil
}

var reNombre = regexp.MustCompile(`filename\*?=(?:UTF-8'')?"?([^";]+)"?`)

func nombreDeLaRespuesta(r *http.Response) string {
	if m := reNombre.FindStringSubmatch(r.Header.Get("Content-Disposition")); m != nil {
		if n, err := url.PathUnescape(m[1]); err == nil {
			return n
		}
		return m[1]
	}
	partes := strings.Split(r.Request.URL.Path, "/")
	return partes[len(partes)-1]
}

// --- los links compartidos ---

var (
	reDriveArchivo = regexp.MustCompile(`^/(?:a/[^/]+/)?file/d/([A-Za-z0-9_-]{10,})`)
	reDriveCarpeta = regexp.MustCompile(`/folders/([A-Za-z0-9_-]{10,})`)
	reID           = regexp.MustCompile(`^[A-Za-z0-9_-]{10,}$`)
)

// DescargaDirecta convierte un link «para ver» de Drive, Dropbox u OneDrive
// en el de bajar el archivo. Lo que no reconoce lo deja igual. Google Fotos
// no tiene link directo: lo resuelve Bajador.Resolver mirando la página.
func DescargaDirecta(link string) string {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil {
		return link
	}
	host := strings.ToLower(u.Hostname())
	switch {
	case host == "drive.google.com" || host == "docs.google.com":
		id := ""
		if m := reDriveArchivo.FindStringSubmatch(u.Path); m != nil {
			id = m[1]
		} else if v := u.Query().Get("id"); reID.MatchString(v) && (u.Path == "/open" || u.Path == "/uc") {
			id = v
		}
		if id != "" {
			return DescargaDeDrive(id)
		}
	case host == "www.dropbox.com" || host == "dropbox.com":
		q := u.Query()
		q.Del("dl")
		q.Set("raw", "1")
		u.RawQuery = q.Encode()
		u.Host = "www.dropbox.com"
		return u.String()
	case host == "1drv.ms" || host == "onedrive.live.com":
		// La API pública de OneDrive acepta cualquier link compartido
		// codificado así («u!» + base64url sin relleno).
		return "https://api.onedrive.com/v1.0/shares/u!" + base64.RawURLEncoding.EncodeToString([]byte(u.String())) + "/root/content"
	}
	return link
}

// DescargaDeDrive es el link directo de un archivo de Drive compartido por
// enlace, sin clave ni API (el mismo que usa `curl` en docs/fotos.md).
func DescargaDeDrive(id string) string {
	return "https://drive.usercontent.google.com/download?id=" + url.QueryEscape(id) + "&export=download&confirm=t"
}

// IDDeCarpetaDeDrive saca el id de un link de carpeta de Drive.
func IDDeCarpetaDeDrive(link string) string {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil {
		return ""
	}
	if m := reDriveCarpeta.FindStringSubmatch(u.Path); m != nil {
		return m[1]
	}
	if v := u.Query().Get("id"); reID.MatchString(v) {
		return v
	}
	if reID.MatchString(link) {
		return link
	}
	return ""
}

var reImagenDeGoogleFotos = regexp.MustCompile(`https://lh3\.googleusercontent\.com/(?:pw/)?[A-Za-z0-9_-]{20,}`)

// esGoogleFotos: los links de compartir de Google Fotos.
func esGoogleFotos(u *url.URL) bool {
	h := strings.ToLower(u.Hostname())
	return h == "photos.app.goo.gl" || (h == "photos.google.com" && strings.Contains(u.Path, "/share/"))
}

// Resolver devuelve los links directos de un link compartido: uno para un
// archivo, todos los de un álbum de Google Fotos (hasta `max`).
func (b *Bajador) Resolver(ctx context.Context, link string, max int) ([]string, error) {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil {
		return nil, motivo("Ese link no se entiende.")
	}
	if !esGoogleFotos(u) {
		return []string{DescargaDirecta(link)}, nil
	}
	pagina, _, err := b.Bajar(ctx, link, TopePagina, TiempoPorUno)
	if err != nil {
		return nil, err
	}
	vistos := map[string]bool{}
	var out []string
	for _, m := range reImagenDeGoogleFotos.FindAllString(string(pagina), -1) {
		if vistos[m] || len(out) >= max {
			continue
		}
		vistos[m] = true
		// «=d» pide el original; «=w2560» alcanza y pesa menos.
		out = append(out, m+"=w2560-h2560")
	}
	if len(out) == 0 {
		return nil, motivo("No encontré fotos en ese link de Google Fotos (¿está compartido?).")
	}
	return out, nil
}

// ArchivoDeDrive es un archivo de una carpeta compartida.
type ArchivoDeDrive struct {
	ID     string `json:"id"`
	Nombre string `json:"nombre"`
	Link   string `json:"link"`
	Imagen bool   `json:"esImagen"`
}

// CarpetaDeDrive es lo que hay en una carpeta compartida por enlace.
type CarpetaDeDrive struct {
	Archivos    []ArchivoDeDrive `json:"archivos"`
	Subcarpetas []ArchivoDeDrive `json:"subcarpetas"`
}

var (
	reEntrada = regexp.MustCompile(`(?s)<div class="flip-entry" id="entry-([A-Za-z0-9_-]+)".*?<a href="([^"]+)".*?<div class="flip-entry-title">(.*?)</div>`)
	reEsImg   = regexp.MustCompile(`(?i)\.(jpe?g|png|webp|avif|heic|heif|gif|bmp|tiff?)$`)
)

// ListarCarpetaDeDrive lee una carpeta de Drive compartida «cualquiera con
// el enlace» sin clave de API: la vista embebida pública
// (drive.google.com/embeddedfolderview) trae id, nombre y tipo de cada
// archivo. Si Drive cambia esa página, falla con un motivo claro.
func (b *Bajador) ListarCarpetaDeDrive(ctx context.Context, link string) (CarpetaDeDrive, error) {
	id := IDDeCarpetaDeDrive(link)
	if id == "" {
		return CarpetaDeDrive{}, motivo("Ese no es el link de una carpeta de Drive.")
	}
	pagina, _, err := b.Bajar(ctx, "https://drive.google.com/embeddedfolderview?id="+url.QueryEscape(id), TopePagina, TiempoPorUno)
	if err != nil {
		return CarpetaDeDrive{}, err
	}
	return LeerCarpetaDeDrive(string(pagina))
}

// LeerCarpetaDeDrive interpreta la página embebida de una carpeta.
func LeerCarpetaDeDrive(pagina string) (CarpetaDeDrive, error) {
	out := CarpetaDeDrive{Archivos: []ArchivoDeDrive{}, Subcarpetas: []ArchivoDeDrive{}}
	for _, m := range reEntrada.FindAllStringSubmatch(pagina, -1) {
		nombre := htmlTexto(m[3])
		a := ArchivoDeDrive{ID: m[1], Nombre: nombre}
		if strings.Contains(m[2], "/folders/") {
			a.Link = "https://drive.google.com/drive/folders/" + m[1]
			out.Subcarpetas = append(out.Subcarpetas, a)
			continue
		}
		a.Link = DescargaDeDrive(m[1])
		a.Imagen = reEsImg.MatchString(nombre)
		out.Archivos = append(out.Archivos, a)
	}
	if len(out.Archivos) == 0 && len(out.Subcarpetas) == 0 && !strings.Contains(pagina, "flip-entries") {
		return out, motivo("No pude leer la carpeta: ¿está compartida como «Cualquier persona con el enlace»?")
	}
	return out, nil
}

var reEtiqueta = regexp.MustCompile(`<[^>]*>`)

func htmlTexto(s string) string {
	s = reEtiqueta.ReplaceAllString(s, "")
	r := strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", `"`, "&#39;", "'", "&nbsp;", " ")
	return strings.TrimSpace(r.Replace(s))
}
