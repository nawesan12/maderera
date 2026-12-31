package checkout

import (
	"context"
	"errors"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/cobros"
	"mjbj/internal/cola"
	"mjbj/internal/cortes"
	"mjbj/internal/cuentas"
	"mjbj/internal/fiscal"
	"mjbj/internal/jsmath"
	"mjbj/internal/limites"
	"mjbj/internal/numeracion"
	"mjbj/internal/plataforma"
	"mjbj/internal/profesionales"
	"mjbj/internal/reglas"
	"mjbj/internal/reservas"
	"mjbj/internal/sqlc"
	"mjbj/internal/ventas"
)

// Los avisos que deja la compra y el presupuesto en la cola, en la misma
// transacción: el acuse al cliente (y la venta nueva al panel) los manda el
// worker (internal/notificaciones). Antes los mandaba Next en el after() de
// la acción.
const (
	TrabajoPedidoRecibido      = "pedido.recibido"
	TrabajoPresupuestoRecibido = "presupuesto.recibido"
)

func espera(v limites.Veredicto) error {
	return plataforma.NuevoProblema(http.StatusTooManyRequests, limites.AvisoDeEspera(v))
}

// clientePorCorreo es la ficha con ese correo, **solo si el correo es el de
// la sesión** (auditoría del 30/10, default prudente): sin sesión, o con un
// correo que no es el de quien entró, el pedido o el presupuesto queda sin
// cliente aunque haya una ficha con ese correo. Si no, cualquiera que supiera
// el correo de un cliente le metía pedidos en su historial (y en su portal).
// El panel los muestra para unirlos a mano (pedidos.UnirAFicha). Una ficha
// que ya es de otra cuenta web tampoco se toma.
//
// El correo se compara como en el panel (pedidos.fichaConElCorreo): sin
// mayúsculas ni espacios, y con varias fichas, primero la de esta cuenta y
// después la más vieja. Antes era `email = $1` exacto y sin orden: «Juan@…»
// no se ataba a «juan@…» y, con dos fichas, la elegida cambiaba.
func (s *Servicio) clientePorCorreo(ctx context.Context, ses *auth.Sesion, email string) (*string, error) {
	if ses == nil || ses.Correo == "" || !strings.EqualFold(strings.TrimSpace(ses.Correo), strings.TrimSpace(email)) {
		return nil, nil
	}
	var id string
	err := s.pool.QueryRow(ctx, `SELECT id FROM customers
		WHERE lower(trim(email)) = lower(trim($1)) AND active AND (user_id IS NULL OR user_id = $2)
		ORDER BY (user_id IS NOT DISTINCT FROM $2) DESC, created_at, id LIMIT 1`,
		email, ses.UserID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &id, err
}

// --- app/(public)/carrito/actions.ts ---

// Presupuesto es lo que contesta pedirPresupuesto.
type Presupuesto struct {
	Ok      string `json:"ok"`
	Numero  string `json:"numero"`
	Express bool   `json:"express"`
	QuoteID string `json:"quoteId"`
}

// DiasDeValidez de un presupuesto pedido desde el sitio.
const DiasDeValidez = 15

// PedirPresupuesto convierte el carrito en un presupuesto con número y los
// precios del momento. El carrito no se vacía. El acuse por correo queda
// encolado (presupuesto.recibido) en la misma transacción.
func (s *Servicio) PedirPresupuesto(ctx context.Context, q Quien, ip string, m map[string]any) (*Presupuesto, error) {
	d, e := LeerPedidoDePresupuesto(m)
	if e != nil {
		return nil, fallo(e.Mensaje)
	}
	if v := s.lim.PorAmbos(ctx, limites.Presupuesto, ip, "correo", d.Email); !v.Permitido {
		return nil, espera(v)
	}
	carrito, err := s.Obtener(ctx, q)
	if err != nil {
		return nil, err
	}
	if carrito.ID == nil || len(carrito.Items) == 0 {
		return nil, fallo("Agregá al menos un producto antes de pedir el presupuesto.")
	}
	// Quien pide para una cuenta que no es la suya necesita el permiso del
	// titular (auth/cuenta.go), y el presupuesto dice que lo pidió él.
	cuenta, err := auth.CuentaDe(ctx, s.pool, q.Ses)
	if err != nil {
		return nil, err
	}
	if cuenta != nil && !cuenta.Permisos.Pedidos {
		return nil, auth.ErrSinPermiso
	}
	persona := auth.PersonaDe(cuenta, q.Ses)
	prof, err := profesionales.Nuevo(s.pool, nil, "", s.log).Estado(ctx, q.Ses)
	if err != nil {
		return nil, err
	}
	cliente := prof.CustomerID
	if cliente == nil {
		if cliente, err = s.clientePorCorreo(ctx, q.Ses, d.Email); err != nil {
			return nil, err
		}
	}
	express := prof.Aprobado
	ahora := s.ahora()
	origen, responde := "sitio", VencimientoDelDia(ahora)
	if express {
		origen, responde = "express", VencimientoExpress(ahora)
	}
	var usuario *string
	if q.Ses != nil {
		usuario = &q.Ses.UserID
	}
	p := &Presupuesto{Express: express}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		numero, err := numeracion.Presupuesto(ctx, tx, ahora.In(argentina))
		if err != nil {
			return err
		}
		p.Numero = numero
		subtotal := jsmath.Fijo2(carrito.Subtotal)
		if err := tx.QueryRow(ctx, `
			INSERT INTO quotes (numero, customer_id, contacto_nombre, contacto_email, contacto_telefono, branch_id, estado, origen,
			                    subtotal, total, notas, valido_hasta, necesita_para, responde_hasta, created_by_user_id, persona_user_id)
			VALUES ($1, $2, $3, $4, $5, $6, 'pendiente', $7::origen_presupuesto, $8::numeric, $8::numeric, $9, $10, $11, $12, $13, $14)
			RETURNING id`,
			numero, cliente, d.Nombre, d.Email, d.Telefono, d.SucursalID, origen, subtotal, NotasDelPresupuesto(d.Motivos, d.Notas),
			ahora.In(argentina).AddDate(0, 0, DiasDeValidez), d.NecesitaPara, responde, usuario, personaSiEsDeLaCuenta(persona, cliente, cuenta)).Scan(&p.QuoteID); err != nil {
			return err
		}
		for i, it := range carrito.Items {
			precio := precioDelItem(it)
			if _, err := tx.Exec(ctx, `
				INSERT INTO quote_items (quote_id, variant_id, descripcion, unidad, cantidad, precio_unitario, subtotal, notas, orden)
				VALUES ($1, $2, $3, $4, $5::numeric, $6::numeric, $7::numeric, $8, $9)`,
				p.QuoteID, it.VariantID, it.Descripcion, it.Unidad, jsmath.Fijo2(it.Cantidad), jsmath.Fijo2(precio),
				jsmath.Fijo2(float64(precio*it.Cantidad)), it.Notas, i); err != nil {
				return err
			}
		}
		_, err = cola.Encolar(ctx, sqlc.New(tx), TrabajoPresupuestoRecibido, map[string]string{"quoteId": p.QuoteID}, time.Time{})
		return err
	})
	if err != nil {
		return nil, err
	}
	if express {
		p.Ok = "Recibimos tu pedido " + p.Numero + ". Como sos cliente profesional, entra por la cola express."
	} else {
		p.Ok = "Recibimos tu pedido " + p.Numero + ". Te contestamos a la brevedad con el presupuesto armado."
	}
	return p, nil
}

// --- app/(public)/carrito/confirmar/actions.ts ---

// Compra es el pedido creado.
type Compra struct {
	PedidoID string `json:"pedidoId"`
	Numero   string `json:"numero"`
	Token    string `json:"token"`
}

// Mensajes de confirmarCompra.
const (
	MsjVacio        = "El carrito está vacío."
	MsjSinPrecio    = "Hay productos sin precio cargado. Pedilos por WhatsApp y te pasamos el presupuesto."
	MsjYaConfirmado = "Este carrito ya se confirmó. Revisá tu correo: ahí está el pedido."
)

type lineaDePedido struct {
	variante     *string
	presentacion *string
	descripcion  string
	unidad       string
	cantidad     float64
	precio       float64
	// delCorte: es del despiece de un corte (la placa, las pasadas, el
	// tapacanto), no un producto del carrito.
	delCorte bool
}

// RepartirDescuento reparte el descuento por medio de pago en los precios de
// los renglones, con la misma función que el mostrador
// (ventas.AplicarDescuento): los renglones guardan lo que se cobró y suman
// justo el total sin el envío. El renglón que absorbe el centavo del
// redondeo es el que elige esa función (uno de a uno; si no hay, uno de
// cantidad entera se parte en dos).
//
// Antes la tienda guardaba los renglones a precio lleno y el descuento solo
// en el pedido: la factura cerraba porque la facturación lo reparte, pero
// los reportes por producto, por rubro y de margen contaban de más (10 % por
// efectivo: renglones por $ 62.952 y un total de $ 56.656,80), y la ficha
// del corte decía cobrado lo de lista.
//
// Devuelve las cuentas con el descuento que efectivamente quedó (puede
// diferir en un centavo si no hay cómo cerrarlo exacto) y el total de nuevo.
// El subtotal sigue siendo el de lista, como en el mostrador: así
// pedidos.netosDeLosRenglones, la factura y Mi cuenta saben que el descuento
// ya está en los renglones.
func RepartirDescuento(lineas []lineaDePedido, cu Cuentas) ([]lineaDePedido, Cuentas) {
	if cu.Descuento <= 0 || len(lineas) == 0 {
		return lineas, cu
	}
	ventasDe := make([]ventas.LineaDeVenta, len(lineas))
	for i, l := range lineas {
		// Corte lleva el índice del renglón de origen: una línea partida en
		// dos sale con el mismo y se recupera lo que no viaja en LineaDeVenta.
		origen := i
		ventasDe[i] = ventas.LineaDeVenta{VariantID: l.variante, Presentacion: l.presentacion, Descripcion: l.descripcion,
			Unidad: l.unidad, Cantidad: l.cantidad, PrecioUnitario: l.precio, Corte: &origen}
	}
	rebajadas, descuento := ventas.AplicarDescuento(ventasDe, cu.Descuento)
	out := make([]lineaDePedido, len(rebajadas))
	for i, r := range rebajadas {
		l := lineas[*r.Corte]
		l.cantidad, l.precio = r.Cantidad, r.PrecioUnitario
		out[i] = l
	}
	cu.Descuento = descuento
	cu.Total = ventas.ACentavos(float64(cu.Subtotal-cu.Descuento) + cu.CostoEnvio)
	return out, cu
}

// Confirmar es confirmarCompra: crea el pedido con los precios de la base
// (nunca del formulario), los cortes a medida recalculados, el costo
// congelado, la deuda si es a cuenta corriente y la mercadería reservada,
// todo en una transacción, y desactiva el carrito.
//
// **Bloquea la fila del carrito** y verifica que siga activo: en el TS dos
// clics en «Confirmar» (o dos pestañas) creaban dos pedidos del mismo
// carrito, con la mercadería reservada dos veces.
func (s *Servicio) Confirmar(ctx context.Context, q Quien, ip string, m map[string]any) (*Compra, error) {
	d, e := LeerDatosDeCompra(m)
	if e != nil {
		return nil, falloDeFormulario(e)
	}
	// Mercado Pago sin con qué cobrar, o transferencia sin los datos para
	// transferir: la tienda ya no los ofrece, y si llegan igual no se crea un
	// pedido que no se puede pagar (mes simulado, M2S2-002 y M3S1-016).
	if d.MedioPago == "mercado_pago" && s.PagoOnline != nil && !s.PagoOnline() {
		return nil, fallo(MsjSinPagoOnline)
	}
	if d.MedioPago == "transferencia" {
		hay, err := HayDatosParaTransferir(ctx, s.pool)
		if err != nil {
			return nil, err
		}
		if !hay {
			return nil, fallo(MsjSinDatosBancarios)
		}
	}
	// El freno, antes de tocar nada: quema numeración y reserva stock.
	if v := s.lim.PorAmbos(ctx, limites.Comprar, ip, "correo", d.Email); !v.Permitido {
		return nil, espera(v)
	}
	// El carrito con los cortes ya resueltos con la lista vigente: lo que
	// mostró la pantalla es lo que se cobra.
	carrito, lista, resueltos, msg, err := s.obtener(ctx, q)
	if err != nil {
		return nil, err
	}
	if carrito.ID == nil || (len(carrito.Items) == 0 && len(carrito.Cortes) == 0) {
		return nil, fallo(MsjVacio)
	}
	cartID := *carrito.ID
	if ok, err := s.medioDisponible(ctx, d.MedioPago, lista.EsDiferenciada); err != nil {
		return nil, err
	} else if !ok {
		return nil, falloDeFormulario(&ErrorDeFormulario{Campo: "medioPago", Mensaje: MsjMedioApagado})
	}
	if msg != "" {
		return nil, fallo(msg)
	}
	items := make([]float64, len(carrito.Items))
	for i, it := range carrito.Items {
		items[i] = it.Subtotal
		if precioDelItem(it) <= 0 {
			return nil, fallo(MsjSinPrecio)
		}
	}
	totalesCortes := make([]float64, len(resueltos))
	for i, c := range resueltos {
		totalesCortes[i] = c.Cuenta.Total
	}
	var zona *Zona
	if d.Entrega == "envio" && d.ZonaID != nil {
		var z Zona
		var costo, gratis jsmath.Num
		err := s.pool.QueryRow(ctx, `SELECT nombre, costo, envio_gratis_desde, a_cotizar FROM shipping_zones WHERE id = $1 AND activa`,
			*d.ZonaID).Scan(&z.Nombre, &costo, &gratis, &z.ACotizar)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fallo("Esa zona de envío ya no está disponible.")
		}
		if err != nil {
			return nil, err
		}
		z.Costo, z.EnvioGratisDesde = float64(costo), float64(gratis)
		zona = &z
	}
	var cliente, usuario, persona *string
	var cuenta *auth.Cuenta
	if q.Ses != nil {
		usuario = &q.Ses.UserID
		// La cuenta para la que compra (auth/cuenta.go): la suya, o la de
		// quien lo invitó, con permiso de hacer pedidos.
		cuenta, err = auth.CuentaDe(ctx, s.pool, q.Ses)
		if err != nil {
			return nil, err
		}
		if cuenta != nil {
			if !cuenta.Permisos.Pedidos {
				return nil, auth.ErrSinPermiso
			}
			cliente, persona = &cuenta.ClienteID, auth.PersonaDe(cuenta, q.Ses)
		}
	}
	if cliente == nil {
		if cliente, err = s.clientePorCorreo(ctx, q.Ses, d.Email); err != nil {
			return nil, err
		}
	}
	escalas, err := s.escalasDePago(ctx)
	if err != nil {
		return nil, err
	}
	pol := Politica{
		AlFlete:           reglas.Es(ctx, s.pool, reglas.DescuentoAlFlete, "si"),
		SinEscalaConLista: reglas.Es(ctx, s.pool, reglas.EscalaConLista, "no"),
	}
	cu, msj := CuentasDeLaCompraCon(items, totalesCortes, zona, d.MedioPago, lista.EsDiferenciada, escalas, pol)
	if msj != "" {
		return nil, fallo(msj)
	}
	// El total que vio quien compra (lo manda el formulario): si ahora es más
	// alto —un precio subió con la página abierta—, no se confirma a ciegas
	// (recorrido de la compra web, 31/12/2026). El pedido salía al precio
	// nuevo sin que nadie lo viera; con efectivo o transferencia, recién se
	// enteraba al pagar. Más barato sí sigue.
	if visto, ok := TotalVisto(m); ok && cu.Total > visto+Tolerancia {
		return nil, fallo(MsjCambioElTotal(cu.Total))
	}
	var lineas []lineaDePedido
	for _, it := range carrito.Items {
		lineas = append(lineas, lineaDePedido{variante: it.VariantID, presentacion: it.Presentacion, descripcion: it.Descripcion,
			unidad: it.Unidad, cantidad: it.Cantidad, precio: precioDelItem(it)})
	}
	for _, c := range resueltos {
		for _, l := range c.Lineas {
			// El material va con su fracción (cortes.LineasDeLaCompra): la
			// reserva mueve su parte de la placa.
			lineas = append(lineas, lineaDePedido{variante: l.VariantID, presentacion: l.Presentacion, descripcion: l.Descripcion,
				unidad: l.Unidad, cantidad: l.Cantidad, precio: l.PrecioUnitario, delCorte: true})
		}
	}
	// El descuento por medio de pago, en los precios de los renglones (como
	// el mostrador), antes de mirar el crédito: el total es el que queda.
	lineas, cu = RepartirDescuento(lineas, cu)
	if d.MedioPago == "cuenta_corriente" {
		c, err := cuentas.CreditoDeLaSesion(ctx, s.pool, q.Ses, cu.Total)
		if err != nil {
			return nil, err
		}
		if !c.Habilitado || cliente == nil {
			if c.Motivo != nil {
				return nil, fallo(*c.Motivo)
			}
			return nil, fallo("No podemos cargar esta compra a cuenta corriente. Elegí otro medio de pago.")
		}
	}
	var vendedor *string
	if cliente != nil {
		if err := s.pool.QueryRow(ctx, `SELECT seller_id FROM customers WHERE id = $1`, *cliente).Scan(&vendedor); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}

	// La factura que pidió (factura.go). Con «consumidor final» elegido y
	// una ficha de inscripto, el pedido lo dice: si no, la factura saldría
	// A con la ficha.
	f := d.Factura
	var facturaCond *string
	if f.ConCuit() {
		facturaCond = &f.Condicion
	} else if d.EligioFactura && cliente != nil {
		var c string
		if err := s.pool.QueryRow(ctx, `SELECT condicion_iva::text FROM customers WHERE id = $1`, *cliente).Scan(&c); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if c != "" && c != fiscal.ConsumidorFinal {
			cf := fiscal.ConsumidorFinal
			facturaCond = &cf
		}
	}
	if f == nil {
		f = &fiscal.FacturaPedida{}
	}

	stockVisible := s.stockVisible(ctx)
	compra := &Compra{}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if !s.SinCandado {
			var activo bool
			err := tx.QueryRow(ctx, `SELECT activo FROM carts WHERE id = $1 FOR UPDATE`, cartID).Scan(&activo)
			if errors.Is(err, pgx.ErrNoRows) || (err == nil && !activo) {
				return fallo(MsjYaConfirmado)
			}
			if err != nil {
				return err
			}
		}
		// El límite otra vez, con el candado del cliente: dos compras a la
		// vez pasaban las dos la revisión de afuera y se pasaban entre las dos.
		if d.MedioPago == "cuenta_corriente" && cliente != nil && !s.SinCandado {
			motivo, err := cobros.LimiteEnLaTransaccion(ctx, tx, *cliente, cu.Total)
			if err != nil {
				return err
			}
			if motivo != "" {
				return fallo(motivo)
			}
		}
		numero, err := numeracion.Pedido(ctx, tx)
		if err != nil {
			return err
		}
		compra.Numero = numero
		if err := tx.QueryRow(ctx, `
			INSERT INTO orders (numero, customer_id, contacto_nombre, contacto_email, contacto_telefono, branch_id, estado, origen,
			                    tipo_entrega, direccion_entrega, zona_envio, costo_envio, subtotal, descuento, total, medio_pago,
			                    estado_pago, notas, seller_id, created_by_user_id, descuento_motivo, persona_user_id,
			                    factura_condicion_iva, factura_cuit, factura_razon_social, factura_calle, factura_localidad,
			                    factura_provincia, factura_codigo_postal, factura_email)
			VALUES ($1, $2, $3, $4, $5, $6, 'pendiente', 'tienda', $7::tipo_entrega, $8, $9, $10::numeric, $11::numeric, $12::numeric,
			        $13::numeric, $14::medio_pago, 'pendiente', $15, $16, $17, $18, $19,
			        $20::condicion_iva, $21, $22, $23, $24, $25, $26, $27)
			RETURNING id, public_token`,
			numero, cliente, d.Nombre, d.Email, d.Telefono, d.SucursalID, d.Entrega, d.Direccion, cu.NombreZona,
			jsmath.Fijo2(cu.CostoEnvio), jsmath.Fijo2(cu.Subtotal), jsmath.Fijo2(cu.Descuento), jsmath.Fijo2(cu.Total), d.MedioPago,
			d.Notas, vendedor, usuario, cu.MotivoDescuento, persona,
			facturaCond, nulo(f.Cuit), nulo(f.RazonSocial), nulo(f.Calle), nulo(f.Localidad), nulo(f.Provincia),
			nulo(f.CodigoPostal), nulo(f.Email)).Scan(&compra.PedidoID, &compra.Token); err != nil {
			return err
		}
		// Los datos fiscales a la ficha, si no tenía otros (factura.go).
		if cuenta != nil && cliente != nil && *cliente == cuenta.ClienteID {
			if err := s.guardarEnLaFicha(ctx, tx, q.Ses, cuenta, f); err != nil {
				return err
			}
		}
		// El costo del momento, congelado, y cuánto stock mueve cada línea.
		variantes, err := guardarRenglones(ctx, tx, compra.PedidoID, lineas)
		if err != nil {
			return err
		}
		// Cada corte abre su orden en la cola del taller, en la misma
		// transacción.
		for _, c := range resueltos {
			if err := abrirCorte(ctx, tx, c, compra.PedidoID, cliente, d, usuario); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO order_status_history (order_id, estado, nota, created_by_user_id) VALUES ($1, 'pendiente', 'Pedido hecho desde la tienda', $2)`,
			compra.PedidoID, usuario); err != nil {
			return err
		}
		if d.MedioPago == "cuenta_corriente" && cliente != nil {
			if _, err := tx.Exec(ctx, `
				INSERT INTO account_movements (customer_id, tipo, monto, detalle, referencia)
				VALUES ($1, 'compra', $2::numeric, $3, $4)`, *cliente, jsmath.Fijo2(cu.Total), "Pedido "+numero, numero); err != nil {
				return err
			}
		}
		// Los candados del stock de todas las variantes juntos y en orden
		// (reservarPedido los toma renglón por renglón). Hoy el candado de la
		// serie de pedidos ya ordena dos compras; esto cubre una venta del
		// mostrador o una entrega que toque las mismas placas en otro orden.
		if err := bloquearEnOrden(ctx, tx, d.SucursalID, variantes); err != nil {
			return err
		}
		// Con los candados tomados: la sucursal del retiro tiene que tener
		// lo que se lleva (ver retiro.go). Dos compras a la vez de la última
		// placa no pasan las dos.
		if d.Entrega == "retiro" && d.SucursalID != nil {
			msj, err := faltaParaRetirar(ctx, tx, *d.SucursalID, lineasDeStock(lineas), stockVisible)
			if err != nil {
				return err
			}
			if msj != "" {
				return sinStockParaRetirar(msj)
			}
		}
		if err := reservas.ReservarPedido(ctx, tx, compra.PedidoID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM cart_items WHERE cart_id = $1`, cartID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM cart_cortes WHERE cart_id = $1`, cartID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE carts SET activo = false, updated_at = now() WHERE id = $1`, cartID); err != nil {
			return err
		}
		// El acuse al cliente y la venta nueva al panel: si el pedido
		// queda, el aviso también.
		_, err = cola.Encolar(ctx, sqlc.New(tx), TrabajoPedidoRecibido, map[string]string{"orderId": compra.PedidoID}, time.Time{})
		return err
	})
	if err != nil {
		return nil, err
	}
	return compra, nil
}

// guardarRenglones escribe los renglones de un pedido nuevo con el costo
// del momento congelado y cuánto stock mueve cada uno, y devuelve las
// variantes (para los candados del stock). Lo usan la compra del sitio y el
// pedido del bot de WhatsApp (bot.go).
func guardarRenglones(ctx context.Context, tx pgx.Tx, pedidoID string, lineas []lineaDePedido) ([]string, error) {
	var variantes []string
	conPres := make([]reservas.LineaConPresentacion, len(lineas))
	for i, l := range lineas {
		if l.variante != nil {
			variantes = append(variantes, *l.variante)
		}
		conPres[i] = reservas.LineaConPresentacion{VariantID: l.variante, Presentacion: l.presentacion}
	}
	costos, err := reservas.CostosParaCongelar(ctx, tx, variantes)
	if err != nil {
		return nil, err
	}
	factores, err := reservas.FactoresDeStock(ctx, tx, conPres)
	if errors.Is(err, ventas.ErrSinMedidas) {
		return nil, fallo(err.Error())
	}
	if err != nil {
		return nil, err
	}
	for i, l := range lineas {
		var costo, alicuota *string
		if l.variante != nil {
			if c, ok := costos[*l.variante]; ok {
				costo = c.CostoUnitario
				a := c.AlicuotaIva
				alicuota = &a
			}
		}
		f := factores[i]
		desc := l.descripcion
		if !l.delCorte {
			desc = ventas.DescripcionConPresentacion(l.descripcion, f.Presentacion)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO order_items (order_id, variant_id, descripcion, unidad, cantidad, precio_unitario, subtotal,
			                         presentacion, stock_por_unidad, costo_unitario, alicuota_iva, orden, del_corte)
			VALUES ($1, $2, $3, $4, $5::numeric, $6::numeric, $7::numeric, $8, $9::numeric, $10::numeric, $11::numeric, $12, $13)`,
			pedidoID, l.variante, desc, l.unidad, jsmath.Fijo2(l.cantidad), jsmath.Fijo2(l.precio),
			jsmath.Fijo2(float64(l.precio*l.cantidad)), f.Presentacion, jsmath.Texto(f.StockPorUnidad),
			// Los renglones del despiece (placa, pasadas, tapacanto) son del
			// corte, como en el mostrador: sin la marca, la ficha del corte
			// cobraba «Fuera del pedido» lo que la compra ya cobró (mes
			// simulado, CRT-3 de PED-1116).
			reservas.CostoPorUnidadDeVenta(costo, f.StockPorUnidad), alicuota, i, l.delCorte); err != nil {
			return nil, err
		}
	}
	return variantes, nil
}

func bloquearEnOrden(ctx context.Context, tx pgx.Tx, sucursal *string, variantes []string) error {
	suc := ""
	if sucursal != nil {
		suc = *sucursal
	} else {
		err := tx.QueryRow(ctx, `SELECT id FROM branches WHERE active = true ORDER BY sort_order LIMIT 1`).Scan(&suc)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
	}
	unicas := map[string]bool{}
	var orden []string
	for _, v := range variantes {
		if !unicas[v] {
			unicas[v] = true
			orden = append(orden, v)
		}
	}
	sort.Strings(orden)
	for _, v := range orden {
		if err := reservas.Bloquear(ctx, tx, v, suc); err != nil {
			return err
		}
	}
	return nil
}

// nulo es NULL para el texto vacío.
func nulo(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func entero(v float64) int32 { return int32(math.Round(v)) }

func abrirCorte(ctx context.Context, tx pgx.Tx, c cortes.CorteResuelto, pedido string, cliente *string, d DatosDeCompra, usuario *string) error {
	numero, err := numeracion.Corte(ctx, tx)
	if err != nil {
		return err
	}
	var id string
	if err := tx.QueryRow(ctx, `
		INSERT INTO cutting_orders (numero, customer_id, order_id, contacto_nombre, branch_id, variant_id, material_descripcion,
		                            placa_largo_mm, placa_ancho_mm, mitad, placas, ancho_sierra_mm, pasadas, canto_descripcion,
		                            estado, notas, created_by_user_id, motor_plano, fracciones)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::mitad_placa, $11, $12::numeric, $13, $14, 'en-cola', 'Pedido desde el sitio', $15, $16, $17)
		RETURNING id`,
		numero, cliente, pedido, d.Nombre, d.SucursalID, c.Placa.VariantID, c.Placa.Descripcion, entero(c.PlacaLargoMm),
		entero(c.PlacaAnchoMm), c.Mitad, int32(c.Placas), jsmath.Texto(c.AnchoSierraMm), int32(c.Pasadas), c.CantoDescripcion,
		// Qué fracción de cada placa se vendió: el taller lo muestra.
		usuario, int32(cortes.MotorActual), c.Fracciones).Scan(&id); err != nil {
		return err
	}
	for i, p := range c.Piezas {
		if _, err := tx.Exec(ctx, `
			INSERT INTO cutting_items (cutting_order_id, largo_mm, ancho_mm, cantidad, respeta_veta, canto_largo, canto_ancho, etiqueta, orden)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			id, entero(p.LargoMm), entero(p.AnchoMm), entero(p.Cantidad), entero(p.RespetaVeta), entero(p.CantoLargo),
			entero(p.CantoAncho), p.Etiqueta, int32(i)); err != nil {
			return err
		}
	}
	return nil
}

func (s *Servicio) escalasDePago(ctx context.Context) ([]ventas.EscalaDePago, error) {
	filas, err := s.pool.Query(ctx, `
		SELECT medio::text, desde_monto::float8, porcentaje::float8, etiqueta FROM payment_discounts WHERE activo
		ORDER BY medio, desde_monto`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(filas, func(r pgx.CollectableRow) (ventas.EscalaDePago, error) {
		var e ventas.EscalaDePago
		return e, r.Scan(&e.Medio, &e.DesdeMonto, &e.Porcentaje, &e.Etiqueta)
	})
}

// personaSiEsDeLaCuenta es persona_user_id del presupuesto: solo si quedó
// atado a la cuenta del que invitó (y no a una ficha encontrada por correo).
func personaSiEsDeLaCuenta(persona, cliente *string, cuenta *auth.Cuenta) *string {
	if persona == nil || cliente == nil || cuenta == nil || *cliente != cuenta.ClienteID {
		return nil
	}
	return persona
}
