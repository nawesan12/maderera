package cuadre

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"mjbj/internal/cobros"
	"mjbj/internal/mostrador"
	"mjbj/internal/reportes"
	"mjbj/internal/ventas"
)

// La venta de las 22 del último día del mes es de ese mes en todo el
// paquete del contador: en las ventas por producto, en el libro IVA y en las
// cajas. El paquete cortaba las ventas, los cheques, las cajas y las
// retenciones con el mes en UTC (desde las 21 del último día del mes
// anterior): esa venta salía en el archivo de ventas de los dos meses, y el
// turno que cerró a las 22 en las cajas del mes siguiente, mientras el
// libro IVA y los asientos la ponían en el suyo.
func TestElPaqueteCortaElMesEnHoraArgentina(t *testing.T) {
	s := armarSemana(t)
	ahora := time.Now().In(reportes.Argentina)
	inicio := time.Date(ahora.Year(), ahora.Month(), 1, 0, 0, 0, 0, reportes.Argentina)
	las22 := inicio.Add(-2 * time.Hour) // el último día del mes anterior, 22 h
	anterior := las22.Format("2006-01")
	este := ahora.Format("2006-01")

	// Mercadería y una venta con Factura B, cobrada en efectivo en un turno.
	s.exec(t, `update inventory set qty = 10 where variant_id = $1 and branch_id = $2`, s.placa, s.central)
	s.exec(t, `insert into variant_costs (variant_id, cantidad_base, costo_promedio) values ($1, 10, 25000)`, s.placa)
	turno := s.abrir(t, s.ana, s.central, 20000, "")
	v := s.vender(t, s.ana, mostrador.VentaPedida{MedioPago: ventas.Efectivo, Comprobante: "fiscal", Lineas: []ventas.LineaDeVenta{s.placas(1)}})
	esp := s.esperadoDelTurno(t, turno)
	if _, err := s.mos.CerrarCaja(s.ctx, s.ana, turno, esp-100, "faltan 100", &esp); err != nil {
		fallo(t, err)
	}
	// Todo pasó a las 22 del último día del mes anterior.
	s.exec(t, `update orders set created_at = $2, entregado_at = $2, facturado_at = $2, vendido_at = $2 where id = $1`, v.pedido, las22)
	s.exec(t, `update order_payments set created_at = $2 where order_id = $1`, v.pedido, las22)
	s.exec(t, `update invoices set fecha_emision = $2, created_at = $2 where order_id = $1`, v.pedido, las22)
	s.exec(t, `update cash_sessions set abierta_at = $2::timestamptz - interval '1 hour', cerrada_at = $2::timestamptz + interval '30 minutes' where id = $1`, turno, las22)
	s.exec(t, `update cash_movements set created_at = $2 where session_id = $1`, turno, las22)
	if n := s.num(t, `select count(*)::float8 from orders where id = $1 and vendido_at = $2`, v.pedido, las22); n != 1 {
		t.Fatalf("la venta no quedó a las 22: %v", n)
	}

	ventasDe := func(mes string) (ventas, cajas, libro string) {
		t.Helper()
		p, err := s.paquete(t, reportes.PeriodoDelCierre(mes, ahora))
		if err != nil {
			fallo(t, err)
		}
		ultima := func(nombre string, col int) string {
			f := p[nombre]
			if len(f) == 0 || len(f[len(f)-1]) <= col {
				return ""
			}
			return f[len(f)-1][col]
		}
		return ultima("1-ventas-por-producto", 3), ultima("5-cajas", 5), ultima("2-libro-iva-ventas", 12)
	}
	vAnt, cAnt, lAnt := ventasDe(anterior)
	if vAnt != "45980" || lAnt != "45980" || cAnt != "-100" {
		t.Errorf("el mes de la venta: ventas %q, libro %q, cajas %q", vAnt, lAnt, cAnt)
	}
	vEste, cEste, lEste := ventasDe(este)
	if vEste != "0" || lEste != "0" || cEste != "0" {
		t.Errorf("el mes siguiente no la tiene: ventas %q, libro %q, cajas %q", vEste, lEste, cEste)
	}
}

// Una retención es de un día (se guarda a las 0 UTC, como una factura de
// compra): la del 1° es de ese mes y la del 1° del mes siguiente, del
// siguiente. El paquete cortaba las retenciones con el fin del mes en hora
// argentina (las 3 UTC del 1° del siguiente) y metía la del 1° del mes
// siguiente en los dos.
func TestElPaqueteTomaLasRetencionesPorSuDia(t *testing.T) {
	s := armarSemana(t)
	ahora := time.Now().In(reportes.Argentina)
	primero := time.Date(ahora.Year(), ahora.Month(), 1, 0, 0, 0, 0, time.UTC)
	siguiente := primero.AddDate(0, 1, 0)
	for i, dia := range []time.Time{primero, siguiente} {
		if _, err := s.cob.CargarRetencionSufrida(s.ctx, s.admin, cobros.FormRetencion{CustomerID: s.sur, Numero: fmt.Sprintf("IIBB-%d", i+1),
			Impuesto: "iibb", CodigoRegimen: "IIBB", Base: "100000", Importe: "1500", Fecha: dia.Format("2006-01-02")}); err != nil {
			fallo(t, err)
		}
	}
	cuantas := func(mes string) int {
		t.Helper()
		p, err := s.paquete(t, reportes.PeriodoDelCierre(mes, ahora))
		if err != nil {
			fallo(t, err)
		}
		n := 0
		for _, f := range p["9-retenciones-sufridas"] {
			for _, c := range f {
				if strings.HasPrefix(c, "IIBB-") {
					n++
				}
			}
		}
		return n
	}
	if n := cuantas(primero.Format("2006-01")); n != 1 {
		t.Errorf("este mes tiene %d retenciones, tiene que tener la del 1°", n)
	}
	if n := cuantas(siguiente.Format("2006-01")); n != 1 {
		t.Errorf("el mes siguiente tiene %d retenciones", n)
	}
}
