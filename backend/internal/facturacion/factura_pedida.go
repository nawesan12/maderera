package facturacion

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"mjbj/internal/auth"
	"mjbj/internal/bitacora"
	"mjbj/internal/facturapedida"
	"mjbj/internal/fiscal"
	"mjbj/internal/plataforma"
	"mjbj/internal/sqlc"
)

// MsjFacturaPedidaFacturado: con el comprobante emitido, lo que dice la
// factura ya no se cambia en el pedido (se corrige con una nota de crédito).
const MsjFacturaPedidaFacturado = "El pedido ya está facturado: para cambiar los datos, anulá la factura con una nota de crédito y facturalo de nuevo."

// CorregirFacturaPedida cambia la factura que pidió el pedido antes de
// facturarlo (recorrido de la compra web, 31/12/2026): en la tienda el CUIT
// o la razón social pueden llegar mal escritos, y la factura pedida manda
// sobre la ficha (PedidoParaFacturar), así que sin esto la única salida era
// facturar mal y anular con una nota de crédito. Sirve también para pedir la
// A después de comprar como consumidor final. Las reglas y los mensajes son
// los de la compra (facturapedida.Leer).
func (s *Servicio) CorregirFacturaPedida(ctx context.Context, ses *auth.Sesion, orderID string, m map[string]any) (string, error) {
	if !plataforma.UUIDValido(orderID) {
		return "", errEmision("No encontramos ese pedido.")
	}
	var contacto *string
	err := s.pool.QueryRow(ctx, `SELECT contacto_email FROM orders WHERE id = $1`, orderID).Scan(&contacto)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errEmision("No encontramos ese pedido.")
	}
	if err != nil {
		return "", err
	}
	correo := ""
	if contacto != nil {
		correo = *contacto
	}
	f, campo, msj := facturapedida.LeerSuelta(m, correo)
	if msj != "" {
		return "", plataforma.Invalido(map[string]string{campo: msj})
	}
	if f == nil {
		f = &fiscal.FacturaPedida{}
	}
	cond := fiscal.ConsumidorFinal
	if f.ConCuit() {
		cond = f.Condicion
	}
	var numero string
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var estado string
		var antes fiscal.FacturaPedida
		if err := tx.QueryRow(ctx, `SELECT numero, estado::text, coalesce(factura_condicion_iva::text, ''), coalesce(factura_cuit, ''),
			coalesce(factura_razon_social, '') FROM orders WHERE id = $1 FOR NO KEY UPDATE`, orderID).
			Scan(&numero, &estado, &antes.Condicion, &antes.Cuit, &antes.RazonSocial); err != nil {
			return err
		}
		if estado == "cancelado" {
			return errEmision("El pedido está cancelado: no se factura.")
		}
		var hay bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM invoices WHERE order_id = $1 AND estado <> 'anulada')`, orderID).Scan(&hay); err != nil {
			return err
		}
		if hay {
			return errEmision(MsjFacturaPedidaFacturado)
		}
		if _, err := tx.Exec(ctx, `UPDATE orders SET factura_condicion_iva = $2::condicion_iva, factura_cuit = $3, factura_razon_social = $4,
			factura_calle = $5, factura_localidad = $6, factura_provincia = $7, factura_codigo_postal = $8, factura_email = $9,
			updated_at = now() WHERE id = $1`, orderID, cond, nulo(f.Cuit), nulo(f.RazonSocial), nulo(f.Calle), nulo(f.Localidad),
			nulo(f.Provincia), nulo(f.CodigoPostal), nulo(f.Email)); err != nil {
			return err
		}
		bitacora.Anotar(ctx, sqlc.New(tx), s.log, ses, sqlc.AccionAuditoriaEditar, "pedido", orderID,
			"Corrigió la factura pedida del pedido "+numero, map[string]any{
				"antes":   map[string]any{"condicionIva": antes.Condicion, "cuit": antes.Cuit, "razonSocial": antes.RazonSocial},
				"despues": map[string]any{"condicionIva": cond, "cuit": f.Cuit, "razonSocial": f.RazonSocial, "domicilio": f.Domicilio()},
			})
		return nil
	})
	if err != nil {
		return "", err
	}
	if f.ConCuit() {
		// «S.R.L.» ya trae el punto.
		return "Listo: el pedido " + numero + " se factura a " + strings.TrimRight(f.RazonSocial, ".") + ".", nil
	}
	return "Listo: el pedido " + numero + " se factura a consumidor final.", nil
}
