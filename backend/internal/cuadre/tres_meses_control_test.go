package cuadre

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"mjbj/internal/caja"
	"mjbj/internal/clientes"
	"mjbj/internal/cobros"
	"mjbj/internal/compras"
	"mjbj/internal/facturacion"
	"mjbj/internal/listado"
	"mjbj/internal/reportes"
	"mjbj/internal/sqlc"
)

// raro es un pendiente del cierre que no es trabajo del contador sino un
// número que el sistema no puede dar: los libros que no dan el mayor, la
// plata en negativo, una cantidad imposible.
func raro(p reportes.PendienteDelCierre) bool {
	switch p.Clave {
	case "deudores-mayor", "proveedores-mayor":
		return true
	}
	if p.Cantidad < 0 || p.Cantidad > 100000 {
		return true
	}
	for _, c := range p.Casos {
		if c.Importe != nil && (math.IsNaN(*c.Importe) || math.Abs(*c.Importe) > 1e10) {
			return true
		}
	}
	return false
}

// saldosHasta es el saldo (debe − haber) de cada cuenta, los dos circuitos
// juntos y el blanco solo, de todos los asientos desde el principio.
func (m *tresMeses) saldosHasta(t *testing.T, hasta time.Time) (todo, blanco map[string]float64) {
	t.Helper()
	as, err := m.rep.AsientosDelPeriodo(m.ctx, time.Date(2000, 1, 1, 0, 0, 0, 0, reportes.Argentina), hasta)
	if err != nil {
		fallo(t, err)
	}
	todo, blanco = map[string]float64{}, map[string]float64{}
	for _, a := range as {
		for _, r := range a.Renglones {
			todo[r.Cuenta] = r2(todo[r.Cuenta] + r.Debe - r.Haber)
			if a.Circuito != reportes.CircuitoNegro {
				blanco[r.Cuenta] = r2(blanco[r.Cuenta] + r.Debe - r.Haber)
			}
		}
	}
	return
}

// controlDelDia es lo que se mira al terminar cada día: los cruces de las
// pantallas entre sí y con lo que la prueba sabe que pasó.
func (m *tresMeses) controlDelDia(t *testing.T, dia time.Time) {
	t.Helper()
	m.cantidades.controles++
	ctx := m.ctx
	ahora := m.reloj.ahora()
	etiqueta := dia.Format("02/01")
	mes := reportes.ResolverPeriodo("mes", ahora)
	hoy := reportes.ResolverPeriodo("hoy", ahora)
	todo := reportes.ResolverPeriodo("todo", ahora)
	pm := reportes.PeriodoDelCierre("", ahora)
	pf := facturacion.LeerPeriodo("", ahora)
	pc := compras.LeerPeriodoMensual("", ahora)
	finDelMes := reportes.PeriodoDelCierre("", ahora).Hasta

	ventasPor := map[string]any{}
	for _, corte := range []string{"producto", "cliente", "sucursal", "vendedor", "canal", "rubro"} {
		r, err := m.rep.ReporteDeVentas(ctx, corte, mes, reportes.Filtros{})
		ventasPor[corte] = arbol(t, r, err)
	}
	rh, err := m.rep.ReporteDeVentas(ctx, "sucursal", hoy, reportes.Filtros{})
	deHoy := arbol(t, rh, err)
	rt, err := m.rep.ReporteDeVentas(ctx, "cliente", todo, reportes.Filtros{})
	porClienteSiempre := arbol(t, rt, err)
	rf, err := m.rep.ReporteDeVentas(ctx, "producto", mes, reportes.Filtros{SoloFacturadas: true})
	facturadas := arbol(t, rf, err)
	rc, err := m.rep.CompararSucursales(ctx, mes, reportes.Filtros{})
	comparar := arbol(t, rc, err)
	res, err := m.fac.ResumenDe(ctx, &pf.Desde, &pf.Hasta)
	resumen := arbol(t, res, err)
	lib, err := m.fac.LibroIva(ctx, pf.Desde, pf.Hasta)
	libro := arbol(t, lib, err)
	_, tc, err := m.com.LibroIvaCompras(ctx, pc.Desde, pc.Hasta)
	libroCompras := arbol(t, tc, err)
	pos, err := m.rep.PosicionDeIvaDelMes(ctx, pm.Desde, pm.Hasta)
	posicion := arbol(t, pos, err)
	met, err := m.rep.MetricasDelResumen(ctx, mes)
	metricas := arbol(t, met, err)
	vd, err := m.rep.VentasDelDueno(ctx, ahora)
	delDueno := arbol(t, vd, err)
	nd, err := m.rep.NumerosDelDueno(ctx)
	numeros := arbol(t, nd, err)
	ph, err := m.rep.PlataHoy(ctx, ahora)
	plata := arbol(t, ph, err)
	pend, err := m.rep.PendientesDelRol(ctx, sqlc.StaffRoleAdmin)
	paraHoy := arbol(t, pend, err)
	cyv, err := m.rep.CompradoYVendidoDelMes(ctx, reportes.LeerPeriodoMensual("", ahora, reportes.Argentina), "")
	compradoVendido := arbol(t, cyv, err)
	gan, err := m.rep.ResultadoDelMes(ctx, pm)
	ganancia := arbol(t, gan, err)
	tsl, err := m.rep.TarjetasSinLiquidar(ctx, ahora.Add(time.Minute))
	if err != nil {
		fallo(t, err)
	}
	cf, err := m.pan.CajasFuertes(ctx)
	if err != nil {
		fallo(t, err)
	}
	st, err := m.sto.Listar(ctx, listado.Filtros{Limite: 100})
	grilla := arbol(t, st, err)
	ms, err := m.sto.MetricasPorSucursal(ctx, ahora)
	sucursales := arbol(t, ms, err)
	cl := clientes.Nuevo(m.pool, silencio)
	cart, err := cl.Listar(ctx, clientes.FiltrosDeClientes{}, ahora)
	cartera := arbol(t, cart, err)
	chs, err := cobros.Cheques(ctx, m.pool, "", "")
	cheques := arbol(t, chs, err)
	rdm, err := m.rep.ResumenDelMes(ctx, pm.Desde, pm.Hasta)
	cierre := arbol(t, rdm, err)
	lp, err := m.fac.ListarPagina(ctx, facturacion.Filtros{Desde: &pf.Desde, Hasta: &pf.Hasta}, 50, 0)
	listadoFacturas := arbol(t, lp, err)
	dv, _, _, err := m.fac.LibroIvaDigital(ctx, pf.Desde, pf.Hasta)
	if err != nil {
		fallo(t, err)
	}
	digital := 0.0
	for _, c := range dv {
		signo := 1.0
		if c.Codigo == 3 || c.Codigo == 8 || c.Codigo == 13 {
			signo = -1
		}
		digital = r2(digital + signo*c.Total)
	}
	fc, err := m.com.ListarFacturas(ctx, compras.FiltroDeFacturas{}, ahora)
	facturasCompra := arbol(t, fc, err)
	paq, err := m.paquete(t, pm)
	if err != nil {
		t.Fatalf("%s: el paquete: %v", etiqueta, err)
	}
	totalDe := func(archivo string, col int) float64 {
		f := paq[archivo]
		if len(f) == 0 || len(f[len(f)-1]) <= col {
			return nan()
		}
		v, err := strconv.ParseFloat(f[len(f)-1][col], 64)
		if err != nil {
			return nan()
		}
		return v
	}
	delMes, err := m.saldos(t, pm)
	if err != nil {
		fallo(t, err)
	}
	cuentaDelMes := func(circuitos, codigo string) float64 {
		total := 0.0
		for k, v := range delMes {
			for _, c := range strings.Split(circuitos, "+") {
				if strings.HasPrefix(k, c+"/"+codigo+" ") {
					total = r2(total + v)
				}
			}
		}
		return total
	}
	siempre, siempreBlanco := m.saldosHasta(t, finDelMes)
	sumaCheques := func(estado string) float64 {
		total := 0.0
		for _, c := range cheques.([]any) {
			x := c.(map[string]any)
			if x["estado"] == estado && x["sentido"] == "recibido" {
				total = r2(total + x["importe"].(float64))
			}
		}
		return total
	}
	pendiente := func(clave string) float64 {
		v := en(paraHoy, "[clave="+clave+"].cantidad")
		if v != v {
			return 0
		}
		return v
	}
	fuerte := 0.0
	for _, f := range cf {
		fuerte = r2(fuerte + f.Saldo)
	}
	enLosCajones := 0.0
	for _, v := range m.cajon {
		enLosCajones = r2(enLosCajones + v)
	}

	cruces := []cruce{
		// --- Ventas del mes
		{"Vendido en el mes (con IVA)", []vista{
			{"Reportes por producto", en(ventasPor["producto"], "totales.total")}, {"Σ filas por producto", suma(ventasPor["producto"], "filas", "total")},
			{"Σ por cliente", suma(ventasPor["cliente"], "filas", "total")}, {"Σ por sucursal", suma(ventasPor["sucursal"], "filas", "total")},
			{"Σ por vendedor", suma(ventasPor["vendedor"], "filas", "total")}, {"Σ por canal", suma(ventasPor["canal"], "filas", "total")},
			{"Σ por rubro", suma(ventasPor["rubro"], "filas", "total")},
			{"Inicio: ventas del mes", en(metricas, "ventasMes")}, {"Inicio: vendido este mes", en(delDueno, "tramos[tramo=mes].total")},
			{"Comparar sucursales", suma(comparar, "sucursales", "total")}}},
		{"Vendido hoy", []vista{{"Reportes por sucursal", en(deHoy, "totales.total")},
			{"Inicio: vendido hoy", en(delDueno, "tramos[tramo=hoy].total")}, {"Sucursales: vendido hoy", suma(sucursales, "", "ventasHoy")}}},
		{"Vendido sin IVA", []vista{{"Reportes", en(ventasPor["producto"], "totales.netoVenta")},
			{"Ganancia del mes", en(ganancia, "actual.ventasNetas")}, {"Inicio: ganancia", en(numeros, "ganancia.actual.ventasNetas")},
			{"Comprado y vendido", en(compradoVendido, "ventaNeta")}}},
		{"Costo de lo vendido", []vista{{"Reportes", ceroSiNo(en(ventasPor["producto"], "totales.costo"))}, {"Ganancia del mes", en(ganancia, "actual.costo")}}},
		// Criterio (docs/tres-meses-simulados.md): el asiento redondea el costo
		// de cada venta al centavo (el costo promedio tiene cuatro decimales) y
		// los reportes suman sin redondear: medio centavo por venta, a lo sumo.
		{"≈Costo de lo vendido en los libros", []vista{{"Ganancia del mes", en(ganancia, "actual.costo")},
			{"Asientos: CMV (los dos circuitos)", cuentaDelMes("blanco+negro", "5.2.01")}}},
		{"≈Costo repartido en cada corte", []vista{{"Reportes: total", ceroSiNo(en(ventasPor["producto"], "totales.costo"))},
			{"Σ por producto", suma(ventasPor["producto"], "filas", "costo")}, {"Σ por cliente", suma(ventasPor["cliente"], "filas", "costo")},
			{"Σ por sucursal", suma(ventasPor["sucursal"], "filas", "costo")}, {"Σ por vendedor", suma(ventasPor["vendedor"], "filas", "costo")},
			{"Σ por canal", suma(ventasPor["canal"], "filas", "costo")}}},
		{"≈Vendido sin IVA repartido en cada corte", []vista{{"Reportes: total", en(ventasPor["producto"], "totales.netoVenta")},
			{"Σ por producto", suma(ventasPor["producto"], "filas", "netoVenta")}, {"Σ por cliente", suma(ventasPor["cliente"], "filas", "netoVenta")},
			{"Σ por sucursal", suma(ventasPor["sucursal"], "filas", "netoVenta")}, {"Σ por vendedor", suma(ventasPor["vendedor"], "filas", "netoVenta")}}},
		{"≈Margen menos gastos", []vista{{"Reportes (neto − costo) − gastos + envíos", r2(ceroSiNo(en(ventasPor["producto"], "totales.netoCosteado")) - ceroSiNo(en(ventasPor["producto"], "totales.costo")) -
			en(ganancia, "actual.gastos") + en(ganancia, "actual.envios"))},
			{"Ganancia del mes", en(ganancia, "actual.resultado")}, {"Inicio: ganancia", en(numeros, "ganancia.actual.resultado")}}},
		{"Vendido sin IVA en el cierre", []vista{{"Reportes", en(ventasPor["producto"], "totales.netoVenta")},
			{"Cierre: vendido", en(cierre, "vendido.total")},
			{"Cierre: facturado + sin CAE + interno + sin factura", r2(en(cierre, "vendido.facturado.total") + en(cierre, "vendido.sinCae.total") +
				en(cierre, "vendido.interno.total") + en(cierre, "vendido.sinFactura.total"))}}},

		// --- Facturación del mes
		{"Facturado (con IVA, neto de notas de crédito)", []vista{
			{"Facturación: total del mes", en(resumen, "totalMes")}, {"Libro IVA ventas", en(libro, "totales.total")},
			{"Paquete: ventas por producto", totalDe("1-ventas-por-producto", 3)}, {"Paquete: libro IVA", totalDe("2-libro-iva-ventas", 12)},
			{"Facturación: suma del listado", en(listadoFacturas, "suma")}, {"Cierre del mes: ventas", en(cierre, "ventas.total")},
			{"Libro IVA digital (ARCA)", digital}, {"Reportes: solo facturadas", en(facturadas, "totales.total")}}},
		{"Facturado sin IVA", []vista{{"Libro IVA ventas", en(libro, "totales.neto")}, {"Asientos: Ventas", -cuentaDelMes("blanco", "4.1.01")}}},
		{"IVA débito fiscal", []vista{{"Libro IVA ventas", en(libro, "totales.iva21")}, {"Facturación: IVA del mes", en(resumen, "ivaMes")},
			{"Posición de IVA", en(posicion, "debito")}, {"Asientos: IVA débito", -cuentaDelMes("blanco", "2.1.03")}}},
		{"Sin autorizar en ARCA", []vista{{"lo que pasó", m.num(t, `select count(*)::float8 from invoices where cae is null and estado in ('emitida', 'rechazada')`)},
			{"Facturación", en(resumen, "pendientesDeAutorizar")}, {"Para hoy", pendiente("sin-cae")}}},
		{"Comprado con factura (con IVA)", []vista{{"Libro IVA compras", en(libroCompras, "total")}, {"Paquete: libro IVA compras", totalDe("3-libro-iva-compras", 11)},
			{"Cierre del mes: compras", en(cierre, "compras.total")}}},
		{"IVA crédito fiscal", []vista{{"Libro IVA compras", en(libroCompras, "iva21")}, {"Posición de IVA", en(posicion, "credito")},
			{"Asientos: IVA crédito", cuentaDelMes("blanco", "1.1.05")}}},

		// --- Lo que se debe
		{"Me deben", []vista{{"Inicio: me deben", en(numeros, "meDeben.total")},
			{"Clientes: deuda total", en(cartera, "deudaTotal")}, {"Σ por cobrar", suma(cartera, "porCobrar", "saldo")}}},
		// La deuda con el proveedor nace con el remito (compras.LaDeudaNaceConElRemito):
		// las fichas, el Inicio y el paquete la cuentan desde la recepción; las
		// facturas de compra y los asientos, desde la factura.
		{"Le debemos a los proveedores", []vista{{"Σ fichas de los proveedores", m.debemos(t)},
			{"Inicio: debo", en(numeros, "debo.total")}, {"Paquete: cuentas a pagar", totalDe("8-cuentas-a-pagar", 7)}}},
		{"Le debemos a los proveedores, con factura", []vista{{"Σ fichas − recepciones sin factura", r2(m.debemos(t) - m.num(t, `select coalesce(sum(x.monto), 0)::float8
			from supplier_movements x join goods_receipts g on g.id = x.goods_receipt_id where g.estado = 'confirmada' and `+reportes.RecepcionSinFactura))},
			{"Facturas de compra: impago", en(facturasCompra, "impago")},
			{"Asientos: Proveedores (desde el principio)", -siempreBlanco["2.1.01"]}}},

		// --- La plata
		{"Efectivo (cajones y cajas fuertes)", []vista{{"lo que pasó", r2(enLosCajones + fuerte)},
			{"Inicio: cajas + caja fuerte", r2(en(plata, "efectivo") + en(plata, "cajaFuerte"))},
			{"Asientos: Caja (los dos circuitos, desde el principio)", siempre[reportes.Cuentas.Caja]}}},
		{"Caja fuerte", []vista{{"Caja: cajas fuertes", fuerte}, {"Inicio", en(plata, "cajaFuerte")}}},
		{"Tarjetas sin liquidar", []vista{{"Tarjetas sin liquidar", tsl}, {"Cierre del mes", en(cierre, "tarjetasSinLiquidar")},
			{"Asientos: Tarjetas a acreditar (desde el principio)", siempre["1.1.13"]}}},
		{"Cheques de terceros en la casa", []vista{{"Cheques: en cartera + depositados", r2(sumaCheques("cartera") + sumaCheques("depositado"))},
			{"Inicio: cheques + depositados", r2(en(plata, "cheques.total") + en(plata, "chequesDepositados.total"))},
			{"Asientos: Valores a depositar (desde el principio)", siempre["1.1.04"]}}},
		{"Diferencias de caja del mes", []vista{{"Paquete: cajas, en los libros", totalDe("5-cajas", 6)}, {"Asientos: Diferencias de caja", -cuentaDelMes("blanco", "5.1.12")}}},

		// --- Para hoy e Inicio
		{"Pedidos sin entregar", []vista{{"Inicio", en(metricas, "pedidosSinEntregar")},
			{"Para hoy: por preparar + listos", pendiente("preparar") + pendiente("entregar")},
			{"Sucursales: sin entregar", suma(sucursales, "", "pedidosAbiertos")}}},
	}
	// Las sucursales y los vendedores.
	for _, suc := range []string{"Casa Central", "Aserradero"} {
		cruces = append(cruces, cruce{"Vendido en el mes en " + suc, []vista{
			{"Reportes por sucursal", ceroSiNo(en(ventasPor["sucursal"], "filas[etiqueta="+suc+"].total"))},
			{"Inicio por sucursal", ceroSiNo(en(delDueno, "tramos[tramo=mes].porSucursal[nombre="+suc+"].total"))},
			{"Comparar sucursales", ceroSiNo(en(comparar, "sucursales[nombre="+suc+"].total"))}}})
	}
	for _, v := range []string{"Ana", "Carla", "Beto"} {
		cruces = append(cruces, cruce{"Vendió " + v + " en el mes", []vista{
			{"Reportes por vendedor", ceroSiNo(en(ventasPor["vendedor"], "filas[etiqueta="+v+"].total"))},
			{"Inicio por vendedor", ceroSiNo(en(delDueno, "tramos[tramo=mes].porVendedor[nombre="+v+"].total"))}}})
	}
	// Cada cliente: su ficha, la suma de sus movimientos y la cartera.
	for _, c := range m.clientes {
		f, err := cl.Obtener(ctx, c.id)
		ficha := arbol(t, f, err)
		movs, _, err := cobros.Historial(ctx, sqlc.New(m.pool), c.id, nil, "", 5000)
		if err != nil {
			fallo(t, err)
		}
		historial := 0.0
		for _, x := range movs {
			if x.Importe != nil {
				historial = r2(historial + *x.Importe)
			}
		}
		vs := []vista{{"Ficha: saldo", en(ficha, "saldo")}, {"Ficha: Σ de los movimientos", historial}}
		// Lo comprado de la cartera son los pedidos tomados; Reportes, lo
		// vendido (entregado o facturado): se cruzan con todo entregado.
		abiertos := m.num(t, `select count(*)::float8 from orders where customer_id = $1 and estado not in ('entregado', 'cancelado')`, c.id)
		if v := en(cartera, "porCobrar[nombre="+c.nombre+"].saldo"); v == v {
			vs = append(vs, vista{"Clientes: por cobrar", v})
		}
		if v := en(cartera, "porCobrar[nombre="+c.nombre+"].saldo"); v == v && abiertos == 0 {
			cruces = append(cruces, cruce{"Le vendimos a " + c.nombre + " (siempre)", []vista{
				{"Reportes por cliente", ceroSiNo(en(porClienteSiempre, "filas[clave="+c.id+"].total"))},
				{"Clientes: comprado", en(cartera, "porCobrar[nombre="+c.nombre+"].totalComprado")}}})
		}
		cruces = append(cruces, cruce{"Cuenta corriente de " + c.nombre, vs})
	}
	// El stock de cada medida en cada sucursal: lo que la prueba sabe, la
	// tabla, el libro de movimientos, la grilla y las existencias del paquete.
	for _, p := range m.productos {
		for _, suc := range []string{m.central, m.aserradero} {
			nombre := m.nombreSucursal(suc)
			var qty, reservado, movs float64
			if err := m.pool.QueryRow(ctx, `select i.qty::float8, coalesce(i.reservado, 0)::float8,
				coalesce((select sum(x.qty) from inventory_movements x where x.variant_id = i.variant_id and x.branch_id = i.branch_id), 0)::float8
				from inventory i where i.variant_id = $1 and i.branch_id = $2`, p.variante, suc).Scan(&qty, &reservado, &movs); err != nil {
				fallo(t, err)
			}
			cruces = append(cruces, cruce{p.nombre + " en " + nombre, []vista{{"lo que pasó", m.fisico[[2]string{p.variante, suc}]},
				{"Stock (tabla)", qty}, {"Σ movimientos de stock", movs},
				{"Stock (grilla)", ceroSiNo(en(grilla, "filas[variantId="+p.variante+"].sucursales[nombre="+nombre+"].qty"))}}})
			if qty < 0 || reservado < 0 || reservado > qty+0.001 {
				t.Errorf("%s: %s en %s: físico %v, reservado %v", etiqueta, p.nombre, nombre, qty, reservado)
			}
		}
	}
	// Medio centavo por venta del mes: lo que puede separar la suma de los
	// costos redondeados uno por uno de la suma sin redondear.
	m.redondeo = 0.005*m.num(t, `select count(*)::float8 from orders where created_at >= $1`, *mes.Desde) + 0.011
	// Con comprobantes esperando el CAE (ARCA caído desde la tarde),
	// Facturación, el paquete y Reportes cuentan lo emitido, y el libro IVA,
	// el cierre y los asientos (la venta y su costo) lo autorizado: se cruzan
	// cuando ARCA los autorizó (criterio, docs/tres-meses-simulados.md).
	if m.num(t, `select count(*)::float8 from invoices where cae is null and estado in ('emitida', 'rechazada')`) > 0 {
		var quedan []cruce
		for _, c := range cruces {
			if c.nombre != "Facturado (con IVA, neto de notas de crédito)" && c.nombre != "≈Costo de lo vendido en los libros" {
				quedan = append(quedan, c)
			}
		}
		cruces = quedan
	}
	m.cruzarCallado(t, etiqueta, cruces)

	// Ningún pendiente raro en el cierre del mes en curso.
	pc2, err := m.rep.PendientesDelCierre(ctx, pm.Desde, pm.Hasta)
	if err != nil {
		t.Errorf("%s: los pendientes del cierre: %v", etiqueta, err)
	}
	for _, x := range pc2 {
		if raro(x) {
			t.Errorf("%s: pendiente raro en el cierre del mes: %s", etiqueta, comoTexto(x))
		}
	}
	// Deudores en los libros es lo que el listado del contador dice que deben.
	csv, err := m.rep.CsvDeudores(ctx, ahora, true)
	if err != nil {
		fallo(t, err)
	}
	renglones := strings.Split(strings.TrimSpace(csv), "\r\n")
	total := strings.Split(renglones[len(renglones)-1], ";")
	if len(total) > 5 {
		listado, _ := strconv.ParseFloat(strings.Replace(total[5], ",", ".", 1), 64)
		if !cerca(siempreBlanco[reportes.Cuentas.Deudores], listado) {
			t.Errorf("%s: Deudores en los libros es %v y el listado de deudores dice %v", etiqueta, siempreBlanco[reportes.Cuentas.Deudores], listado)
		}
	}
	// Los meses cerrados no cambiaron, y el atajo de los saldos da lo mismo
	// que sumar desde el principio.
	m.losCerradosNoCambian(t, etiqueta, false)
	_ = caja.SaldoDeCajaFuerteSQL
}

func (m *tresMeses) debemos(t *testing.T) float64 {
	t.Helper()
	total := 0.0
	for _, p := range m.proveedores {
		f, err := m.com.ObtenerProveedor(m.ctx, p)
		total = r2(total + en(arbol(t, f, err), "saldo"))
	}
	return total
}

func comoTexto(p reportes.PendienteDelCierre) string {
	out := fmt.Sprintf("%s (%d): %s", p.Titulo, p.Cantidad, p.Detalle)
	for _, c := range p.Casos {
		if c.Importe != nil {
			out += fmt.Sprintf(" · %s %v", c.Nombre, *c.Importe)
		} else {
			out += " · " + c.Nombre
		}
	}
	return out
}

func ceroSiNo(v float64) float64 {
	if v != v {
		return 0
	}
	return v
}

// cruzarCallado es cruzar sin la tabla en el registro (noventa días de
// tablas no se leen): solo lo que no cierra.
func (m *tresMeses) cruzarCallado(t *testing.T, dia string, cruces []cruce) {
	t.Helper()
	for _, c := range cruces {
		ok := true
		tolerancia := 0.011
		if strings.HasPrefix(c.nombre, "≈") {
			tolerancia = m.redondeo
		}
		for _, v := range c.vistas[1:] {
			if !(math.Abs(v.valor-c.vistas[0].valor) < tolerancia) {
				ok = false
			}
		}
		if ok {
			continue
		}
		var detalle []string
		for _, v := range c.vistas {
			detalle = append(detalle, fmt.Sprintf("%s = %v", v.donde, v.valor))
		}
		t.Errorf("%s: %s no cierra: %s", dia, c.nombre, strings.Join(detalle, " · "))
	}
}

// losCerradosNoCambian: cada mes cerrado, armado de nuevo, es el que se le
// mandó al estudio (asientos de los dos circuitos y, al final, el paquete), y
// el atajo de los saldos da lo mismo que sumar desde el principio.
func (m *tresMeses) losCerradosNoCambian(t *testing.T, dia string, conPaquete bool) {
	t.Helper()
	for _, mes := range m.cerrados {
		p := reportes.PeriodoDelCierre(mes, m.reloj.ahora())
		vivos, err := m.rep.AsientosDelPeriodo(m.ctx, p.Desde, p.Hasta)
		if err != nil {
			fallo(t, err)
		}
		c := m.congelados[mes]
		if b := reportes.CsvAsientos(vivos, "blanco"); b != c.blanco {
			t.Errorf("%s: los asientos de %s cambiaron (blanco):\n%s", dia, mes, diferencia(c.blanco, b))
		}
		if b := reportes.CsvAsientos(vivos, reportes.CircuitoNegro); b != c.negro {
			t.Errorf("%s: los asientos de %s cambiaron (B):\n%s", dia, mes, diferencia(c.negro, b))
		}
		con, sin, err := m.rep.RevisarElAtajo(m.ctx, mes)
		if err != nil {
			fallo(t, err)
		}
		if con != sin {
			t.Errorf("%s: hasta %s, con lo guardado %+v y desde el principio %+v", dia, mes, con, sin)
		}
		if conPaquete {
			paq, err := m.paquete(t, p)
			if err != nil {
				fallo(t, err)
			}
			for archivo, filas := range c.paquete {
				if a, b := fmt.Sprint(filas), fmt.Sprint(paq[archivo]); a != b {
					t.Errorf("%s: el paquete de %s cambió (%s):\n%s", dia, mes, archivo, diferencia(strings.Join(filasComoTexto(filas), "\n"), strings.Join(filasComoTexto(paq[archivo]), "\n")))
				}
			}
		}
	}
	if len(m.cerrados) > 0 {
		este := m.reloj.ahora().In(reportes.Argentina).Format("2006-01")
		con, sin, err := m.rep.RevisarElAtajo(m.ctx, este)
		if err != nil {
			fallo(t, err)
		}
		if con != sin {
			t.Errorf("%s: hasta %s, con lo guardado %+v y desde el principio %+v", dia, este, con, sin)
		}
	}
}

func filasComoTexto(filas [][]string) []string {
	out := make([]string, len(filas))
	for i, f := range filas {
		out[i] = strings.Join(f, " | ")
	}
	return out
}

// alFinal: los congelados de cada mes cerrado, con el paquete entero.
func (m *tresMeses) alFinal(t *testing.T) {
	t.Helper()
	m.losCerradosNoCambian(t, "al final", true)
}
