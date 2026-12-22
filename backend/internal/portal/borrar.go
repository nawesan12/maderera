package portal

import (
	"context"
	"log/slog"
	"time"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/push"
	"mjbj/internal/sqlc"
)

// El cliente que pide que borren sus datos (Ley 25.326, art. 16; casos del
// portal y el reparto, 9). El panel ya sabía hacerlo (clientes.Anonimizar,
// casos de la dueña, 20), pero el cliente no tenía dónde pedirlo: escribía
// por WhatsApp, y el pedido se perdía entre los presupuestos.
//
// No se borra en el acto: las facturas y los remitos se guardan por ley, y
// con deuda o un pedido en curso todavía hace falta saber a quién se le
// entrega o se le cobra (lo controla Anonimizar). El pedido queda en la
// ficha con la fecha —la ley da cinco días hábiles— y le llega al panel.

// MsjBorrarDatosPedido es lo que lee el cliente.
const MsjBorrarDatosPedido = "Listo, recibimos tu pedido. Los borramos en cinco días hábiles. Las facturas se guardan porque lo pide la ley."

// PedirBorrarDatos anota el pedido; pedirlo de nuevo no mueve la fecha.
func (s *Servicio) PedirBorrarDatos(ctx context.Context, ses *auth.Sesion, c *Cliente) (string, error) {
	var nuevo bool
	var cuando time.Time
	err := s.pool.QueryRow(ctx, `UPDATE customers SET borrar_datos_pedido_at = coalesce(borrar_datos_pedido_at, now())
		WHERE id = $1 RETURNING borrar_datos_pedido_at, borrar_datos_pedido_at = now()`, c.ID).Scan(&cuando, &nuevo)
	if err != nil {
		return "", err
	}
	if !nuevo {
		return MsjBorrarDatosPedido, nil
	}
	bitacora.Anotar(ctx, sqlc.New(s.pool), slog.Default(), ses, sqlc.AccionAuditoriaEditar, "cliente", c.ID,
		"El cliente pidió desde Mi cuenta que borren sus datos (Ley 25.326)", nil)
	if s.push != nil {
		go s.push.Avisar(context.WithoutCancel(ctx), push.Aviso{
			Titulo: "Pidió borrar sus datos · " + c.Nombre, Cuerpo: "Lo pidió desde Mi cuenta. La ley da cinco días hábiles.",
			URL: "/admin/clientes/" + c.ID, Pantalla: "/admin/clientes", Etiqueta: "borrar_datos",
		})
	}
	return MsjBorrarDatosPedido, nil
}
