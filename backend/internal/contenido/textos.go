package contenido

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// --- los textos, fotos y enlaces del sitio (17/12/2026) ---
//
// La clienta pidió editar todo lo público. Lo que se puede editar, con su
// valor de siempre, lo dice el código del sitio (lib/sitio/editables): acá
// solo se guarda lo que ella cambió. Una clave sin fila sale con su valor de
// siempre; borrar la fila es «Volver al original».
//
// El tipo sale del final de la clave: «.imagen» es una foto, «.enlace» una
// dirección, y el resto es texto.

var claveValida = regexp.MustCompile(`^[a-z0-9]+([._-][a-z0-9]+)*$`)

const maxTexto = 6000

func validarClave(clave string) error {
	if len(clave) > 120 || !claveValida.MatchString(clave) {
		return plataforma.NuevoProblema(404, "Ese texto no existe. Recargá la pantalla.")
	}
	return nil
}

func esImagen(clave string) bool { return strings.HasSuffix(clave, ".imagen") }
func esEnlace(clave string) bool { return strings.HasSuffix(clave, ".enlace") }

// TextosDelSitio son los que la clienta cambió, por clave.
func (s *Servicio) TextosDelSitio(ctx context.Context) (map[string]string, error) {
	filas, err := s.pool.Query(ctx, `select clave, valor from textos_del_sitio`)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	out := map[string]string{}
	for filas.Next() {
		var c, v string
		if err := filas.Scan(&c, &v); err != nil {
			return nil, err
		}
		out[c] = v
	}
	return out, filas.Err()
}

// GuardarTexto guarda un texto o un enlace. Vacío vuelve al original.
func (s *Servicio) GuardarTexto(ctx context.Context, ses *auth.Sesion, clave, valor string) error {
	if err := validarClave(clave); err != nil {
		return err
	}
	if esImagen(clave) {
		// Una foto se sube; acá solo se acepta una del propio sitio, para
		// volver a una de las que ya estaban.
		valor = strings.TrimSpace(valor)
		if valor != "" && (!strings.HasPrefix(valor, "/") || strings.HasPrefix(valor, "//")) {
			return plataforma.Invalido(map[string]string{"valor": "Subí la foto."})
		}
	}
	if strings.HasSuffix(clave, ".mostrar") && valor != "" && valor != "si" && valor != "no" {
		return plataforma.Invalido(map[string]string{"valor": "Elegí si se muestra o no."})
	}
	if esEnlace(clave) {
		limpio, ok := normalizarEnlace(strings.TrimSpace(valor))
		if !ok {
			return plataforma.Invalido(map[string]string{"valor": "Poné una dirección del sitio (/catalogo…) o una completa (https://…)."})
		}
		valor = limpio
		if err := s.controlarPagina(ctx, valor, "valor"); err != nil {
			return err
		}
	}
	// Los saltos de línea se respetan (párrafos); los espacios de los bordes, no.
	valor = strings.TrimSpace(strings.ReplaceAll(valor, "\r\n", "\n"))
	if utf8.RuneCountInString(valor) > maxTexto {
		return plataforma.Invalido(map[string]string{"valor": "Quedó muy largo."})
	}
	previo, err := s.textoGuardado(ctx, clave)
	if err != nil {
		return err
	}
	if valor == "" {
		if _, err := s.pool.Exec(ctx, `delete from textos_del_sitio where clave = $1`, clave); err != nil {
			return err
		}
	} else if _, err := s.pool.Exec(ctx, `insert into textos_del_sitio (clave, valor) values ($1, $2)
		on conflict (clave) do update set valor = excluded.valor, updated_at = now()`, clave, valor); err != nil {
		return err
	}
	if previo != nil && esImagen(clave) && *previo != valor {
		s.soltarLogo(previo)
	}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "texto_del_sitio", clave, "Sitio: "+clave,
		map[string]any{"antes": previo, "despues": valor})
	return nil
}

func (s *Servicio) textoGuardado(ctx context.Context, clave string) (*string, error) {
	var v string
	err := s.pool.QueryRow(ctx, `select valor from textos_del_sitio where clave = $1`, clave).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// SubirImagenDelSitio guarda la foto de una clave «.imagen» y devuelve su
// dirección. La anterior, si era subida, se borra del disco.
func (s *Servicio) SubirImagenDelSitio(ctx context.Context, ses *auth.Sesion, clave string, img *Imagen) (string, error) {
	if err := validarClave(clave); err != nil {
		return "", err
	}
	if !esImagen(clave) {
		return "", plataforma.Invalido(map[string]string{"imagen": "Esto no lleva foto."})
	}
	if img == nil || len(img.Datos) == 0 {
		return "", plataforma.Invalido(map[string]string{"imagen": "Elegí una foto."})
	}
	previo, err := s.textoGuardado(ctx, clave)
	if err != nil {
		return "", err
	}
	url, err := s.guardarImagenDe(img, "sitio", "imagen")
	if err != nil {
		return "", err
	}
	if _, err := s.pool.Exec(ctx, `insert into textos_del_sitio (clave, valor) values ($1, $2)
		on conflict (clave) do update set valor = excluded.valor, updated_at = now()`, clave, *url); err != nil {
		s.borrarImagenVieja(url, nil)
		return "", err
	}
	s.soltarLogo(previo)
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaEditar, "texto_del_sitio", clave, "Sitio: foto de "+clave,
		map[string]any{"antes": previo, "despues": *url})
	return *url, nil
}
