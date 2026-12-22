package contenido

import (
	"context"
	"strings"

	"mjbj/internal/plataforma"
)

// --- que el enlace lleve a una página que existe (22/12/2026) ---
//
// Un banner o un botón del sitio con «/catalgo» o «/catalogo/fenolico-18»
// (un producto que se llama distinto) llevaba a «Página no encontrada», y
// nadie se enteraba hasta que un cliente tocaba el botón. La forma ya se
// controlaba (bloques.NormalizarEnlace); ahora también que la página exista.
//
// Las del sitio son las de app/(public) y app/(auth). Las de un producto, una
// sucursal o un evento se buscan en la base. Las de afuera (https://…) no se
// controlan: no hay forma de saber desde acá si responden.

// paginasDelSitio son las direcciones fijas del sitio. Las que terminan en
// «/» valen con lo que siga (las de Mi cuenta).
var paginasDelSitio = []string{
	"/", "/catalogo", "/contacto", "/nosotros", "/sucursales", "/eventos", "/moldava", "/corte",
	"/profesionales", "/stock", "/documentacion", "/cambios-y-devoluciones", "/carrito", "/carrito/confirmar",
	"/mi-cuenta", "/mi-cuenta/", "/ingresar", "/registro", "/baja", "/mi-lista-de-precios",
}

// rutaDelEnlace es el camino de un enlace del sitio, sin «?…» ni «#…» y sin
// la barra del final. Vacío si el enlace es de afuera.
func rutaDelEnlace(enlace string) string {
	if !strings.HasPrefix(enlace, "/") {
		return ""
	}
	r := enlace
	if i := strings.IndexAny(r, "?#"); i >= 0 {
		r = r[:i]
	}
	if len(r) > 1 {
		r = strings.TrimRight(r, "/")
	}
	if r == "" {
		r = "/"
	}
	return strings.ToLower(r)
}

// paginaFija dice si la ruta es una de las páginas fijas del sitio.
func paginaFija(r string) bool {
	for _, p := range paginasDelSitio {
		if r == p || (len(p) > 1 && strings.HasSuffix(p, "/") && strings.HasPrefix(r, p)) {
			return true
		}
	}
	return false
}

// paginaExiste dice si el enlace lleva a una página que hoy se ve. Los de
// afuera se dan por buenos.
func (s *Servicio) paginaExiste(ctx context.Context, enlace string) (bool, error) {
	r := rutaDelEnlace(enlace)
	if r == "" || paginaFija(r) {
		return true, nil
	}
	partes := strings.Split(strings.TrimPrefix(r, "/"), "/")
	if len(partes) != 2 || partes[1] == "" {
		return false, nil
	}
	var consulta string
	switch partes[0] {
	case "catalogo":
		consulta = `SELECT EXISTS (SELECT 1 FROM products WHERE active AND lower(slug) = $1)`
	case "sucursales":
		consulta = `SELECT EXISTS (SELECT 1 FROM branches WHERE active AND lower(slug) = $1)`
	case "eventos":
		consulta = `SELECT EXISTS (SELECT 1 FROM events WHERE lower(slug) = $1)`
	default:
		return false, nil
	}
	var hay bool
	err := s.pool.QueryRow(ctx, consulta, partes[1]).Scan(&hay)
	return hay, err
}

// enlaceSinPagina es el error del campo cuando la página no existe.
func (s *Servicio) controlarPagina(ctx context.Context, enlace, campo string) error {
	if enlace == "" {
		return nil
	}
	ok, err := s.paginaExiste(ctx, enlace)
	if err != nil {
		return err
	}
	if !ok {
		return plataforma.Invalido(map[string]string{campo: "Esa página no existe en el sitio. Abrila en el sitio y copiá la dirección de arriba."})
	}
	return nil
}
