package faltantes

import (
	"context"
	"math"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/cola"
	"mjbj/internal/formato"
	"mjbj/internal/jsmath"
	"mjbj/internal/pdf"
	"mjbj/internal/reservas"
	"mjbj/internal/sqlc"
	"mjbj/internal/ventas"
)

// La rotura de una placa reservada (decisión del 31/12/2026). En el Stock,
// una rotura que dejaba el físico por debajo de lo reservado se rechazaba:
// la placa estaba rota igual, y el sistema seguía diciendo que había. Ahora
// se carga, y lo que deja de haber pasa a faltar en los pedidos que lo
// tenían apartado, con el mismo faltante desde el pedido: la reserva baja,
// el pedido espera mercadería y se les avisa a quien lo vendió y a
// administración. Cuando entra mercadería, Reponer lo completa como a
// cualquier faltante.
//
// A quién le falta: al último que reservó. El primero que pagó se queda con
// lo que hay, como en el mostrador. Un pedido que ya salió (en camino) no
// pierde nada: lo suyo está en el camión, no en el estante.

// Afectado es un pedido al que la rotura le dejó un faltante.
type Afectado struct {
	ID, Numero, Cliente string
	// Que es lo que le falta, en la unidad del renglón («2 placas»).
	Que string
}

// PedidosConReserva son los pedidos que tienen apartada esa medida en esa
// sucursal y la pueden perder: para tomar sus filas antes que el stock (el
// orden de siempre, ver el comienzo del paquete).
func PedidosConReserva(ctx context.Context, db Consultor, variante, sucursal string) ([]string, error) {
	filas, err := db.Query(ctx, `SELECT DISTINCT r.order_id::text FROM stock_reservations r JOIN orders o ON o.id = r.order_id
		WHERE r.estado = 'activa' AND r.variant_id = $1 AND r.branch_id = $2 AND o.estado NOT IN ('cancelado', 'en-camino', 'entregado')
		ORDER BY 1`, variante, sucursal)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(filas, pgx.RowTo[string])
}

// PorRotura pasa `exceso` (en unidades de stock: lo reservado que ya no está
// en el estante) a faltante de los pedidos que lo tenían apartado, del
// último que reservó al primero. Solo toca los pedidos de `tomados`, cuyas
// filas ya tiene quien llama; quien llama tiene también el candado del
// stock. Devuelve a quiénes les falta, y lo que no pudo repartir (lo
// reservado por pedidos que no estaban tomados).
func PorRotura(ctx context.Context, tx pgx.Tx, variante, sucursal, nombreSucursal string, exceso float64, tomados []string,
	usuario *string) ([]Afectado, float64, error) {
	if exceso <= 0.0005 || len(tomados) == 0 {
		return nil, exceso, nil
	}
	filas, err := tx.Query(ctx, `
		SELECT r.id::text, r.order_item_id::text, r.order_id::text, r.cantidad::float8, coalesce(nullif(oi.stock_por_unidad, 0), 1)::float8,
		       oi.descripcion, oi.unidad, o.numero, o.estado::text, coalesce(c.nombre, o.contacto_nombre, '')
		FROM stock_reservations r
		JOIN order_items oi ON oi.id = r.order_item_id
		JOIN orders o ON o.id = r.order_id
		LEFT JOIN customers c ON c.id = o.customer_id
		WHERE r.estado = 'activa' AND r.variant_id = $1 AND r.branch_id = $2 AND r.order_id::text = ANY($3::text[])
		  AND o.estado NOT IN ('cancelado', 'en-camino', 'entregado')
		ORDER BY r.created_at DESC, r.id DESC
		FOR UPDATE OF r`, variante, sucursal, tomados)
	if err != nil {
		return nil, exceso, err
	}
	type reserva struct {
		id, renglon, pedido                          string
		cantidad, factor                             float64
		descripcion, unidad, numero, estado, cliente string
	}
	rs, err := pgx.CollectRows(filas, func(r pgx.CollectableRow) (reserva, error) {
		var x reserva
		return x, r.Scan(&x.id, &x.renglon, &x.pedido, &x.cantidad, &x.factor, &x.descripcion, &x.unidad, &x.numero, &x.estado, &x.cliente)
	})
	if err != nil {
		return nil, exceso, err
	}
	var out []Afectado
	resto := ventas.CantidadDeStock(exceso)
	for _, r := range rs {
		if resto <= 0.0005 {
			break
		}
		quita := ventas.CantidadDeStock(math.Min(resto, r.cantidad))
		if quita <= 0 {
			continue
		}
		if err := reservas.ReducirUnaReserva(ctx, tx, r.id, variante, sucursal, r.cantidad, quita); err != nil {
			return nil, resto, err
		}
		resto = ventas.CantidadDeStock(resto - quita)
		falta := ventas.CantidadDeStock(quita / r.factor)
		if falta <= 0 {
			falta = 0.001
		}
		var id string
		nota := "Rotura cargada en el Stock"
		if err := tx.QueryRow(ctx, `INSERT INTO pedido_faltantes (order_id, order_item_id, variant_id, branch_id, descripcion, unidad, cantidad,
			bajo_del_fisico, motivo, nota, created_by_user_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7::numeric, $8::numeric, 'rota', $9, $10) RETURNING id::text`,
			r.pedido, r.renglon, variante, sucursal, r.descripcion, r.unidad, jsmath.Texto(falta), jsmath.Texto(quita), nota, usuario).
			Scan(&id); err != nil {
			return nil, resto, err
		}
		estado := r.estado
		if estado == "listo" {
			estado = "preparando"
			if _, err := tx.Exec(ctx, `UPDATE orders SET estado = 'preparando', updated_at = now() WHERE id = $1`, r.pedido); err != nil {
				return nil, resto, err
			}
		}
		que := cuanto(falta, r.unidad, r.descripcion)
		if _, err := tx.Exec(ctx, `INSERT INTO order_status_history (order_id, estado, nota, created_by_user_id) VALUES ($1, $2::estado_pedido, $3, $4)`,
			r.pedido, estado, "Espera mercadería: falta "+que+" (rota, "+nombreSucursal+"; se cargó la rotura en el Stock)", usuario); err != nil {
			return nil, resto, err
		}
		if _, err := cola.Encolar(ctx, sqlc.New(tx), TrabajoAnotado, map[string]string{"faltanteId": id}, time.Time{}); err != nil {
			return nil, resto, err
		}
		out = append(out, Afectado{ID: r.pedido, Numero: r.numero, Cliente: r.cliente, Que: formato.Cantidad(falta) + " " + pdf.UnidadPara(r.unidad, falta, r.descripcion)})
	}
	return out, resto, nil
}
