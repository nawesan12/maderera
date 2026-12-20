package portal

import (
	"context"
	"errors"
	"html"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/avisos"
	"mjbj/internal/campanas"
	"mjbj/internal/email"
	"mjbj/internal/plataforma"
)

// La reseña después de comprar (casos, 34): entregado el pedido, se le pide
// la opinión al cliente una sola vez por correo, con el enlace del pedido.
// Ahí opina sin entrar a ninguna cuenta (el token del enlace autoriza), y la
// reseña queda pendiente hasta que alguien la publica desde Contenido.

// ProductoParaOpinar es un producto del pedido entregado.
type ProductoParaOpinar struct {
	ProductID string `json:"productId"`
	Nombre    string `json:"nombre"`
	Medida    string `json:"medida"`
	YaOpino   bool   `json:"yaOpino"`
}

// EventoResenaPedida es el aviso del correo (se apaga en /admin/avisos).
const EventoResenaPedida = "resena_pedida"

// paraOpinar son los productos del pedido, uno por producto.
func (s *Servicio) paraOpinar(ctx context.Context, orderID string) ([]ProductoParaOpinar, error) {
	filas, err := s.pool.Query(ctx, `
		SELECT p.id::text, p.name, string_agg(DISTINCT v.label, ', ')::text,
		       EXISTS (SELECT 1 FROM product_reviews r WHERE r.order_id = $1 AND r.product_id = p.id)
		FROM order_items oi
		JOIN product_variants v ON v.id = oi.variant_id
		JOIN products p ON p.id = v.product_id
		WHERE oi.order_id = $1 AND p.active
		GROUP BY p.id, p.name ORDER BY min(oi.orden)`, orderID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(filas, pgx.RowToStructByPos[ProductoParaOpinar])
}

// nombreCorto es «Ana G.»: la reseña se publica con el nombre y la
// inicial del apellido, no con el nombre completo de quien compró.
func nombreCorto(nombre string) string {
	partes := strings.Fields(nombre)
	if len(partes) == 0 {
		return "Cliente"
	}
	if len(partes) == 1 {
		return partes[0]
	}
	r, _ := utf8.DecodeRuneInString(partes[len(partes)-1])
	return partes[0] + " " + strings.ToUpper(string(r)) + "."
}

// OpinarDelPedido guarda la reseña de un producto de un pedido entregado,
// desde el enlace del pedido. Una por producto y pedido.
func (s *Servicio) OpinarDelPedido(ctx context.Context, ses *auth.Sesion, numero, token, productID string, estrellas int, texto string) (string, error) {
	if ses != nil && ses.EsStaff() && token == "" {
		return "", ErrNoEsta
	}
	p, err := s.Seguir(ctx, ses, numero, token)
	if err != nil {
		return "", err
	}
	if p.Estado != "entregado" {
		return "", plataforma.Invalido(map[string]string{"productId": "Vas a poder opinar cuando recibas el pedido."})
	}
	if estrellas < 1 || estrellas > 5 {
		return "", plataforma.Invalido(map[string]string{"estrellas": "Elegí de una a cinco estrellas."})
	}
	texto = strings.TrimSpace(texto)
	if utf8.RuneCountInString(texto) > 1000 {
		return "", plataforma.Invalido(map[string]string{"texto": "Quedó muy largo."})
	}
	if !plataforma.UUIDValido(productID) {
		return "", plataforma.Invalido(map[string]string{"productId": "Ese producto no está en el pedido."})
	}
	var id, slug string
	err = s.pool.QueryRow(ctx, `
		INSERT INTO product_reviews (product_id, customer_id, order_id, estrellas, texto, nombre)
		SELECT p.id, $3::uuid, $2, $4, $5, $6 FROM products p
		WHERE p.id = $1 AND EXISTS (SELECT 1 FROM order_items oi JOIN product_variants v ON v.id = oi.variant_id
		                            WHERE oi.order_id = $2 AND v.product_id = p.id)
		ON CONFLICT (order_id, product_id) DO NOTHING
		RETURNING id, (SELECT slug FROM products WHERE id = $1)`,
		productID, p.ID, p.customerID, estrellas, texto, nombreCorto(p.Cliente)).Scan(&id, &slug)
	if errors.Is(err, pgx.ErrNoRows) {
		var ya bool
		if e := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM product_reviews WHERE order_id = $1 AND product_id = $2::uuid)`, p.ID, productID).Scan(&ya); e != nil {
			return "", e
		}
		if ya {
			return "", plataforma.NuevoProblema(409, "Ya opinaste sobre este producto.")
		}
		return "", plataforma.Invalido(map[string]string{"productId": "Ese producto no está en el pedido."})
	}
	return slug, err
}

// Despachador manda un correo (avisos.Servicio).
type Despachador interface {
	Despachar(ctx context.Context, d avisos.Despacho)
}

// DiasParaPedirResena: se pide a partir de los dos días de entregado (ya lo
// usó) y hasta los treinta (después ya no se acuerda).
const (
	desdeLaEntrega = 2 * 24 * time.Hour
	hastaLaEntrega = 30 * 24 * time.Hour
)

// PedirResenas manda el correo a los pedidos entregados que todavía no lo
// recibieron. Cada pedido se marca antes de mandar: aunque la tarea corra
// dos veces a la vez, el correo sale una sola. No se le escribe a quien se
// dio de baja de las novedades ni a una ficha anonimizada.
func (s *Servicio) PedirResenas(ctx context.Context, d Despachador, sitio, secreto string, ahora time.Time) (int, error) {
	filas, err := s.pool.Query(ctx, `
		SELECT o.id::text, o.numero, o.public_token::text, coalesce(nullif(trim(o.contacto_email), ''), c.email), o.contacto_nombre
		FROM orders o LEFT JOIN customers c ON c.id = o.customer_id
		WHERE o.estado = 'entregado' AND o.resena_pedida_at IS NULL
		  AND o.entregado_at <= $1 AND o.entregado_at >= $2
		  AND c.anonimizado_at IS NULL
		  AND coalesce(nullif(trim(o.contacto_email), ''), c.email) IS NOT NULL
		  AND NOT EXISTS (SELECT 1 FROM bajas_de_correo b
		                  WHERE b.email = lower(trim(coalesce(nullif(trim(o.contacto_email), ''), c.email))))
		  AND EXISTS (SELECT 1 FROM order_items oi JOIN product_variants v ON v.id = oi.variant_id
		              JOIN products p ON p.id = v.product_id WHERE oi.order_id = o.id AND p.active)
		ORDER BY o.entregado_at LIMIT 50`, ahora.Add(-desdeLaEntrega), ahora.Add(-hastaLaEntrega))
	if err != nil {
		return 0, err
	}
	type pendiente struct{ id, numero, token, para, nombre string }
	var lista []pendiente
	for filas.Next() {
		var p pendiente
		if err := filas.Scan(&p.id, &p.numero, &p.token, &p.para, &p.nombre); err != nil {
			filas.Close()
			return 0, err
		}
		lista = append(lista, p)
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return 0, err
	}
	sitio = strings.TrimSuffix(sitio, "/")
	n := 0
	for _, p := range lista {
		tag, err := s.pool.Exec(ctx, `UPDATE orders SET resena_pedida_at = now() WHERE id = $1 AND resena_pedida_at IS NULL`, p.id)
		if err != nil {
			return n, err
		}
		if tag.RowsAffected() == 0 {
			continue
		}
		d.Despachar(ctx, avisos.Despacho{
			Evento: EventoResenaPedida, Para: p.para, EntidadTipo: "pedido", EntidadID: p.id,
			Correo: CorreoDeResena(sitio, secreto, p.para, p.nombre, p.numero, p.token),
		})
		n++
	}
	return n, nil
}

// CorreoDeResena es el pedido de opinión, con el enlace del pedido y la baja.
func CorreoDeResena(sitio, secreto, para, nombre, numero, token string) avisos.Correo {
	e, t := campanas.ParametrosDeBaja(para, secreto)
	baja := sitio + "/baja?e=" + e + "&t=" + t
	o := email.Opciones{
		Titulo:   "¿Qué te pareció tu compra?",
		Adelanto: "Contanos en un minuto qué te pareció el pedido " + numero + ".",
		Saludo:   campanas.PrimerNombre(nombre),
		Parrafos: []string{"Tu pedido " + numero + " ya está entregado. Si tenés un minuto, contanos qué te pareció: a otros clientes les sirve para elegir."},
		CTA:      &email.Enlace{Texto: "Dejar mi opinión", URL: sitio + "/pedido/" + numero + "?t=" + token + "#opinar"},
		Pie: &email.Pie{
			HTML:  `Te lo pedimos una sola vez. Si no querés recibir más novedades, <a href="` + html.EscapeString(baja) + `" style="color:#7A6F66;">date de baja acá</a>.`,
			Texto: "Te lo pedimos una sola vez. Si no querés recibir más novedades, date de baja en " + baja,
		},
	}
	h, txt := email.Envolver(sitio, o)
	return avisos.Correo{Asunto: "¿Qué te pareció tu compra?", HTML: h, Texto: txt}
}
