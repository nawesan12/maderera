package contenido

import (
	"context"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/email"
	"mjbj/internal/plataforma"
	"mjbj/internal/whatsapp"
)

// --- el catálogo de Moldava ---
//
// La clienta (28/11/2026): un botón visible para bajar el catálogo de Moldava
// que antes pida nombre y teléfono, y que a la maderera le llegue un aviso
// «así hacemos seguimiento». El pedido se guarda primero y el correo va
// después: sin correo conectado el aviso no sale, y el pedido igual aparece
// en el panel (Profesionales). Quien lo pidió recibe el catálogo siempre.

// ArchivoDelCatalogo es el PDF que se baja, en public/ de Next. El catálogo no
// tiene precios (perfiles, códigos y medidas), así que no es secreto: el
// formulario es para saber quién lo pidió, no un candado.
const ArchivoDelCatalogo = "/moldava/catalogo-moldava-2026.pdf"

// PedidoDelCatalogo es quien pidió el catálogo, como lo ve el panel.
type PedidoDelCatalogo struct {
	ID         string     `json:"id"`
	Nombre     string     `json:"nombre"`
	Telefono   string     `json:"telefono"`
	WhatsApp   string     `json:"whatsapp"`
	CreatedAt  time.Time  `json:"createdAt"`
	AtendidoAt *time.Time `json:"atendidoAt"`
}

// validarPedidoDelCatalogo pide lo mismo que el contacto: un nombre y un
// WhatsApp al que se le pueda escribir con un toque.
func validarPedidoDelCatalogo(nombre, telefono string) (string, string, error) {
	nombre, telefono = strings.TrimSpace(nombre), strings.TrimSpace(telefono)
	if n := utf8.RuneCountInString(nombre); n < 3 || n > 120 {
		return "", "", plataforma.Invalido(map[string]string{"nombre": "Escribí tu nombre."})
	}
	if utf8.RuneCountInString(telefono) > 40 || whatsapp.AWaId(telefono) == "" {
		return "", "", plataforma.Invalido(map[string]string{"telefono": "Revisá el WhatsApp: con la característica, como 223 15 123-4567."})
	}
	return nombre, telefono, nil
}

// PedirCatalogo guarda el pedido y avisa a la casilla de la maderera, con el
// botón para escribirle por WhatsApp. Devuelve la dirección del PDF.
func (s *Servicio) PedirCatalogo(ctx context.Context, envio email.Proveedor, cfg ConfigContacto, nombre, telefono string) (string, error) {
	nombre, telefono, err := validarPedidoDelCatalogo(nombre, telefono)
	if err != nil {
		return "", err
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO pedidos_del_catalogo (nombre, telefono) VALUES ($1, $2)`, nombre, telefono); err != nil {
		return "", err
	}
	c := Consulta{Nombre: nombre, Telefono: telefono}
	asunto := "Catálogo Moldava — " + nombre
	var cta *email.Enlace
	if enlace := enlaceParaContestar(c); enlace != "" {
		cta = &email.Enlace{Texto: "Escribirle por WhatsApp", URL: enlace}
	}
	html, texto := email.Envolver(cfg.URLDelSitio(), email.Opciones{
		Titulo:   "Bajaron el catálogo de Moldava",
		Adelanto: nombre + " bajó el catálogo de Moldava.",
		Saludo:   "Pidió el catálogo de Moldava",
		Parrafos: []string{"Lo bajó desde la página de Moldava. Queda en el panel, en Profesionales, hasta que lo marques como atendido."},
		Datos:    []email.Bloque{{Etiqueta: "Nombre", Valor: nombre}, {Etiqueta: "WhatsApp", Valor: telefono}},
		CTA:      cta,
	})
	r := envio.Enviar(ctx, email.Mensaje{Para: cfg.Casilla, Asunto: asunto, HTML: html, Texto: texto})
	if !r.Enviado && !r.Simulado {
		s.log.Warn("no salió el aviso del catálogo", "error", r.Error)
	}
	return ArchivoDelCatalogo, nil
}

// PedidosDelCatalogo son los últimos cien: primero los que faltan atender.
func (s *Servicio) PedidosDelCatalogo(ctx context.Context) ([]PedidoDelCatalogo, error) {
	filas, err := s.pool.Query(ctx, `SELECT id::text, nombre, telefono, created_at, atendido_at FROM pedidos_del_catalogo
		ORDER BY atendido_at IS NOT NULL, created_at DESC LIMIT 100`)
	if err != nil {
		return nil, err
	}
	lista, err := pgx.CollectRows(filas, func(f pgx.CollectableRow) (PedidoDelCatalogo, error) {
		var p PedidoDelCatalogo
		err := f.Scan(&p.ID, &p.Nombre, &p.Telefono, &p.CreatedAt, &p.AtendidoAt)
		p.WhatsApp = enlaceParaContestar(Consulta{Nombre: p.Nombre, Telefono: p.Telefono})
		return p, err
	})
	if lista == nil {
		lista = []PedidoDelCatalogo{}
	}
	return lista, err
}

// AtenderPedidoDelCatalogo lo saca de los pendientes (o lo vuelve, con
// atendido en false).
func (s *Servicio) AtenderPedidoDelCatalogo(ctx context.Context, id, quien string, atendido bool) error {
	t, err := s.pool.Exec(ctx, `UPDATE pedidos_del_catalogo
		SET atendido_at = CASE WHEN $3 THEN coalesce(atendido_at, now()) END,
		    atendido_por = CASE WHEN $3 THEN coalesce(atendido_por, $2) END
		WHERE id = $1`, id, quien, atendido)
	if err != nil {
		return err
	}
	if t.RowsAffected() == 0 {
		return plataforma.NuevoProblema(http.StatusNotFound, "Ese pedido ya no está.")
	}
	return nil
}
