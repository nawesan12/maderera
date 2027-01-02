package portal

import (
	"context"
	"crypto/subtle"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/cobros"
	"mjbj/internal/cortes"
	"mjbj/internal/fiscal"
	"mjbj/internal/reglas"
	"mjbj/internal/roles"
	"mjbj/internal/ventas/fragmentos"
)

// Seguimiento es la página pública de un pedido (lib/dal/seguimiento.ts):
// la única que muestra datos de una persona sin exigir sesión, porque la
// mayoría compra sin cuenta.
//
// Lo que autoriza es el token del enlace, no el número (que es consecutivo
// y va en el remito). Sin token entra el dueño con sesión, o el personal.
// Para cualquier otro, ErrNoEsta: lo mismo que si no existiera, así probar
// números no dice cuáles existen.
type Seguimiento struct {
	ID               string             `json:"id"`
	Numero           string             `json:"numero"`
	PublicToken      string             `json:"publicToken"`
	Cliente          string             `json:"cliente"`
	Telefono         *string            `json:"telefono"`
	TipoEntrega      string             `json:"tipoEntrega"`
	DireccionEntrega *string            `json:"direccionEntrega"`
	ZonaEnvio        *string            `json:"zonaEnvio"`
	CostoEnvio       *string            `json:"costoEnvio"`
	Subtotal         string             `json:"subtotal"`
	Total            string             `json:"total"`
	MedioPago        *string            `json:"medioPago"`
	EstadoPago       string             `json:"estadoPago"`
	Estado           string             `json:"estado"`
	Sucursal         *string            `json:"sucursal"`
	SucursalSlug     *string            `json:"sucursalSlug"`
	CreatedAt        time.Time          `json:"createdAt"`
	Items            []RenglonDelPedido `json:"items"`
	// Lo que la página necesitaba para decir en qué está el pedido (mes
	// simulado, M2S1-103, M2S2-110, M2S3-010, M3S4-043): decía «Listo,
	// recibimos tu pedido» y pedía transferir uno entregado y cobrado.
	//
	// Descuento: el repartido en los renglones (como Mi cuenta, H209), y su
	// motivo («10% por transferencia»): la página del pedido no tenía nada
	// entre el subtotal y el total (M2S4-044).
	Descuento       float64 `json:"descuento"`
	DescuentoMotivo *string `json:"descuentoMotivo"`
	// SinCobrar: lo que falta cobrar fuera de la cuenta corriente, con la
	// regla de «Me deben» (cobrado en el mostrador o con un recibo no se
	// vuelve a pedir). Cero si no falta nada o está en revisión.
	SinCobrar float64 `json:"sinCobrar"`
	// EntregadoAt: cuándo se entregó o se retiró (el último paso a
	// «entregado»).
	EntregadoAt *time.Time `json:"entregadoAt"`
	// ConCuenta: el cliente ya tiene usuario en el sitio; no se le ofrece
	// crear una cuenta.
	ConCuenta bool `json:"conCuenta"`
	// DeLaSesion: es del cliente que entró. Con la sesión de otra persona
	// (abrió el enlace de una compra hecha sin cuenta), «Seguí este pedido
	// desde tu cuenta» llevaba a un 404: el pedido no está en su cuenta.
	DeLaSesion bool `json:"deLaSesion"`
	// Solicitudes: lo que el cliente pidió cambiar o cancelar (casos, 30),
	// y si todavía se puede pedir (el pedido no salió).
	Solicitudes    []Solicitud `json:"solicitudes"`
	SePuedeCambiar bool        `json:"sePuedeCambiar"`
	// ParaOpinar: los productos del pedido entregado, para dejar la reseña
	// desde el enlace (casos, 34). Vacío si no se entregó.
	ParaOpinar []ProductoParaOpinar `json:"paraOpinar"`
	// Cortes: los del taller, con el día que sale (casos, 55). Al marcar uno
	// urgente, el de los demás se corre y el cliente lo ve acá.
	Cortes []CorteSeguido `json:"cortes"`
	// RepartoEl: el día del viaje de reparto en el que va, si es con envío,
	// ya tiene viaje y todavía no se entregó (casos del cliente web, 11:
	// «¿cuándo me llega?»).
	RepartoEl *string `json:"repartoEl"`
	// ParadasAntes: con el pedido en camino, cuántas paradas del mismo
	// viaje todavía no se entregaron antes de la suya (casos del portal y
	// el reparto, 14: «¿a qué hora llega?»). La hora no se promete: el
	// tránsito y la descarga no se saben; cuántas faltan, sí. Nil fuera de
	// un viaje o si no está en camino.
	ParadasAntes *int `json:"paradasAntes"`
	// SinPrecios: lo mira una persona de la cuenta sin permiso de ver
	// precios: los importes vienen en cero y la página no los muestra.
	SinPrecios bool `json:"sinPrecios"`
	// VencidoAt: se canceló solo porque nadie lo pagó a tiempo
	// (pedidos.VencerSinPagar). La página dice que venció y cómo volver a
	// pedirlo, en vez de un «cancelado» sin explicación.
	VencidoAt *time.Time `json:"vencidoAt"`
	// Factura: la que pidió a un CUIT en la tienda (01330), en un renglón
	// («Factura A · CUIT 30-… · Razón social»). Nil si es consumidor final,
	// y para una persona de la cuenta que no es el titular (los datos
	// fiscales son del titular, como en Mi cuenta).
	Factura    *string `json:"factura"`
	customerID *string
}

// CorteSeguido es un corte del pedido, como lo ve el cliente con el enlace.
type CorteSeguido struct {
	Numero   string           `json:"numero"`
	Estado   string           `json:"estado"`
	Material *string          `json:"material"`
	RetiraEl *time.Time       `json:"retiraEl"`
	Cola     *cortes.EnLaCola `json:"cola" db:"-"`
}

// colaDe completa el lugar en la cola de cada corte que espera.
func (s *Servicio) colaDe(ctx context.Context, ids []string) (map[string]cortes.EnLaCola, error) {
	l, err := cortes.Nuevo(s.pool, nil).LugarEnLaCola(ctx, ids, time.Now())
	// El porqué (cuánto trabajo hay en la cola) es para el personal.
	for id, c := range l {
		c.Porque = ""
		l[id] = c
	}
	return l, err
}

// RenglonDelPedido es lo que la página muestra de cada renglón: ni el costo
// ni la alícuota, que no tienen por qué salir por una ruta pública.
type RenglonDelPedido struct {
	ID             string  `json:"id"`
	VariantID      *string `json:"variantId"`
	Descripcion    string  `json:"descripcion"`
	Unidad         string  `json:"unidad"`
	Cantidad       string  `json:"cantidad"`
	PrecioUnitario string  `json:"precioUnitario"`
	Subtotal       string  `json:"subtotal"`
	Presentacion   *string `json:"presentacion"`
	Orden          int32   `json:"orden"`
	// Recibido: lo que ya se llevó con un remito entregado. Un envío
	// partido decía «Listo» con las 6 placas a quien acababa de firmar 4
	// (recorrido del reparto, 29/12/2026).
	Recibido string `json:"recibido"`
}

// recibidoDelRenglon es, sobre la fila `oi` de order_items, lo que salió
// con remitos ya entregados.
const recibidoDelRenglon = `coalesce((SELECT sum(di.cantidad) FROM delivery_items di JOIN deliveries d ON d.id = di.delivery_id
	WHERE di.order_item_id = oi.id AND d.estado = 'entregada'), 0)::text`

// entregadoConLaFirma es, sobre la fila `h` del historial, cuándo pasó: el
// «entregado» de la venta del mostrador se escribe al cobrar, y el cliente
// se la lleva cuando firma el retiro. PED-1125 decía «Entregado 17:00» con
// el remito firmado a las 17:42 y el pedido en «Para firmar» hasta entonces
// (mes 23).
const entregadoConLaFirma = `CASE WHEN h.estado = 'entregado' THEN greatest(h.created_at,
	  (SELECT max(df.firmado_at) FROM deliveries df WHERE df.order_id = h.order_id AND df.tipo = 'retiro' AND df.estado = 'entregada'))
	  ELSE h.created_at END`

// Seguir devuelve el pedido si quien pregunta lo puede ver.
//
// Con el token del enlace se ve todo (es el enlace del pedido). Con la
// sesión de una persona que no es el titular, sin el token (revisión de
// seguridad, 22/12/2026: el token seguía abriendo el pedido después de que
// le sacaran el acceso) y, si no puede ver precios, sin los importes.
func (s *Servicio) Seguir(ctx context.Context, ses *auth.Sesion, numero, token string) (*Seguimiento, error) {
	p, _, err := s.seguir(ctx, ses, numero, token)
	return p, err
}

// seguir es Seguir, y además la cuenta por la que entró la sesión (nil con
// el token o el personal).
func (s *Servicio) seguir(ctx context.Context, ses *auth.Sesion, numero, token string) (*Seguimiento, *Cliente, error) {
	p, c, err := s.seguirSinRecortar(ctx, ses, numero, token)
	if err != nil {
		return p, c, err
	}
	if c == nil || c.Titular {
		if p.Factura, err = s.facturaPedida(ctx, p.ID); err != nil {
			return nil, nil, err
		}
	}
	if c == nil {
		return p, c, nil
	}
	if !c.Titular {
		p.PublicToken = ""
	}
	if !c.Puede(auth.VerPrecios) {
		p.SinPrecios = true
		cero := "0"
		p.Subtotal, p.Total, p.Descuento, p.DescuentoMotivo, p.SinCobrar = cero, cero, 0, nil, 0
		if p.CostoEnvio != nil {
			p.CostoEnvio = &cero
		}
		for i := range p.Items {
			p.Items[i].PrecioUnitario, p.Items[i].Subtotal = cero, cero
		}
	}
	return p, c, nil
}

func (s *Servicio) seguirSinRecortar(ctx context.Context, ses *auth.Sesion, numero, token string) (*Seguimiento, *Cliente, error) {
	var p Seguimiento
	var porSesion *Cliente
	err := s.pool.QueryRow(ctx, `
		SELECT o.id, o.numero, o.public_token::text, o.customer_id::text, o.contacto_nombre, o.contacto_telefono, o.tipo_entrega::text,
		  o.direccion_entrega, o.zona_envio, o.costo_envio::text, o.subtotal::text, o.total::text, o.medio_pago::text,
		  o.estado_pago::text, `+fragmentos.EstadoParaElCliente+`, b.name, b.slug, o.created_at,
		  coalesce(o.descuento, 0)::float8, `+fragmentos.MotivoDelDescuento+`, coalesce(`+fragmentos.SinCobrarDelPedido+`, 0)::float8,
		  CASE WHEN `+fragmentos.EstadoParaElCliente+` = 'entregado' THEN (SELECT max(`+entregadoConLaFirma+`) FROM order_status_history h
		    WHERE h.order_id = o.id AND h.estado = 'entregado') END,
		  EXISTS (SELECT 1 FROM customers c WHERE c.id = o.customer_id AND c.user_id IS NOT NULL),
		  CASE WHEN o.tipo_entrega = 'envio' AND `+fragmentos.EstadoParaElCliente+` NOT IN ('entregado', 'por-firmar', 'cancelado') THEN
		    (SELECT v.fecha::text FROM paradas_de_reparto pr JOIN viajes_de_reparto v ON v.id = pr.viaje_id WHERE pr.order_id = o.id) END,
		  CASE WHEN o.tipo_entrega = 'envio' AND o.estado = 'en-camino' AND EXISTS (SELECT 1 FROM paradas_de_reparto px WHERE px.order_id = o.id) THEN
		    (SELECT count(*)::int FROM paradas_de_reparto mia JOIN paradas_de_reparto otra ON otra.viaje_id = mia.viaje_id AND otra.orden < mia.orden
		     JOIN orders oo ON oo.id = otra.order_id
		     WHERE mia.order_id = o.id AND oo.estado NOT IN ('entregado', 'cancelado')) END,
		  CASE WHEN o.estado = 'cancelado' THEN o.vencido_at END
		FROM orders o LEFT JOIN branches b ON b.id = o.branch_id
		WHERE o.numero = $1`, numero).Scan(&p.ID, &p.Numero, &p.PublicToken, &p.customerID, &p.Cliente, &p.Telefono, &p.TipoEntrega,
		&p.DireccionEntrega, &p.ZonaEnvio, &p.CostoEnvio, &p.Subtotal, &p.Total, &p.MedioPago, &p.EstadoPago, &p.Estado,
		&p.Sucursal, &p.SucursalSlug, &p.CreatedAt, &p.Descuento, &p.DescuentoMotivo, &p.SinCobrar, &p.EntregadoAt, &p.ConCuenta, &p.RepartoEl, &p.ParadasAntes,
		&p.VencidoAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, ErrNoEsta
	}
	if err != nil {
		return nil, nil, err
	}
	conToken := token != "" && subtle.ConstantTimeCompare([]byte(token), []byte(p.PublicToken)) == 1
	if ses != nil && !ses.EsStaff() && p.customerID != nil {
		c, err := s.ClienteDe(ctx, ses)
		if err != nil {
			return nil, nil, err
		}
		p.DeLaSesion = c != nil && *p.customerID == c.ID
	}
	if !conToken {
		if ses == nil {
			return nil, nil, ErrNoEsta
		}
		if ses.EsStaff() && !ses.Tiene(roles.QuienEntra("/admin/pedidos")...) {
			return nil, nil, ErrNoEsta
		}
		if !ses.EsStaff() {
			c, err := s.ClienteDe(ctx, ses)
			if err != nil {
				return nil, nil, err
			}
			if c == nil || p.customerID == nil || *p.customerID != c.ID {
				return nil, nil, ErrNoEsta
			}
			porSesion = c
		}
	}
	filas, err := s.pool.Query(ctx, `SELECT id, variant_id, descripcion, unidad, cantidad::text, precio_unitario::text, subtotal::text,
		presentacion, orden, `+recibidoDelRenglon+` FROM order_items oi WHERE order_id = $1 ORDER BY orden`, p.ID)
	if err != nil {
		return nil, nil, err
	}
	p.Items, err = pgx.CollectRows(filas, pgx.RowToStructByPos[RenglonDelPedido])
	if err != nil {
		return nil, nil, err
	}
	if p.Solicitudes, err = s.SolicitudesDe(ctx, p.ID); err != nil {
		return nil, nil, err
	}
	if p.SePuedeCambiar, err = s.sePuedeCambiar(ctx, p.ID, p.Estado); err != nil {
		return nil, nil, err
	}
	p.ParaOpinar = []ProductoParaOpinar{}
	if p.Estado == "entregado" {
		if p.ParaOpinar, err = s.paraOpinar(ctx, p.ID); err != nil {
			return nil, nil, err
		}
	}
	filas, err = s.pool.Query(ctx, `SELECT id::text, numero, estado::text, material_descripcion, retira_el::timestamptz
		FROM cutting_orders WHERE order_id = $1 AND estado <> 'cancelado' ORDER BY created_at`, p.ID)
	if err != nil {
		return nil, nil, err
	}
	var ids []string
	p.Cortes = []CorteSeguido{}
	for filas.Next() {
		var id string
		var c CorteSeguido
		if err := filas.Scan(&id, &c.Numero, &c.Estado, &c.Material, &c.RetiraEl); err != nil {
			filas.Close()
			return nil, nil, err
		}
		if c.Material != nil {
			o := cortes.MaterialEnOrden(*c.Material, nil, nil)
			c.Material = &o
		}
		ids = append(ids, id)
		p.Cortes = append(p.Cortes, c)
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return nil, nil, err
	}
	cola, err := s.colaDe(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	for i, id := range ids {
		if l, ok := cola[id]; ok {
			p.Cortes[i].Cola = &l
		}
	}
	return &p, porSesion, nil
}

// PedidoPropio es miPedido: un pedido del cliente de la sesión, con sus
// renglones (sin costo) y su historial de estados. Los retiros y el acopio
// los da internal/entregas.
type PedidoPropio struct {
	// HechoPor: la persona que lo pidió, si no fue el titular.
	HechoPor         *string            `json:"hechoPor"`
	ID               string             `json:"id"`
	Numero           string             `json:"numero"`
	Estado           string             `json:"estado"`
	EstadoPago       string             `json:"estadoPago"`
	MedioPago        *string            `json:"medioPago"`
	TipoEntrega      string             `json:"tipoEntrega"`
	DireccionEntrega *string            `json:"direccionEntrega"`
	ZonaEnvio        *string            `json:"zonaEnvio"`
	CostoEnvio       *string            `json:"costoEnvio"`
	Subtotal         string             `json:"subtotal"`
	Total            string             `json:"total"`
	Notas            *string            `json:"notas"`
	Sucursal         *string            `json:"sucursal"`
	SucursalSlug     *string            `json:"sucursalSlug"`
	CreatedAt        time.Time          `json:"createdAt"`
	Items            []RenglonDelPedido `json:"items"`
	Historial        []EstadoDelPedido  `json:"historial"`
	// Descuento es el que se repartió en los precios de los renglones: los
	// renglones ya lo traen, y el subtotal guardado es el de antes (H209).
	Descuento float64 `json:"descuento"`
	// DescuentoMotivo: lo que dice el renglón del descuento (M2S2-116).
	DescuentoMotivo *string `json:"descuentoMotivo"`
	// PublicToken: el del enlace de seguimiento, para compartirlo con quien
	// retira o recibe (mes simulado, M2S1-109). Solo lo ve el titular: a una
	// persona de la cuenta no se le da (revisión de seguridad, 22/12/2026),
	// porque el enlace le seguía abriendo el pedido después de que le
	// sacaran el acceso. Ella entra al seguimiento y paga con su sesión.
	PublicToken string `json:"publicToken"`
	// DebeEnCuenta: ver Pedido.DebeEnCuenta.
	DebeEnCuenta *float64 `json:"debeEnCuenta"`
	// CuestaEnCuenta: ver Pedido.CuestaEnCuenta.
	CuestaEnCuenta *float64           `json:"cuestaEnCuenta"`
	Cortes         []CorteDelPedido   `json:"cortes"`
	Facturas       []FacturaDelPedido `json:"facturas"`
	Recibos        []ReciboDelPedido  `json:"recibos"`
	// Ajustes son las notas de crédito y de débito de la cuenta que nombran
	// al pedido (un faltante, una anulación): sin esto el pedido seguía
	// diciendo 120 m² y el cliente no veía la corrección (H302).
	Ajustes    []AjusteDelPedido `json:"ajustes"`
	EnRevision *float64          `json:"enRevision"`
	// Devuelto es lo devuelto de cada renglón y Devoluciones el importe de
	// todas: el pedido seguía diciendo «10 u.» y el total de antes de la
	// devolución (mes simulado, M3S1-046 y M2S3-030).
	Devuelto     []DevueltoDelRenglon `json:"devuelto"`
	Devoluciones float64              `json:"devoluciones"`
	origen       string
}

// DevueltoDelRenglon es lo devuelto de un renglón del pedido.
type DevueltoDelRenglon struct {
	OrderItemID string  `json:"orderItemId"`
	Cantidad    float64 `json:"cantidad"`
	Importe     float64 `json:"importe"`
}

// CorteDelPedido es un trabajo del taller atado al pedido (H210).
type CorteDelPedido struct {
	ID       string     `json:"id"`
	Numero   string     `json:"numero"`
	Estado   string     `json:"estado"`
	Material *string    `json:"material"`
	Placas   int32      `json:"placas"`
	RetiraEl *time.Time `json:"retiraEl"`
	// Cola: cuántos tiene adelante y qué día sale (casos, 55).
	Cola *cortes.EnLaCola `json:"cola" db:"-"`
	// Piezas es el despiece: lo que el cliente viene a buscar.
	Piezas []PiezaDelCorte `json:"piezas" db:"-"`
}

// PiezaDelCorte es un renglón del despiece.
type PiezaDelCorte struct {
	LargoMm  int32   `json:"largoMm"`
	AnchoMm  int32   `json:"anchoMm"`
	Cantidad int32   `json:"cantidad"`
	Etiqueta *string `json:"etiqueta"`
}

// FacturaDelPedido es un comprobante emitido del pedido (H305).
type FacturaDelPedido struct {
	ID         string  `json:"id"`
	Tipo       string  `json:"tipo"`
	PuntoVenta int32   `json:"puntoVenta"`
	Numero     int32   `json:"numero"`
	Estado     string  `json:"estado"`
	Total      float64 `json:"total"`
}

// AjusteDelPedido es un asiento de la cuenta con la referencia del pedido.
type AjusteDelPedido struct {
	ID      string    `json:"id"`
	Tipo    string    `json:"tipo"`
	Monto   float64   `json:"monto"`
	Detalle *string   `json:"detalle"`
	Fecha   time.Time `json:"fecha"`
}

// ReciboDelPedido es un recibo que cobró el pedido (H305).
type ReciboDelPedido struct {
	ID     string  `json:"id"`
	Numero string  `json:"numero"`
	Estado string  `json:"estado"`
	Total  float64 `json:"total"`
}

// EstadoDelPedido es un paso del historial.
type EstadoDelPedido struct {
	ID        string    `json:"id"`
	Estado    string    `json:"estado"`
	Nota      *string   `json:"nota"`
	CreatedAt time.Time `json:"createdAt"`
}

// MiPedido busca por número **y** dueño juntos: si el filtro por dueño
// fuera después, ya se habría leído el pedido de otro.
func (s *Servicio) MiPedido(ctx context.Context, c *Cliente, numero string) (*PedidoPropio, error) {
	var p PedidoPropio
	err := s.pool.QueryRow(ctx, `
		SELECT o.id, o.numero, `+fragmentos.EstadoParaElCliente+`, o.estado_pago::text, o.medio_pago::text, o.tipo_entrega::text, o.direccion_entrega,
		  o.zona_envio, o.costo_envio::text, o.subtotal::text, o.total::text, o.notas, b.name, b.slug, o.created_at,
		  coalesce(o.descuento, 0)::float8, o.origen::text, `+fragmentos.MotivoDelDescuento+`, o.public_token::text, `+SQLPersona("o")+`
		FROM orders o LEFT JOIN branches b ON b.id = o.branch_id
		WHERE o.numero = $1 AND o.customer_id = $2`, numero, c.ID).
		Scan(&p.ID, &p.Numero, &p.Estado, &p.EstadoPago, &p.MedioPago, &p.TipoEntrega, &p.DireccionEntrega, &p.ZonaEnvio,
			&p.CostoEnvio, &p.Subtotal, &p.Total, &p.Notas, &p.Sucursal, &p.SucursalSlug, &p.CreatedAt, &p.Descuento, &p.origen, &p.DescuentoMotivo, &p.PublicToken,
			&p.HechoPor)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoEsta
	}
	if err != nil {
		return nil, err
	}
	filas, err := s.pool.Query(ctx, `SELECT id, variant_id, descripcion, unidad, cantidad::text, precio_unitario::text, subtotal::text,
		presentacion, orden, `+recibidoDelRenglon+` FROM order_items oi WHERE order_id = $1 ORDER BY orden`, p.ID)
	if err != nil {
		return nil, err
	}
	if p.Items, err = pgx.CollectRows(filas, pgx.RowToStructByPos[RenglonDelPedido]); err != nil {
		return nil, err
	}
	filas, err = s.pool.Query(ctx, `SELECT h.id, h.estado::text, h.nota, `+entregadoConLaFirma+` AS cuando FROM order_status_history h
		WHERE h.order_id = $1 ORDER BY cuando DESC, h.created_at DESC`, p.ID)
	if err != nil {
		return nil, err
	}
	if p.Historial, err = pgx.CollectRows(filas, pgx.RowToStructByPos[EstadoDelPedido]); err != nil {
		return nil, err
	}
	// Mientras el retiro espera la firma, «Qué fue pasando» no dice
	// «Entregado» con el pedido arriba en «Para firmar» (mes 23, M2S1-071).
	if p.Estado == "listo" || p.Estado == "por-firmar" {
		h := p.Historial[:0]
		for _, e := range p.Historial {
			if e.Estado != "entregado" {
				h = append(h, e)
			}
		}
		p.Historial = h
	}
	paraElCliente(&p)

	filas, err = s.pool.Query(ctx, `SELECT id, numero, estado::text, material_descripcion, placas, retira_el::timestamptz
		FROM cutting_orders WHERE order_id = $1 AND estado <> 'cancelado' ORDER BY created_at`, p.ID)
	if err != nil {
		return nil, err
	}
	if p.Cortes, err = pgx.CollectRows(filas, pgx.RowToStructByPos[CorteDelPedido]); err != nil {
		return nil, err
	}
	idsCola := make([]string, len(p.Cortes))
	for i := range p.Cortes {
		idsCola[i] = p.Cortes[i].ID
	}
	colaPropia, err := s.colaDe(ctx, idsCola)
	if err != nil {
		return nil, err
	}
	for i := range p.Cortes {
		if l, ok := colaPropia[p.Cortes[i].ID]; ok {
			p.Cortes[i].Cola = &l
		}
		if m := p.Cortes[i].Material; m != nil {
			o := cortes.MaterialEnOrden(*m, nil, nil)
			p.Cortes[i].Material = &o
		}
		filas, err = s.pool.Query(ctx, `SELECT largo_mm, ancho_mm, cantidad, etiqueta FROM cutting_items
			WHERE cutting_order_id = $1 ORDER BY orden`, p.Cortes[i].ID)
		if err != nil {
			return nil, err
		}
		if p.Cortes[i].Piezas, err = pgx.CollectRows(filas, pgx.RowToStructByPos[PiezaDelCorte]); err != nil {
			return nil, err
		}
	}
	filas, err = s.pool.Query(ctx, `SELECT id, tipo::text, punto_venta, numero, estado::text, total::float8
		FROM invoices WHERE order_id = $1 AND customer_id = $2 AND estado <> 'borrador' ORDER BY fecha_emision, numero`, p.ID, c.ID)
	if err != nil {
		return nil, err
	}
	if p.Facturas, err = pgx.CollectRows(filas, pgx.RowToStructByPos[FacturaDelPedido]); err != nil {
		return nil, err
	}
	filas, err = s.pool.Query(ctx, `SELECT id, numero, estado::text, total::float8
		FROM receipts WHERE order_id = $1 AND customer_id = $2 ORDER BY created_at`, p.ID, c.ID)
	if err != nil {
		return nil, err
	}
	if p.Recibos, err = pgx.CollectRows(filas, pgx.RowToStructByPos[ReciboDelPedido]); err != nil {
		return nil, err
	}
	filas, err = s.pool.Query(ctx, `SELECT id, tipo::text, monto::float8, detalle, created_at FROM account_movements
		WHERE customer_id = $1 AND referencia = $2 AND tipo IN ('nota_credito', 'nota_debito', 'ajuste') ORDER BY created_at`, c.ID, p.Numero)
	if err != nil {
		return nil, err
	}
	if p.Ajustes, err = pgx.CollectRows(filas, pgx.RowToStructByPos[AjusteDelPedido]); err != nil {
		return nil, err
	}
	for i := range p.Ajustes {
		p.Ajustes[i].Detalle = cobros.DetalleParaElCliente(p.Ajustes[i].Detalle)
	}
	filas, err = s.pool.Query(ctx, `SELECT di.order_item_id::text, sum(di.cantidad)::float8, sum(di.importe)::float8
		FROM devolucion_items di JOIN devoluciones d ON d.id = di.devolucion_id
		WHERE d.order_id = $1 AND di.order_item_id IS NOT NULL GROUP BY di.order_item_id`, p.ID)
	if err != nil {
		return nil, err
	}
	if p.Devuelto, err = pgx.CollectRows(filas, pgx.RowToStructByPos[DevueltoDelRenglon]); err != nil {
		return nil, err
	}
	if err := s.pool.QueryRow(ctx, `SELECT coalesce(sum(importe), 0)::float8 FROM devoluciones WHERE order_id = $1`, p.ID).
		Scan(&p.Devoluciones); err != nil {
		return nil, err
	}
	var revision float64
	if err := s.pool.QueryRow(ctx, `SELECT coalesce(sum(monto), 0)::float8 FROM payments
		WHERE order_id = $1 AND estado = 'en_revision'`, p.ID).Scan(&revision); err != nil {
		return nil, err
	}
	if revision > 0 {
		p.EnRevision = &revision
	}
	if c.cuenta != nil && !c.Titular {
		p.PublicToken = ""
	}
	if !c.Puede(auth.VerPrecios) {
		// Sigue el pedido sin ver cuánto sale (auth.Permisos.Precios).
		cero := "0"
		p.Subtotal, p.Total, p.Descuento, p.DescuentoMotivo, p.EnRevision, p.Devoluciones = cero, cero, 0, nil, nil, 0
		if p.CostoEnvio != nil {
			p.CostoEnvio = &cero
		}
		for i := range p.Items {
			p.Items[i].PrecioUnitario, p.Items[i].Subtotal = cero, cero
		}
		for i := range p.Devuelto {
			p.Devuelto[i].Importe = 0
		}
	}
	if !c.Puede(auth.VerCuenta) {
		// Los comprobantes y la deuda son de la cuenta (personas.go).
		p.Facturas, p.Recibos, p.Ajustes = []FacturaDelPedido{}, []ReciboDelPedido{}, []AjusteDelPedido{}
	} else if p.MedioPago != nil && *p.MedioPago == "cuenta_corriente" {
		debe, neto, err := s.pendientesDeLaCuenta(ctx, c)
		if err != nil {
			return nil, err
		}
		if v, ok := debe[p.Numero]; ok {
			n := neto[p.Numero]
			p.DebeEnCuenta, p.CuestaEnCuenta = &v, &n
		}
	}
	return &p, nil
}

// paraElCliente saca lo que escribió la casa para la casa.
//
// Las notas del pedido las escribe el vendedor («Pidió por WhatsApp», «ojo,
// paga tarde») y la anulación les suma su motivo, que puede nombrar a otro
// cliente. El portal las mostraba como «Tu nota» (H084, H310, H386). Quedan
// solo las de un pedido hecho en la tienda, que escribió el cliente, sin lo
// que agregó la anulación; y del historial, los estados y las fechas.
func paraElCliente(p *PedidoPropio) {
	if p.origen != "tienda" {
		p.Notas = nil
	} else if p.Notas != nil {
		var propias []string
		for _, l := range strings.Split(*p.Notas, "\n") {
			if strings.HasPrefix(l, "Anulada: ") || l == "La mercadería no volvió." {
				continue
			}
			propias = append(propias, l)
		}
		t := strings.TrimSpace(strings.Join(propias, "\n"))
		p.Notas = nil
		if t != "" {
			p.Notas = &t
		}
	}
	for i := range p.Historial {
		p.Historial[i].Nota = nil
	}
}

// facturaPedida es el renglón de la factura que pidió a un CUIT, o nil.
func (s *Servicio) facturaPedida(ctx context.Context, pedido string) (*string, error) {
	var f fiscal.FacturaPedida
	err := s.pool.QueryRow(ctx, `SELECT coalesce(factura_condicion_iva::text, ''), coalesce(factura_cuit, ''),
		coalesce(factura_razon_social, '') FROM orders WHERE id = $1`, pedido).Scan(&f.Condicion, &f.Cuit, &f.RazonSocial)
	if err != nil || !f.ConCuit() {
		if errors.Is(err, pgx.ErrNoRows) {
			err = nil
		}
		return nil, err
	}
	letra, err := reglas.LetraPara(ctx, s.pool, f.Condicion)
	if err != nil {
		return nil, err
	}
	r := f.Rotulo(letra)
	return &r, nil
}
