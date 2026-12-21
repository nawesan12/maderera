// Package vinode lee de dónde vino quien pide (casos de la cuarta tanda, 63):
// el link con origen (`?o=instagram`) de su primera visita, que el sitio
// guarda en la cookie propia `mjbj_origen`. Next le pasa a Go todas las
// cookies del pedido, así que el pedido, el presupuesto o la consulta que se
// crea después lo lee de acá sin cambiar ningún formulario.
package vinode

import (
	"context"
	"regexp"
	"strings"

	"mjbj/internal/plataforma"
)

// Cookie es el nombre de la cookie (la escribe components/sitio/contar-visita.tsx).
const Cookie = "mjbj_origen"

var valido = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,29}$`)

// Limpiar deja un origen como se guarda: minúsculas, letras, números y
// guiones, hasta 30. Lo que no cumple es "".
func Limpiar(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if !valido.MatchString(v) {
		return ""
	}
	return v
}

// DelPedido es el origen del que pide, o nil si llegó sin link con origen.
func DelPedido(ctx context.Context) *string {
	r := plataforma.PedidoDe(ctx)
	if r == nil {
		return nil
	}
	c, err := r.Cookie(Cookie)
	if err != nil {
		return nil
	}
	if v := Limpiar(c.Value); v != "" {
		return &v
	}
	return nil
}
