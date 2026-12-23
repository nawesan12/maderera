package cuadre

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"mjbj/internal/facturacion"
	"mjbj/internal/fiscal"
	"mjbj/internal/mostrador"
	"mjbj/internal/reportes"
	"mjbj/internal/ventas"
)

// **Un mes cerrado no cambia** (docs/volumen.md, «Un mes cerrado no
// cambia»), y por eso el atajo de los saldos guardados (reportes/saldos.go)
// da lo mismo que sumar la historia desde el principio.
//
// Una semana de la maderera pasa el último día del mes anterior (se hace
// hoy con los servicios de verdad y después se corre toda la base hacia
// atrás), el contador cierra ese mes y se guarda lo acumulado. Después llega
// todo lo que puede escribir con fecha del mes cerrado: la venta sin
// conexión que sincroniza tarde, el CAE que ARCA otorgó y se recupera con su
// fecha, la nota de crédito que recibe el CAE más tarde, unir un pedido a una
// ficha (tocaba payments.updated_at), el aviso de Mercado Pago con una
// acreditación vieja o que des-reintegra un pago, la liquidación de la
// tarjeta y el movimiento manual de una cuenta con fecha vieja, el gasto y la
// factura de compra del mes cerrado, y lo de todos los días (un cheque del
// mes que rebota hoy, un cobro, un ajuste de stock, facturar hoy un pedido
// del mes cerrado). Después de cada una:
//
//   - los asientos del mes cerrado, armados de nuevo, son los congelados (lo
//     que se le mandó al estudio), los dos circuitos, byte a byte;
//   - lo acumulado hasta el fin del mes cerrado y hasta el fin de este, con
//     lo guardado, es lo mismo que sumar desde el principio (==).
func TestUnMesCerradoNoCambia(t *testing.T) {
	s := armarSemana(t)
	ctx := s.ctx
	ahora := time.Now().In(reportes.Argentina)
	inicioDeEste := time.Date(ahora.Year(), ahora.Month(), 1, 0, 0, 0, 0, reportes.Argentina)
	ultimoDia := inicioDeEste.AddDate(0, 0, -1)
	cerrado := ultimoDia.Format("2006-01")
	este := ahora.Format("2006-01")
	// La semana pasa el último día del mes anterior, a las 10.
	pasado := time.Date(ultimoDia.Year(), ultimoDia.Month(), ultimoDia.Day(), 10, 0, 0, 0, reportes.Argentina)

	// ---- Lo que pasó ese día, hecho hoy.
	s.exec(t, `update inventory set qty = 100 where variant_id = $1 and branch_id = $2`, s.placa, s.central)
	s.exec(t, `insert into variant_costs (variant_id, cantidad_base, costo_promedio) values ($1, 100, 25000)`, s.placa)
	turno := s.abrir(t, s.ana, s.central, 20000, "")
	s.vender(t, s.ana, mostrador.VentaPedida{MedioPago: ventas.Efectivo, Comprobante: "fiscal", Lineas: []ventas.LineaDeVenta{s.placas(2)}})
	debito := s.vender(t, s.ana, mostrador.VentaPedida{MedioPago: ventas.Debito, Comprobante: "fiscal", Lineas: []ventas.LineaDeVenta{s.placas(1)}})
	sur := s.sur
	s.vender(t, s.ana, mostrador.VentaPedida{MedioPago: ventas.CuentaCorriente, Comprobante: "fiscal", CustomerID: &sur, ContactoNombre: "Constructora Sur",
		Lineas: []ventas.LineaDeVenta{s.placas(5)}})
	sinFactura := s.vender(t, s.ana, mostrador.VentaPedida{MedioPago: ventas.Efectivo, Lineas: []ventas.LineaDeVenta{s.placas(1)}})
	// Una venta con débito, sin cliente, que se anula: el cobro reintegrado.
	anulada := s.vender(t, s.ana, mostrador.VentaPedida{MedioPago: ventas.Debito, ContactoNombre: "Laura Paz", Lineas: []ventas.LineaDeVenta{s.placas(1)}})
	if r, err := s.mos.Anular(ctx, s.admin, anulada.pedido, mostrador.PedidoDeAnulacion{Motivo: "Se arrepintió", VolvioLaMercaderia: true}); err != nil || r.Error != "" {
		t.Fatalf("anular: %v %+v", err, r)
	}
	// Una venta con cheque, a Gómez y sin factura, cuyo cheque rebota ese
	// mismo día.
	gomez := s.gomez
	conCheque := s.vender(t, s.ana, mostrador.VentaPedida{MedioPago: ventas.Cheque, CustomerID: &gomez, ContactoNombre: "Ana Gómez",
		Lineas: []ventas.LineaDeVenta{s.placas(1)}, Pagos: []ventas.PagoDeVenta{{Medio: ventas.Cheque, Importe: 48400,
			Cheque: &ventas.ChequeDePago{Tipo: "fisico", Numero: "00077701", Banco: "Galicia", FechaPago: ahora.Format("2006-01-02")}}}})
	chequeVenta := s.id(t, `select id::text from cheques where numero = '00077701'`)
	for _, e := range []string{"depositado", "rechazado"} {
		if _, err := s.cob.CambiarEstado(ctx, s.admin, chequeVenta, e, "Sin fondos"); err != nil {
			fallo(t, err)
		}
	}
	// Y otra, a Obra Norte, cuyo cheque se acredita ese día.
	obra := s.obra
	acreditado := s.vender(t, s.ana, mostrador.VentaPedida{MedioPago: ventas.Cheque, CustomerID: &obra, ContactoNombre: "Obra Norte",
		Lineas: []ventas.LineaDeVenta{s.placas(1)}, Pagos: []ventas.PagoDeVenta{{Medio: ventas.Cheque, Importe: 48400,
			Cheque: &ventas.ChequeDePago{Tipo: "fisico", Numero: "00077702", Banco: "Galicia", FechaPago: ahora.Format("2006-01-02")}}}})
	chequeAcreditado := s.id(t, `select id::text from cheques where numero = '00077702'`)
	for _, e := range []string{"depositado", "acreditado"} {
		if _, err := s.cob.CambiarEstado(ctx, s.admin, chequeAcreditado, e, ""); err != nil {
			fallo(t, err)
		}
	}
	// Constructora Sur paga a cuenta con transferencia y un cheque.
	if _, err := s.cob.CobrarACliente(ctx, s.admin, s.sur, "", "Pago a cuenta", partes(t,
		map[string]any{"medio": "transferencia", "importe": "100000", "referencia": "TR-1"},
		map[string]any{"medio": "cheque", "importe": "50000", "cheque": map[string]any{"numero": "00055501", "banco": "Nación", "fechaPago": ahora.Format("2006-01-02")}},
	), clave()); err != nil {
		fallo(t, err)
	}
	// La devolución de la venta con débito: la nota de crédito no consigue
	// el CAE (ARCA caído) y el tramo vuelve por afuera.
	renglon := s.id(t, `select id::text from invoice_items where invoice_id = $1 order by orden limit 1`, debito.factura)
	s.sim.Caer(true)
	dev, err := s.fac.DevolucionParcial(ctx, s.ana.UserID, facturacion.PedidoDeDevolucion{InvoiceID: debito.factura, Clave: clave(),
		Destino: facturacion.DevolverPorAfuera, Motivo: "No era la medida", BranchID: s.central,
		Renglones: []facturacion.RenglonADevolver{{ItemID: renglon, Cantidad: 1, AlStock: true}}})
	s.sim.Caer(false)
	if err != nil {
		fallo(t, err)
	}
	nota := s.id(t, `select d.nota_id::text from devoluciones d where d.invoice_id = $1`, debito.factura)
	if n := s.num(t, `select count(*)::float8 from invoices where id = $1 and cae is null`, nota); n != 1 {
		t.Fatalf("la nota tenía que quedar sin CAE: %v", dev)
	}
	if n := s.num(t, `select count(*)::float8 from payment_refunds t join devoluciones d on d.id = t.devolucion_id where d.nota_id = $1`, nota); n != 1 {
		t.Fatalf("la devolución por afuera deja su tramo: %v", n)
	}
	esperado := s.esperadoDelTurno(t, turno)
	if _, err := s.mos.CerrarCaja(ctx, s.ana, turno, esperado-300, "faltan 300", &esperado); err != nil {
		fallo(t, err)
	}
	// Un cobro de Mercado Pago aprobado (sin recibo, de la tienda) y otro
	// reintegrado.
	pedidoMP := s.id(t, `insert into orders (numero, estado, origen, tipo_entrega, subtotal, total, branch_id, contacto_nombre)
		values ('W-9001', 'pendiente', 'tienda', 'retiro', 1000, 1000, $1, 'Tienda') returning id::text`, s.central)
	mpAprobado := s.id(t, `insert into payments (order_id, tipo, proveedor, medio, monto, estado, acreditado_at)
		values ($1, 'pedido', 'mercado_pago', 'visa', 1000, 'aprobado', now()) returning id::text`, pedidoMP)
	pedidoMP2 := s.id(t, `insert into orders (numero, estado, origen, tipo_entrega, subtotal, total, branch_id, contacto_nombre)
		values ('W-9002', 'pendiente', 'tienda', 'retiro', 700, 700, $1, 'Tienda') returning id::text`, s.central)
	mpReintegrado := s.id(t, `insert into payments (order_id, tipo, proveedor, medio, monto, estado, acreditado_at)
		values ($1, 'pedido', 'mercado_pago', 'visa', 700, 'reintegrado', now()) returning id::text`, pedidoMP2)
	for _, p := range []string{pedidoMP, pedidoMP2} {
		f, err := s.fac.EmitirParaLaVenta(ctx, facturacion.PedidoDeComprobante{OrderID: p, ReceptorNombre: "Tienda",
			Lineas: []facturacion.LineaDeVenta{{Descripcion: "Fenólico 18 mm", Unidad: "placa", Cantidad: 1, PrecioUnitario: 1000}}, UsuarioID: s.admin.UserID})
		if err != nil || !f.Autorizado {
			t.Fatalf("factura de la tienda: %v %+v", err, f)
		}
	}

	// ---- Todo eso pasó el último día del mes anterior.
	corrimiento := time.Since(pasado.Add(-5 * time.Minute))
	s.correrLaBase(t, corrimiento)
	t.Logf("la semana quedó el %s", s.id(t, `select to_char(min(created_at) at time zone 'America/Argentina/Buenos_Aires', 'DD/MM HH24:MI') from orders`))

	// El CAE que ARCA otorga y no llega a guardarse: una factura de ese día,
	// pedida ese día, con la respuesta perdida.
	ese := pasado.Add(3 * time.Hour)
	facEse := s.fac.ConReloj(func() time.Time { return ese })
	s.sim.Ahora = func() time.Time { return ese }
	// Con su propio punto de venta: ARCA no autoriza una fecha anterior a la
	// del último de la serie, y los de la semana los autorizó con la de hoy.
	punto := s.id(t, `INSERT INTO puntos_venta (numero, nombre, numero_inicial) VALUES (5, 'Administración', 0) RETURNING id::text`)
	perdida, err := facEse.EmitirComprobante(ctx, facturacion.DatosEmision{CustomerID: &sur, PuntoVentaID: &punto, ReceptorNombre: "Constructora Sur S.A.",
		ReceptorCuit: ptr("30712345671"), ReceptorCondicionIva: "responsable_inscripto",
		Lineas: []facturacion.Linea{{LineaEntrada: fiscal.LineaEntrada{Descripcion: "Fenólico 18 mm", Cantidad: 3, PrecioFinalUnitario: 48400}}}})
	if err != nil {
		fallo(t, err)
	}
	s.exec(t, `update invoices set fecha_emision = $2, created_at = $2 where id = $1`, perdida, ese)
	var una sync.Once
	s.sim.AntesDeResponder(func(metodo string) {
		if metodo == "FECAESolicitar" {
			una.Do(func() { panic(http.ErrAbortHandler) })
		}
	})
	if _, err := facEse.Autorizar(ctx, perdida); facturacion.Mensaje(err) != "No se pudo conectar con ARCA." {
		t.Fatalf("la respuesta tenía que perderse: %v", err)
	}
	nro := s.num(t, `select numero::float8 from invoices where id = $1`, perdida)
	pv := s.num(t, `select punto_venta::float8 from invoices where id = $1`, perdida)
	t.Logf("pedidos de CAE: %d", s.sim.Llamadas("FECAESolicitar"))
	if e, ok := s.sim.Emitido(int64(pv), 1, int64(nro)); !ok || e.CbteFch != fiscal.FechaArca(ese) {
		t.Fatalf("ARCA tenía que tener el comprobante con la fecha de ese día: %v %+v", ok, e)
	}
	s.sim.AntesDeResponder(func(string) {})
	s.sim.Ahora = time.Now

	// ---- El contador cierra el mes.
	if _, err := s.rep.CerrarElMes(ctx, cerrado, true, s.admin.UserID, "Marta"); err != nil {
		fallo(t, err)
	}
	verificar := func(paso string) {
		t.Helper()
		p := reportes.PeriodoDelCierre(cerrado, time.Now())
		congelados, esCongelado, err := s.rep.AsientosDelMes(ctx, p)
		if err != nil || !esCongelado {
			t.Fatalf("%s: los congelados: %v %v", paso, esCongelado, err)
		}
		vivos, err := s.rep.AsientosDelPeriodo(ctx, p.Desde, p.Hasta)
		if err != nil {
			fallo(t, err)
		}
		for _, c := range []string{"blanco", reportes.CircuitoNegro} {
			if a, b := reportes.CsvAsientos(congelados, c), reportes.CsvAsientos(vivos, c); a != b {
				t.Errorf("%s: el mes cerrado cambió (%s):\n%s", paso, c, diferencia(a, b))
			}
		}
		for _, mes := range []string{cerrado, este} {
			con, sin, err := s.rep.RevisarElAtajo(ctx, mes)
			if err != nil {
				fallo(t, err)
			}
			if con != sin {
				t.Errorf("%s: hasta %s, con lo guardado %+v y desde el principio %+v", paso, mes, con, sin)
			}
		}
	}
	verificar("al cerrar")
	if n := s.num(t, `select count(*)::float8 from saldos_de_apertura where mes = $1`, cerrado); n != 1 {
		t.Fatalf("se guarda lo acumulado hasta el mes cerrado: %v", n)
	}
	asientosDeEste := func() []reportes.Asiento {
		t.Helper()
		p := reportes.PeriodoDelCierre(este, time.Now())
		v, err := s.rep.AsientosDelPeriodo(ctx, p.Desde, p.Hasta)
		if err != nil {
			fallo(t, err)
		}
		return v
	}
	conConcepto := func(v []reportes.Asiento, que string) []reportes.Asiento {
		var out []reportes.Asiento
		for _, a := range v {
			if strings.Contains(a.Concepto, que) {
				out = append(out, a)
			}
		}
		return out
	}

	// 1. La venta sin conexión que sincroniza después del cierre, cobrada en
	// efectivo en el turno ya arqueado del mes cerrado.
	var abierta, cerradaAt time.Time
	if err := s.pool.QueryRow(ctx, `select abierta_at, cerrada_at from cash_sessions where id = $1`, turno).Scan(&abierta, &cerradaAt); err != nil {
		fallo(t, err)
	}
	cuando := abierta.Add(cerradaAt.Sub(abierta) / 2)
	mosTarde := mostrador.Nuevo(s.pool, silencio).ConClaveDeCola("secreto-de-prueba-del-cuadre-de-32-caracteres").ConFacturacion(s.fac).
		ConReloj(func() time.Time { return inicioDeEste.Add(36 * time.Hour) })
	r, err := mosTarde.Cobrar(ctx, s.ana, mostrador.VentaPedida{Clave: clave(), BranchID: s.central, ContactoNombre: "Sin conexión",
		MedioPago: ventas.Efectivo, Lineas: []ventas.LineaDeVenta{s.placas(1)}, CobradaAt: &cuando, NumeroProvisorio: ptr("P-0001")})
	if err != nil || !r.Ok {
		t.Fatalf("la venta de la cola: %v %+v", err, r)
	}
	verificar("venta sin conexión")
	if f := s.id(t, `select mes_de_instante(asentado_at) from payments where order_id = $1`, r.OrderID); f != este {
		t.Errorf("el cobro de la venta tardía va a este mes: %s", f)
	}
	if f := s.id(t, `select mes_de_instante(cobrada_at) from orders where id = $1`, r.OrderID); f != cerrado {
		t.Errorf("cobrada_at guarda la hora de verdad: %s", f)
	}

	// 2. El CAE recuperado de ARCA, con la fecha de ARCA (del mes cerrado).
	if _, err := s.fac.Autorizar(ctx, perdida); err != nil {
		fallo(t, err)
	}
	var emision, asiento string
	if err := s.pool.QueryRow(ctx, `select mes_de_instante(fecha_emision), mes_de_instante(fecha_asiento) from invoices where id = $1 and cae is not null`, perdida).
		Scan(&emision, &asiento); err != nil {
		fallo(t, err)
	}
	if emision != cerrado || asiento != este {
		t.Errorf("el CAE recuperado: fecha de ARCA en %s (tiene que ser %s), asiento en %s (tiene que ser %s)", emision, cerrado, asiento, este)
	}
	verificar("CAE recuperado")
	pe := reportes.PeriodoDelCierre(este, time.Now())
	pend, err := s.rep.PendientesDelCierre(ctx, pe.Desde, pe.Hasta)
	if err != nil {
		fallo(t, err)
	}
	avisa := false
	for _, p := range pend {
		if p.Clave == "cae-tarde" && p.Cantidad == 1 && strings.Contains(p.Detalle, "recibió el CAE después: revisalo") {
			avisa = true
		}
	}
	if !avisa {
		t.Errorf("el cierre de este mes avisa del CAE que llegó tarde: %+v", pend)
	}
	if len(conConcepto(asientosDeEste(), "Constructora Sur S.A.")) == 0 {
		t.Error("la venta del CAE recuperado se asienta en este mes")
	}

	// 3. La nota de crédito sin CAE recibe el CAE hoy, con la fecha de hoy.
	if _, err := s.fac.Autorizar(ctx, nota); err != nil {
		fallo(t, err)
	}
	if m := s.id(t, `select mes_de_instante(fecha_emision) from invoices where id = $1 and cae is not null`, nota); m != este {
		t.Errorf("la nota sale con la fecha de hoy: %s", m)
	}
	if m := s.id(t, `select mes_de_instante(t.asentado_at) from payment_refunds t join devoluciones d on d.id = t.devolucion_id where d.nota_id = $1`, nota); m != cerrado {
		t.Errorf("el tramo se queda en el mes cerrado: %s", m)
	}
	verificar("nota con CAE tardío")

	// 4. El pedido anulado se une a una ficha: payments.updated_at cambia.
	s.exec(t, `update orders set contacto_email = 'laura@paz.test' where id = $1`, anulada.pedido)
	laura := s.id(t, `insert into customers (nombre, email) values ('Laura Paz', 'laura@paz.test') returning id::text`)
	if _, err := s.ped.UnirAFicha(ctx, s.admin, "orders", anulada.pedido, laura); err != nil {
		fallo(t, err)
	}
	if n := s.num(t, `select count(*)::float8 from payments where order_id = $1 and estado = 'reintegrado' and mes_de_instante(updated_at) = $2`, anulada.pedido, este); n != 1 {
		t.Fatalf("unir tenía que tocar el pago: %v", n)
	}
	verificar("unir a la ficha")

	// 5. Mercado Pago: una acreditación con fecha nueva del pago aprobado del
	// mes cerrado, y el aviso que des-reintegra el pago reintegrado.
	s.exec(t, `update payments set acreditado_at = now() where id = $1`, mpAprobado)
	if m := s.id(t, `select mes_de_instante(asentado_at) from payments where id = $1`, mpAprobado); m != cerrado {
		t.Errorf("el cobro ya asentado se queda en el mes cerrado: %s", m)
	}
	verificar("acreditación nueva")
	if _, err := s.pool.Exec(ctx, `update payments set estado = 'aprobado' where id = $1`, mpReintegrado); err == nil || !strings.Contains(err.Error(), "MES_CERRADO "+cerrado) {
		t.Errorf("des-reintegrar un pago del mes cerrado tiene que frenar: %v", err)
	}
	if _, err := s.pool.Exec(ctx, `update payments set estado = 'rechazado' where id = $1`, mpAprobado); err == nil || !strings.Contains(err.Error(), "MES_CERRADO "+cerrado) {
		t.Errorf("rechazar un pago aprobado del mes cerrado tiene que frenar: %v", err)
	}
	// Un pago que llega aprobado hoy con acreditación de ese día va a este mes.
	tarde := s.id(t, `insert into payments (order_id, tipo, proveedor, medio, monto, estado, acreditado_at)
		values ($1, 'pedido', 'mercado_pago', 'visa', 1000, 'aprobado', $2) returning id::text`, pedidoMP, pasado)
	if m := s.id(t, `select mes_de_instante(asentado_at) from payments where id = $1`, tarde); m != este {
		t.Errorf("el aviso tardío de Mercado Pago va a este mes: %s", m)
	}
	verificar("aviso tardío de Mercado Pago")

	// 6. Lo que se carga a mano con fecha del mes cerrado no entra.
	if err := s.rep.CargarLiquidacion(ctx, reportes.Liquidacion{Fecha: pasado, Bruto: 5000, Comision: 150}, s.admin.UserID); err == nil ||
		!strings.Contains(err.Error(), "MES_CERRADO "+cerrado) {
		t.Errorf("la liquidación del mes cerrado: %v", err)
	}
	if _, err := s.pool.Exec(ctx, `insert into account_movements (customer_id, tipo, monto, detalle, created_at) values ($1, 'nota_debito', 999, 'Vieja', $2)`,
		s.gomez, pasado); err == nil || !strings.Contains(err.Error(), "MES_CERRADO "+cerrado) {
		t.Errorf("el movimiento manual del mes cerrado: %v", err)
	}
	if _, err := s.pool.Exec(ctx, `insert into expenses (fecha, descripcion, importe, medio, circuito) values ($1, 'Flete', 1000, 'efectivo', 'blanco')`,
		time.Date(ultimoDia.Year(), ultimoDia.Month(), ultimoDia.Day(), 0, 0, 0, 0, time.UTC)); err == nil || !strings.Contains(err.Error(), "MES_CERRADO "+cerrado) {
		t.Errorf("el gasto del mes cerrado: %v", err)
	}
	verificar("lo cargado a mano")

	// 7. Lo de todos los días: el cheque del mes cerrado rebota hoy, un
	// cobro, un ajuste de stock y la factura de hoy de una venta del mes
	// cerrado.
	cheque := s.id(t, `select id::text from cheques where numero = '00055501'`)
	if _, err := s.cob.CambiarEstado(ctx, s.admin, cheque, "depositado", ""); err != nil {
		fallo(t, err)
	}
	if _, err := s.cob.CambiarEstado(ctx, s.admin, cheque, "rechazado", "Sin fondos"); err != nil {
		fallo(t, err)
	}
	if _, err := s.cob.CobrarACliente(ctx, s.admin, s.sur, "", "Pago a cuenta", partes(t,
		map[string]any{"medio": "transferencia", "importe": "20000", "referencia": "TR-2"}), clave()); err != nil {
		fallo(t, err)
	}
	f, err := s.fac.EmitirParaLaVenta(ctx, facturacion.PedidoDeComprobante{OrderID: sinFactura.pedido, ReceptorNombre: "Consumidor final",
		Lineas: []facturacion.LineaDeVenta{{Descripcion: "Fenólico 18 mm", Unidad: "placa", Cantidad: 1, PrecioUnitario: sinFactura.total}}, UsuarioID: s.admin.UserID})
	if err != nil || !f.Autorizado {
		t.Fatalf("la factura de hoy de la venta del mes cerrado: %v %+v", err, f)
	}
	verificar("lo de todos los días")

	// La venta con el cheque rebotado del mes cerrado se factura hoy: el
	// rechazo se asentaba con la fecha de la primera factura del pedido
	// (fragmentos.FechaDelCheque) y se iba del mes cerrado.
	f, err = s.fac.EmitirParaLaVenta(ctx, facturacion.PedidoDeComprobante{OrderID: conCheque.pedido, CustomerID: &gomez, ReceptorNombre: "Ana Gómez",
		Lineas: []facturacion.LineaDeVenta{{Descripcion: "Fenólico 18 mm", Unidad: "placa", Cantidad: 1, PrecioUnitario: conCheque.total}}, UsuarioID: s.admin.UserID})
	if err != nil || !f.Autorizado {
		t.Fatalf("la factura de hoy de la venta con cheque: %v %+v", err, f)
	}
	verificar("factura de hoy de la venta con el cheque rebotado")
	f, err = s.fac.EmitirParaLaVenta(ctx, facturacion.PedidoDeComprobante{OrderID: acreditado.pedido, CustomerID: &obra, ReceptorNombre: "Obra Norte S.R.L.",
		Cuit: ptr("30698765433"), Lineas: []facturacion.LineaDeVenta{{Descripcion: "Fenólico 18 mm", Unidad: "placa", Cantidad: 1, PrecioUnitario: acreditado.total}},
		UsuarioID: s.admin.UserID})
	if err != nil || !f.Autorizado {
		t.Fatalf("la factura de hoy de la venta con el cheque acreditado: %v %+v", err, f)
	}
	verificar("factura de hoy de la venta con el cheque acreditado")
	// La acreditación queda en el B del mes cerrado, y en este mes sale del
	// B y entra al archivo del estudio.
	ajuste := conConcepto(asientosDeEste(), "Ajuste del mes cerrado · Cheque N° 00077702")
	if len(ajuste) != 1 || ajuste[0].Circuito != reportes.CircuitoNegro {
		t.Errorf("el ajuste de la acreditación en este mes: %+v", ajuste)
	}

	// 8. Y el mes cerrado sigue sin cambiar con el atajo prendido en el
	// cierre de este mes.
	if _, err := s.rep.PaqueteDelMes(ctx, reportes.PeriodoDelCierre(este, time.Now())); err != nil {
		fallo(t, err)
	}
	verificar("el paquete de este mes")
}

// correrLaBase pasa toda la base `d` para atrás: cada fecha de cada tabla
// (sin los triggers, que verían cambios que no son hechos nuevos).
func (s *semana) correrLaBase(t *testing.T, d time.Duration) {
	t.Helper()
	tx, err := s.pool.Begin(s.ctx)
	if err != nil {
		fallo(t, err)
	}
	defer tx.Rollback(s.ctx)
	if _, err := tx.Exec(s.ctx, `SET LOCAL session_replication_role = replica`); err != nil {
		fallo(t, err)
	}
	rs, err := tx.Query(s.ctx, `SELECT c.table_name, c.column_name FROM information_schema.columns c
		JOIN information_schema.tables t ON t.table_schema = c.table_schema AND t.table_name = c.table_name AND t.table_type = 'BASE TABLE'
		WHERE c.table_schema = 'public' AND c.data_type IN ('timestamp with time zone', 'timestamp without time zone', 'date')
		  AND c.table_name NOT IN ('goose_db_version', 'meses_cerrados', 'arca_tokens')
		ORDER BY 1, 2`)
	if err != nil {
		fallo(t, err)
	}
	porTabla := map[string][]string{}
	var tablas []string
	for rs.Next() {
		var tabla, col string
		if err := rs.Scan(&tabla, &col); err != nil {
			fallo(t, err)
		}
		if _, ok := porTabla[tabla]; !ok {
			tablas = append(tablas, tabla)
		}
		porTabla[tabla] = append(porTabla[tabla], col)
	}
	rs.Close()
	intervalo := fmt.Sprintf("%d microseconds", d.Microseconds())
	for _, tabla := range tablas {
		var sets []string
		for _, c := range porTabla[tabla] {
			sets = append(sets, fmt.Sprintf(`"%s" = "%s" - $1::interval`, c, c))
		}
		if _, err := tx.Exec(s.ctx, fmt.Sprintf(`UPDATE "%s" SET %s`, tabla, strings.Join(sets, ", ")), intervalo); err != nil {
			t.Fatalf("correr %s: %v", tabla, err)
		}
	}
	if err := tx.Commit(s.ctx); err != nil {
		fallo(t, err)
	}
}

// diferencia son las líneas que están en uno y no en el otro.
func diferencia(a, b string) string {
	en := map[string]int{}
	for _, l := range strings.Split(a, "\n") {
		en[l]++
	}
	var out []string
	for _, l := range strings.Split(b, "\n") {
		if en[l] > 0 {
			en[l]--
			continue
		}
		out = append(out, "+ "+l)
	}
	for l, n := range en {
		for ; n > 0; n-- {
			out = append(out, "- "+l)
		}
	}
	return strings.Join(out, "\n")
}
