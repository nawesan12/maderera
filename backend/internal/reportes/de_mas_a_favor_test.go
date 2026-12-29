package reportes

import (
	"context"
	"testing"
	"time"

	"mjbj/internal/auth"
	"mjbj/internal/cobros"
	"mjbj/internal/facturacion"
	"mjbj/internal/sqlc"
)

// deMasAFavor es lo de la revisión del 29/12: lo de más de un cobro de un
// pedido que queda a favor en la cuenta del cliente.
type deMasAFavor struct {
	*entorno
	ses     *auth.Sesion
	usuario string
	cob     *cobros.Servicio
	fac     *facturacion.Servicio
	cliente string
}

func armarDeMasAFavor(t *testing.T) *deMasAFavor {
	t.Helper()
	e := armar(t)
	e.staff(t, "admin@prueba.test", "admin")
	ctx := context.Background()
	usuario := e.id(t, `select id from "user" limit 1`)
	admin := sqlc.StaffRoleAdmin
	fac := facturacion.Nuevo(e.pool, silencio).ConEntorno(func(string) string { return "" })
	if _, err := fac.ObtenerEmisor(ctx); err != nil {
		t.Fatal(err)
	}
	e.exec(t, `update configuracion_fiscal set cuit = '30589445259', condicion_iva = 'responsable_inscripto', ingresos_brutos = '901-123456-7', inicio_actividades = '1981-03-01'`)
	e.exec(t, `insert into puntos_venta (numero, nombre, numero_inicial) values (3, 'Mostrador', 0)`)
	return &deMasAFavor{entorno: e, usuario: usuario, ses: &auth.Sesion{UserID: usuario, Rol: sqlc.UserRoleStaff, RolStaff: &admin},
		cob: cobros.Nuevo(e.pool, silencio), fac: fac,
		cliente: e.id(t, `insert into customers (nombre) values ('Obra Sur') returning id`)}
}

// facturar emite la factura del pedido con dos placas y le pone el CAE a
// mano (el proveedor interno no autoriza).
func (d *deMasAFavor) facturar(t *testing.T, pedido string, precio float64) (factura, renglon string) {
	t.Helper()
	r, err := d.fac.EmitirParaLaVenta(context.Background(), facturacion.PedidoDeComprobante{OrderID: pedido, CustomerID: &d.cliente,
		ReceptorNombre: "Obra Sur", UsuarioID: d.usuario,
		Lineas: []facturacion.LineaDeVenta{{Descripcion: "Placa", Unidad: "placa", Cantidad: 2, PrecioUnitario: precio}}})
	if err != nil || r.InvoiceID == nil {
		t.Fatalf("factura: %v %+v", err, r)
	}
	d.exec(t, `update invoices set cae = '71234567890123', estado = 'autorizada' where id = $1`, *r.InvoiceID)
	return *r.InvoiceID, d.id(t, `select id::text from invoice_items where invoice_id = $1`, *r.InvoiceID)
}

func (d *deMasAFavor) reparto(t *testing.T, recibo string) (cobros.Reparto, float64) {
	t.Helper()
	var r cobros.Reparto
	var libre float64
	if err := d.pool.QueryRow(context.Background(), `select reparto_deudores::float8, reparto_anticipo::float8, reparto_b::float8,
		coalesce(reparto_libre, 0)::float8 from receipts where id = $1`, recibo).Scan(&r.Deudores, &r.Anticipo, &r.B, &libre); err != nil {
		t.Fatal(err)
	}
	return r, libre
}

func (d *deMasAFavor) asientos(t *testing.T) (blanco, b []Asiento) {
	t.Helper()
	a, err := d.s.AsientosDelPeriodo(context.Background(), time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2030, 12, 31, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range a {
		if !x.Balancea {
			t.Errorf("no cierra: %+v", x)
		}
	}
	return DelCircuito(a, "blanco"), DelCircuito(a, CircuitoNegro)
}

func (d *deMasAFavor) saldo(t *testing.T) float64 {
	t.Helper()
	var s float64
	if err := d.pool.QueryRow(context.Background(), `select coalesce(sum(monto), 0)::float8 from account_movements where customer_id = $1`, d.cliente).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// Revisión del 29/12, punto 1: el cheque de $ 150.000 de un pedido de
// contado de $ 100.000 dejaba Anticipo 100.000 y **B 50.000**: lo de más no
// pasaba por SaldoAFavorBancarizado porque el recibo tiene pedido. Desde la
// ficha, sin pedido, el mismo cheque daba Anticipo y nada en el B. Ahora lo
// de más es saldo a favor sin destino: el pedido facturado con CAE se cancela
// con su seña, una devolución por afuera no se lleva lo que está en la cuenta,
// y la próxima venta con factura que paga ese saldo cierra Deudores.
func TestLoDeMasDelChequeDeUnPedidoDeContadoEsSaldoAFavor(t *testing.T) {
	d := armarDeMasAFavor(t)
	ctx := context.Background()
	hoy := time.Now().In(Argentina).Format("2006-01-02")
	pedido := d.id(t, `insert into orders (numero, contacto_nombre, customer_id, branch_id, origen, estado, medio_pago, total)
		values ('PED-1', 'Obra Sur', $1, $2, 'presupuesto', 'listo', 'cheque', 100000) returning id`, d.cliente, d.central)
	r, err := d.cob.CobrarPedido(ctx, d.ses, pedido, `[{"medio":"cheque","importe":"150000","cheque":{"numero":"00412201","banco":"Nación","fechaPago":"`+hoy+`"}}]`, "ch-1", "")
	if err != nil {
		t.Fatal(err)
	}
	if rep, libre := d.reparto(t, *r.ReceiptID); rep.Anticipo != 150000 || rep.B != 0 || libre != 50000 {
		t.Fatalf("el cheque de más: %+v, libre %v (quiere Anticipo 150.000 con 50.000 libres, B 0)", rep, libre)
	}

	// El pedido se factura con CAE: su seña lo cancela.
	factura, renglon := d.facturar(t, pedido, 50000)
	if dv, err := d.fac.ParaDevolver(ctx, factura); err != nil || dv == nil || dv.Afuera != 100000 {
		t.Fatalf("lo de más está en la cuenta, no se devuelve por afuera: %+v %v", dv, err)
	}
	// Devuelve una placa por afuera (vuelve por transferencia).
	dv, err := d.fac.DevolucionParcial(ctx, d.usuario, facturacion.PedidoDeDevolucion{InvoiceID: factura, Clave: "dev-1",
		Destino: facturacion.DevolverPorAfuera, Motivo: "Le sobró una", BranchID: d.central,
		Renglones: []facturacion.RenglonADevolver{{ItemID: renglon, Cantidad: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	d.exec(t, `update invoices set cae = '71234567890124', estado = 'autorizada' where id = $1`, dv.NotaID)

	// La próxima venta, a cuenta corriente y con factura, la paga el saldo a
	// favor.
	otro := d.id(t, `insert into orders (numero, contacto_nombre, customer_id, branch_id, origen, estado, medio_pago, total)
		values ('PED-2', 'Obra Sur', $1, $2, 'presupuesto', 'entregado', 'cuenta_corriente', 50000) returning id`, d.cliente, d.central)
	d.exec(t, `insert into account_movements (customer_id, tipo, monto, referencia) values ($1, 'compra', 50000, 'PED-2')`, d.cliente)
	d.facturaConCae(t, &d.cliente, 9, 50000, time.Now().Add(time.Minute).UTC().Format(time.RFC3339), &otro)
	if s := d.saldo(t); s != 0 {
		t.Errorf("la cuenta: %v (quiere 0)", s)
	}

	blanco, b := d.asientos(t)
	if n := len(b); n != 0 {
		t.Errorf("el B tiene %d asientos: %+v", n, b)
	}
	if n := cuenta(blanco, Cuentas.ValoresADepositar); n != 150000 {
		t.Errorf("Valores a depositar: %v", n)
	}
	if n := cuenta(blanco, Cuentas.AnticiposDeClientes); n != 0 {
		t.Errorf("Anticipos de clientes: %v (quiere 0: la seña y el saldo a favor se aplicaron)", n)
	}
	if n := cuenta(blanco, Cuentas.Deudores); n != 0 {
		t.Errorf("Deudores: %v (quiere 0)", n)
	}
	if n := cuenta(blanco, Cuentas.MovimientosAImputar); n != -50000 {
		t.Errorf("Movimientos a imputar (lo devuelto por afuera): %v", n)
	}
}

// El mismo agujero en el pedido a cuenta corriente cobrado de más: lo de más
// iba al B y no a Anticipos. Ahora queda a favor, sin destino, hasta la
// próxima factura.
func TestLoDeMasDeUnPedidoACuentaEsSaldoAFavor(t *testing.T) {
	d := armarDeMasAFavor(t)
	ctx := context.Background()
	pedido := d.id(t, `insert into orders (numero, contacto_nombre, customer_id, branch_id, origen, estado, medio_pago, total)
		values ('PED-3', 'Obra Sur', $1, $2, 'presupuesto', 'listo', 'cuenta_corriente', 100000) returning id`, d.cliente, d.central)
	d.exec(t, `insert into account_movements (customer_id, tipo, monto, referencia) values ($1, 'compra', 100000, 'PED-3')`, d.cliente)
	r, err := d.cob.CobrarPedido(ctx, d.ses, pedido, `[{"medio":"transferencia","importe":"150000"}]`, "tr-3", "")
	if err != nil {
		t.Fatal(err)
	}
	if rep, libre := d.reparto(t, *r.ReceiptID); rep.Anticipo != 150000 || rep.B != 0 || libre != 50000 {
		t.Fatalf("la transferencia de más: %+v, libre %v", rep, libre)
	}
	d.facturar(t, pedido, 50000)
	blanco, b := d.asientos(t)
	if n := len(b); n != 0 {
		t.Errorf("el B tiene %d asientos: %+v", n, b)
	}
	if n := cuenta(blanco, Cuentas.AnticiposDeClientes); n != -50000 {
		t.Errorf("Anticipos de clientes: %v (quiere −50.000, el saldo a favor)", n)
	}
	if n := cuenta(blanco, Cuentas.Deudores); n != 0 {
		t.Errorf("Deudores: %v", n)
	}
	if s := d.saldo(t); s != -50000 {
		t.Errorf("la cuenta: %v", s)
	}
}

// Revisión del 29/12, punto 5: el cheque rechazado de un recibo de pedido
// seguía contando como plata del banco en el tope de la devolución: «por
// afuera» se podía devolver un cheque que nunca se cobró, y a la cuenta, que
// la nota de débito cargó, nada. Ahora sale del tope por afuera y vuelve a
// la cuenta lo que la nota cargó, menos lo de más que había quedado a favor.
func TestElChequeRechazadoDeUnReciboNoSeDevuelvePorAfuera(t *testing.T) {
	d := armarDeMasAFavor(t)
	ctx := context.Background()
	hoy := time.Now().In(Argentina).Format("2006-01-02")
	for i, importe := range []string{"100000", "150000"} {
		numero := []string{"PED-4", "PED-5"}[i]
		cheque := []string{"00412301", "00412302"}[i]
		pedido := d.id(t, `insert into orders (numero, contacto_nombre, customer_id, branch_id, origen, estado, medio_pago, total)
			values ($1, 'Obra Sur', $2, $3, 'presupuesto', 'listo', 'cheque', 100000) returning id`, numero, d.cliente, d.central)
		if _, err := d.cob.CobrarPedido(ctx, d.ses, pedido, `[{"medio":"cheque","importe":"`+importe+`","cheque":{"numero":"`+cheque+
			`","banco":"Nación","fechaPago":"`+hoy+`"}}]`, "ch-"+numero, ""); err != nil {
			t.Fatal(err)
		}
		factura, _ := d.facturar(t, pedido, 50000)
		ch := d.id(t, `select id from cheques where numero = $1`, cheque)
		if _, err := d.cob.CambiarEstado(ctx, d.ses, ch, "depositado", ""); err != nil {
			t.Fatal(err)
		}
		if _, err := d.cob.CambiarEstado(ctx, d.ses, ch, "rechazado", "Sin fondos"); err != nil {
			t.Fatal(err)
		}
		dv, err := d.fac.ParaDevolver(ctx, factura)
		if err != nil || dv == nil {
			t.Fatal(err)
		}
		if dv.Afuera != 0 || dv.Cuenta != 100000 {
			t.Errorf("%s, cheque de %s rechazado: por afuera %v (quiere 0), a la cuenta %v (quiere 100.000)", numero, importe, dv.Afuera, dv.Cuenta)
		}
	}
}
