package pagos

import (
	"context"
	"crypto/subtle"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/jsmath"
	"mjbj/internal/plataforma"
	"mjbj/internal/reportes"
	"mjbj/internal/roles"
	"mjbj/internal/ventas/fragmentos"
)

// --- lib/dal/pagos.ts ---

// CobroDelPedido es el último intento de cobro de un pedido.
type CobroDelPedido struct {
	ID             string    `json:"id"`
	Estado         string    `json:"estado"`
	Proveedor      string    `json:"proveedor"`
	Monto          float64   `json:"monto"`
	ComprobanteURL *string   `json:"comprobanteUrl"`
	MotivoRechazo  *string   `json:"motivoRechazo"`
	CreatedAt      time.Time `json:"createdAt"`
}

// PedidoAutorizado es pedidoAutorizado (lib/dal/seguimiento.ts): el pedido
// solo si quien pregunta puede tocarlo (el token, el dueño con sesión o el
// personal). nil también si no existe: no se distingue.
type PedidoAutorizado struct {
	ID         string
	Numero     string
	CustomerID *string
	Total      float64
	EstadoPago string
}

// Autorizado lee el pedido por número y decide: para mirar su cobro. Una
// persona de la cuenta lo ve (auth/cuenta.go); para pagar está paraPagar.
func (s *Servicio) Autorizado(ctx context.Context, numero, token string, ses *auth.Sesion) (*PedidoAutorizado, error) {
	return s.autorizado(ctx, numero, token, ses, auth.NadaEnEspecial)
}

// paraPagar es Autorizado para pagar: con el link del pedido, o con una
// sesión que tenga permiso de pagar en la cuenta del pedido.
func (s *Servicio) paraPagar(ctx context.Context, numero, token string, ses *auth.Sesion) (*PedidoAutorizado, error) {
	return s.autorizado(ctx, numero, token, ses, auth.Pagar)
}

func (s *Servicio) autorizado(ctx context.Context, numero, token string, ses *auth.Sesion, permiso func(auth.Permisos) bool) (*PedidoAutorizado, error) {
	var p PedidoAutorizado
	var publico string
	var total jsmath.Num
	err := s.pool.QueryRow(ctx, `SELECT id, numero, public_token, customer_id, total, estado_pago::text FROM orders WHERE numero = $1 LIMIT 1`,
		numero).Scan(&p.ID, &p.Numero, &publico, &p.CustomerID, &total, &p.EstadoPago)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p.Total = float64(total)
	if token != "" && subtle.ConstantTimeCompare([]byte(token), []byte(publico)) == 1 {
		return &p, nil
	}
	if ses == nil {
		return nil, nil
	}
	if ses.EsStaff() {
		if !ses.Tiene(roles.QuienEntra("/admin/pedidos")...) {
			return nil, nil
		}
		return &p, nil
	}
	cuenta, err := auth.ClienteDeLaSesion(ctx, s.pool, ses, permiso)
	if err != nil || cuenta == nil {
		return nil, err
	}
	cliente := *cuenta
	if p.CustomerID == nil || *p.CustomerID != cliente {
		return nil, nil
	}
	return &p, nil
}

// CobroDePedido es cobroDelPedido, para la página de seguimiento: con el
// mismo permiso que esa página (token, dueño o personal).
func (s *Servicio) CobroDePedido(ctx context.Context, numero, token string, ses *auth.Sesion) (*CobroDelPedido, bool, error) {
	return s.CobroDePedidoAlVolver(ctx, numero, token, ses, "")
}

// CobroDePedidoAlVolver es CobroDePedido con el pago que trae la vuelta de
// Mercado Pago (payment_id en la dirección de regreso): si el cobro sigue
// abierto, se lo consulta a Mercado Pago y se acredita como si hubiera
// llegado el aviso (recorrido de la compra web, 31/12/2026). Sin esto, un
// aviso que no llegaba dejaba el pedido sin pagar con la plata cobrada, y
// «Reconsultar» del panel no tenía qué consultar (el id de Mercado Pago lo
// trae el aviso), así que el pedido vencía y se cancelaba solo.
func (s *Servicio) CobroDePedidoAlVolver(ctx context.Context, numero, token string, ses *auth.Sesion, pagoRemoto string) (*CobroDelPedido, bool, error) {
	p, err := s.Autorizado(ctx, numero, token, ses)
	if err != nil || p == nil {
		return nil, false, err
	}
	if pagoRemoto != "" {
		s.consultarAlVolver(ctx, p.ID, pagoRemoto)
	}
	var c CobroDelPedido
	var monto jsmath.Num
	err = s.pool.QueryRow(ctx, `
		SELECT id, estado::text, proveedor::text, monto, comprobante_url, motivo_rechazo, created_at
		FROM payments WHERE order_id = $1 ORDER BY created_at DESC LIMIT 1`, p.ID).
		Scan(&c.ID, &c.Estado, &c.Proveedor, &monto, &c.ComprobanteURL, &c.MotivoRechazo, &c.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, true, nil
	}
	if err != nil {
		return nil, true, err
	}
	c.Monto = float64(monto)
	// Lo ve quien compra: el código de Mercado Pago, en castellano.
	c.MotivoRechazo = MotivoParaElCliente(c.MotivoRechazo)
	return &c, true, nil
}

// CobroSimulado es lo que muestra la pantalla de demostración.
type CobroSimulado struct {
	ID       string  `json:"id"`
	Monto    float64 `json:"monto"`
	Estado   string  `json:"estado"`
	Tipo     string  `json:"tipo"`
	Concepto string  `json:"concepto"`
	VolverA  string  `json:"volverA"`
}

// Simulado es cobroSimulado: **solo cobros del proveedor demo** (si no, la
// pantalla aprobaría a mano un cobro real).
func (s *Servicio) Simulado(ctx context.Context, pagoID string) (*CobroSimulado, error) {
	if !plataforma.UUIDValido(pagoID) {
		return nil, nil
	}
	var c CobroSimulado
	var monto jsmath.Num
	var proveedor string
	var numero, token, cliente, evento, slug *string
	err := s.pool.QueryRow(ctx, `
		SELECT p.id, p.monto, p.estado::text, p.tipo::text, p.proveedor::text, o.numero, o.public_token, c.nombre, e.titulo, e.slug
		FROM payments p
		LEFT JOIN orders o ON o.id = p.order_id
		LEFT JOIN customers c ON c.id = p.customer_id
		LEFT JOIN event_registrations r ON r.payment_id = p.id
		LEFT JOIN events e ON e.id = r.event_id
		WHERE p.id = $1 LIMIT 1`, pagoID).Scan(&c.ID, &monto, &c.Estado, &c.Tipo, &proveedor, &numero, &token, &cliente, &evento, &slug)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && proveedor != "demo") {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	c.Monto = float64(monto)
	switch {
	case numero != nil:
		c.Concepto, c.VolverA = "Pedido "+*numero, EnlaceDeSeguimiento(*numero, *token)
	case evento != nil:
		c.Concepto = *evento
	default:
		c.Concepto = "Cuenta corriente"
		if cliente != nil && *cliente != "" {
			c.Concepto += " · " + *cliente
		}
	}
	if numero == nil {
		if slug != nil && *slug != "" {
			c.VolverA = "/eventos/" + *slug
		} else {
			c.VolverA = "/mi-cuenta/cuenta-corriente"
		}
	}
	return &c, nil
}

// DatosParaTransferir son los datos bancarios; nil si no se cargaron.
type DatosParaTransferir struct {
	Banco         string  `json:"banco"`
	Titular       string  `json:"titular"`
	Cuit          string  `json:"cuit"`
	Cbu           string  `json:"cbu"`
	Alias         string  `json:"alias"`
	Instrucciones *string `json:"instrucciones"`
}

func (s *Servicio) datosBancarios(ctx context.Context) (*DatosParaTransferir, *string, error) {
	var d DatosParaTransferir
	var id string
	err := s.pool.QueryRow(ctx, `SELECT id, banco, titular, cuit, cbu, alias, instrucciones FROM datos_bancarios LIMIT 1`).
		Scan(&id, &d.Banco, &d.Titular, &d.Cuit, &d.Cbu, &d.Alias, &d.Instrucciones)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	return &d, &id, nil
}

// --- lib/dal/admin/pagos.ts ---

// PagoListado es una fila de la conciliación.
type PagoListado struct {
	ID                 string     `json:"id"`
	Tipo               string     `json:"tipo"`
	Proveedor          string     `json:"proveedor"`
	Estado             string     `json:"estado"`
	Monto              float64    `json:"monto"`
	Medio              *string    `json:"medio"`
	ComprobanteURL     *string    `json:"comprobanteUrl"`
	MotivoRechazo      *string    `json:"motivoRechazo"`
	ProveedorPaymentID *string    `json:"proveedorPaymentId"`
	NumeroPedido       *string    `json:"numeroPedido"`
	OrderID            *string    `json:"orderId"`
	Cliente            *string    `json:"cliente"`
	CustomerID         *string    `json:"customerId"`
	CreatedAt          time.Time  `json:"createdAt"`
	AcreditadoAt       *time.Time `json:"acreditadoAt"`
	// Lo que hace falta para decidir uno a verificar (mes simulado, H375):
	// lo que debe hoy el cliente y si es el mismo aviso que otro (mismo
	// cliente o pedido, mismo importe, a menos de diez minutos). El aviso de
	// un pedido que no va a la cuenta lleva lo que falta cobrar del pedido:
	// con la cuenta decía «Sin deuda» de un pedido sin cobrar, y empujaba a
	// rechazarlo (mes simulado, tercera prueba).
	SaldoCliente *float64 `json:"saldoCliente"`
	Duplicado    bool     `json:"duplicado"`
	// PedidoCancelado: el pago es de un pedido que se canceló (el aviso que
	// llegó tarde, casos 37): no se acredita, se devuelve.
	PedidoCancelado bool `json:"pedidoCancelado"`
	// El comprobante que llegó por WhatsApp y cargó alguien de la bandeja
	// (01100): la conversación de donde salió y quién lo cargó.
	ConversacionWhatsapp *string `json:"conversacionWhatsapp,omitempty"`
	CargadoPor           *string `json:"cargadoPor,omitempty"`
}

// Listar es listarPagos: los últimos 300, del período.
func (s *Servicio) Listar(ctx context.Context, estado string, desde *time.Time) ([]PagoListado, error) {
	var e *string
	if estado != "" {
		e = &estado
	}
	filas, err := s.pool.Query(ctx, `
		SELECT p.id, p.tipo::text, p.proveedor::text, p.estado::text, p.monto::float8, p.medio, p.comprobante_url, p.motivo_rechazo,
		       p.proveedor_payment_id, o.numero, p.order_id, c.nombre, p.customer_id, p.created_at, p.acreditado_at,
		       CASE WHEN p.estado = 'en_revision' AND p.order_id IS NOT NULL AND o.estado = 'cancelado' THEN NULL
		       WHEN p.estado = 'en_revision' AND p.order_id IS NOT NULL AND o.medio_pago IS DISTINCT FROM 'cuenta_corriente' THEN
		         greatest(`+fragmentos.ACobrarDelPedido+` - `+fragmentos.CobradoDelPedido+`, 0)::float8
		       WHEN p.estado = 'en_revision' AND p.customer_id IS NOT NULL THEN
		         (SELECT coalesce(sum(m.monto), 0)::float8 FROM account_movements m WHERE m.customer_id = p.customer_id) END,
		       p.estado = 'en_revision' AND EXISTS (SELECT 1 FROM payments q WHERE q.id <> p.id AND q.estado IN ('en_revision', 'aprobado')
		         AND q.monto = p.monto AND (q.customer_id = p.customer_id OR q.order_id = p.order_id)
		         AND q.created_at BETWEEN p.created_at - interval '10 minutes' AND p.created_at + interval '10 minutes'
		         AND (q.created_at, q.id) < (p.created_at, p.id)),
		       coalesce(o.estado = 'cancelado', false),
		       wm.conversacion_id::text, CASE WHEN wm.id IS NOT NULL THEN u.name END
		FROM payments p
		LEFT JOIN orders o ON o.id = p.order_id
		LEFT JOIN customers c ON c.id = p.customer_id
		LEFT JOIN whatsapp_mensajes wm ON wm.id = p.whatsapp_mensaje_id
		LEFT JOIN "user" u ON u.id = p.created_by_user_id
		WHERE ($1::text IS NULL OR p.estado::text = $1) AND ($2::timestamptz IS NULL OR p.created_at >= $2)
		ORDER BY p.created_at DESC LIMIT 300`, e, desde)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(filas, func(r pgx.CollectableRow) (PagoListado, error) {
		var p PagoListado
		err := r.Scan(&p.ID, &p.Tipo, &p.Proveedor, &p.Estado, &p.Monto, &p.Medio, &p.ComprobanteURL, &p.MotivoRechazo,
			&p.ProveedorPaymentID, &p.NumeroPedido, &p.OrderID, &p.Cliente, &p.CustomerID, &p.CreatedAt, &p.AcreditadoAt,
			&p.SaldoCliente, &p.Duplicado, &p.PedidoCancelado, &p.ConversacionWhatsapp, &p.CargadoPor)
		if p.ComprobanteURL != nil {
			u := URLDelComprobante(p.ID)
			p.ComprobanteURL = &u
		}
		return p, err
	})
}

// ResumenPagos son los números de arriba de la conciliación.
type ResumenPagos struct {
	AcreditadoMes   float64 `json:"acreditadoMes"`
	CantidadMes     int     `json:"cantidadMes"`
	EnRevision      int     `json:"enRevision"`
	MontoEnRevision float64 `json:"montoEnRevision"`
	RechazadosMes   int     `json:"rechazadosMes"`
	EnVivo          bool    `json:"enVivo"`
	AvisosConError  int     `json:"avisosConError"`
}

// Resumen es resumenPagos: «en revisión» sin corte de fecha (es lo trabado
// ahora).
func (s *Servicio) Resumen(ctx context.Context, p reportes.Periodo) (ResumenPagos, error) {
	r := ResumenPagos{EnVivo: s.EnVivo()}
	err := s.pool.QueryRow(ctx, `
		SELECT coalesce(sum(monto) FILTER (WHERE estado = 'aprobado' AND ($1::timestamptz IS NULL OR acreditado_at >= $1)
		                                    AND ($2::timestamptz IS NULL OR acreditado_at < $2)), 0)::float8,
		       (count(*) FILTER (WHERE estado = 'aprobado' AND ($1::timestamptz IS NULL OR acreditado_at >= $1)
		                          AND ($2::timestamptz IS NULL OR acreditado_at < $2)))::int,
		       coalesce(sum(monto) FILTER (WHERE estado = 'en_revision'), 0)::float8,
		       (count(*) FILTER (WHERE estado = 'en_revision'))::int,
		       (count(*) FILTER (WHERE estado = 'rechazado' AND ($1::timestamptz IS NULL OR created_at >= $1)
		                          AND ($2::timestamptz IS NULL OR created_at < $2)))::int
		FROM payments`, p.Desde, p.Hasta).Scan(&r.AcreditadoMes, &r.CantidadMes, &r.MontoEnRevision, &r.EnRevision, &r.RechazadosMes)
	if err != nil {
		return r, err
	}
	err = s.pool.QueryRow(ctx, `
		SELECT count(*)::int FROM payment_events WHERE error IS NOT NULL
		  AND ($1::timestamptz IS NULL OR created_at >= $1) AND ($2::timestamptz IS NULL OR created_at < $2)`, p.Desde, p.Hasta).
		Scan(&r.AvisosConError)
	return r, err
}

// AvisoListado es un aviso recibido.
type AvisoListado struct {
	ID          string     `json:"id"`
	Proveedor   string     `json:"proveedor"`
	EventoID    string     `json:"eventoId"`
	Tipo        *string    `json:"tipo"`
	FirmaValida *string    `json:"firmaValida"`
	Error       *string    `json:"error"`
	ProcesadoAt *time.Time `json:"procesadoAt"`
	CreatedAt   time.Time  `json:"createdAt"`
}

// Avisos son los últimos avisos.
func (s *Servicio) Avisos(ctx context.Context, limite int) ([]AvisoListado, error) {
	filas, err := s.pool.Query(ctx, `
		SELECT id, proveedor::text, evento_id, tipo, firma_valida, error, procesado_at, created_at
		FROM payment_events ORDER BY created_at DESC LIMIT $1`, limite)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(filas, func(r pgx.CollectableRow) (AvisoListado, error) {
		var a AvisoListado
		return a, r.Scan(&a.ID, &a.Proveedor, &a.EventoID, &a.Tipo, &a.FirmaValida, &a.Error, &a.ProcesadoAt, &a.CreatedAt)
	})
}

// consultarAlVolver consulta el pago que trajo la vuelta de Mercado Pago y lo
// acredita si es de un cobro abierto de este pedido. El id llega en la
// dirección, así que vale solo si Mercado Pago dice que el pago es de un
// cobro nuestro del pedido (external_reference): un id ajeno no toca nada.
// No falla: lo que no se pudo queda para el aviso o para «Reconsultar».
func (s *Servicio) consultarAlVolver(ctx context.Context, pedido, pagoRemoto string) {
	if len(pagoRemoto) > 30 || strings.Trim(pagoRemoto, "0123456789") != "" {
		return
	}
	// Solo mientras no llegó ningún aviso (iniciado): con uno pendiente
	// (Rapipago) el próximo aviso trae el cambio, y la página pendiente se
	// recarga sola cada 30 segundos con esta misma dirección.
	var abierto bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM payments WHERE order_id = $1 AND proveedor = 'mercado_pago'
		AND estado = 'iniciado')`, pedido).Scan(&abierto); err != nil || !abierto {
		return
	}
	prov := s.porNombre("mercado_pago")
	if prov == nil {
		return
	}
	remoto, err := prov.ConsultarPago(ctx, pagoRemoto)
	if err != nil || remoto == nil || remoto.Referencia == nil || !plataforma.UUIDValido(*remoto.Referencia) {
		if err != nil {
			s.log.Warn("pagos: no se pudo consultar el pago de la vuelta", "pedido", pedido, "error", err)
		}
		return
	}
	var pago string
	if err := s.pool.QueryRow(ctx, `SELECT id FROM payments WHERE id = $1 AND order_id = $2 AND proveedor = 'mercado_pago'`,
		*remoto.Referencia, pedido).Scan(&pago); err != nil {
		return
	}
	if _, err := s.Acreditar(ctx, pago, remoto); err != nil {
		s.log.Warn("pagos: no se pudo acreditar el pago de la vuelta", "pedido", pedido, "pago", pago, "error", err)
	}
}
