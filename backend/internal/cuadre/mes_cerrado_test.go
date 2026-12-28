package cuadre

import (
	"fmt"
	"net/http"
	"strconv"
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
	// Una venta de la cola con la hora de antes de abrir la caja: no cae en
	// ningún turno (la plata está en el cajón y el arqueo la ve de más) hasta
	// que alguien la asigna al turno (AsignarVentaAlTurno).
	antesDeAbrir := time.Now().Add(-time.Minute)
	sinTurno := s.vender(t, s.ana, mostrador.VentaPedida{MedioPago: ventas.Efectivo, ContactoNombre: "Sin turno", CobradaAt: &antesDeAbrir,
		NumeroProvisorio: ptr("P-0002"), Lineas: []ventas.LineaDeVenta{s.placas(1)}})
	if n := s.num(t, `select count(*)::float8 from cash_movements where order_id = $1`, sinTurno.pedido); n != 0 {
		t.Fatalf("la venta sin turno no tiene movimiento de caja: %v", n)
	}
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
	// Y una tercera, a Obra Norte, cuyo cheque se acredita ese día: su venta
	// se factura sin CAE antes del cierre y la factura se da de baja después.
	conBaja := s.vender(t, s.ana, mostrador.VentaPedida{MedioPago: ventas.Cheque, CustomerID: &obra, ContactoNombre: "Obra Norte",
		Lineas: []ventas.LineaDeVenta{s.placas(2)}, Pagos: []ventas.PagoDeVenta{{Medio: ventas.Cheque, Importe: 96800,
			Cheque: &ventas.ChequeDePago{Tipo: "fisico", Numero: "00077703", Banco: "Galicia", FechaPago: ahora.Format("2006-01-02")}}}})
	chequeBaja := s.id(t, `select id::text from cheques where numero = '00077703'`)
	for _, e := range []string{"depositado", "acreditado"} {
		if _, err := s.cob.CambiarEstado(ctx, s.admin, chequeBaja, e, ""); err != nil {
			fallo(t, err)
		}
	}
	// Un cobro en efectivo de Constructora Sur cuyo efectivo no entró a
	// ningún turno (un recibo de antes de H132, o migrado): la plata está en
	// el cajón hasta que se asigna al turno (AsignarReciboAlTurno).
	if _, err := s.cob.CobrarACliente(ctx, s.admin, s.sur, "", "Pago a cuenta", partes(t,
		map[string]any{"medio": "efectivo", "importe": "10000"}), clave()); err != nil {
		fallo(t, err)
	}
	recibo := s.id(t, `select r.id::text from receipts r join receipt_parts x on x.receipt_id = r.id where x.medio = 'efectivo'`)
	s.exec(t, `delete from cash_movements where session_id = $1 and motivo like 'Recibo %'`, turno)
	// El arqueo: lo que el cajón tiene de verdad. La venta de la cola que
	// sincroniza después del cierre, el ingreso sin conexión, la venta sin
	// turno y el recibo están en el cajón; faltan 300.
	ventaDeLaCola, ingresoSinConexion, efectivoDelRecibo := sinTurno.total, 3000.0, 10000.0
	esperado := s.esperadoDelTurno(t, turno)
	contado := esperado - 300 + ventaDeLaCola + ingresoSinConexion + sinTurno.total + efectivoDelRecibo
	if _, err := s.mos.CerrarCaja(ctx, s.ana, turno, contado, "faltan 300", &esperado); err != nil {
		fallo(t, err)
	}
	// Mientras la venta sin turno y el recibo no están en el turno, su
	// efectivo está dos veces en los libros (el cobro y el sobrante del
	// arqueo): es lo que el panel muestra como sobrante.
	enDosLados := sinTurno.total + efectivoDelRecibo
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
	// Y uno que se reintegra y Mercado Pago vuelve a aprobar ese mismo día
	// (reintegrado_at quedaba con la fecha del primer reintegro).
	pedidoMP3 := s.id(t, `insert into orders (numero, estado, origen, tipo_entrega, subtotal, total, branch_id, contacto_nombre)
		values ('W-9003', 'pendiente', 'tienda', 'retiro', 1000, 1000, $1, 'Tienda') returning id::text`, s.central)
	mpCiclo := s.id(t, `insert into payments (order_id, tipo, proveedor, medio, monto, estado, acreditado_at)
		values ($1, 'pedido', 'mercado_pago', 'visa', 1000, 'aprobado', now()) returning id::text`, pedidoMP3)
	s.exec(t, `update payments set estado = 'reintegrado' where id = $1`, mpCiclo)
	s.exec(t, `update payments set estado = 'aprobado' where id = $1`, mpCiclo)
	for _, p := range []string{pedidoMP, pedidoMP2, pedidoMP3} {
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

	// La venta con el tercer cheque se factura hoy, antes del cierre, y ARCA
	// está caído: la factura queda sin CAE (y el cheque, en el blanco).
	s.sim.Caer(true)
	fb, err := s.fac.EmitirParaLaVenta(ctx, facturacion.PedidoDeComprobante{OrderID: conBaja.pedido, CustomerID: &obra, ReceptorNombre: "Obra Norte S.R.L.",
		Cuit: ptr("30698765433"), Lineas: []facturacion.LineaDeVenta{{Descripcion: "Fenólico 18 mm", Unidad: "placa", Cantidad: 2, PrecioUnitario: 48400}},
		UsuarioID: s.admin.UserID})
	s.sim.Caer(false)
	if err != nil || fb.InvoiceID == nil || fb.Autorizado {
		t.Fatalf("la factura sin CAE de la venta con cheque: %v %+v", err, fb)
	}
	facturaSinCAE := *fb.InvoiceID

	// ---- El contador cierra el mes.
	if _, err := s.rep.CerrarElMes(ctx, cerrado, true, s.admin.UserID, "Marta"); err != nil {
		fallo(t, err)
	}
	paqueteCerrado := func() [][]string {
		t.Helper()
		paq, err := s.paquete(t, reportes.PeriodoDelCierre(cerrado, time.Now()))
		if err != nil {
			fallo(t, err)
		}
		return paq["4-cheques"]
	}
	chequesDelCierre := paqueteCerrado()
	cajasDelMes := func() string {
		t.Helper()
		paq, err := s.paquete(t, reportes.PeriodoDelCierre(cerrado, time.Now()))
		if err != nil {
			fallo(t, err)
		}
		return fmt.Sprint(paq["5-cajas"])
	}
	cajasDelCierre := cajasDelMes()
	if len(chequesDelCierre) == 0 {
		t.Fatal("el paquete del mes cerrado tiene su planilla de cheques")
	}
	// Al cerrar se fija lo que cae en el mes: los cheques de las ventas sin
	// factura, sí; el de la venta facturada hoy (su fecha es la de la
	// factura, en este mes), no.
	if n := s.num(t, `select count(*)::float8 from cheque_estados e join cheques c on c.id = e.cheque_id
		where c.numero in ('00077701', '00077702') and e.asentado_at is not null`); n != 4 {
		t.Errorf("los cambios de estado de los cheques del mes cerrado quedan fijados: %v", n)
	}
	if n := s.num(t, `select count(*)::float8 from cheque_estados e join cheques c on c.id = e.cheque_id
		where c.numero = '00077703' and e.asentado_at is not null`); n != 0 {
		t.Errorf("el cheque cuya fecha cae en este mes no se fija: %v", n)
	}
	// El mes abierto también cuadra con lo de verdad: la Caja de los libros
	// (los dos circuitos, desde el principio) es lo que hay en el cajón (lo
	// contado, más lo que todavía está en dos lados), y Deudores es lo que el
	// listado de clientes dice que deben.
	elAbierto := func(paso string) {
		t.Helper()
		todos, err := s.rep.AsientosDelPeriodo(ctx, time.Date(2000, 1, 1, 0, 0, 0, 0, reportes.Argentina), reportes.PeriodoDelCierre(este, time.Now()).Hasta)
		if err != nil {
			fallo(t, err)
		}
		caja, deudores := 0.0, 0.0
		for _, a := range todos {
			for _, r := range a.Renglones {
				switch {
				case r.Cuenta == reportes.Cuentas.Caja:
					caja = r2(caja + r.Debe - r.Haber)
				case r.Cuenta == reportes.Cuentas.Deudores && a.Circuito != reportes.CircuitoNegro:
					deudores = r2(deudores + r.Debe - r.Haber)
				}
			}
		}
		enElCajon := s.num(t, `select coalesce(sum(coalesce(contado_corregido, contado)), 0)::float8 from cash_sessions where estado = 'cerrada'`)
		if !cerca(caja, r2(enElCajon+enDosLados)) {
			t.Errorf("%s: la Caja de los libros es %v y en el cajón hay %v (más %v en dos lados)", paso, caja, enElCajon, enDosLados)
		}
		// El listado de deudores del contador (el del paquete): su columna
		// «Con CAE (1.1.03)», en el renglón del total.
		csv, err := s.rep.CsvDeudores(ctx, time.Now(), true)
		if err != nil {
			fallo(t, err)
		}
		renglones := strings.Split(strings.TrimSpace(csv), "\r\n")
		total := strings.Split(renglones[len(renglones)-1], ";")
		listado, err := strconv.ParseFloat(strings.Replace(total[5], ",", ".", 1), 64)
		if err != nil {
			t.Fatalf("%s: el total del listado de deudores: %q %v", paso, total, err)
		}
		if !cerca(deudores, listado) {
			t.Errorf("%s: Deudores en los libros es %v y el listado de deudores dice %v", paso, deudores, listado)
		}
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
		elAbierto(paso)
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
	if f := s.id(t, `select coalesce(mes_de_instante(declarado_at), '') from cash_movements where order_id = $1`, r.OrderID); f != cerrado {
		t.Errorf("el movimiento de la caja guarda la hora de verdad: %q", f)
	}

	// El ingreso sin conexión de ese turno (el cambio que trajo alguien), que
	// llega con la caja ya arqueada.
	if res, err := mosTarde.MovimientoDiferido(ctx, s.ana, mostrador.MovimientoDiferido{Clave: clave(), BranchID: s.central, Tipo: "ingreso",
		Monto: ingresoSinConexion, Motivo: "Cambio", HechoAt: cuando, Destino: ptr("otro")}); err != nil || res["ok"] != true {
		t.Fatalf("el ingreso sin conexión: %v %v", err, res)
	}
	verificar("ingreso sin conexión")

	// La venta sin turno y el recibo se asignan al turno arqueado.
	if _, err := s.pan.AsignarVentaAlTurno(ctx, s.admin, sinTurno.pedido, turno); err != nil {
		fallo(t, err)
	}
	enDosLados = r2(enDosLados - sinTurno.total)
	verificar("venta asignada al turno")
	if _, err := s.pan.AsignarReciboAlTurno(ctx, s.admin, recibo, turno); err != nil {
		fallo(t, err)
	}
	enDosLados = r2(enDosLados - efectivoDelRecibo)
	verificar("recibo asignado al turno")
	// La pantalla de la caja muestra el turno como se contó: con todo lo que
	// estaba en el cajón, faltan 300.
	ts, _, err := s.pan.TurnosCerrados(ctx, abierta.Add(-time.Hour), time.Now().Add(time.Hour), 10, 0, "")
	if err != nil || len(ts) != 1 || ts[0].Contado == nil {
		t.Fatalf("los turnos: %v %+v", err, ts)
	}
	if d := r2(*ts[0].Contado - ts[0].Esperado); d != -300 {
		t.Errorf("el turno arqueado: contado %v, esperado %v (diferencia %v, tiene que ser -300)", *ts[0].Contado, ts[0].Esperado, d)
	}
	// Y en este mes, el ajuste del arqueo da vuelta lo que el sobrante del
	// mes cerrado tenía de esos cuatro.
	sale := 0.0
	for _, a := range conConcepto(asientosDeEste(), "Ajuste del arqueo de un mes cerrado") {
		for _, x := range a.Renglones {
			if x.Cuenta == reportes.Cuentas.Caja {
				sale = r2(sale + x.Haber - x.Debe)
			}
		}
	}
	if want := r2(ventaDeLaCola + ingresoSinConexion + sinTurno.total + efectivoDelRecibo); sale != want {
		t.Errorf("el ajuste del arqueo del mes cerrado saca de Caja %v (tiene que ser %v)", sale, want)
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
		// Por la clave y la cantidad, no por la redacción: los textos del
		// cierre se reescribieron en castellano llano (27/12/2026).
		if p.Clave == "cae-tarde" && p.Cantidad == 1 && strings.Contains(p.Detalle, "revisala") {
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
	// El que se reintegró y se volvió a aprobar ese día se reintegra hoy: el
	// reintegro es de hoy, no del primero.
	s.exec(t, `update payments set estado = 'reintegrado' where id = $1`, mpCiclo)
	if m := s.id(t, `select coalesce(mes_de_instante(reintegrado_at), '') from payments where id = $1`, mpCiclo); m != este {
		t.Errorf("el segundo reintegro va a este mes: %q", m)
	}
	verificar("reintegrado otra vez")

	// La factura sin CAE de la venta con el tercer cheque se da de baja: el
	// cheque vuelve al B, y su fecha a la del cambio de estado (del mes
	// cerrado).
	if _, err := s.fac.DarDeBaja(ctx, s.admin, facturaSinCAE, "Se cargó mal", nil); err != nil {
		fallo(t, err)
	}
	verificar("baja de la factura sin CAE de la venta con cheque")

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
	// El paquete del mes cerrado, armado de nuevo, lista los mismos cheques
	// (paquete.chequesDelMes miraba el circuito de hoy).
	// Y la planilla de cajas, con la venta de la cola y el ingreso sin
	// conexión que llegaron después del cierre (tres meses simulados: el
	// panel los suma al esperado y el sobrante del mes cerrado cambiaba).
	if a, b := cajasDelCierre, cajasDelMes(); a != b {
		t.Errorf("las cajas del paquete del mes cerrado cambiaron:\n%s\n%s", a, b)
	}
	if a, b := fmt.Sprint(chequesDelCierre), fmt.Sprint(paqueteCerrado()); a != b {
		t.Errorf("los cheques del paquete del mes cerrado cambiaron:\n%s\n%s", a, b)
	}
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

	// 9. El contador reabre el mes: lo que se corrió al mes abierto por
	// haber llegado tarde vuelve a su fecha (rectificar el mes es reabrirlo,
	// sin tocar la base a mano), y al volver a cerrarlo queda como está.
	if _, err := s.rep.CerrarElMes(ctx, cerrado, false, s.admin.UserID, "Marta"); err != nil {
		fallo(t, err)
	}
	for _, c := range []struct{ que, sql, mes string }{
		{"la factura del CAE recuperado", `select mes_de_instante(fecha_asiento) from invoices where id = '` + perdida + `'`, cerrado},
		{"el cobro de la venta de la cola", `select mes_de_instante(asentado_at) from payments where order_id = '` + r.OrderID + `'`, cerrado},
		{"el aviso tardío de Mercado Pago", `select mes_de_instante(asentado_at) from payments where id = '` + tarde + `'`, cerrado},
		{"la acreditación nueva del pago aprobado", `select mes_de_instante(asentado_at) from payments where id = '` + mpAprobado + `'`, este},
		{"el tramo de la nota con CAE tardío", `select mes_de_instante(coalesce(t.asentado_at, greatest(t.created_at, n.fecha_emision))) from payment_refunds t
			join devoluciones d on d.id = t.devolucion_id join invoices n on n.id = d.nota_id where n.id = '` + nota + `'`, este},
		{"los movimientos de la caja", `select coalesce(string_agg(distinct mes_de_instante(asentado_at), ','), 'ninguno') from cash_movements where asentado_at is not null`, "ninguno"},
	} {
		if m := s.id(t, c.sql); m != c.mes {
			t.Errorf("al reabrir, %s: en %s (tiene que ser %s)", c.que, m, c.mes)
		}
	}
	elAbierto("reabierto")
	if _, err := s.rep.CerrarElMes(ctx, cerrado, true, s.admin.UserID, "Marta"); err != nil {
		fallo(t, err)
	}
	verificar("cerrado otra vez")
	// Y lo de después del segundo cierre sigue sin cambiarlo.
	if _, err := s.cob.CobrarACliente(ctx, s.admin, s.sur, "", "Pago a cuenta", partes(t,
		map[string]any{"medio": "transferencia", "importe": "5000", "referencia": "TR-3"}), clave()); err != nil {
		fallo(t, err)
	}
	verificar("después del segundo cierre")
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
