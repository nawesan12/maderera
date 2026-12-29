package fotoslote

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/plataforma"
)

// El link para subir fotos desde el celular: Claude no recibe los bytes de
// una foto que se adjunta en el chat, así que para las del teléfono le da a
// la persona un link corto, de un solo uso, que vence en 30 minutos, atado
// a quien lo pidió y a los productos. La página es mínima, sin JavaScript,
// y la sirve Go: se elige o se saca una o varias fotos por producto y se
// tocan «Subir». Elegirlas y tocar «Subir» es la confirmación.

const (
	VenceEnlace   = 30 * time.Minute
	TopeProductos = 30
	TopeSubida    = 150 << 20 // todo el formulario
	TopeFotosForm = 60
	RutaSubida    = "/subir-fotos/"
)

// Enlace es un link para subir.
type Enlace struct {
	Link  string    `json:"link"`
	Vence time.Time `json:"vence"`
}

func hashDe(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

// CrearEnlace arma el link. `base` es la dirección pública del sitio.
func (s *Servicio) CrearEnlace(ctx context.Context, ses *auth.Sesion, conexion, base string, refs []string) (Enlace, []Producto, error) {
	if err := exigir(ses); err != nil {
		return Enlace{}, nil, err
	}
	if len(refs) == 0 || len(refs) > TopeProductos {
		return Enlace{}, nil, motivo("Decime de 1 a %d productos (código o id).", TopeProductos)
	}
	var ids []string
	var prods []Producto
	vistos := map[string]bool{}
	for _, r := range refs {
		p, err := s.Buscar(ctx, r)
		if err != nil {
			return Enlace{}, nil, err
		}
		if p == nil {
			return Enlace{}, nil, motivo("No hay ningún producto con el código o id «%s».", r)
		}
		if !vistos[p.ID] {
			vistos[p.ID] = true
			ids = append(ids, p.ID)
			prods = append(prods, *p)
		}
	}
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	token := base64.RawURLEncoding.EncodeToString(b)
	vence := s.ahora().Add(VenceEnlace)
	var con *string
	if conexion != "" {
		con = &conexion
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO fotos_enlaces (hash, user_id, conexion_id, productos, vence_at) VALUES ($1, $2, $3, $4, $5)`,
		hashDe(token), ses.UserID, con, ids, vence); err != nil {
		return Enlace{}, nil, err
	}
	return Enlace{Link: strings.TrimSuffix(base, "/") + RutaSubida + token, Vence: vence}, prods, nil
}

type enlaceGuardado struct {
	userID    string
	productos []string
}

// enlace lo lee sin gastarlo; nil si no existe, venció o ya se usó.
func (s *Servicio) enlace(ctx context.Context, token string) (*enlaceGuardado, error) {
	var e enlaceGuardado
	err := s.pool.QueryRow(ctx, `SELECT user_id, productos::text[] FROM fotos_enlaces WHERE hash = $1 AND usado_at IS NULL AND vence_at > now()`,
		hashDe(token)).Scan(&e.userID, &e.productos)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &e, err
}

// gastar lo marca usado; false si otro pedido llegó antes.
func (s *Servicio) gastar(ctx context.Context, token string) (bool, error) {
	t, err := s.pool.Exec(ctx, `UPDATE fotos_enlaces SET usado_at = now() WHERE hash = $1 AND usado_at IS NULL AND vence_at > now()`, hashDe(token))
	return t.RowsAffected() == 1, err
}

// SesionDe devuelve la sesión de un usuario por su id (auth.Servicio.SesionDelUsuario).
type SesionDe func(ctx context.Context, userID string) (*auth.Sesion, error)

var pagina = template.Must(template.New("subir").Parse(`<!doctype html>
<html lang="es">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>Subir fotos · Maderera Juan B. Justo</title>
<link rel="icon" href="/icono.svg">
<style>
:root{--fondo:oklch(.985 .005 80);--tarjeta:#fff;--texto:oklch(.15 .01 60);--suave:oklch(.45 .01 60);--accion:oklch(.58 .19 45);--accion-hover:oklch(.50 .18 42);--hundido:oklch(.965 .006 80);--ok:oklch(.45 .12 150);--error:oklch(.52 .19 27)}
@media (prefers-color-scheme:dark){:root{--fondo:oklch(.13 .01 60);--tarjeta:oklch(.18 .01 60);--texto:oklch(.96 .005 80);--suave:oklch(.72 .01 60);--hundido:oklch(.15 .01 60);--ok:oklch(.78 .13 150);--error:oklch(.72 .16 27)}}
*{box-sizing:border-box}
body{margin:0;min-height:100vh;background:var(--fondo);color:var(--texto);font:18px/1.5 "Geist",ui-sans-serif,system-ui,-apple-system,"Segoe UI",sans-serif;padding:24px 16px 48px}
main{max-width:520px;margin:0 auto}
.marca{display:flex;align-items:center;gap:12px;margin-bottom:20px;font-weight:600;font-size:17px}
.marca img{width:36px;height:36px}
h1{font-size:28px;line-height:1.2;margin:0 0 20px;letter-spacing:-.01em}
.producto{background:var(--tarjeta);border-radius:18px;padding:16px;margin:0 0 14px;box-shadow:0 1px 2px rgb(0 0 0/.06),0 8px 24px rgb(0 0 0/.05)}
.fila{display:flex;gap:14px;align-items:center;margin-bottom:12px}
.foto{width:64px;height:64px;border-radius:12px;background:var(--hundido);object-fit:cover;flex:none}
.nombre{font-weight:700;font-size:19px;line-height:1.25}
.codigo{color:var(--suave);font-size:16px}
label.elegir{display:block;border-radius:14px;background:var(--hundido);padding:8px;box-shadow:inset 0 1px 2px rgb(0 0 0/.08)}
label.elegir input{width:100%;font:inherit;font-size:16px;color:var(--suave)}
label.elegir input::file-selector-button{font:inherit;font-weight:700;font-size:18px;min-height:52px;padding:0 18px;margin-right:12px;border:0;border-radius:12px;background:var(--tarjeta);color:var(--texto);box-shadow:0 1px 2px rgb(0 0 0/.12);cursor:pointer}
button{width:100%;font:inherit;font-weight:700;font-size:20px;padding:16px;border-radius:14px;border:0;cursor:pointer;min-height:60px;background:var(--accion);color:#fff;box-shadow:0 2px 0 var(--accion-hover);margin-top:8px}
button:hover{background:var(--accion-hover)}
input:focus-visible,button:focus-visible{outline:3px solid var(--accion);outline-offset:2px}
.error{color:var(--error);font-weight:600}
.ok{color:var(--ok);font-weight:700;font-size:22px}
ul{padding-left:22px}
</style>
</head>
<body>
<main>
  <div class="marca"><img src="/icono.svg" alt="" width="36" height="36"><span>Maderera Juan B. Justo</span></div>
  {{if .Fatal}}
    <h1>{{.Fatal}}</h1>
    <p>Pedile a Claude un link nuevo.</p>
  {{else if .Hecho}}
    <h1 class="ok">{{.Hecho}}</h1>
    {{if .Fallas}}<p>No se pudieron subir:</p><ul>{{range .Fallas}}<li>{{.}}</li>{{end}}</ul>{{end}}
    <p>Ya están en el sitio. Podés cerrar esta página.</p>
  {{else}}
    <h1>Subir fotos</h1>
    {{if .Error}}<p class="error" role="alert">{{.Error}}</p>{{end}}
    <form method="post" enctype="multipart/form-data">
      {{range .Productos}}
      <section class="producto">
        <div class="fila">
          {{if .Foto}}<img class="foto" src="{{.Foto}}" alt="">{{else}}<span class="foto" aria-hidden="true"></span>{{end}}
          <div><div class="nombre">{{.Nombre}}</div><div class="codigo">{{.Codigo}}{{if .Fotos}} · {{.Fotos}} foto{{if ne .Fotos 1}}s{{end}}{{end}}</div></div>
        </div>
        <label class="elegir"><input type="file" name="p_{{.ID}}" accept="image/*" multiple aria-label="Elegir o sacar fotos de {{.Nombre}}"></label>
      </section>
      {{end}}
      <button type="submit">Subir</button>
    </form>
  {{end}}
</main>
</body>
</html>`))

type productoDeLaPagina struct {
	ID, Nombre, Codigo, Foto string
	Fotos                    int
}

type datosDeLaPagina struct {
	Fatal, Error, Hecho string
	Fallas              []string
	Productos           []productoDeLaPagina
}

func escribirPagina(w http.ResponseWriter, estado int, d datosDeLaPagina) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(estado)
	_ = pagina.Execute(w, d)
}

// ManejadorDeSubida atiende /subir-fotos/<token>.
func (s *Servicio) ManejadorDeSubida(sesionDe SesionDe) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.URL.Path, RutaSubida)
		if token == "" || len(token) > 64 || strings.Contains(token, "/") {
			escribirPagina(w, http.StatusNotFound, datosDeLaPagina{Fatal: "Este link no existe."})
			return
		}
		ctx := r.Context()
		e, err := s.enlace(ctx, token)
		if err != nil {
			escribirPagina(w, http.StatusInternalServerError, datosDeLaPagina{Fatal: "No se pudo abrir. Probá de nuevo."})
			return
		}
		if e == nil {
			escribirPagina(w, http.StatusGone, datosDeLaPagina{Fatal: "Este link venció o ya se usó."})
			return
		}
		ses, err := sesionDe(ctx, e.userID)
		if err != nil || ses == nil || !Permitido(ses) {
			escribirPagina(w, http.StatusForbidden, datosDeLaPagina{Fatal: "Este link ya no sirve."})
			return
		}
		prods, err := s.productosDeLaPagina(ctx, e.productos)
		if err != nil {
			escribirPagina(w, http.StatusInternalServerError, datosDeLaPagina{Fatal: "No se pudo abrir. Probá de nuevo."})
			return
		}
		switch r.Method {
		case http.MethodGet, http.MethodHead:
			escribirPagina(w, http.StatusOK, datosDeLaPagina{Productos: prods})
		case http.MethodPost:
			s.recibir(w, r, token, ses, prods)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})
}

func (s *Servicio) productosDeLaPagina(ctx context.Context, ids []string) ([]productoDeLaPagina, error) {
	filas, err := s.pool.Query(ctx, `SELECT p.id::text, p.name,
		  coalesce((SELECT v.sku FROM product_variants v WHERE v.product_id = p.id ORDER BY v.active DESC, v.sort_order LIMIT 1), ''),
		  coalesce((SELECT i.url FROM product_images i WHERE i.product_id = p.id ORDER BY i.sort_order, i.created_at LIMIT 1), ''),
		  (SELECT count(*) FROM product_images i WHERE i.product_id = p.id)::int
		FROM unnest($1::uuid[]) WITH ORDINALITY AS x(id, n) JOIN products p ON p.id = x.id ORDER BY x.n`, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(filas, func(r pgx.CollectableRow) (productoDeLaPagina, error) {
		var p productoDeLaPagina
		err := r.Scan(&p.ID, &p.Nombre, &p.Codigo, &p.Foto, &p.Fotos)
		if !strings.HasPrefix(p.Foto, "/") {
			p.Foto = "" // solo lo propio: la página no carga nada de afuera
		}
		return p, err
	})
}

func (s *Servicio) recibir(w http.ResponseWriter, r *http.Request, token string, ses *auth.Sesion, prods []productoDeLaPagina) {
	r.Body = http.MaxBytesReader(w, r.Body, TopeSubida)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		escribirPagina(w, http.StatusRequestEntityTooLarge, datosDeLaPagina{Productos: prods,
			Error: "Son demasiadas fotos o pesan mucho juntas (150 MB). Subí menos de una vez."})
		return
	}
	defer r.MultipartForm.RemoveAll()
	var pedidos []Pedido
	for _, p := range prods {
		for _, fh := range r.MultipartForm.File["p_"+p.ID] {
			if len(pedidos) >= TopeFotosForm {
				break
			}
			f, err := fh.Open()
			if err != nil {
				continue
			}
			b, err := io.ReadAll(io.LimitReader(f, TopeFoto+1))
			f.Close()
			if err != nil {
				continue
			}
			if len(b) > TopeFoto {
				b = []byte{} // Preparar dice «no es una foto»; mejor el motivo de abajo
			}
			pedidos = append(pedidos, Pedido{Producto: p.ID, Nombre: fh.Filename, Datos: b, Modo: Sumar})
		}
	}
	if len(pedidos) == 0 {
		escribirPagina(w, http.StatusOK, datosDeLaPagina{Productos: prods, Error: "Elegí al menos una foto."})
		return
	}
	ctx := r.Context()
	ok, err := s.gastar(ctx, token)
	if err != nil || !ok {
		escribirPagina(w, http.StatusGone, datosDeLaPagina{Fatal: "Este link venció o ya se usó."})
		return
	}
	l, err := s.Preparar(ctx, ses, "", "celular", pedidos)
	if err != nil {
		escribirPagina(w, http.StatusOK, datosDeLaPagina{Fatal: "No se pudieron subir: " + mensaje(err)})
		return
	}
	res, err := s.Aplicar(ctx, ses, "", l.ID)
	if err != nil {
		escribirPagina(w, http.StatusOK, datosDeLaPagina{Fatal: "No se pudieron subir: " + motivoDe(err)})
		return
	}
	var fallas []string
	for _, it := range l.Items {
		if !it.Lista {
			fallas = append(fallas, it.Origen+": "+it.Motivo)
		}
	}
	fallas = append(fallas, res.NoSePudieron...)
	hecho := "Listo: se subió 1 foto"
	if res.Cargadas != 1 {
		hecho = fmt.Sprintf("Listo: se subieron %d fotos", res.Cargadas)
	}
	if res.Cargadas == 0 {
		hecho = "No se subió ninguna foto"
	}
	escribirPagina(w, http.StatusOK, datosDeLaPagina{Hecho: hecho, Fallas: fallas})
}

// ErrSinPermiso para quien no carga fotos.
var ErrSinPermiso = plataforma.NuevoProblema(403, "Tu puesto no carga fotos de productos.")
