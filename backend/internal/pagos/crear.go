package pagos

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/jsmath"
	"mjbj/internal/plataforma"
)

func jsonDe(v any) ([]byte, error) { return json.Marshal(v) }

func parsearURL(crudo string) (url.Values, error) {
	u, err := url.Parse(crudo)
	if err != nil {
		return nil, err
	}
	return u.Query(), nil
}

// EnlaceDeSeguimiento es enlaceDeSeguimiento (lib/seguimiento.ts).
func EnlaceDeSeguimiento(numero, token string) string {
	return "/pedido/" + encodeURIComponent(numero) + "?t=" + token
}

// encodeURIComponent de JS.
func encodeURIComponent(s string) string {
	const sinEscapar = "-_.!~*'()"
	var b []byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || indexByte(sinEscapar, c) {
			b = append(b, c)
			continue
		}
		b = append(b, '%', "0123456789ABCDEF"[c>>4], "0123456789ABCDEF"[c&15])
	}
	return string(b)
}

func indexByte(s string, c byte) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return true
		}
	}
	return false
}

// CobroAbierto es a dónde mandar a pagar.
type CobroAbierto struct {
	PagoID  string `json:"pagoId"`
	URLPago string `json:"urlPago"`
	Real    bool   `json:"real"`
}

// abrir crea la fila de payments **antes** de pedirle nada al proveedor (su
// id es la referencia que vuelve en el aviso) y guarda la preferencia.
func (s *Servicio) abrir(ctx context.Context, insertar func(prov string) (string, error), sol func(id string) SolicitudPreferencia) (*CobroAbierto, error) {
	prov := s.elegido()
	if prov == nil {
		// Antes de insertar la fila: un cobro sin proveedor no se abre.
		return nil, sinPagoOnline()
	}
	if s.Proveedor != nil {
		if p := s.Proveedor(prov.Nombre()); p != nil {
			prov = p
		}
	}
	id, err := insertar(prov.Nombre())
	if err != nil {
		return nil, err
	}
	pref, err := prov.CrearPreferencia(ctx, sol(id))
	if err != nil {
		return nil, err
	}
	if _, err := s.pool.Exec(ctx, `UPDATE payments SET preferencia_id = $2, updated_at = now() WHERE id = $1`, id, pref.ID); err != nil {
		return nil, err
	}
	return &CobroAbierto{PagoID: id, URLPago: pref.URL, Real: prov.Real()}, nil
}

// IniciarPagoDePedido es iniciarPagoDePedido: el checkout de un pedido.
func (s *Servicio) IniciarPagoDePedido(ctx context.Context, pedido string, usuario *string) (*CobroAbierto, error) {
	var numero, token, estadoPago, estado string
	var total jsmath.Num
	var cliente, nombre, email *string
	var vence *time.Time
	// El plazo del pedido de la tienda que vence sin pagar
	// (pedidos.candidatosAVencer): el link de Mercado Pago vence con él. Lo
	// que cargó el personal, lo mayorista y lo que no es de la tienda no
	// vence (la tienda encendida, 26/12/2026).
	err := s.pool.QueryRow(ctx, `
		SELECT o.numero, o.public_token, o.total, o.estado_pago::text, o.estado::text, o.customer_id, o.contacto_nombre, o.contacto_email,
		       CASE WHEN o.origen = 'tienda' AND NOT o.mayorista AND $2 > 0
		              AND NOT EXISTS (SELECT 1 FROM profiles pr WHERE pr.user_id = o.created_by_user_id AND pr.role = 'staff')
		            THEN o.created_at + make_interval(hours => $2) END
		FROM orders o WHERE o.id = $1`, pedido, s.cfg.VencenHoras).Scan(&numero, &token, &total, &estadoPago, &estado, &cliente, &nombre, &email, &vence)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fallo("El pedido no existe.")
	}
	if err != nil {
		return nil, err
	}
	if estadoPago == "pagado" {
		return nil, fallo("Este pedido ya está pagado.")
	}
	// Vencido o cancelado: un pago ahora no tiene a dónde ir y habría que
	// devolverlo (la tienda encendida, 26/12/2026).
	if estado == "cancelado" {
		return nil, fallo(MsjPedidoCancelado)
	}
	// Faltando menos de un cuarto de hora no se pone plazo: Mercado Pago
	// rechaza uno que ya pasó, y el pedido vence en la próxima vuelta del
	// worker.
	if vence != nil && vence.Before(s.ahora().Add(15*time.Minute)) {
		vence = nil
	}
	monto := float64(total)
	if !(monto > 0) {
		return nil, fallo("El pedido no tiene importe a cobrar.")
	}
	filas, err := s.pool.Query(ctx, `SELECT descripcion, cantidad::float8, precio_unitario::float8 FROM order_items WHERE order_id = $1`, pedido)
	if err != nil {
		return nil, err
	}
	lineas, err := pgx.CollectRows(filas, func(r pgx.CollectableRow) (ItemPreferencia, error) {
		var i ItemPreferencia
		return i, r.Scan(&i.Titulo, &i.Cantidad, &i.PrecioUnitario)
	})
	if err != nil {
		return nil, err
	}
	if len(lineas) == 0 {
		lineas = []ItemPreferencia{{Titulo: "Pedido " + numero, Cantidad: 1, PrecioUnitario: monto}}
	}
	return s.abrir(ctx, func(prov string) (string, error) {
		var id string
		err := s.pool.QueryRow(ctx, `
			INSERT INTO payments (order_id, customer_id, tipo, proveedor, monto, estado, created_by_user_id, persona_user_id)
			VALUES ($1, $2, 'pedido', $3::proveedor_pago, $4::numeric, 'iniciado', $5, `+PersonaSQL("$2", "$5")+`) RETURNING id`,
			pedido, cliente, prov, jsmath.Fijo2(monto), usuario).Scan(&id)
		return id, err
	}, func(id string) SolicitudPreferencia {
		return SolicitudPreferencia{
			Referencia: id, Descripcion: "Pedido " + numero, Monto: monto, Items: lineas,
			Pagador: &Pagador{Nombre: nombre, Email: email},
			// Con token: quien vuelve de Mercado Pago puede no tener sesión.
			URLRetorno: s.cfg.URLBase() + EnlaceDeSeguimiento(numero, token), URLWebhook: s.cfg.URLWebhook(),
			Vence: vence,
		}
	})
}

// MsjPedidoCancelado: el pedido venció o se canceló antes de pagarlo.
const MsjPedidoCancelado = "Este pedido ya no está vigente: venció o se canceló. Armalo de nuevo desde el catálogo o escribinos por WhatsApp."

// IniciarPagoDeInscripcion es iniciarPagoDeInscripcion: la inscripción ya
// está reservada (ocupa lugar) y se confirma cuando se acredita el pago.
func (s *Servicio) IniciarPagoDeInscripcion(ctx context.Context, inscripcion string, usuario *string) (*CobroAbierto, error) {
	if !plataforma.UUIDValido(inscripcion) {
		return nil, fallo("La inscripción no existe.")
	}
	var estado, evento, slug string
	var nombre, email string
	var cliente *string
	var precio *jsmath.Num
	err := s.pool.QueryRow(ctx, `
		SELECT r.nombre, r.email, r.customer_id, r.estado::text, e.titulo, e.slug, e.precio
		FROM event_registrations r JOIN events e ON e.id = r.event_id WHERE r.id = $1`, inscripcion).
		Scan(&nombre, &email, &cliente, &estado, &evento, &slug, &precio)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fallo("La inscripción no existe.")
	}
	if err != nil {
		return nil, err
	}
	if estado == "confirmada" {
		return nil, fallo("Esta inscripción ya está paga.")
	}
	monto := 0.0
	if precio != nil {
		monto = float64(*precio)
	}
	if !(monto > 0) {
		return nil, fallo("Este evento no tiene costo.")
	}
	return s.abrir(ctx, func(prov string) (string, error) {
		var id string
		err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			if err := tx.QueryRow(ctx, `
				INSERT INTO payments (customer_id, tipo, proveedor, monto, estado, created_by_user_id)
				VALUES ($1, 'inscripcion', $2::proveedor_pago, $3::numeric, 'iniciado', $4) RETURNING id`,
				cliente, prov, jsmath.Fijo2(monto), usuario).Scan(&id); err != nil {
				return err
			}
			// La inscripción guarda el pago antes de mandar a nadie a pagar.
			_, err := tx.Exec(ctx, `UPDATE event_registrations SET payment_id = $2, updated_at = now() WHERE id = $1`, inscripcion, id)
			return err
		})
		return id, err
	}, func(id string) SolicitudPreferencia {
		return SolicitudPreferencia{
			Referencia: id, Descripcion: evento, Monto: monto,
			Items:      []ItemPreferencia{{Titulo: evento, Cantidad: 1, PrecioUnitario: monto}},
			Pagador:    &Pagador{Nombre: &nombre, Email: &email},
			URLRetorno: s.cfg.URLBase() + "/eventos/" + slug, URLWebhook: s.cfg.URLWebhook(),
		}
	})
}
