package facturacion

import (
	"context"
	"time"

	"mjbj/internal/bitacora"
	"mjbj/internal/fiscal"
	"mjbj/internal/sqlc"
)

// El reintento solo (casos de la segunda tanda, 36: ARCA no responde al
// facturar). La venta del mostrador queda hecha y su factura «emitida» sin
// CAE; antes se quedaba así hasta que alguien entrara a Facturación y tocara
// Autorizar, y si nadie lo hacía el cliente nunca recibía su factura. Ahora
// el worker vuelve a pedir el CAE cada CadaCuantoReintentar.
//
// Solo lo que ARCA acepta con su propia fecha: los de los últimos
// diasConSuFecha días y del mes en curso (ver arca.alDia). Lo más viejo, o lo
// de un mes que ya cerró, no se mueve de fecha sin que alguien lo decida
// desde Facturación: es la pregunta que el documento le hace al estudio.
// Tampoco lo rechazado: eso pide corregir un dato, y reintentar no lo
// arregla.

// CadaCuantoReintentar es cada cuánto el worker vuelve a pedir el CAE de lo
// que quedó pendiente.
const CadaCuantoReintentar = 10 * time.Minute

// diasConSuFecha es lo que ARCA acepta para atrás con la fecha original
// (cinco días para productos, RG 4291).
const diasConSuFecha = 5

// MensajeSinConexion es lo que dice el pedido de CAE cuando ARCA no contesta.
const MensajeSinConexion = "No se pudo conectar con ARCA."

// AvisoSinConexion es lo que lee el vendedor cuando ARCA no contestó: la
// venta está hecha y la factura se autoriza sola.
const AvisoSinConexion = "ARCA no responde: la factura queda pendiente y se autoriza sola cuando vuelva."

// Reintento es lo que hizo una vuelta.
type Reintento struct {
	Autorizados int
	// Pendientes son los que siguen sin CAE por otro motivo (un anterior de
	// otro día, un dato que ARCA rechazó).
	Pendientes int
	// SinConexion: ARCA sigue sin contestar; se corta la vuelta y se prueba
	// en la siguiente.
	SinConexion bool
}

// ReintentarPendientes pide el CAE de lo emitido en los últimos días que
// quedó sin autorizar, serie por serie y en orden. Corta apenas ARCA no
// contesta (no tiene sentido esperar veinticinco segundos por cada uno), y
// dentro de una serie corta en el primero que no sale: ARCA no acepta el
// siguiente número sin el anterior.
func (s *Servicio) ReintentarPendientes(ctx context.Context) (Reintento, error) {
	var r Reintento
	if !s.env.UsaArca() {
		return r, nil
	}
	desde := s.ahora().In(fiscal.Argentina).AddDate(0, 0, -diasConSuFecha)
	filas, err := s.pool.Query(ctx, `SELECT i.id, i.punto_venta, i.tipo::text, i.numero FROM invoices i
		WHERE i.estado = 'emitida' AND i.cae IS NULL AND i.fecha_emision >= $1
		  AND (i.tipo::text LIKE 'nota_credito%' OR NOT EXISTS (SELECT 1 FROM orders o WHERE o.id = i.order_id AND o.estado = 'cancelado'))
		ORDER BY i.punto_venta, i.tipo, i.numero`, desde)
	if err != nil {
		return r, err
	}
	type pendiente struct {
		id         string
		pv, numero int64
		tipo       string
	}
	var lista []pendiente
	for filas.Next() {
		var p pendiente
		if err := filas.Scan(&p.id, &p.pv, &p.tipo, &p.numero); err != nil {
			filas.Close()
			return r, err
		}
		lista = append(lista, p)
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return r, err
	}
	type serie struct {
		pv   int64
		tipo string
	}
	trabada := map[serie]bool{}
	for i, p := range lista {
		if ctx.Err() != nil {
			return r, nil
		}
		k := serie{p.pv, p.tipo}
		if trabada[k] {
			r.Pendientes++
			continue
		}
		// La cadena de otro pudo haberlo autorizado ya.
		var conCAE bool
		if err := s.pool.QueryRow(ctx, `SELECT cae IS NOT NULL FROM invoices WHERE id = $1`, p.id).Scan(&conCAE); err != nil {
			return r, err
		}
		if conCAE {
			continue
		}
		_, err := s.AutorizarAlEmitir(ctx, p.id)
		if err == nil {
			r.Autorizados++
			if e := s.AvisarFactura(ctx, p.id); e != nil {
				s.log.Error("encolando el aviso de la factura", "invoiceId", p.id, "error", e)
			}
			bitacora.AnotarDelSistema(ctx, s.q, s.log, sqlc.AccionAuditoriaCambiarEstado, "factura", p.id,
				"ARCA autorizó la "+etiqueta(p.tipo, p.pv, p.numero)+" al reintentar solo")
			continue
		}
		m := Mensaje(err)
		if m == "" {
			return r, err
		}
		if m == MensajeSinConexion {
			r.SinConexion = true
			r.Pendientes += len(lista) - i
			return r, nil
		}
		trabada[k] = true
		r.Pendientes++
	}
	return r, nil
}
