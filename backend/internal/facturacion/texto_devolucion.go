package facturacion

import (
	"context"
	"strings"

	"mjbj/internal/formato"
)

// ComoVuelveLaPlata dice, para el aviso, de dónde sale o adónde va la plata
// de una devolución según su destino (jornada del vendedor, 8: el aviso decía
// solo «Devolución registrada.»).
func ComoVuelveLaPlata(destino string) string {
	switch destino {
	case DevolverPorCaja:
		return "en efectivo de la caja"
	case DevolverPorAfuera:
		return "por el banco o el posnet"
	case DevolverPorCuenta:
		return "a la cuenta corriente"
	case DevolverLaDeuda:
		return "descontados de lo que falta cobrar"
	case DevolverAFavor:
		return "como saldo a favor en su cuenta"
	}
	return ""
}

// TextoDeLaDevolucion es el aviso de una devolución hecha, armado en Go
// para que el panel y el mostrador digan lo mismo: cuánto, de dónde sale la
// plata y con qué nota de crédito. «como» es ComoVuelveLaPlata (o el medio
// exacto, «por transferencia»); «nota», la etiqueta de la nota o "".
//
//	Devolución registrada: $ 1.640 en efectivo de la caja, con la Nota de crédito B 0003-00000012.
func TextoDeLaDevolucion(importe float64, como, nota string) string {
	var b strings.Builder
	b.WriteString("Devolución registrada: ")
	b.WriteString(formato.Importe(importe))
	if como = strings.TrimSpace(como); como != "" {
		b.WriteString(" ")
		b.WriteString(como)
	}
	if nota = strings.TrimSpace(nota); nota != "" {
		b.WriteString(", con la ")
		b.WriteString(nota)
	}
	b.WriteString(".")
	return b.String()
}

// EtiquetaDeLaNota es «Nota de crédito B 0003-00000012», o "" si no hay
// nota o no se pudo leer (el aviso sale igual, sin el número).
func (s *Servicio) EtiquetaDeLaNota(ctx context.Context, notaID string) string {
	if s == nil || notaID == "" {
		return ""
	}
	var tipo string
	var pv, n int64
	if err := s.pool.QueryRow(ctx, `SELECT tipo::text, punto_venta, numero FROM invoices WHERE id = $1`, notaID).Scan(&tipo, &pv, &n); err != nil {
		return ""
	}
	return etiqueta(tipo, pv, n)
}
