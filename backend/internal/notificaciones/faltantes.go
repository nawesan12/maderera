package notificaciones

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/faltantes"
	"mjbj/internal/formato"
	"mjbj/internal/pdf"
	"mjbj/internal/push"
	"mjbj/internal/sqlc"
)

// Los avisos del faltante desde el pedido (faltantes): al teléfono del
// personal, nunca al cliente. El WhatsApp para el cliente lo arma la ficha
// y lo manda una persona.

// AvisoDeFaltante es lo que sale cuando el depósito anota que falta algo:
// al vendedor que tomó el pedido (si lo cargó alguien del panel) y a
// administración.
type AvisoDeFaltante struct {
	Vendedor string
	Aviso    push.Aviso
}

// ArmarAvisoDeFaltante lee el faltante y arma el aviso; nil si ya no existe.
func ArmarAvisoDeFaltante(ctx context.Context, db faltantes.Consultor, id string) (*AvisoDeFaltante, error) {
	var pedido, numero, cliente, descripcion, unidad, motivo, sucursal string
	var cantidad float64
	var vendedor *string
	err := db.QueryRow(ctx, `
		SELECT o.id::text, o.numero, coalesce(c.nombre, o.contacto_nombre, ''), f.descripcion, f.unidad, f.cantidad::float8, f.motivo, b.name,
		       (SELECT p.user_id FROM profiles p WHERE p.user_id = o.created_by_user_id AND p.role = 'staff')
		FROM pedido_faltantes f JOIN orders o ON o.id = f.order_id JOIN branches b ON b.id = f.branch_id
		LEFT JOIN customers c ON c.id = o.customer_id
		WHERE f.id = $1`, id).Scan(&pedido, &numero, &cliente, &descripcion, &unidad, &cantidad, &motivo, &sucursal, &vendedor)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	cuerpo := formato.Cantidad(cantidad) + " " + pdf.UnidadPara(unidad, cantidad, descripcion) + " · " + descripcion +
		" (" + faltantes.Motivos[motivo] + ", " + sucursal + ")"
	if cliente != "" {
		cuerpo += " · " + cliente
	}
	out := &AvisoDeFaltante{Aviso: push.Aviso{Titulo: "Falta mercadería · " + numero, Cuerpo: cuerpo + ". Avisale al cliente.",
		URL: "/admin/pedidos/" + pedido, Etiqueta: "pedido-faltante"}}
	if vendedor != nil {
		out.Vendedor = *vendedor
	}
	return out, nil
}

// FaltanteAnotado manda el aviso: a quien vendió y a los admins (sin
// repetirlo si quien vendió es admin, el teléfono lo recibiría dos veces).
func (s *Servicio) FaltanteAnotado(ctx context.Context, id string) error {
	a, err := ArmarAvisoDeFaltante(ctx, s.pool, id)
	if err != nil || a == nil {
		return err
	}
	esAdmin := false
	if a.Vendedor != "" {
		_ = s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM profiles WHERE user_id = $1 AND staff_role = 'admin')`, a.Vendedor).Scan(&esAdmin)
		if !esAdmin {
			v := a.Aviso
			v.Usuario = a.Vendedor
			s.alPanel(ctx, v)
		}
	}
	admins := a.Aviso
	admins.Roles = []sqlc.StaffRole{sqlc.StaffRoleAdmin}
	s.alPanel(ctx, admins)
	return nil
}

// PedidoRepuesto le avisa al depósito que a un pedido ya no le falta nada:
// llegó la mercadería y vuelve a preparar.
func (s *Servicio) PedidoRepuesto(ctx context.Context, id string) error {
	var numero, cliente string
	err := s.pool.QueryRow(ctx, `SELECT o.numero, coalesce(c.nombre, o.contacto_nombre, '') FROM orders o
		LEFT JOIN customers c ON c.id = o.customer_id WHERE o.id = $1 AND o.estado NOT IN ('entregado', 'cancelado')`, id).Scan(&numero, &cliente)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	s.alPanel(ctx, push.Aviso{Titulo: "Llegó lo que faltaba · " + numero, Cuerpo: cliente + ": ya se puede preparar.",
		URL: "/admin/pedidos/" + id, Etiqueta: "pedido-repuesto", Roles: []sqlc.StaffRole{sqlc.StaffRoleDeposito, sqlc.StaffRoleAdmin}})
	return nil
}
