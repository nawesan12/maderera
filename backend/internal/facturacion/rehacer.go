package facturacion

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/clientes"
	"mjbj/internal/fiscal"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// «Me hiciste B y necesitaba A» (casos de la tercera tanda, 41).
//
// Una factura autorizada no se cambia: la B se anula con su nota de crédito
// por el total y sale una A nueva por lo mismo, a nombre del CUIT que trajo
// el cliente. Las tres quedan enlazadas (la nota con comprobante_origen_id,
// la B con reemplazada_por_id) y todo en una transacción: si la A no se
// puede numerar (falta el CUIT, un cheque endosado en el B), la nota tampoco
// sale y la B sigue viva.
//
// La A lleva los mismos renglones, los mismos importes y los mismos tributos
// que la B: la venta ya se cobró por ese total, y un total distinto dejaría
// el pedido con saldo. Lo cobrado de la B (invoice_payments) pasa a la A,
// que es el comprobante vivo de esa plata. Ni el stock ni la caja se mueven:
// es el mismo negocio con otro papel.

// DatosParaLaA es lo que pide «Rehacer como A».
type DatosParaLaA struct {
	Cuit      string
	Condicion string
	Nombre    string
	Domicilio string
}

// Rehecha es lo que salió: la nota de crédito de la B y la A nueva.
type Rehecha struct {
	NotaID, FacturaID string
	// FichaActualizada: la ficha del cliente no tenía CUIT y quedó con este.
	FichaActualizada bool
	Etiquetas        [3]string // la B, la nota y la A
}

func malA(campo, m string) error { return plataforma.Invalido(map[string]string{campo: m}) }

// validarParaLaA es el formulario.
func validarParaLaA(d DatosParaLaA) (DatosParaLaA, error) {
	d.Nombre = strings.TrimSpace(d.Nombre)
	d.Domicilio = strings.TrimSpace(d.Domicilio)
	doc, msj := clientes.LeerDocumento(d.Cuit)
	switch {
	case strings.TrimSpace(d.Cuit) == "":
		return d, malA("cuit", "Escribí el CUIT del cliente.")
	case msj != "":
		return d, malA("cuit", msj)
	case doc.Tipo != "cuit":
		return d, malA("cuit", "Para una factura A hace falta el CUIT, no el DNI.")
	}
	d.Cuit = doc.Digitos
	if d.Condicion != fiscal.ResponsableInscripto && d.Condicion != fiscal.Monotributista {
		return d, malA("condicionIva", "Elegí si es responsable inscripto o monotributista.")
	}
	if plataforma.LargoJS(d.Nombre) < 2 || strings.EqualFold(d.Nombre, "consumidor final") {
		return d, malA("nombre", "Escribí la razón social.")
	}
	if plataforma.LargoJS(d.Nombre) > 160 {
		return d, malA("nombre", "La razón social es muy larga.")
	}
	if plataforma.LargoJS(d.Domicilio) > 200 {
		return d, malA("domicilio", "El domicilio es muy largo.")
	}
	return d, nil
}

// RehacerComoA anula la B con su nota de crédito y emite la A, enlazadas. Los
// CAE se piden después, fuera de la transacción (como toda emisión).
func (s *Servicio) RehacerComoA(ctx context.Context, ses *auth.Sesion, invoiceID string, d DatosParaLaA) (Rehecha, error) {
	var r Rehecha
	d, err := validarParaLaA(d)
	if err != nil {
		return r, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		o, err := bloquearOriginal(ctx, tx, invoiceID)
		if err != nil {
			return err
		}
		switch {
		case o == nil:
			return errEmision("No encontramos el comprobante.")
		case o.tipo != "factura_b":
			return errEmision("Solo una factura B se rehace como A.")
		case o.estado == "anulada":
			return errEmision("Esa factura ya está anulada.")
		case o.cae == nil:
			return errEmision("Todavía no tiene CAE: corregí el cliente y se autoriza como corresponde.")
		case o.acreditado > 0.005:
			return errEmision("Ya tiene una nota de crédito: hacé la A desde Facturación › Nueva.")
		}
		if err := s.ambienteParaNota(o); err != nil {
			return err
		}
		config, err := emisorEn(ctx, tx)
		if err != nil {
			return err
		}
		letra, err := letraPara(ctx, tx, config.CondicionIva, d.Condicion)
		if err != nil {
			return err
		}
		if letra != "A" {
			return errEmision("Con esa condición frente al IVA le corresponde " + fiscal.NombreComprobante(fiscal.TipoFactura(letra)) +
				": no hace falta rehacerla.")
		}
		etB := etiqueta(o.tipo, o.puntoVenta, o.numero)
		calc, err := calcularNota(ctx, tx, o, nil)
		if err != nil {
			return err
		}
		r.NotaID, err = s.emitirNota(ctx, tx, o, "Se rehace como factura A", &ses.UserID, calc, true)
		if err != nil {
			return err
		}
		// De qué renglón del pedido sale cada uno: la devolución de la A sabe
		// así qué vuelve al stock, igual que con la B.
		delPedido := map[string]*string{}
		filas, err := tx.Query(ctx, `SELECT id::text, order_item_id::text FROM invoice_items WHERE invoice_id = $1`, o.id)
		if err != nil {
			return err
		}
		for filas.Next() {
			var id string
			var renglon *string
			if err := filas.Scan(&id, &renglon); err != nil {
				filas.Close()
				return err
			}
			delPedido[id] = renglon
		}
		filas.Close()
		if err := filas.Err(); err != nil {
			return err
		}
		lineas := make([]Linea, len(calc.Lineas))
		for i, l := range calc.Lineas {
			unidad, alic := l.Unidad, l.Alicuota
			lineas[i] = Linea{LineaEntrada: fiscal.LineaEntrada{Descripcion: l.Descripcion, Unidad: &unidad, Cantidad: l.Cantidad,
				PrecioFinalUnitario: l.PrecioFinalUnitario, Alicuota: &alic, Neto: l.Neto}, OrderItemID: delPedido[l.ItemOrigenID]}
		}
		tributos := calc.TributosDados
		if tributos == nil {
			tributos = []fiscal.Tributo{}
		}
		domicilio := o.receptorDomicilio
		if d.Domicilio != "" {
			domicilio = &d.Domicilio
		}
		obs := "Reemplaza a la " + etB
		r.FacturaID, err = s.EmitirEnTransaccion(ctx, tx, DatosEmision{CustomerID: o.customerID, OrderID: o.orderID, ReceptorNombre: d.Nombre,
			ReceptorCuit: &d.Cuit, ReceptorCondicionIva: d.Condicion, ReceptorDomicilio: domicilio, PuntoVentaID: o.puntoVentaID,
			Observaciones: &obs, CreatedByUserID: &ses.UserID, TributosDados: tributos, Lineas: lineas}, "factura_a")
		if err != nil {
			return err
		}
		// Mismo negocio, mismo total: si no da, algo de arriba cambió y no
		// se sigue (la venta quedaría con saldo).
		var totalA float64
		if err := tx.QueryRow(ctx, `SELECT total::float8 FROM invoices WHERE id = $1`, r.FacturaID).Scan(&totalA); err != nil {
			return err
		}
		if d := totalA - o.total; d > 0.005 || d < -0.005 {
			return errEmision("La A no da el mismo total que la B: no se rehízo nada.")
		}
		if _, err := tx.Exec(ctx, `UPDATE invoices SET reemplazada_por_id = $2, updated_at = now() WHERE id = $1`, o.id, r.FacturaID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE invoice_payments SET invoice_id = $2 WHERE invoice_id = $1`, o.id, r.FacturaID); err != nil {
			return err
		}
		// La ficha sin CUIT queda con el que trajo: la próxima sale A sola.
		// Una ficha con otro CUIT no se pisa.
		if o.customerID != nil {
			t, err := tx.Exec(ctx, `UPDATE customers SET cuit = $2, condicion_iva = $3::condicion_iva,
				razon_social = coalesce(nullif(razon_social, ''), $4), updated_at = now()
				WHERE id = $1 AND coalesce(cuit, '') = ''`, *o.customerID, d.Cuit, d.Condicion, d.Nombre)
			if err != nil {
				return err
			}
			r.FichaActualizada = t.RowsAffected() > 0
		}
		if err := s.encolarAviso(ctx, tx, r.FacturaID); err != nil {
			return err
		}
		var nota, nueva struct {
			tipo   string
			pv, nr int64
		}
		if err := tx.QueryRow(ctx, `SELECT tipo::text, punto_venta, numero FROM invoices WHERE id = $1`, r.NotaID).Scan(&nota.tipo, &nota.pv, &nota.nr); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT tipo::text, punto_venta, numero FROM invoices WHERE id = $1`, r.FacturaID).Scan(&nueva.tipo, &nueva.pv, &nueva.nr); err != nil {
			return err
		}
		r.Etiquetas = [3]string{etB, etiqueta(nota.tipo, nota.pv, nota.nr), etiqueta(nueva.tipo, nueva.pv, nueva.nr)}
		return nil
	})
	if err != nil {
		return Rehecha{}, s.comoEmision(err, "fiscal.rehacer-a", "No se pudo rehacer la factura. Intentá de nuevo.")
	}
	detalle := map[string]any{"notaDeCreditoId": r.NotaID, "facturaAId": r.FacturaID, "cuit": d.Cuit, "condicionIva": d.Condicion}
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaAnular, "factura", invoiceID,
		"Rehízo la "+r.Etiquetas[0]+" como "+r.Etiquetas[2]+" (con la "+r.Etiquetas[1]+")", detalle)
	bitacora.Anotar(ctx, s.q, s.log, ses, sqlc.AccionAuditoriaCrear, "factura", r.FacturaID,
		"Emitió la "+r.Etiquetas[2]+" en reemplazo de la "+r.Etiquetas[0], detalle)
	return r, nil
}
