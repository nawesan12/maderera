// Package bloques es el esquema de un texto armado por bloques: títulos,
// párrafos, fotos, galerías, citas, botones, separadores y videos. Lo escribe
// el editor del panel (components/bloques/editor.tsx) y lo arma el sitio
// (components/bloques/vista.tsx).
//
// Nació para la crónica de los eventos que ya pasaron (8/12/2026), pero no
// sabe nada de eventos: quien lo usa le dice qué fotos valen. Mañana sirve
// igual para una nota o un blog.
//
// **Nunca HTML.** Lo que se guarda es un arreglo de bloques con campos
// conocidos; el párrafo lleva tres marcas acotadas —**negrita**, _cursiva_ y
// [texto](enlace)— que el sitio arma como elementos de React, no como HTML.
// Un «<script>» escrito en un párrafo se ve como texto.
package bloques

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"mjbj/internal/plataforma"
)

// Los tipos que se conocen. Uno que no está acá no se guarda.
const (
	Titulo    = "titulo"
	Parrafo   = "parrafo"
	Foto      = "foto"
	Galeria   = "galeria"
	Cita      = "cita"
	Boton     = "boton"
	Separador = "separador"
	Video     = "video"
)

// Los topes. Generosos para escribir y chicos para que nadie pegue un libro
// en un bloque.
const (
	MaxBloques      = 200
	maxTitulo       = 140
	maxParrafo      = 4000
	maxCita         = 400
	maxAutor        = 80
	maxTextoBoton   = 40
	maxEpigrafe     = 300
	maxAlt          = 200
	maxFotosGaleria = 60
	maxEnlace       = 500
)

// Bloque es uno de los pedazos del texto. Cada tipo usa algunos campos; los
// demás quedan vacíos y no se guardan.
type Bloque struct {
	// ID lo pone el editor: es la llave para reordenar sin perder el foco.
	ID   string `json:"id"`
	Tipo string `json:"tipo"`
	// Nivel del título: 2 (sección) o 3 (subsección). El 1 es el de la página.
	Nivel int `json:"nivel,omitempty"`
	// Texto del título, del párrafo (con marcas), de la cita o del botón.
	Texto string `json:"texto,omitempty"`
	// Autor de la cita, opcional.
	Autor string `json:"autor,omitempty"`
	// URL de la foto.
	URL      string `json:"url,omitempty"`
	Alt      string `json:"alt,omitempty"`
	Epigrafe string `json:"epigrafe,omitempty"`
	// Ancho de la foto: «texto» (el de la columna) o «completo».
	Ancho string `json:"ancho,omitempty"`
	// Fotos de la galería, por URL y en orden.
	Fotos []string `json:"fotos,omitempty"`
	// Enlace del botón: del sitio («/catalogo») o de afuera («https://…»).
	Enlace string `json:"enlace,omitempty"`
	// Youtube es el id del video (once caracteres). Se acepta pegar el
	// enlace entero: se guarda el id.
	Youtube string `json:"youtube,omitempty"`
}

// FotoValida dice si una URL es una foto que el texto puede usar: para un
// evento, una de su galería.
type FotoValida func(url string) bool

var (
	idValido      = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)
	idDeYoutube   = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	enlaceEnTexto = regexp.MustCompile(`\[([^\]\n]+)\]\(([^)\s]*)\)`)
)

var nombres = map[string]string{
	Titulo: "título", Parrafo: "párrafo", Foto: "foto", Galeria: "galería", Cita: "cita",
	Boton: "botón", Separador: "separador", Video: "video",
}

// Leer valida un arreglo de bloques que llega como JSON y lo devuelve limpio:
// los textos recortados, los enlaces normalizados, los videos por su id y
// sin los bloques vacíos (el que se agregó y no se llenó). Los errores dicen
// qué bloque, con su número, para que se encuentre en la pantalla.
func Leer(crudo json.RawMessage, foto FotoValida) ([]Bloque, error) {
	var entrada []Bloque
	if len(crudo) == 0 || string(crudo) == "null" {
		return []Bloque{}, nil
	}
	if err := json.Unmarshal(crudo, &entrada); err != nil {
		return nil, invalido("No pudimos leer el texto. Recargá la pantalla y probá de nuevo.")
	}
	return Validar(entrada, foto)
}

// Validar es Leer sobre bloques ya decodificados.
func Validar(entrada []Bloque, foto FotoValida) ([]Bloque, error) {
	if len(entrada) > MaxBloques {
		return nil, invalido(fmt.Sprintf("Son muchos bloques: el máximo son %d.", MaxBloques))
	}
	out := make([]Bloque, 0, len(entrada))
	vistos := map[string]bool{}
	for i, b := range entrada {
		n := i + 1
		if !idValido.MatchString(b.ID) || vistos[b.ID] {
			return nil, invalido("No pudimos leer el texto. Recargá la pantalla y probá de nuevo.")
		}
		vistos[b.ID] = true
		nombre, conocido := nombres[b.Tipo]
		if !conocido {
			return nil, invalido(fmt.Sprintf("El bloque %d es de un tipo que no conocemos.", n))
		}
		mal := func(m string) error { return invalido(fmt.Sprintf("El bloque %d (%s): %s", n, nombre, m)) }
		limpio := Bloque{ID: b.ID, Tipo: b.Tipo}
		switch b.Tipo {
		case Titulo:
			limpio.Texto = unaLinea(b.Texto)
			if limpio.Texto == "" {
				continue
			}
			if largo(limpio.Texto) > maxTitulo {
				return nil, mal(fmt.Sprintf("el máximo son %d caracteres.", maxTitulo))
			}
			limpio.Nivel = 2
			if b.Nivel == 3 {
				limpio.Nivel = 3
			}
		case Parrafo:
			limpio.Texto = texto(b.Texto)
			if limpio.Texto == "" {
				continue
			}
			if largo(limpio.Texto) > maxParrafo {
				return nil, mal(fmt.Sprintf("el máximo son %d caracteres. Partilo en dos.", maxParrafo))
			}
			t, err := enlacesDelParrafo(limpio.Texto)
			if err != "" {
				return nil, mal(err)
			}
			limpio.Texto = t
		case Cita:
			limpio.Texto = texto(b.Texto)
			limpio.Autor = unaLinea(b.Autor)
			if limpio.Texto == "" {
				continue
			}
			if largo(limpio.Texto) > maxCita {
				return nil, mal(fmt.Sprintf("el máximo son %d caracteres: es una frase, no un párrafo.", maxCita))
			}
			if largo(limpio.Autor) > maxAutor {
				return nil, mal(fmt.Sprintf("el autor tiene %d caracteres como máximo.", maxAutor))
			}
		case Foto:
			limpio.URL = strings.TrimSpace(b.URL)
			limpio.Alt = unaLinea(b.Alt)
			limpio.Epigrafe = unaLinea(b.Epigrafe)
			if limpio.URL == "" {
				continue
			}
			if foto == nil || !foto(limpio.URL) {
				return nil, mal("esa foto ya no está. Elegí otra.")
			}
			if largo(limpio.Epigrafe) > maxEpigrafe {
				return nil, mal(fmt.Sprintf("el epígrafe tiene %d caracteres como máximo.", maxEpigrafe))
			}
			if largo(limpio.Alt) > maxAlt {
				return nil, mal(fmt.Sprintf("la descripción tiene %d caracteres como máximo.", maxAlt))
			}
			limpio.Ancho = "texto"
			if b.Ancho == "completo" {
				limpio.Ancho = "completo"
			}
		case Galeria:
			for _, u := range b.Fotos {
				u = strings.TrimSpace(u)
				if u == "" {
					continue
				}
				if foto == nil || !foto(u) {
					return nil, mal("una de las fotos ya no está. Sacala y volvé a elegir.")
				}
				limpio.Fotos = append(limpio.Fotos, u)
			}
			if len(limpio.Fotos) == 0 {
				continue
			}
			if len(limpio.Fotos) > maxFotosGaleria {
				return nil, mal(fmt.Sprintf("el máximo son %d fotos.", maxFotosGaleria))
			}
		case Boton:
			limpio.Texto = unaLinea(b.Texto)
			e := strings.TrimSpace(b.Enlace)
			if limpio.Texto == "" && e == "" {
				continue
			}
			if limpio.Texto == "" {
				return nil, mal("falta lo que dice el botón.")
			}
			if largo(limpio.Texto) > maxTextoBoton {
				return nil, mal(fmt.Sprintf("el texto tiene %d caracteres como máximo.", maxTextoBoton))
			}
			if e == "" {
				return nil, mal("falta a dónde lleva.")
			}
			normal, ok := NormalizarEnlace(e)
			if !ok || len(normal) > maxEnlace {
				return nil, mal("el enlace no sirve. Usá una dirección del sitio («/catalogo») o una completa («https://…»).")
			}
			limpio.Enlace = normal
		case Video:
			v := strings.TrimSpace(b.Youtube)
			if v == "" {
				continue
			}
			id, ok := IDDeYoutube(v)
			if !ok {
				return nil, mal("pegá el enlace de un video de YouTube.")
			}
			limpio.Youtube = id
		case Separador:
			// No lleva nada.
		}
		out = append(out, limpio)
	}
	return out, nil
}

// Limpiar saca de un texto ya guardado las fotos que dejaron de valer (se
// borraron de la galería después de escribirlo): la foto suelta se va, la
// galería se queda con las que siguen y, si no le queda ninguna, también se
// va. Es lo que se hace al leer, para que el sitio nunca pida una foto
// borrada.
func Limpiar(bs []Bloque, foto FotoValida) []Bloque {
	out := make([]Bloque, 0, len(bs))
	for _, b := range bs {
		switch b.Tipo {
		case Foto:
			if !foto(b.URL) {
				continue
			}
		case Galeria:
			quedan := []string{}
			for _, u := range b.Fotos {
				if foto(u) {
					quedan = append(quedan, u)
				}
			}
			if len(quedan) == 0 {
				continue
			}
			b.Fotos = quedan
		}
		out = append(out, b)
	}
	return out
}

// Decodificar lee lo guardado en la base sin volver a validarlo (ya se
// validó al guardarlo). Lo que no se puede leer cuenta como vacío: el sitio
// no se cae por una fila rota.
func Decodificar(crudo []byte) []Bloque {
	if len(crudo) == 0 {
		return []Bloque{}
	}
	var bs []Bloque
	if err := json.Unmarshal(crudo, &bs); err != nil {
		return []Bloque{}
	}
	return bs
}

func invalido(m string) error { return plataforma.Invalido(map[string]string{"bloques": m}) }

func largo(s string) int { return plataforma.LargoJS(s) }

// texto recorta y saca los caracteres de control, salvo los saltos de línea
// (un párrafo puede tener un renglón cortado a mano).
func texto(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.Map(func(r rune) rune {
		if r == '\n' {
			return r
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}

// unaLinea es texto() sin saltos: un título o un epígrafe van en un renglón.
func unaLinea(s string) string {
	return strings.Join(strings.Fields(texto(s)), " ")
}

// enlacesDelParrafo revisa cada [texto](enlace) del párrafo y lo deja
// normalizado. Un enlace que no sirve es un error, no se tira callado: quien
// escribe tiene que ver que no va a funcionar.
func enlacesDelParrafo(t string) (string, string) {
	var problema string
	nuevo := enlaceEnTexto.ReplaceAllStringFunc(t, func(m string) string {
		p := enlaceEnTexto.FindStringSubmatch(m)
		normal, ok := NormalizarEnlace(p[2])
		if !ok || normal == "" || len(normal) > maxEnlace {
			if problema == "" {
				problema = "el enlace de «" + p[1] + "» no sirve. Usá una dirección del sitio («/catalogo») o una completa («https://…»)."
			}
			return m
		}
		return "[" + p[1] + "](" + normal + ")"
	})
	return nuevo, problema
}

// NormalizarEnlace deja un enlace listo para guardar, o dice que no sirve.
// Valen dos formas:
//
//   - Una dirección del sitio, que empieza con «/»: «/catalogo?cat=seco».
//   - Una de afuera, completa: «https://…» (o «http://…»). Con «www.» al
//     principio se completa con https, que es como la pega cualquiera.
//
// Lo demás no: «javascript:», «//otro.sitio» (que el navegador lee como
// externo aunque parezca del sitio) o una dirección con espacios, que es un
// texto pegado en el campo equivocado. Es la regla de los enlaces de los
// banners (internal/contenido), que la usa desde acá.
func NormalizarEnlace(v string) (string, bool) {
	if v == "" {
		return "", true
	}
	if strings.ContainsFunc(v, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return "", false
	}
	if strings.HasPrefix(strings.ToLower(v), "www.") {
		v = "https://" + v
	}
	if strings.HasPrefix(v, "/") {
		if strings.HasPrefix(v, "//") || strings.HasPrefix(v, "/\\") {
			return "", false
		}
		_, err := url.Parse(v)
		return v, err == nil
	}
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || !strings.Contains(u.Hostname(), ".") {
		return "", false
	}
	return v, true
}

// IDDeYoutube saca el id de un video de lo que se pegó: el id solo o un
// enlace de youtube.com (watch, shorts, embed, live) o youtu.be.
func IDDeYoutube(v string) (string, bool) {
	v = strings.TrimSpace(v)
	if idDeYoutube.MatchString(v) {
		return v, true
	}
	if !strings.Contains(v, "://") {
		v = "https://" + v
	}
	u, err := url.Parse(v)
	if err != nil {
		return "", false
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	host = strings.TrimPrefix(host, "m.")
	var id string
	switch host {
	case "youtu.be":
		id = strings.Trim(u.Path, "/")
	case "youtube.com", "youtube-nocookie.com", "music.youtube.com":
		if u.Path == "/watch" {
			id = u.Query().Get("v")
		} else {
			partes := strings.Split(strings.Trim(u.Path, "/"), "/")
			if len(partes) == 2 && (partes[0] == "shorts" || partes[0] == "embed" || partes[0] == "live") {
				id = partes[1]
			}
		}
	}
	if !idDeYoutube.MatchString(id) {
		return "", false
	}
	return id, true
}
