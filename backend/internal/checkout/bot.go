package checkout

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/jsmath"
	"mjbj/internal/numeracion"
	"mjbj/internal/reglas"
	"mjbj/internal/reservas"
	"mjbj/internal/ventas"
)

// El pedido que arma el bot de WhatsApp (Nahuel, 22/12/2026: «que la
// persona solo tenga que entrar al link y pagar»). El bot junta el carrito
// en la charla y, con «listo», pide crear el pedido: acá se crea como la
// compra del sitio —precios de la base (la lista general, nunca los del
// chat), costo congelado, stock reservado y, si retira, la sucursal con lo
// que se lleva— pero sin carrito de la tienda (que puede estar apagada) y
// sin correo. El medio queda en Mercado Pago: el seguimiento ofrece pagar en
// línea si hay con qué y, si no, la transferencia (lib/pagos/camino.ts).

// LineaPorWhatsapp es un renglón del carrito del bot.
type LineaPorWhatsapp struct {
	VarianteID   string
	Presentacion string // vacío: la entera
	Cantidad     float64
	Unidad       string
}

// PedidoPorWhatsapp es lo que el bot juntó para el pedido.
type PedidoPorWhatsapp struct {
	Nombre, Telefono string
	ClienteID        *string
	Entrega          string // retiro | envio
	SucursalSlug     string // con retiro
	Zona             string // nombre de la zona, con envío
	Direccion        string
	Lineas           []LineaPorWhatsapp
}

// PedidoArmadoPorWhatsapp es el pedido creado.
type PedidoArmadoPorWhatsapp struct {
	ID, Numero, Token string
	Total, Envio      float64
	// SinStock: la sucursal del retiro no tiene lo que se lleva (el texto
	// para el cliente); no se creó nada.
	SinStock string
}

// sinStockParaElBot corta la transacción cuando la sucursal no tiene lo que
// se lleva: el bot le ofrece al cliente la otra o el envío.
type sinStockParaElBot struct{ msj string }

func (e *sinStockParaElBot) Error() string { return e.msj }

// PedidoPorWhatsapp crea el pedido del bot. motivo no vacío: no se pudo
// solo (sin precio, un flete que se cotiza) y no se creó nada; SinStock, la
// sucursal elegida no tiene lo que se lleva.
func (s *Servicio) PedidoPorWhatsapp(ctx context.Context, d PedidoPorWhatsapp) (armado PedidoArmadoPorWhatsapp, motivo string, err error) {
	if len(d.Lineas) == 0 {
		return armado, "El carrito quedó vacío.", nil
	}
	if strings.TrimSpace(d.Nombre) == "" {
		d.Nombre = "Cliente de WhatsApp"
	}
	var sucursal *string
	if d.Entrega == "retiro" {
		var id string
		err := s.pool.QueryRow(ctx, `SELECT id FROM branches WHERE slug = $1 AND active`, d.SucursalSlug).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return armado, "Quiere retirar en una sucursal que no está activa (" + d.SucursalSlug + ").", nil
		}
		if err != nil {
			return armado, "", err
		}
		sucursal = &id
	}
	var zona *Zona
	var direccion *string
	if d.Entrega == "envio" {
		var z Zona
		var costo, gratis jsmath.Num
		err := s.pool.QueryRow(ctx, `SELECT nombre, costo, envio_gratis_desde, a_cotizar FROM shipping_zones WHERE nombre = $1 AND activa`,
			d.Zona).Scan(&z.Nombre, &costo, &gratis, &z.ACotizar)
		if errors.Is(err, pgx.ErrNoRows) {
			return armado, "Quiere envío a " + d.Zona + ", que ya no está entre las zonas.", nil
		}
		if err != nil {
			return armado, "", err
		}
		z.Costo, z.EnvioGratisDesde = float64(costo), float64(gratis)
		if z.ACotizar || !(z.Costo > 0) {
			return armado, "Quiere envío a " + z.Nombre + ": el flete se cotiza.", nil
		}
		zona = &z
		dir := strings.TrimSpace(d.Direccion)
		direccion = &dir
	}
	general, err := s.cat.General(ctx)
	if err != nil {
		return armado, "", err
	}
	var lineas []lineaDePedido
	var subtotales []float64
	for _, l := range d.Lineas {
		var desc string
		var pct float64
		var precio *jsmath.Num
		err := s.pool.QueryRow(ctx, `
			SELECT trim(p.name || ' ' || v.label), coalesce(p.precio_media_pct, 0)::float8, pli.price
			FROM product_variants v JOIN products p ON p.id = v.product_id
			LEFT JOIN price_list_items pli ON pli.variant_id = v.id AND pli.price_list_id = $2
			WHERE v.id = $1 AND p.active`, l.VarianteID, general.ID).Scan(&desc, &pct, &precio)
		if errors.Is(err, pgx.ErrNoRows) {
			return armado, "Un producto del carrito ya no está a la venta.", nil
		}
		if err != nil {
			return armado, "", err
		}
		if precio == nil || !(float64(*precio) > 0) {
			return armado, "Sin precio cargado: " + desc + ".", nil
		}
		unitario := float64(*precio)
		var pres *string
		if l.Presentacion != "" {
			p := l.Presentacion
			pres = &p
			unitario = ventas.PrecioDePresentacion(unitario, pres, pct)
		}
		v := l.VarianteID
		lineas = append(lineas, lineaDePedido{variante: &v, presentacion: pres, descripcion: desc, unidad: l.Unidad,
			cantidad: l.Cantidad, precio: unitario})
		subtotales = append(subtotales, ventas.ACentavos(float64(unitario*l.Cantidad)))
	}
	escalas, err := s.escalasDePago(ctx)
	if err != nil {
		return armado, "", err
	}
	pol := Politica{
		AlFlete:           reglas.Es(ctx, s.pool, reglas.DescuentoAlFlete, "si"),
		SinEscalaConLista: reglas.Es(ctx, s.pool, reglas.EscalaConLista, "no"),
	}
	const medio = "mercado_pago"
	cu, msj := CuentasDeLaCompraCon(subtotales, nil, zona, medio, false, escalas, pol)
	if msj != "" {
		return armado, msj, nil
	}
	lineas, cu = RepartirDescuento(lineas, cu)
	var vendedor *string
	if d.ClienteID != nil {
		if err := s.pool.QueryRow(ctx, `SELECT seller_id FROM customers WHERE id = $1`, *d.ClienteID).Scan(&vendedor); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return armado, "", err
		}
	}
	var telefono *string
	if t := strings.TrimSpace(d.Telefono); t != "" {
		telefono = &t
	}
	tipo := "retiro"
	if d.Entrega == "envio" {
		tipo = "envio"
	}
	stockVisible := s.stockVisible(ctx)
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		numero, err := numeracion.Pedido(ctx, tx)
		if err != nil {
			return err
		}
		armado.Numero = numero
		if err := tx.QueryRow(ctx, `
			INSERT INTO orders (numero, customer_id, contacto_nombre, contacto_telefono, branch_id, estado, origen,
			                    tipo_entrega, direccion_entrega, zona_envio, costo_envio, subtotal, descuento, total, medio_pago,
			                    estado_pago, notas, seller_id, descuento_motivo)
			VALUES ($1, $2, $3, $4, $5, 'pendiente', 'tienda', $6::tipo_entrega, $7, $8, $9::numeric, $10::numeric, $11::numeric,
			        $12::numeric, $13::medio_pago, 'pendiente', $14, $15, $16)
			RETURNING id, public_token`,
			numero, d.ClienteID, d.Nombre, telefono, sucursal, tipo, direccion, cu.NombreZona,
			jsmath.Fijo2(cu.CostoEnvio), jsmath.Fijo2(cu.Subtotal), jsmath.Fijo2(cu.Descuento), jsmath.Fijo2(cu.Total), medio,
			"Lo armó el bot de WhatsApp: el cliente lo paga por el enlace.", vendedor, cu.MotivoDescuento).Scan(&armado.ID, &armado.Token); err != nil {
			return err
		}
		variantes, err := guardarRenglones(ctx, tx, armado.ID, lineas)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO order_status_history (order_id, estado, nota) VALUES ($1, 'pendiente', 'Pedido armado por el bot de WhatsApp')`,
			armado.ID); err != nil {
			return err
		}
		if err := bloquearEnOrden(ctx, tx, sucursal, variantes); err != nil {
			return err
		}
		// Retira: la sucursal tiene que tener lo que se lleva, como en la
		// compra del sitio. Si no, no se crea nada y sigue una persona.
		if sucursal != nil {
			msj, err := faltaParaRetirar(ctx, tx, *sucursal, lineasDeStock(lineas), stockVisible)
			if err != nil {
				return err
			}
			if msj != "" {
				return &sinStockParaElBot{msj: msj}
			}
		}
		return reservas.ReservarPedido(ctx, tx, armado.ID)
	})
	var sin *sinStockParaElBot
	if errors.As(err, &sin) {
		return PedidoArmadoPorWhatsapp{SinStock: sin.msj}, "", nil
	}
	if err != nil {
		return PedidoArmadoPorWhatsapp{}, "", err
	}
	armado.Total, armado.Envio = cu.Total, cu.CostoEnvio
	return armado, "", nil
}
