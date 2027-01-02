// Package notificaciones son los avisos al cliente (y al panel) que se
// encolan cuando pasa algo: el recibo emitido, el cheque rechazado, el
// comprobante emitido, el pedido recibido o que avanzó, el pago acreditado,
// el presupuesto pedido o enviado y el remito para firmar o firmado (lo que era
// lib/notificaciones/*.ts). Cada uno va por WhatsApp y por correo, con el PDF
// cuando lo hay. Los atiende el worker: lo que los originó ya se confirmó y
// un aviso que falla no lo toca.
package notificaciones

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"mjbj/internal/avisos"
	"mjbj/internal/checkout"
	"mjbj/internal/cobros"
	"mjbj/internal/cola"
	"mjbj/internal/cuentas"
	"mjbj/internal/documentos"
	"mjbj/internal/email"
	"mjbj/internal/entregas"
	"mjbj/internal/facturacion"
	"mjbj/internal/faltantes"
	"mjbj/internal/fiscal"
	"mjbj/internal/formato"
	"mjbj/internal/pagos"
	"mjbj/internal/pdf"
	"mjbj/internal/pedidos"
	"mjbj/internal/profesionales"
	"mjbj/internal/push"
	"mjbj/internal/whatsapp"
)

// Servicio arma y manda los avisos.
type Servicio struct {
	pool        *pgxpool.Pool
	sitio       string
	correo      *avisos.Servicio
	wa          *whatsapp.Servicio
	facturacion *facturacion.Servicio
	entregas    *entregas.Servicio
	pedidos     *pedidos.Servicio
	// panel son los avisos al teléfono del personal (la venta nueva y el
	// pago acreditado); eventos, el correo de una inscripción pagada. Los
	// pone ConPanel; sin ellos, esos avisos no salen (pruebas).
	panel   *push.Avisador
	eventos *profesionales.Servicio
	log     *slog.Logger
}

// Nuevo arma el servicio. sitio es la URL pública (APP_URL).
func Nuevo(pool *pgxpool.Pool, sitio string, correo *avisos.Servicio, wa *whatsapp.Servicio, f *facturacion.Servicio, log *slog.Logger) *Servicio {
	return &Servicio{pool: pool, sitio: sitio, correo: correo, wa: wa, facturacion: f, entregas: entregas.Nuevo(pool, log),
		pedidos: pedidos.Nuevo(pool, log), log: log}
}

// ConPanel suma el aviso al panel y el de las inscripciones pagadas.
func (s *Servicio) ConPanel(panel *push.Avisador, eventos *profesionales.Servicio) *Servicio {
	s.panel, s.eventos = panel, eventos
	return s
}

// Registrar suma los manejadores a la cola.
func (s *Servicio) Registrar(c *cola.Cola) {
	porID := func(campo string, f func(context.Context, string) error) cola.Manejador {
		return s.manejador(func(ctx context.Context, crudo json.RawMessage) error {
			var carga map[string]any
			if err := json.Unmarshal(crudo, &carga); err != nil {
				return err
			}
			id, _ := carga[campo].(string)
			return f(ctx, id)
		})
	}
	c.Registrar(checkout.TrabajoPedidoRecibido, porID("orderId", s.PedidoRecibido))
	c.Registrar(checkout.TrabajoPresupuestoRecibido, porID("quoteId", s.PresupuestoRecibido))
	c.Registrar(pedidos.TrabajoPresupuestoEnviado, porID("quoteId", s.PresupuestoEnviado))
	c.Registrar(pedidos.TrabajoPresupuestoPorCorreo, porID("quoteId", s.PresupuestoPorCorreo))
	c.Registrar(entregas.TrabajoRemitoParaFirmar, porID("deliveryId", s.RemitoParaFirmar))
	c.Registrar(entregas.TrabajoRemitoFirmado, porID("deliveryId", s.RemitoFirmado))
	c.Registrar(faltantes.TrabajoAnotado, porID("faltanteId", s.FaltanteAnotado))
	c.Registrar(faltantes.TrabajoRepuesto, porID("orderId", s.PedidoRepuesto))
	c.Registrar(pedidos.TrabajoCambioDeEstado, s.manejador(func(ctx context.Context, crudo json.RawMessage) error {
		var carga struct {
			OrderID string `json:"orderId"`
			Estado  string `json:"estado"`
		}
		if err := json.Unmarshal(crudo, &carga); err != nil {
			return err
		}
		return s.CambioDeEstado(ctx, carga.OrderID, carga.Estado)
	}))
	c.Registrar(pagos.TipoResultado, s.manejador(func(ctx context.Context, crudo json.RawMessage) error {
		var carga CargaResultadoDePago
		if err := json.Unmarshal(crudo, &carga); err != nil {
			return err
		}
		return s.ResultadoDePago(ctx, carga)
	}))
	c.Registrar(cobros.TrabajoAvisoDeRecibo, s.manejador(func(ctx context.Context, crudo json.RawMessage) error {
		var carga struct {
			ReceiptID string `json:"receiptId"`
		}
		if err := json.Unmarshal(crudo, &carga); err != nil {
			return err
		}
		return s.Recibo(ctx, carga.ReceiptID)
	}))
	c.Registrar(cobros.TrabajoChequeRechazado, s.manejador(func(ctx context.Context, crudo json.RawMessage) error {
		var carga struct {
			ChequeID        string `json:"chequeId"`
			PorElBanco      bool   `json:"porElBanco"`
			Devuelto        bool   `json:"devuelto"`
			VolvioALaCuenta bool   `json:"volvioALaCuenta"`
		}
		if err := json.Unmarshal(crudo, &carga); err != nil {
			return err
		}
		if carga.Devuelto {
			return s.ChequeDevuelto(ctx, carga.ChequeID, carga.VolvioALaCuenta)
		}
		return s.ChequeRechazado(ctx, carga.ChequeID, carga.PorElBanco)
	}))
	c.Registrar(facturacion.TrabajoAvisoDeRenumerada, s.manejador(func(ctx context.Context, crudo json.RawMessage) error {
		var carga struct {
			InvoiceID string `json:"invoiceId"`
			Anterior  string `json:"anterior"`
		}
		if err := json.Unmarshal(crudo, &carga); err != nil {
			return err
		}
		return s.FacturaRenumerada(ctx, carga.InvoiceID, carga.Anterior)
	}))
	c.Registrar(facturacion.TrabajoAvisoDeBaja, s.manejador(func(ctx context.Context, crudo json.RawMessage) error {
		var carga struct {
			BajaID string `json:"bajaId"`
		}
		if err := json.Unmarshal(crudo, &carga); err != nil {
			return err
		}
		return s.FacturaDadaDeBaja(ctx, carga.BajaID)
	}))
	c.Registrar(facturacion.TrabajoAvisoDeFactura, s.manejador(func(ctx context.Context, crudo json.RawMessage) error {
		var carga struct {
			InvoiceID string `json:"invoiceId"`
		}
		if err := json.Unmarshal(crudo, &carga); err != nil {
			return err
		}
		return s.Factura(ctx, carga.InvoiceID)
	}))
}

// manejador no reintenta: como en el TS, un aviso que no sale queda en el
// registro de avisos y en el log, y no se vuelve a mandar (un reintento
// mandaría dos veces el WhatsApp que sí salió). El correo que rebota
// temporalmente ya se reintenta solo (email.reintento).
func (s *Servicio) manejador(f func(context.Context, json.RawMessage) error) cola.Manejador {
	return func(ctx context.Context, crudo json.RawMessage) error {
		if err := f(ctx, crudo); err != nil {
			s.log.Error("notificaciones: el aviso no salió", "carga", string(crudo), "error", err)
		}
		return nil
	}
}

// primerNombre es el nombre del saludo del correo: el de una empresa va
// entero, sin «SRL» (whatsapp.NombreDeSaludo).
func primerNombre(n string) string { return whatsapp.NombreDeSaludo(n) }

type cliente struct {
	nombre          string
	email, telefono *string
}

func (s *Servicio) cliente(ctx context.Context, id string) (*cliente, error) {
	var c cliente
	err := s.pool.QueryRow(ctx, `SELECT nombre, email, telefono FROM customers WHERE id = $1`, id).Scan(&c.nombre, &c.email, &c.telefono)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &c, err
}

// Recibo es notificarRecibo: WhatsApp y correo, con el recibo en PDF.
func (s *Servicio) Recibo(ctx context.Context, id string) error {
	r, err := cobros.Recibo(ctx, s.pool, id)
	if errors.Is(err, cobros.ErrNoEsta) {
		return nil
	}
	if err != nil {
		return err
	}
	if r.Cliente == nil || r.Estado != "emitido" {
		return nil
	}
	c, err := s.cliente(ctx, r.Cliente.ID)
	if err != nil || c == nil {
		return err
	}
	emisor, err := documentos.EmisorDe(ctx, s.pool)
	if err != nil {
		return err
	}
	archivo, err := pdf.Recibo(pdf.DatosRecibo{Recibo: cuentas.ReciboParaPdf(r), Emisor: emisor}, timeNow())
	if err != nil {
		return err
	}
	nombreArchivo := "recibo-" + r.Numero + ".pdf"
	var medios []string
	vistos := map[string]bool{}
	for _, p := range r.Partes {
		m := cobros.NombreDelMedio[cobros.Medio(p.Medio)]
		if !vistos[m] {
			vistos[m] = true
			medios = append(medios, m)
		}
	}
	saldo := 0.0
	if r.SaldoDespues != nil {
		saldo = *r.SaldoDespues
	}
	nombre := c.nombre
	s.wa.AvisarPorWhatsapp(ctx, whatsapp.OpcionesAviso{
		Evento: "recibo_emitido", Telefono: c.telefono, Nombre: &nombre,
		Valores:      map[string]string{"importe": formato.Importe(r.Total), "recibo": r.Numero, "saldo": whatsapp.SaldoEnLaPlantilla(saldo)},
		Entidad:      &whatsapp.Entidad{Tipo: "receipt", ID: id},
		ConDocumento: true, Documento: &whatsapp.Documento{Contenido: archivo, Nombre: nombreArchivo},
	})
	if c.email == nil || *c.email == "" {
		return nil
	}
	// Con lo aplicado al pedido y lo que quedó a favor, si dejó algo.
	pedido := ""
	if r.Pedido != nil {
		pedido = *r.Pedido
	}
	s.correo.Despachar(ctx, avisos.Despacho{
		Evento: "recibo_emitido", Para: *c.email, EntidadTipo: "receipt", EntidadID: id, Referencia: r.Numero,
		Correo: avisos.ReciboConLoDeMas(s.sitio, primerNombre(c.nombre), r.Numero, r.Total, strings.Join(medios, ", "), r.SaldoDespues,
			pedido, r.AFavor),
		Adjuntos: []email.Adjunto{{Nombre: nombreArchivo, Contenido: archivo, Tipo: "application/pdf"}},
	})
	return nil
}

// ChequeRechazado es notificarChequeRechazado.
func (s *Servicio) ChequeRechazado(ctx context.Context, id string, porElBanco bool) error {
	var tipo, numero, nombre string
	var banco, motivo, correo, telefono *string
	var importe float64
	err := s.pool.QueryRow(ctx, `SELECT ch.tipo::text, ch.numero, ch.banco, ch.importe::float8, ch.motivo_rechazo, c.nombre, c.email, c.telefono
		FROM cheques ch JOIN customers c ON c.id = ch.customer_id WHERE ch.id = $1`, id).
		Scan(&tipo, &numero, &banco, &importe, &motivo, &nombre, &correo, &telefono)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	cheque := cobros.NombreDelCheque(tipo, banco, numero)
	m := ""
	if motivo != nil {
		m = strings.TrimSpace(*motivo)
	}
	paraWa := m
	if paraWa == "" {
		paraWa = "no se pudo tomar"
		if porElBanco {
			paraWa = "lo rechazó el banco"
		}
	}
	// La plantilla de WhatsApp de este evento dice que el importe volvió a
	// la cuenta: de un cheque que no se aceptó es falso (M2S4-017). Ese va
	// solo por correo.
	if porElBanco {
		s.wa.AvisarPorWhatsapp(ctx, whatsapp.OpcionesAviso{
			Evento: "cheque_rechazado", Telefono: telefono, Nombre: &nombre,
			Valores: map[string]string{"cheque": whatsapp.ChequeEnLaPlantilla(tipo, banco, numero), "importe": formato.Importe(importe), "motivo": paraWa},
			Entidad: &whatsapp.Entidad{Tipo: "cheque", ID: id},
		})
	}
	if correo == nil || *correo == "" {
		return nil
	}
	sinRecortar := ""
	if motivo != nil {
		sinRecortar = *motivo
	}
	s.correo.Despachar(ctx, avisos.Despacho{
		Evento: "cheque_rechazado", Para: *correo, EntidadTipo: "cheque", EntidadID: id, Referencia: cheque,
		Correo:       avisos.ChequeRechazado(s.sitio, primerNombre(nombre), cheque, importe, sinRecortar, porElBanco),
		AsuntoPropio: !porElBanco,
	})
	return nil
}

// ChequeDevuelto avisa por correo que se le devolvió al cliente un cheque de
// la cartera. Por WhatsApp no sale solo: la plantilla de cheque_rechazado
// dice que no se pudo acreditar (M2S4-017); a mano, el botón arma el texto
// de la devolución.
func (s *Servicio) ChequeDevuelto(ctx context.Context, id string, volvioALaCuenta bool) error {
	var tipo, numero, nombre string
	var banco, correo *string
	var importe float64
	err := s.pool.QueryRow(ctx, `SELECT ch.tipo::text, ch.numero, ch.banco, ch.importe::float8, c.nombre, c.email
		FROM cheques ch JOIN customers c ON c.id = ch.customer_id WHERE ch.id = $1`, id).
		Scan(&tipo, &numero, &banco, &importe, &nombre, &correo)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if correo == nil || *correo == "" {
		return nil
	}
	s.correo.Despachar(ctx, avisos.Despacho{
		Evento: "cheque_rechazado", Para: *correo, EntidadTipo: "cheque", EntidadID: id,
		Correo:       avisos.ChequeDevuelto(s.sitio, primerNombre(nombre), cobros.NombreDelCheque(tipo, banco, numero), importe, volvioALaCuenta),
		AsuntoPropio: true,
	})
	return nil
}

// Factura es enviarComprobantePorCorreo: el correo con el comprobante en PDF
// a quien tiene ficha con correo.
func (s *Servicio) Factura(ctx context.Context, id string) error {
	c, err := s.facturacion.Obtener(ctx, id)
	if err != nil || c == nil {
		return err
	}
	// El correo que dejó para la factura en la tienda (01330) manda: es el
	// de quien la pidió, haya ficha o no.
	var paraLaFactura *string
	if c.OrderID != nil {
		if err := s.pool.QueryRow(ctx, `SELECT nullif(trim(factura_email), '') FROM orders WHERE id = $1`, *c.OrderID).Scan(&paraLaFactura); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
	}
	if c.CustomerID == nil && paraLaFactura == nil {
		return nil
	}
	// Sin CAE el número todavía no es definitivo: una baja anterior lo corre
	// y el cliente se quedaba con el PDF de un número que ya no existe (mes
	// simulado 2). Sale con el CAE (AvisarFactura, al autorizar). La
	// excepción es el cliente que ya lo tiene (se lo mandaron por WhatsApp
	// desde el panel): si se le corrigen los datos, le llega el corregido
	// (mes 23, FLUJO-F092). Antes la corrección encolaba este aviso y no
	// salía nada.
	if c.Cae == nil || *c.Cae == "" {
		if recibio, err := s.loRecibio(ctx, id); err != nil || !recibio {
			return err
		}
	} else {
		// Con CAE sale una sola vez. La nota de Facturación encola el aviso
		// al emitirse y otro al autorizarse en el acto (AutorizarLaNota): si
		// el primero se atendía con el CAE ya puesto, el cliente recibía la
		// misma nota dos veces (revisión, 2/1/2027). El cerrojo ordena dos
		// avisos del mismo comprobante atendidos a la vez, y lo que se mandó
		// sin CAE (con la advertencia) no cuenta: ese cliente espera el
		// definitivo.
		tx, err := s.pool.Begin(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('factura_emitida:' || $1))`, id); err != nil {
			return err
		}
		if ya, err := recibioElDefinitivo(ctx, tx, id); err != nil || ya {
			return err
		}
	}
	para := paraLaFactura
	if para == nil {
		cl, err := s.cliente(ctx, *c.CustomerID)
		if err != nil || cl == nil || cl.email == nil || *cl.email == "" {
			return err
		}
		para = cl.email
	}
	archivo, nombreArchivo, err := s.facturacion.Pdf(ctx, c)
	if err != nil {
		return err
	}
	// «Factura B 0003-00001234», como el renumerado y la baja: decía
	// «FACTURA_B 0003-00001234», el nombre interno del tipo en mayúsculas.
	etiqueta := fiscal.NombreComprobante(c.Tipo) + " " + fiscal.NumeroFormateado(c.PuntoVenta, c.Numero)
	nombre := primerNombre(c.ReceptorNombre)
	if nombre == "" {
		nombre = "cliente"
	}
	total, _ := strconv.ParseFloat(c.Total, 64)
	s.correo.Despachar(ctx, avisos.Despacho{
		Evento: "factura_emitida", Para: *para, EntidadTipo: "invoice", EntidadID: id, Referencia: etiqueta,
		Correo:   avisos.FacturaEmitida(s.sitio, nombre, etiqueta, total, c.Cae != nil && *c.Cae != ""),
		Adjuntos: []email.Adjunto{{Nombre: nombreArchivo, Contenido: archivo, Tipo: "application/pdf"}},
	})
	return nil
}

// recibioElDefinitivo: ya salió el correo del comprobante con su CAE (el
// cuerpo guardado no lleva la advertencia de «sin autorización»). El cuerpo
// se borra a los 30 días (conexiones, limpieza de reenvíos); sin él no se
// sabe y el aviso sale: mejor uno de más que el definitivo que no llega.
func recibioElDefinitivo(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	var ya bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM notifications_log WHERE evento = 'factura_emitida'
		AND entidad_id = $1::uuid AND estado IN ('enviada', 'simulada')
		AND reenvio IS NOT NULL AND strpos(coalesce(reenvio->>'texto', ''), $2) = 0)`, id, avisos.ComprobanteSinCae).Scan(&ya)
	return ya, err
}

// FacturaRenumerada le reenvía al cliente el comprobante sin CAE que cambió
// de número por una baja, con el PDF nuevo (M2S1-010). Solo a quien tenía el
// número viejo: «Tu comprobante X ahora es Y» le llegaba a un cliente que
// nunca recibió X (mes 23).
func (s *Servicio) FacturaRenumerada(ctx context.Context, id, anterior string) error {
	c, err := s.facturacion.Obtener(ctx, id)
	if err != nil || c == nil || c.CustomerID == nil {
		if errors.Is(err, facturacion.ErrNoEsta) {
			return nil
		}
		return err
	}
	if recibio, err := s.loRecibio(ctx, id); err != nil || !recibio {
		return err
	}
	cl, err := s.cliente(ctx, *c.CustomerID)
	if err != nil || cl == nil || cl.email == nil || *cl.email == "" {
		return err
	}
	archivo, nombreArchivo, err := s.facturacion.Pdf(ctx, c)
	if err != nil {
		return err
	}
	nuevo := fiscal.NombreComprobante(c.Tipo) + " " + fiscal.NumeroFormateado(c.PuntoVenta, c.Numero)
	nombre := primerNombre(c.ReceptorNombre)
	if nombre == "" {
		nombre = "cliente"
	}
	total, _ := strconv.ParseFloat(c.Total, 64)
	s.correo.Despachar(ctx, avisos.Despacho{
		Evento: "comprobante_renumerado", Para: *cl.email, EntidadTipo: "invoice", EntidadID: id,
		Correo:   avisos.ComprobanteRenumerado(s.sitio, nombre, anterior, nuevo, total),
		Adjuntos: []email.Adjunto{{Nombre: nombreArchivo, Contenido: archivo, Tipo: "application/pdf"}},
	})
	return nil
}

// loRecibio: el comprobante ya le llegó al cliente por algún canal (el
// correo, el WhatsApp automático o el que se manda desde el panel).
func (s *Servicio) loRecibio(ctx context.Context, id string) (bool, error) {
	var hay bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM notifications_log WHERE entidad_id = $1::uuid
		AND estado IN ('enviada', 'simulada'))`, id).Scan(&hay)
	return hay, err
}

// FacturaDadaDeBaja le avisa al cliente que el comprobante que recibió se
// dio de baja y no vale (M3S4-009). El motivo es interno: no va. Solo a
// quien lo recibió: sin CAE no se le manda, y «quedó sin efecto» le llegaba
// por un comprobante que nunca vio (mes 23).
func (s *Servicio) FacturaDadaDeBaja(ctx context.Context, bajaID string) error {
	var tipo, receptor, invoiceID string
	var pv, numero int64
	var cliente *string
	var total float64
	err := s.pool.QueryRow(ctx, `SELECT invoice_id::text, tipo::text, punto_venta, numero, customer_id, receptor_nombre, total::float8
		FROM invoices_dadas_de_baja WHERE id = $1`, bajaID).Scan(&invoiceID, &tipo, &pv, &numero, &cliente, &receptor, &total)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && cliente == nil) {
		return nil
	}
	if err != nil {
		return err
	}
	if recibio, err := s.loRecibio(ctx, invoiceID); err != nil || !recibio {
		return err
	}
	cl, err := s.cliente(ctx, *cliente)
	if err != nil || cl == nil || cl.email == nil || *cl.email == "" {
		return err
	}
	nombre := primerNombre(receptor)
	if nombre == "" {
		nombre = "cliente"
	}
	etiqueta := fiscal.NombreComprobante(tipo) + " " + fiscal.NumeroFormateado(pv, numero)
	s.correo.Despachar(ctx, avisos.Despacho{
		Evento: "comprobante_dado_de_baja", Para: *cl.email, EntidadTipo: "baja", EntidadID: bajaID,
		Correo: avisos.ComprobanteDadoDeBaja(s.sitio, nombre, etiqueta, total),
	})
	return nil
}

var timeNow = time.Now
