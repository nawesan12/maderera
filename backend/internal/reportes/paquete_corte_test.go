package reportes

import (
	"context"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Revisión del paquete del contador (27/12/2026): los deudores y las cuentas
// a pagar del paquete de un mes terminado cortan por la fecha del documento,
// como los asientos, y del mes cerrado llevan lo cargado hasta el cierre.

// planillaDelPaquete es la planilla `nombre` del paquete del mes, en filas.
func planillaDelPaquete(t *testing.T, e *entorno, mes string, ahora time.Time, nombre string) [][]string {
	t.Helper()
	archivos, err := e.s.archivosDelPaquete(context.Background(), PeriodoDelCierre(mes, ahora), ahora)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range archivos {
		if a.nombre == nombre {
			var out [][]string
			for _, l := range strings.Split(strings.TrimSpace(strings.TrimPrefix(a.csv, "\ufeff")), "\r\n") {
				out = append(out, strings.Split(l, ";"))
			}
			return out
		}
	}
	t.Fatalf("el paquete no tiene %s", nombre)
	return nil
}

// columna es el índice de la columna `nombre` del encabezado.
func columna(t *testing.T, filas [][]string, nombre string) int {
	t.Helper()
	for i, c := range filas[0] {
		if strings.Trim(c, `"`) == nombre {
			return i
		}
	}
	t.Fatalf("no hay columna %q en %v", nombre, filas[0])
	return -1
}

func celdaNumerica(t *testing.T, celda string) float64 {
	t.Helper()
	celda = strings.Trim(celda, `"`)
	if celda == "" {
		return 0
	}
	v, err := strconv.ParseFloat(strings.Replace(celda, ",", ".", 1), 64)
	if err != nil {
		t.Fatalf("%q no es un número", celda)
	}
	return v
}

// saldoDeLosLibros es el saldo (debe − haber) de la cuenta en los asientos
// del blanco desde el principio hasta el fin del mes.
func saldoDeLosLibros(t *testing.T, e *entorno, mes, cuenta string, ahora time.Time) float64 {
	t.Helper()
	p := PeriodoDelCierre(mes, ahora)
	as, err := e.s.AsientosDelPeriodo(context.Background(), time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), p.Hasta)
	if err != nil {
		t.Fatal(err)
	}
	total := 0.0
	for _, a := range as {
		if a.Circuito == CircuitoNegro {
			continue
		}
		for _, r := range a.Renglones {
			if r.Cuenta == cuenta {
				total = redondear(total + r.Debe - r.Haber)
			}
		}
	}
	return total
}

// La deuda de un pedido a cuenta de noviembre sin entregar sigue en el
// paquete de noviembre aunque en diciembre se facture con fecha de noviembre
// o se entregue: antes el cliente pasaba de deber $ 9.000 a no aparecer.
func TestElPaqueteDeUnMesTerminadoNoPierdeElPedidoACuenta(t *testing.T) {
	ahora := time.Date(2026, 12, 20, 12, 0, 0, 0, Argentina)
	for _, caso := range []struct {
		nombre, columna string
		despues         func(e *entorno, cli, pedido string)
	}{
		{"facturado el 2/12 con fecha del 28/11", "Facturas sin CAE", func(e *entorno, cli, pedido string) {
			e.exec(t, `insert into invoices (tipo, punto_venta, numero, receptor_nombre, neto, iva21, iva105, iva27, tributos, total, estado,
				fecha_emision, created_at, customer_id, order_id) values ('factura_a', 15, 71, 'Cliente', 7438.02, 1561.98, 0, 0, 0, 9000, 'emitida',
				'2026-11-28T15:00:00Z', '2026-12-02T15:00:00Z', $1, $2)`, cli, pedido)
		}},
		{"entregado el 5/12", "Pedidos sin entregar ni facturar", func(e *entorno, _, pedido string) {
			e.exec(t, `insert into deliveries (numero, order_id, estado, created_at) values ('R-0001', $1, 'entregada', '2026-12-05T15:00:00Z')`, pedido)
			e.exec(t, `update orders set estado = 'entregado', entregado_at = '2026-12-05T15:00:00Z' where id = $1`, pedido)
		}},
		{"facturado y entregado después del cierre", "Pedidos sin entregar ni facturar", func(e *entorno, cli, pedido string) {
			e.exec(t, `insert into invoices (tipo, punto_venta, numero, receptor_nombre, neto, iva21, iva105, iva27, tributos, total, estado,
				fecha_emision, created_at, customer_id, order_id) values ('factura_a', 15, 72, 'Cliente', 7438.02, 1561.98, 0, 0, 0, 9000, 'emitida',
				'2026-11-28T15:00:00Z', '2026-12-10T15:00:00Z', $1, $2)`, cli, pedido)
			e.exec(t, `insert into deliveries (numero, order_id, estado, created_at) values ('R-0002', $1, 'entregada', '2026-12-10T15:00:00Z')`, pedido)
			e.exec(t, `update orders set estado = 'entregado', entregado_at = '2026-12-10T15:00:00Z' where id = $1`, pedido)
		}},
	} {
		t.Run(caso.nombre, func(t *testing.T) {
			e := armar(t)
			cli := e.id(t, `insert into customers (nombre) values ('Obra de Noviembre') returning id`)
			pedido := e.id(t, `insert into orders (numero, contacto_nombre, branch_id, origen, estado, estado_pago, medio_pago, total, customer_id, created_at)
				values ('PED-2000', 'Obra', $1, 'mostrador', 'pendiente', 'pendiente', 'cuenta_corriente', 9000, $2, '2026-11-20T15:00:00Z') returning id`, e.central, cli)
			e.exec(t, `insert into account_movements (customer_id, tipo, monto, referencia, created_at) values ($1, 'compra', 9000, 'PED-2000', '2026-11-20T15:00:00Z')`, cli)
			// Noviembre se cerró el 3/12.
			e.exec(t, `insert into meses_cerrados (mes, cerrado_at) values ('2026-11', '2026-12-03T18:00:00Z')`)
			caso.despues(e, cli, pedido)

			filas := planillaDelPaquete(t, e, "2026-11", ahora, "7-deudores")
			var fila []string
			for _, f := range filas {
				if strings.Contains(strings.Join(f, ";"), "Obra de Noviembre") {
					fila = f
				}
			}
			if fila == nil {
				t.Fatalf("el cliente no está en los deudores de noviembre:\n%v", filas)
			}
			if v := celdaNumerica(t, fila[columna(t, filas, "Total")]); v != 9000 {
				t.Errorf("debe %v y debía 9000: %v", v, fila)
			}
			if v := celdaNumerica(t, fila[columna(t, filas, caso.columna)]); v != 9000 {
				t.Errorf("«%s» es %v: %v", caso.columna, v, fila)
			}
			// Con CAE es Deudores por ventas de los asientos del mismo mes.
			total := filas[len(filas)-1]
			if a, b := celdaNumerica(t, total[columna(t, filas, "Con CAE (1.1.03)")]), saldoDeLosLibros(t, e, "2026-11", Cuentas.Deudores, ahora); math.Abs(a-b) > 0.005 {
				t.Errorf("Con CAE %v y Deudores de los asientos %v", a, b)
			}
		})
	}
}

// Las cuentas a pagar del paquete de un mes terminado dan Proveedores de los
// asientos del mismo mes: el pago con fecha del 30/11 cargado el 2/12 y la
// factura del 25/11 cargada en el cierre (el 3/12) están en los asientos y
// en el libro IVA compras, y no estaban en las cuentas a pagar.
func TestLasCuentasAPagarDelPaqueteDanLosAsientos(t *testing.T) {
	ahora := time.Date(2026, 12, 20, 12, 0, 0, 0, Argentina)
	for _, cerrado := range []bool{false, true} {
		t.Run(map[bool]string{false: "noviembre abierto", true: "noviembre cerrado"}[cerrado], func(t *testing.T) {
			e := armar(t)
			prov := e.id(t, `insert into suppliers (nombre, cuit) values ('Tableros', '30711112223') returning id`)
			f111 := e.id(t, `insert into purchase_invoices (supplier_id, tipo, punto_venta, numero, fecha_emision, neto, iva21, total, created_at)
				values ($1, 'factura_a', 4, 111, '2026-11-10', 1000, 210, 1210, '2026-11-10T15:00:00Z') returning id`, prov)
			f333 := e.id(t, `insert into purchase_invoices (supplier_id, tipo, punto_venta, numero, fecha_emision, neto, iva21, total, created_at)
				values ($1, 'factura_a', 4, 333, '2026-11-25', 2000, 420, 2420, '2026-12-03T13:00:00Z') returning id`, prov)
			pago := e.id(t, `insert into supplier_payments (supplier_id, total, neto, medio, fecha, created_at)
				values ($1, 1210, 1210, 'transferencia', '2026-11-30T15:00:00Z', '2026-12-02T15:00:00Z') returning id`, prov)
			e.exec(t, `insert into supplier_payment_allocations (payment_id, purchase_invoice_id, importe) values ($1, $2, 1210)`, pago, f111)
			// El libro, como lo deja cada carga (el pago con fecha vieja, con
			// la fecha del pago: compras.fechaDelMovimiento).
			e.exec(t, `insert into supplier_movements (supplier_id, tipo, monto, purchase_invoice_id, created_at) values
				($1, 'factura', 1210, $2, '2026-11-10T15:00:00Z'), ($1, 'factura', 2420, $3, '2026-12-03T13:00:00Z')`, prov, f111, f333)
			e.exec(t, `insert into supplier_movements (supplier_id, tipo, monto, supplier_payment_id, created_at) values ($1, 'pago', -1210, $2, '2026-11-30T15:00:00Z')`, prov, pago)
			// Lo de después: una factura de diciembre y una con fecha de
			// noviembre cargada después del cierre.
			e.exec(t, `insert into purchase_invoices (supplier_id, tipo, punto_venta, numero, fecha_emision, neto, iva21, total, created_at)
				values ($1, 'factura_a', 4, 444, '2026-12-05', 1000, 210, 1210, '2026-12-05T15:00:00Z')`, prov)
			if cerrado {
				e.exec(t, `insert into meses_cerrados (mes, cerrado_at) values ('2026-11', '2026-12-03T18:00:00Z')`)
			}

			filas := planillaDelPaquete(t, e, "2026-11", ahora, "8-cuentas-a-pagar")
			texto := ""
			for _, f := range filas {
				texto += strings.Join(f, ";") + "\n"
			}
			if strings.Contains(texto, "00000111") || !strings.Contains(texto, "00000333") || strings.Contains(texto, "00000444") {
				t.Errorf("las cuentas a pagar de noviembre:\n%s", texto)
			}
			total := celdaNumerica(t, filas[len(filas)-1][columna(t, filas, "Saldo")])
			if libros := -saldoDeLosLibros(t, e, "2026-11", Cuentas.Proveedores, ahora); math.Abs(total-libros) > 0.005 || total != 2420 {
				t.Errorf("las cuentas a pagar suman %v y Proveedores de los asientos %v:\n%s", total, libros, texto)
			}
		})
	}
}
