package notificaciones

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/avisos"
	"mjbj/internal/email"
	"mjbj/internal/entregas"
	"mjbj/internal/fiscal"
	"mjbj/internal/formato"
	"mjbj/internal/jsmath"
	"mjbj/internal/pdf"
	"mjbj/internal/pedidos"
	"mjbj/internal/push"
	"mjbj/internal/reglas"
	"mjbj/internal/whatsapp"
)

// Los avisos de pedidos, pagos, presupuestos y entregas
// (lib/notificaciones/{avisos,presupuestos,entregas}.ts). Los encola Go en
// la misma transacción que confirma (la compra, el avance del pedido, el
// pago acreditado, el presupuesto pedido o enviado, el remito preparado o firmado) y
// los atiende el worker: lo que antes hacía Next en el after() de la acción.

// medios son los nombres de MEDIOS de lib/notificaciones/avisos.ts (el
// débito no estaba: sale «A coordinar», como en el TS).
var medios = map[string]string{
	"mercado_pago":     "Mercado Pago",
	"transferencia":    "Transferencia",
	"efectivo":         "Efectivo",
	"cuenta_corriente": "Cuenta corriente",
	"cheque":           "Cheque",
}

// medioLegible es el medio de un pago como lo lee el cliente. El aviso de
// pago acreditado mandaba la clave de la base: «Medio: mercado_pago».
func medioLegible(m string) string {
	if l, ok := medios[m]; ok {
		return l
	}
	// Los de Mercado Pago (payment_type_id / payment_method_id).
	switch m {
	case "debito", "debit_card", "prepaid_card":
		return "Débito"
	case "credito", "credit_card":
		return "Crédito"
	case "account_money", "digital_wallet", "digital_currency":
		return "Mercado Pago"
	case "bank_transfer":
		return "Transferencia"
	case "ticket", "atm":
		return "Efectivo"
	}
	m = strings.TrimSpace(strings.ReplaceAll(m, "_", " "))
	if m == "" {
		return ""
	}
	return strings.ToUpper(m[:1]) + m[1:]
}

func vacio(p *string) bool { return p == nil || *p == "" }

func (s *Servicio) alPanel(ctx context.Context, a push.Aviso) {
	if s.panel != nil {
		s.panel.Avisar(ctx, a)
	}
}

// PedidoRecibido es notificarPedidoRecibido: el aviso al panel (sale
// aunque el comprador no haya dejado correo), el WhatsApp y el acuse por
// correo con el detalle.
func (s *Servicio) PedidoRecibido(ctx context.Context, id string) error {
	var numero, token, nombre, total, tipoEntrega string
	var correo, zona, medio *string
	var pedida fiscal.FacturaPedida
	err := s.pool.QueryRow(ctx, `SELECT numero, public_token::text, contacto_nombre, contacto_email, total::text, tipo_entrega::text,
		zona_envio, medio_pago::text, coalesce(factura_condicion_iva::text, ''), coalesce(factura_cuit, ''),
		coalesce(factura_razon_social, '') FROM orders WHERE id = $1`, id).
		Scan(&numero, &token, &nombre, &correo, &total, &tipoEntrega, &zona, &medio, &pedida.Condicion, &pedida.Cuit, &pedida.RazonSocial)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	// Primero al negocio: es el que tiene que salir a preparar el pedido.
	cuerpo := nombre + " · " + formato.Importe(jsmath.Numero(total)) + " · retira"
	if tipoEntrega == "envio" {
		cuerpo = nombre + " · " + formato.Importe(jsmath.Numero(total)) + " · con envío"
	}
	s.alPanel(ctx, push.Aviso{Titulo: "Venta nueva · " + numero, Cuerpo: cuerpo, URL: "/admin/pedidos/" + id, Etiqueta: "venta_ecommerce"})
	s.wa.AvisarCambioDePedido(ctx, id, "pedido_recibido")
	if vacio(correo) {
		return nil
	}
	filas, err := s.pool.Query(ctx, `SELECT descripcion, cantidad::text, unidad, subtotal::text FROM order_items WHERE order_id = $1 ORDER BY orden`, id)
	if err != nil {
		return err
	}
	var lineas []email.LineaCorreo
	for filas.Next() {
		var desc, cant, unidad, sub string
		if err := filas.Scan(&desc, &cant, &unidad, &sub); err != nil {
			filas.Close()
			return err
		}
		lineas = append(lineas, avisos.LineaDeCorreo(desc, jsmath.Numero(cant), &unidad, &sub))
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return err
	}
	entrega := "Envío"
	if tipoEntrega == "retiro" {
		entrega = "Retiro en sucursal"
	} else if !vacio(zona) {
		entrega += " · " + *zona
	}
	medioPago := "A coordinar"
	if medio != nil {
		if m, ok := medios[*medio]; ok {
			medioPago = m
		}
	}
	// La factura que pidió a un CUIT, con la letra que va a salir.
	factura := ""
	if pedida.ConCuit() {
		letra, err := reglas.LetraPara(ctx, s.pool, pedida.Condicion)
		if err != nil {
			return err
		}
		factura = pedida.Rotulo(letra)
	}
	s.correo.Despachar(ctx, avisos.Despacho{
		Evento: "pedido_recibido", Para: *correo, EntidadTipo: "order", EntidadID: id, Referencia: numero,
		Correo: avisos.PedidoRecibido(s.sitio, primerNombre(nombre), numero, token, jsmath.Numero(total), entrega, medioPago, factura, lineas),
	})
	return nil
}

// ordenDelPedido es el orden de los estados de un pedido.
var ordenDelPedido = map[string]int{"pendiente": 0, "preparando": 1, "listo": 2, "en-camino": 3, "entregado": 4, "cancelado": 5}

// PasoDe dice si un pedido en `actual` ya dejó atrás `estado`: el aviso de
// `estado` no sale (recorrido, M4-087).
func PasoDe(actual, estado string) bool {
	a, ok1 := ordenDelPedido[actual]
	e, ok2 := ordenDelPedido[estado]
	return ok1 && ok2 && a > e
}

// CambioDeEstado es avisarCambioDePedido + notificarCambioDeEstado: el
// WhatsApp y el correo de un pedido que avanzó. El evento es el estado.
func (s *Servicio) CambioDeEstado(ctx context.Context, id, estado string) error {
	// Un paso intermedio que el pedido ya dejó atrás no se avisa: sale el
	// del estado al que llegó (recorrido, M4-087). Esperan
	// entregas.EsperaDelAviso para que esto alcance.
	if estado == "preparando" || estado == "listo" {
		var actual string
		err := s.pool.QueryRow(ctx, `SELECT estado::text FROM orders WHERE id = $1`, id).Scan(&actual)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if PasoDe(actual, estado) {
			return nil
		}
	}
	// Un envío listo no se va a retirar (mes simulado 2: le decía «listo para
	// retirar» a quien esperaba el camión): el WhatsApp, que solo tiene ese
	// texto, no sale; el correo dice que sale para la entrega (M2S1-074).
	avisarPorWhatsapp := true
	if estado == "listo" {
		var envio bool
		if err := s.pool.QueryRow(ctx, `SELECT tipo_entrega = 'envio' FROM orders WHERE id = $1`, id).Scan(&envio); err == nil && envio {
			avisarPorWhatsapp = false
		}
	}
	if estado == "entregado" {
		// El retiro con el remito sin firmar todavía no está entregado: el
		// aviso sale con la firma (entregas.RegistrarFirma lo vuelve a
		// encolar). Salían juntos «Firmá el remito» y «Tu pedido fue
		// entregado» (mes simulado, M2S1-071). Y una sola vez por pedido.
		var esperaFirma, yaSalio bool
		if err := s.pool.QueryRow(ctx, `SELECT
			  EXISTS (SELECT 1 FROM deliveries WHERE order_id = $1 AND estado = 'preparada' AND tipo = 'retiro'),
			  EXISTS (SELECT 1 FROM notifications_log WHERE entidad_id = $1 AND evento = 'entregado' AND estado IN ('enviada', 'simulada'))`,
			id).Scan(&esperaFirma, &yaSalio); err != nil {
			return err
		}
		if esperaFirma || yaSalio {
			return nil
		}
	}
	// Un envío que vuelve a salir (se anuló el remito y se hizo otro) no
	// repite «Tu pedido salió para la entrega» por ningún canal: el correo
	// ya lo cuidaba y el WhatsApp salía de nuevo (mes simulado, M3S1-055).
	if estado == "en-camino" {
		var salio bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM notifications_log
			  WHERE entidad_tipo = 'order' AND entidad_id = $1 AND evento = 'en-camino' AND estado IN ('enviada', 'simulada'))`,
			id).Scan(&salio); err != nil {
			return err
		}
		if salio {
			return nil
		}
	}
	if avisarPorWhatsapp {
		s.wa.AvisarCambioDePedido(ctx, id, estado)
	}
	var numero, token, nombre, tipoEntrega string
	var correo *string
	var yaSalio bool
	err := s.pool.QueryRow(ctx, `SELECT numero, public_token::text, contacto_nombre, contacto_email, tipo_entrega::text,
		  EXISTS (SELECT 1 FROM notifications_log n WHERE n.entidad_tipo = 'order' AND n.entidad_id = o.id AND n.evento = $2
		    AND n.canal = 'email' AND n.estado IN ('enviada', 'simulada'))
		FROM orders o WHERE id = $1`, id, estado).
		Scan(&numero, &token, &nombre, &correo, &tipoEntrega, &yaSalio)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if vacio(correo) {
		return nil
	}
	// Un envío que vuelve a salir (se anuló el remito y se hizo otro) no
	// repite «Tu pedido salió para la entrega» (mes simulado, M3S1-055).
	if estado == "en-camino" && yaSalio {
		return nil
	}
	// Con el remito firmado le llega la constancia de entrega, que ya dice
	// que se entregó: «Tu pedido fue entregado» era el cuarto correo del
	// mismo minuto (recorrido, M4-087). El WhatsApp sale igual.
	if estado == "entregado" {
		var conConstancia bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM deliveries WHERE order_id = $1 AND firmado_at IS NOT NULL AND estado <> 'anulada')`,
			id).Scan(&conConstancia); err != nil {
			return err
		}
		if conConstancia {
			return nil
		}
	}
	// El que venció sin pagar no es «puede haber sido un error nuestro»: le
	// dice que venció y cómo volver a pedirlo (pedidos.VencerSinPagar).
	plantilla := estado
	if estado == "cancelado" {
		var vencido bool
		if err := s.pool.QueryRow(ctx, `SELECT vencido_at IS NOT NULL FROM orders WHERE id = $1`, id).Scan(&vencido); err != nil {
			return err
		}
		if vencido {
			plantilla = "vencido"
		}
	}
	var asunto string
	var encabezado *string
	err = s.pool.QueryRow(ctx, `SELECT asunto, encabezado FROM email_avisos WHERE evento = $1 LIMIT 1`, plantilla).Scan(&asunto, &encabezado)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	enc := ""
	if encabezado != nil {
		enc = *encabezado
	}
	donde := ""
	if estado == "listo" && tipoEntrega != "envio" && s.wa != nil {
		donde = s.wa.DondeSeRetira(ctx, id)
	}
	despacho := avisos.Despacho{
		Evento: estado, Para: *correo, EntidadTipo: "order", EntidadID: id, Referencia: numero,
		Correo: avisos.PedidoCambioDeEstado(s.sitio, primerNombre(nombre), numero, token, plantilla, asunto, enc, donde),
	}
	// El listo de un envío no es «para retirar» (M2S1-074): el asunto y el
	// texto son los del envío, salvo un encabezado escrito a mano.
	if estado == "listo" && tipoEntrega == "envio" {
		despacho.Correo = avisos.PedidoCambioDeEstado(s.sitio, primerNombre(nombre), numero, token, "listo-envio", "", enc, "")
		despacho.AsuntoPropio = true
	}
	s.correo.Despachar(ctx, despacho)
	return nil
}

// CargaResultadoDePago es lo que encola pagos al acreditar.
type CargaResultadoDePago struct {
	OrderID    *string `json:"orderId"`
	CustomerID *string `json:"customerId"`
	Tipo       string  `json:"tipo"`
	Detalle    string  `json:"detalle"`
	ReceiptID  *string `json:"receiptId"`
	// De un rechazo en la conciliación: el pago, su importe y el motivo.
	PagoID  *string  `json:"pagoId"`
	Importe *float64 `json:"importe"`
	Motivo  *string  `json:"motivo"`
}

// pagoDe es el cobro que se muestra en el correo. El TS tomaba cualquiera
// (`limit 1` sin orden): con un intento rechazado antes del aprobado, o con
// varios pagos de la cuenta, el importe y el medio podían ser de otro. Va el
// aprobado más reciente.
func (s *Servicio) pagoDe(ctx context.Context, columna, id string) (medio, monto *string, err error) {
	err = s.pool.QueryRow(ctx, `SELECT medio, monto::text FROM payments WHERE `+columna+` = $1
		ORDER BY (estado = 'aprobado') DESC, acreditado_at DESC NULLS LAST, created_at DESC LIMIT 1`, id).Scan(&medio, &monto)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, nil
	}
	return medio, monto, err
}

// ResultadoDePago es notificarResultadoDePago: el aviso de un pago
// acreditado. Una inscripción tiene su propio correo (con la fecha y el
// lugar); un pedido avisa al panel y al cliente; un pago de deuda manda el
// recibo.
func (s *Servicio) ResultadoDePago(ctx context.Context, c CargaResultadoDePago) error {
	// La transferencia de la cuenta que no se acreditó: se le avisa con el
	// motivo, como al cheque no aceptado (M2S1-053). La de un pedido, con
	// su enlace (pagoRechazado, M3S2-014).
	if c.Detalle == "rechazado" && c.OrderID == nil && c.CustomerID != nil {
		cl, err := s.cliente(ctx, *c.CustomerID)
		if err != nil || cl == nil || vacio(cl.email) {
			return err
		}
		importe, motivo := 0.0, ""
		if c.Importe != nil {
			importe = *c.Importe
		}
		if c.Motivo != nil {
			motivo = *c.Motivo
		}
		entidad := *c.CustomerID
		if c.PagoID != nil {
			entidad = *c.PagoID
		}
		s.correo.Despachar(ctx, avisos.Despacho{
			Evento: "transferencia_rechazada", Para: *cl.email, EntidadTipo: "payment", EntidadID: entidad,
			Correo: avisos.TransferenciaRechazada(s.sitio, primerNombre(cl.nombre), importe, motivo),
		})
		return nil
	}
	if c.Detalle == "rechazado" {
		return s.pagoRechazado(ctx, c)
	}
	if c.Detalle != "aprobado" {
		return nil
	}
	if c.Tipo == "inscripcion" {
		if c.CustomerID != nil && s.eventos != nil {
			s.eventos.AvisarInscripcionPorPago(ctx, *c.CustomerID)
		}
		return nil
	}
	if c.OrderID != nil {
		id := *c.OrderID
		var numero, token, nombre, total string
		var correo *string
		err := s.pool.QueryRow(ctx, `SELECT numero, public_token::text, contacto_nombre, contacto_email, total::text FROM orders WHERE id = $1`, id).
			Scan(&numero, &token, &nombre, &correo, &total)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		// Una cosa es que entre el pedido y otra que la plata esté: es lo
		// que habilita a preparar y entregar.
		s.alPanel(ctx, push.Aviso{Titulo: "Pago acreditado · " + numero, Cuerpo: nombre + " · " + formato.Importe(jsmath.Numero(total)),
			URL: "/admin/pedidos/" + id, Etiqueta: "pago_acreditado"})
		if vacio(correo) {
			return nil
		}
		medio, monto, err := s.pagoDe(ctx, "order_id", id)
		if err != nil {
			return err
		}
		if monto == nil {
			monto = &total
		}
		m := ""
		if medio != nil {
			m = medioLegible(*medio)
		}
		s.correo.Despachar(ctx, avisos.Despacho{
			Evento: "pago_acreditado", Para: *correo, EntidadTipo: "order", EntidadID: id, Referencia: numero,
			Correo: avisos.PagoAcreditado(s.sitio, primerNombre(nombre), jsmath.Numero(*monto), m, numero, token, false),
		})
		return nil
	}
	// Un pago de deuda con recibo manda el recibo: es el mismo aviso, con
	// el papel adjunto.
	if c.ReceiptID != nil {
		return s.Recibo(ctx, *c.ReceiptID)
	}
	if c.CustomerID == nil {
		return nil
	}
	cl, err := s.cliente(ctx, *c.CustomerID)
	if err != nil || cl == nil || vacio(cl.email) {
		return err
	}
	medio, monto, err := s.pagoDe(ctx, "customer_id", *c.CustomerID)
	if err != nil {
		return err
	}
	importe := 0.0
	if monto != nil {
		importe = jsmath.Numero(*monto)
	}
	m := ""
	if medio != nil {
		m = medioLegible(*medio)
	}
	s.correo.Despachar(ctx, avisos.Despacho{
		Evento: "pago_acreditado", Para: *cl.email, EntidadTipo: "customer", EntidadID: *c.CustomerID,
		Correo: avisos.PagoAcreditado(s.sitio, primerNombre(cl.nombre), importe, m, "Cuenta corriente", "", true),
	})
	return nil
}

// pagoRechazado avisa al cliente que la transferencia que informó de un
// pedido no se aceptó, con el motivo y el enlace para subir otro
// comprobante (M3S2-014).
func (s *Servicio) pagoRechazado(ctx context.Context, c CargaResultadoDePago) error {
	if c.OrderID == nil {
		return nil
	}
	var numero, token, nombre string
	var correo *string
	err := s.pool.QueryRow(ctx, `SELECT numero, public_token::text, contacto_nombre, contacto_email FROM orders WHERE id = $1`, *c.OrderID).
		Scan(&numero, &token, &nombre, &correo)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && vacio(correo)) {
		return nil
	}
	if err != nil {
		return err
	}
	motivo := ""
	if c.Motivo != nil {
		motivo = *c.Motivo
	}
	s.correo.Despachar(ctx, avisos.Despacho{
		Evento: "pago_rechazado", Para: *correo, EntidadTipo: "order", EntidadID: *c.OrderID, Referencia: numero,
		Correo: avisos.PagoRechazado(s.sitio, primerNombre(nombre), numero, token, motivo),
	})
	return nil
}

// PresupuestoRecibido es notificarPresupuestoRecibido: el acuse de un
// pedido de presupuesto del sitio.
func (s *Servicio) PresupuestoRecibido(ctx context.Context, id string) error {
	var numero, nombre, origen string
	var correo *string
	var responde *time.Time
	err := s.pool.QueryRow(ctx, `SELECT numero, contacto_nombre, contacto_email, origen::text, responde_hasta FROM quotes WHERE id = $1`, id).
		Scan(&numero, &nombre, &correo, &origen, &responde)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil || vacio(correo) {
		return err
	}
	s.correo.Despachar(ctx, avisos.Despacho{
		Evento: "presupuesto_recibido", Para: *correo, EntidadTipo: "quote", EntidadID: id, Referencia: numero,
		Correo: avisos.PresupuestoRecibido(s.sitio, primerNombre(nombre), numero, origen == "express", responde),
	})
	return nil
}

// PresupuestoEnviado es notificarPresupuestoEnviado (98a7443^), que nadie
// llamaba: el presupuesto armado, por WhatsApp con el PDF (el mismo que se
// descarga del panel) y por correo con el detalle. Uno no depende del otro:
// hay quien solo tiene teléfono. Si cuando lo atiende el worker el
// presupuesto ya no está «enviado» (lo volvieron atrás), no sale.
//
// El teléfono y el correo del presupuesto mandan; si no tiene, los de la
// ficha del cliente (el TS solo miraba los del presupuesto, y el del
// mostrador no guarda correo).
func (s *Servicio) PresupuestoEnviado(ctx context.Context, id string) error {
	p, err := s.pedidos.Presupuesto(ctx, id)
	if err != nil || p == nil || p.Estado != "enviado" {
		return err
	}
	var telCliente, correoCliente *string
	if p.CustomerID != nil {
		c, err := s.cliente(ctx, *p.CustomerID)
		if err != nil {
			return err
		}
		if c != nil {
			telCliente, correoCliente = c.telefono, c.email
		}
	}
	telefono := p.Telefono
	if vacio(telefono) {
		telefono = telCliente
	}
	total := jsmath.Numero(p.Total)
	vence := "consultar"
	if p.ValidoHasta != nil {
		vence = whatsapp.FechaCorta(*p.ValidoHasta)
	}
	aviso := whatsapp.OpcionesAviso{
		Evento: "presupuesto_listo", Telefono: telefono, Nombre: &p.Cliente,
		Valores:      map[string]string{"presupuesto": p.Numero, "total": formato.Importe(total), "vence": vence},
		Entidad:      &whatsapp.Entidad{Tipo: "quote", ID: id},
		ConDocumento: true,
	}
	// El PDF se arma solo si el WhatsApp va a salir (apagado, sin teléfono
	// o con la baja pedida, no hace falta): como el `documento: () => …`.
	if r := s.wa.AvisarPorWhatsapp(ctx, aviso); r.Estado == "falta-documento" {
		archivo, err := s.pedidos.PresupuestoPdf(ctx, p)
		if err != nil {
			return err
		}
		aviso.Documento = &whatsapp.Documento{Contenido: archivo, Nombre: p.Numero + ".pdf"}
		s.wa.AvisarPorWhatsapp(ctx, aviso)
	}

	return s.correoDelPresupuesto(ctx, p, correoCliente)
}

// PresupuestoPorCorreo es solo el correo de un presupuesto que ya salió
// (pedidos.TrabajoPresupuestoPorCorreo, M2S1-098).
func (s *Servicio) PresupuestoPorCorreo(ctx context.Context, id string) error {
	p, err := s.pedidos.Presupuesto(ctx, id)
	if err != nil || p == nil || p.Estado == "rechazado" {
		return err
	}
	var correoCliente *string
	if p.CustomerID != nil {
		c, err := s.cliente(ctx, *p.CustomerID)
		if err != nil {
			return err
		}
		if c != nil {
			correoCliente = c.email
		}
	}
	return s.correoDelPresupuesto(ctx, p, correoCliente)
}

// correoDelPresupuesto manda el correo con el detalle y el PDF: al del
// presupuesto o, si no tiene, al de la ficha.
func (s *Servicio) correoDelPresupuesto(ctx context.Context, p *pedidos.FichaDePresupuesto, correoCliente *string) error {
	id := p.ID
	total := jsmath.Numero(p.Total)
	correo := p.Email
	if vacio(correo) {
		correo = correoCliente
	}
	if vacio(correo) {
		return nil
	}
	var lineas []email.LineaCorreo
	for _, it := range p.Items {
		unidad, sub := it.Unidad, it.Subtotal
		lineas = append(lineas, avisos.LineaDeCorreo(it.Descripcion, jsmath.Numero(it.Cantidad), &unidad, &sub))
	}
	// Con el PDF adjunto (M2S1-195): el cliente lo reenvía a quien le paga la
	// obra. Es el mismo que va por WhatsApp y se descarga del panel.
	archivo, err := s.pedidos.PresupuestoPdf(ctx, p)
	if err != nil {
		return err
	}
	s.correo.Despachar(ctx, avisos.Despacho{
		Evento: "presupuesto_listo", Para: *correo, EntidadTipo: "quote", EntidadID: id, Referencia: p.Numero,
		Correo:   avisos.PresupuestoListo(s.sitio, primerNombre(p.Cliente), p.Numero, total, p.ValidoHasta, lineas),
		Adjuntos: []email.Adjunto{{Nombre: p.Numero + ".pdf", Contenido: archivo, Tipo: "application/pdf"}},
	})
	return nil
}

// RemitoParaFirmar es notificarRemitoParaFirmar: el enlace para firmar
// desde el celular.
func (s *Servicio) RemitoParaFirmar(ctx context.Context, id string) error {
	d, err := s.entregas.DatosParaAvisar(ctx, id)
	if errors.Is(err, entregas.ErrNoEsta) {
		return nil
	}
	// El remito firmado en el mostrador o en la puerta no se vuelve a pedir
	// firmar (mes simulado, M2S2-113: dos «Firmá…» por remitos firmados).
	if err != nil || vacio(d.FirmaToken) || vacio(d.Email) || d.Firmado {
		return err
	}
	// Anulado o ya firmado (en el mostrador) antes de que saliera: no se
	// pide la firma (entregas.EsperaDelPedidoDeFirma).
	if d.EstadoRemito != "" && d.EstadoRemito != "preparada" {
		return nil
	}
	url := strings.TrimSuffix(s.sitio, "/") + "/firmar/" + *d.FirmaToken
	despacho := avisos.Despacho{
		Evento: "remito_para_firmar", Para: *d.Email, EntidadTipo: "delivery", EntidadID: id, Referencia: d.Numero,
		Correo: avisos.PedidoParaFirmar(s.sitio, primerNombre(d.Nombre), d.PedidoNumero, d.Numero, url),
	}
	if d.Tipo == "envio" {
		despacho.Correo = avisos.PedidoParaFirmarLaEntrega(s.sitio, primerNombre(d.Nombre), d.PedidoNumero, d.Numero, url)
		despacho.AsuntoPropio = true
	}
	s.correo.Despachar(ctx, despacho)
	return nil
}

// RemitoFirmado es notificarRemitoFirmado: la constancia de lo que se
// retiró, con la fecha de la firma en hora argentina.
func (s *Servicio) RemitoFirmado(ctx context.Context, id string) error {
	r, err := s.entregas.RemitoCompleto(ctx, id)
	if errors.Is(err, entregas.ErrNoEsta) {
		return nil
	}
	if err != nil {
		return err
	}
	d, err := s.entregas.DatosParaAvisar(ctx, id)
	if errors.Is(err, entregas.ErrNoEsta) {
		return nil
	}
	if err != nil {
		return err
	}
	// `pedido.email ?? pedido.emailCliente`: el del pedido manda, aunque
	// esté vacío.
	correo := d.Email
	if correo == nil {
		correo = d.EmailCliente
	}
	if vacio(correo) {
		return nil
	}
	firmado := timeNow()
	if r.FirmadoAt != nil {
		firmado = *r.FirmadoAt
	}
	var lineas []email.LineaCorreo
	for _, l := range r.Lineas {
		unidad := l.Unidad
		lineas = append(lineas, avisos.LineaDeCorreo(l.Descripcion, l.Cantidad, &unidad, nil))
	}
	s.correo.Despachar(ctx, avisos.Despacho{
		Evento: "remito_firmado", Para: *correo, EntidadTipo: "delivery", EntidadID: id, Referencia: r.Numero,
		Correo: avisos.RemitoFirmado(s.sitio, primerNombre(d.Nombre), r.Numero, r.PedidoNumero, d.PedidoToken, pdf.FechaHora(firmado), lineas,
			d.EstadoPedido != "entregado"),
	})
	return nil
}
