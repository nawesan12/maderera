package cuadre

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"mjbj/internal/clientes"
	"mjbj/internal/cobros"
	"mjbj/internal/compras"
	"mjbj/internal/facturacion"
	"mjbj/internal/listado"
	"mjbj/internal/reportes"
	"mjbj/internal/sqlc"
)

// arbol pasa una vista a lo que ve la pantalla: el JSON de la respuesta.
func arbol(t *testing.T, v any, err error) any {
	t.Helper()
	if err != nil {
		fallo(t, err)
	}
	b, _ := json.Marshal(v)
	var x any
	_ = json.Unmarshal(b, &x)
	return x
}

// en lee un número de una vista por su camino: «totales.total»,
// «filas[etiqueta=Ana].total», «tramos[tramo=mes].porSucursal[nombre=Aserradero].total»
// o «filas#» (cuántos hay). Lo que no está es NaN, para que no cierre.
func en(v any, camino string) float64 {
	partes := strings.Split(camino, ".")
	for _, p := range partes {
		contar := strings.HasSuffix(p, "#")
		p = strings.TrimSuffix(p, "#")
		clave, filtro, _ := strings.Cut(p, "[")
		if clave != "" {
			m, ok := v.(map[string]any)
			if !ok {
				return nan()
			}
			v = m[clave]
		}
		if filtro != "" {
			filtro = strings.TrimSuffix(filtro, "]")
			l, ok := v.([]any)
			if !ok {
				return nan()
			}
			k, val, _ := strings.Cut(filtro, "=")
			var hallado any
			for _, e := range l {
				if m, ok := e.(map[string]any); ok && fmt.Sprint(m[k]) == val {
					hallado = e
					break
				}
			}
			if hallado == nil {
				return nan()
			}
			v = hallado
		}
		if contar {
			l, _ := v.([]any)
			return float64(len(l))
		}
	}
	switch x := v.(type) {
	case float64:
		return x
	case string:
		if f, err := strconv.ParseFloat(x, 64); err == nil {
			return f
		}
	}
	return nan()
}

func nan() float64 { var z float64; return z / z }

// suma es la suma de un campo en cada elemento de una lista.
func suma(v any, lista, campo string) float64 {
	m, _ := v.(map[string]any)
	var l []any
	if lista == "" {
		l, _ = v.([]any)
	} else {
		l, _ = m[lista].([]any)
	}
	total := 0.0
	for _, e := range l {
		total = r2(total + en(e, campo))
	}
	return total
}

// cruce es un renglón de la tabla: un número y todas las pantallas que lo
// muestran. Cierra si todas dan lo mismo (y lo esperado, si se dice).
type cruce struct {
	nombre string
	vistas []vista
}

type vista struct {
	donde string
	valor float64
}

func (s *semana) cruzar(t *testing.T, cruces []cruce) {
	t.Helper()
	var tabla strings.Builder
	for _, c := range cruces {
		ok := true
		for _, v := range c.vistas[1:] {
			if !cerca(v.valor, c.vistas[0].valor) {
				ok = false
			}
		}
		marca := "cierra"
		if !ok {
			marca = "NO CIERRA"
			var detalle []string
			for _, v := range c.vistas {
				detalle = append(detalle, fmt.Sprintf("%s = %v", v.donde, v.valor))
			}
			t.Errorf("%s no cierra: %s", c.nombre, strings.Join(detalle, " · "))
		}
		var dondes []string
		for _, v := range c.vistas {
			dondes = append(dondes, v.donde)
		}
		fmt.Fprintf(&tabla, "| %s | %s | %v | %s |\n", c.nombre, strings.Join(dondes, " = "), c.vistas[0].valor, marca)
	}
	t.Logf("Cruces:\n%s", tabla.String())
}

// todasLasVistas lee cada pantalla al final de la semana y cruza los
// números entre sí y con lo que pasó.
func (s *semana) todasLasVistas(t *testing.T, e esperado) {
	t.Helper()
	ctx := s.ctx
	ahora := time.Now()
	todo := reportes.ResolverPeriodo("todo", ahora)
	mes := reportes.ResolverPeriodo("mes", ahora)
	pm := reportes.PeriodoDelCierre("", ahora)
	pf := facturacion.LeerPeriodo("", ahora)
	pc := compras.LeerPeriodoMensual("", ahora)

	ventasPor := map[string]any{}
	for _, corte := range []string{"producto", "cliente", "sucursal", "vendedor", "canal", "rubro"} {
		r, err := s.rep.ReporteDeVentas(ctx, corte, todo, reportes.Filtros{})
		ventasPor[corte] = arbol(t, r, err)
	}
	rf, err := s.rep.ReporteDeVentas(ctx, "producto", todo, reportes.Filtros{SoloFacturadas: true})
	facturadas := arbol(t, rf, err)
	rc, err := s.rep.CompararSucursales(ctx, mes, reportes.Filtros{})
	comparar := arbol(t, rc, err)
	res, err := s.fac.ResumenDe(ctx, &pf.Desde, &pf.Hasta)
	resumen := arbol(t, res, err)
	lib, err := s.fac.LibroIva(ctx, pf.Desde, pf.Hasta)
	libro := arbol(t, lib, err)
	_, tc, err := s.com.LibroIvaCompras(ctx, pc.Desde, pc.Hasta)
	libroCompras := arbol(t, tc, err)
	pos, err := s.rep.PosicionDeIvaDelMes(ctx, pm.Desde, pm.Hasta)
	posicion := arbol(t, pos, err)
	met, err := s.rep.MetricasDelResumen(ctx, mes)
	metricas := arbol(t, met, err)
	vd, err := s.rep.VentasDelDueno(ctx, ahora)
	delDueno := arbol(t, vd, err)
	nd, err := s.rep.NumerosDelDueno(ctx)
	numeros := arbol(t, nd, err)
	ph, err := s.rep.PlataHoy(ctx, ahora)
	plata := arbol(t, ph, err)
	pend, err := s.rep.PendientesDelRol(ctx, sqlc.StaffRoleAdmin)
	paraHoy := arbol(t, pend, err)
	cb, err := s.rep.Cobranzas(ctx, todo, 50, 0)
	cobranzas := arbol(t, cb, err)
	cyv, err := s.rep.CompradoYVendidoDelMes(ctx, reportes.LeerPeriodoMensual("", ahora, reportes.Argentina), "")
	compradoVendido := arbol(t, cyv, err)
	gan, err := s.rep.ResultadoDelMes(ctx, pm)
	ganancia := arbol(t, gan, err)
	tsl, err := s.rep.TarjetasSinLiquidar(ctx, ahora.Add(time.Hour))
	if err != nil {
		fallo(t, err)
	}
	turnos, _, err := s.pan.TurnosCerrados(ctx, ahora.AddDate(0, 0, -7), ahora.Add(time.Hour), 50, 0, "")
	cajas := arbol(t, turnos, err)
	difs, err := s.pan.DiferenciasPorPersona(ctx, ahora.AddDate(0, 0, -7), ahora.Add(time.Hour))
	diferencias := arbol(t, difs, err)
	cf, err := s.pan.CajasFuertes(ctx)
	fuertes := arbol(t, cf, err)
	st, err := s.sto.Listar(ctx, listado.Filtros{Limite: 50})
	grilla := arbol(t, st, err)
	ms, err := s.sto.MetricasPorSucursal(ctx, ahora)
	sucursales := arbol(t, ms, err)
	pe, err := s.sto.Perdidas(ctx, ahora.In(reportes.Argentina).Year(), "")
	perdidas := arbol(t, pe, err)
	cart, err := clientes.Nuevo(s.pool, silencio).Listar(ctx, clientes.FiltrosDeClientes{}, ahora)
	cartera := arbol(t, cart, err)
	ficha := func(id string) any {
		f, err := clientes.Nuevo(s.pool, silencio).Obtener(ctx, id)
		return arbol(t, f, err)
	}
	prov, err := s.com.ObtenerProveedor(ctx, s.proveedor)
	proveedor := arbol(t, prov, err)
	chs, err := cobros.Cheques(ctx, s.pool, "", "")
	cheques := arbol(t, chs, err)
	rdm, err := s.rep.ResumenDelMes(ctx, pm.Desde, pm.Hasta)
	cierre := arbol(t, rdm, err)
	lp, err := s.fac.ListarPagina(ctx, facturacion.Filtros{Desde: &pf.Desde, Hasta: &pf.Hasta}, 50, 0)
	listadoFacturas := arbol(t, lp, err)
	dv, _, _, err := s.fac.LibroIvaDigital(ctx, pf.Desde, pf.Hasta)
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
	historial := func(cliente string) float64 {
		movs, _, err := cobros.Historial(ctx, sqlc.New(s.pool), cliente, nil, "", 200)
		if err != nil {
			fallo(t, err)
		}
		total := 0.0
		for _, m := range movs {
			if m.Importe != nil {
				total = r2(total + *m.Importe)
			}
		}
		return total
	}
	fc, err := s.com.ListarFacturas(ctx, compras.FiltroDeFacturas{}, ahora)
	facturasCompra := arbol(t, fc, err)
	paq, err := s.paquete(t, pm)
	if err != nil {
		fallo(t, err)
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
	filaDe := func(archivo, primera string, col int) float64 {
		for _, f := range paq[archivo] {
			for _, c := range f {
				if c == primera && len(f) > col {
					v, _ := strconv.ParseFloat(f[col], 64)
					return v
				}
			}
		}
		return nan()
	}
	saldo, err := s.saldos(t, pm)
	if err != nil {
		fallo(t, err)
	}
	cuenta := func(circuitos string, codigo string) float64 {
		total := 0.0
		for k, v := range saldo {
			for _, c := range strings.Split(circuitos, "+") {
				if strings.HasPrefix(k, c+"/"+codigo+" ") {
					total = r2(total + v)
				}
			}
		}
		return total
	}
	sumaCheques := func(estado, sentido string) float64 {
		total := 0.0
		for _, c := range cheques.([]any) {
			m := c.(map[string]any)
			if (estado == "" || m["estado"] == estado) && (sentido == "" || m["sentido"] == sentido) {
				total = r2(total + m["importe"].(float64))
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
	cobros := func(tipos ...string) float64 {
		n := 0.0
		for _, f := range cobranzas.(map[string]any)["filas"].([]any) {
			for _, tipo := range tipos {
				if f.(map[string]any)["tipo"] == tipo {
					n++
				}
			}
		}
		return n
	}
	porMedio := func(medio string) float64 { return en(cobranzas, "porMedio[medio="+medio+"].total") }
	turno := func(sucursal, abrio string, i int) any {
		n := 0
		for _, x := range cajas.([]any) {
			m := x.(map[string]any)
			if m["sucursal"] == sucursal && m["abiertaPor"] == abrio {
				if n == i {
					return m
				}
				n++
			}
		}
		return nil
	}
	diferenciaDe := func(x any) float64 { return r2(en(x, "contado") - en(x, "esperado")) }
	sumaDiferencias := 0.0
	for _, x := range cajas.([]any) {
		sumaDiferencias = r2(sumaDiferencias + diferenciaDe(x))
	}
	cierreDe := func(x any, medio string, cobranza bool) float64 {
		total := 0.0
		for _, c := range x.(map[string]any)["cierre"].([]any) {
			m := c.(map[string]any)
			if m["medioPago"] == medio && m["cobranza"] == cobranza && m["devolucion"] == false {
				total = r2(total + m["total"].(float64))
			}
		}
		return total
	}
	placa := "variantId=" + s.placa
	sur, gomez := ficha(s.sur), ficha(s.gomez)
	efectivoCobrado := porMedio("efectivo")

	s.cruzar(t, []cruce{
		// --- Ventas
		{"Vendido en la semana (con IVA)", []vista{{"lo que pasó", e.vendido},
			{"Reportes por producto", en(ventasPor["producto"], "totales.total")}, {"Σ filas por producto", suma(ventasPor["producto"], "filas", "total")},
			{"Σ por cliente", suma(ventasPor["cliente"], "filas", "total")}, {"Σ por sucursal", suma(ventasPor["sucursal"], "filas", "total")},
			{"Σ por vendedor", suma(ventasPor["vendedor"], "filas", "total")}, {"Σ por canal", suma(ventasPor["canal"], "filas", "total")},
			{"Σ por rubro", suma(ventasPor["rubro"], "filas", "total")},
			{"Inicio: ventas del mes", en(metricas, "ventasMes")}, {"Inicio: vendido este mes", en(delDueno, "tramos[tramo=mes].total")},
			{"Inicio: vendido hoy", en(delDueno, "tramos[tramo=hoy].total")}, {"Comparar sucursales", suma(comparar, "sucursales", "total")}}},
		{"Vendido en Casa Central", []vista{{"lo que pasó", e.central},
			{"Reportes por sucursal", en(ventasPor["sucursal"], "filas[etiqueta=Casa Central].total")},
			{"Inicio por sucursal", en(delDueno, "tramos[tramo=mes].porSucursal[nombre=Casa Central].total")},
			{"Sucursales: vendido hoy", en(sucursales, "[nombre=Casa Central].ventasHoy")},
			{"Comparar sucursales", en(comparar, "sucursales[nombre=Casa Central].total")}}},
		{"Vendido en el Aserradero", []vista{{"lo que pasó", e.aserradero},
			{"Reportes por sucursal", en(ventasPor["sucursal"], "filas[etiqueta=Aserradero].total")},
			{"Inicio por sucursal", en(delDueno, "tramos[tramo=mes].porSucursal[nombre=Aserradero].total")},
			{"Sucursales: vendido hoy", en(sucursales, "[nombre=Aserradero].ventasHoy")},
			{"Comparar sucursales", en(comparar, "sucursales[nombre=Aserradero].total")}}},
		{"Vendió Ana", []vista{{"lo que pasó", e.ana},
			{"Reportes por vendedor", en(ventasPor["vendedor"], "filas[etiqueta=Ana].total")},
			{"Inicio por vendedor", en(delDueno, "tramos[tramo=mes].porVendedor[nombre=Ana].total")}}},
		{"Vendió Beto", []vista{{"lo que pasó", e.beto},
			{"Reportes por vendedor", en(ventasPor["vendedor"], "filas[etiqueta=Beto].total")},
			{"Inicio por vendedor", en(delDueno, "tramos[tramo=mes].porVendedor[nombre=Beto].total")}}},
		{"Le vendimos a Constructora Sur", []vista{{"lo que pasó", 580800},
			{"Reportes por cliente", en(ventasPor["cliente"], "filas[clave="+s.sur+"].total")},
			{"Clientes: comprado", en(cartera, "porCobrar[nombre=Constructora Sur].totalComprado")}}},
		{"Le vendimos a Ana Gómez", []vista{{"lo que pasó", e.gomez},
			{"Reportes por cliente", en(ventasPor["cliente"], "filas[etiqueta=Ana Gómez].total")},
			{"Clientes: comprado", en(cartera, "porCobrar[nombre=Ana Gómez].totalComprado")}}},
		{"Placas vendidas", []vista{{"lo que pasó", e.placas},
			{"Reportes por producto", en(ventasPor["producto"], "filas[detalle=18 mm].cantidad")},
			{"Comprado y vendido", en(compradoVendido, "filas["+placa+"].vendido")}}},
		{"Vendido sin IVA", []vista{{"Reportes", en(ventasPor["producto"], "totales.netoVenta")},
			{"Ganancia del mes", en(ganancia, "actual.ventasNetas")}, {"Inicio: ganancia", en(numeros, "ganancia.actual.ventasNetas")},
			{"Comprado y vendido", en(compradoVendido, "ventaNeta")}}},
		{"Costo de lo vendido", []vista{{"lo que pasó", e.costo},
			{"Reportes", en(ventasPor["producto"], "totales.costo")}, {"Ganancia del mes", en(ganancia, "actual.costo")},
			{"Asientos: CMV (los dos circuitos)", cuenta("blanco+negro", "5.2.01")}}},
		{"Costo repartido en cada corte", []vista{{"Reportes: total", en(ventasPor["producto"], "totales.costo")},
			{"Σ por producto", suma(ventasPor["producto"], "filas", "costo")}, {"Σ por cliente", suma(ventasPor["cliente"], "filas", "costo")},
			{"Σ por sucursal", suma(ventasPor["sucursal"], "filas", "costo")}, {"Σ por vendedor", suma(ventasPor["vendedor"], "filas", "costo")},
			{"Σ por canal", suma(ventasPor["canal"], "filas", "costo")}}},
		{"Vendido sin IVA repartido en cada corte", []vista{{"Reportes: total", en(ventasPor["producto"], "totales.netoVenta")},
			{"Σ por producto", suma(ventasPor["producto"], "filas", "netoVenta")}, {"Σ por cliente", suma(ventasPor["cliente"], "filas", "netoVenta")},
			{"Σ por sucursal", suma(ventasPor["sucursal"], "filas", "netoVenta")}, {"Σ por vendedor", suma(ventasPor["vendedor"], "filas", "netoVenta")}}},
		{"Margen", []vista{{"Reportes (neto − costo)", r2(en(ventasPor["producto"], "totales.netoCosteado") - en(ventasPor["producto"], "totales.costo"))},
			{"Ganancia del mes", en(ganancia, "actual.resultado")}, {"Inicio: ganancia", en(numeros, "ganancia.actual.resultado")}}},

		// --- Facturación
		{"Facturado (con IVA, neto de notas de crédito)", []vista{{"lo que pasó", e.facturado},
			{"Facturación: total del mes", en(resumen, "totalMes")}, {"Libro IVA ventas", en(libro, "totales.total")},
			{"Reportes: solo facturadas", en(facturadas, "totales.total")},
			{"Paquete: ventas por producto", totalDe("1-ventas-por-producto", 3)}, {"Paquete: libro IVA", totalDe("2-libro-iva-ventas", 12)}}},
		{"Facturado (otras pantallas)", []vista{{"lo que pasó", e.facturado},
			{"Facturación: suma del listado", en(listadoFacturas, "suma")}, {"Cierre del mes: ventas", en(cierre, "ventas.total")},
			{"Libro IVA digital (ARCA)", digital}}},
		{"Vendido sin IVA en el cierre", []vista{{"Reportes", en(ventasPor["producto"], "totales.netoVenta")},
			{"Cierre: vendido", en(cierre, "vendido.total")},
			{"Cierre: facturado + sin CAE + interno + sin factura", r2(en(cierre, "vendido.facturado.total") + en(cierre, "vendido.sinCae.total") +
				en(cierre, "vendido.interno.total") + en(cierre, "vendido.sinFactura.total"))}}},
		{"Facturado sin IVA", []vista{{"Libro IVA ventas", en(libro, "totales.neto")},
			{"Reportes: solo facturadas", en(facturadas, "totales.netoVenta")}, {"Asientos: Ventas", -cuenta("blanco", "4.1.01")}}},
		{"IVA débito fiscal", []vista{{"Libro IVA ventas", en(libro, "totales.iva21")}, {"Facturación: IVA del mes", en(resumen, "ivaMes")},
			{"Posición de IVA", en(posicion, "debito")}, {"Asientos: IVA débito", -cuenta("blanco", "2.1.03")}}},
		{"Sin autorizar en ARCA", []vista{{"lo que pasó", 0}, {"Facturación", en(resumen, "pendientesDeAutorizar")}, {"Para hoy", pendiente("sin-cae")}}},
		{"Comprado con factura (con IVA)", []vista{{"lo que pasó", e.comprado},
			{"Libro IVA compras", en(libroCompras, "total")}, {"Paquete: libro IVA compras", totalDe("3-libro-iva-compras", 11)},
			{"Cierre del mes: compras", en(cierre, "compras.total")}}},
		{"IVA crédito fiscal", []vista{{"Libro IVA compras", en(libroCompras, "iva21")}, {"Posición de IVA", en(posicion, "credito")},
			{"Asientos: IVA crédito", cuenta("blanco", "1.1.05")}}},

		// --- Cuentas corrientes
		{"Debe Constructora Sur", []vista{{"lo que pasó", 80800}, {"Ficha", en(sur, "saldo")},
			{"Clientes: por cobrar", en(cartera, "porCobrar[nombre=Constructora Sur].saldo")},
			{"Paquete: deudores", filaDe("7-deudores", "Constructora Sur S.A.", 4)}, {"Asientos: Deudores", cuenta("blanco", "1.1.03")}}},
		{"Cuenta corriente de Constructora Sur", []vista{{"Ficha: saldo", en(sur, "saldo")}, {"Ficha: Σ de los movimientos", historial(s.sur)}}},
		{"Cuenta corriente de Ana Gómez", []vista{{"Ficha: saldo", en(gomez, "saldo")}, {"Ficha: Σ de los movimientos", historial(s.gomez)}}},
		{"Debe Ana Gómez (sin factura, el cheque rebotó)", []vista{{"lo que pasó", e.debeGomez}, {"Ficha", en(gomez, "saldo")},
			{"Clientes: por cobrar", en(cartera, "porCobrar[nombre=Ana Gómez].saldo")}}},
		{"Me deben", []vista{{"lo que pasó", 80800 + e.debeGomez}, {"Inicio: me deben", en(numeros, "meDeben.total")},
			{"Clientes: deuda total", en(cartera, "deudaTotal")}, {"Σ por cobrar", suma(cartera, "porCobrar", "saldo")}}},
		{"Le debemos al proveedor", []vista{{"lo que pasó", e.comprado - 1000000}, {"Inicio: debo", en(numeros, "debo.total")},
			{"Ficha del proveedor", en(proveedor, "saldo")}, {"Facturas de compra: impago", en(facturasCompra, "impago")}, {"Paquete: cuentas a pagar", totalDe("8-cuentas-a-pagar", 7)},
			{"Asientos: Proveedores", -cuenta("blanco", "2.1.01")}}},

		// --- La plata
		{"Transferencias", []vista{{"lo que pasó", e.transferencias}, {"Cobranzas", porMedio("transferencia")},
			{"Inicio: entró al banco", en(plata, "bancoEntro")}}},
		{"Mercado Pago", []vista{{"lo que pasó", e.mercadoPago}, {"Cobranzas", porMedio("mercado_pago")}, {"Inicio", en(plata, "mercadoPago")}}},
		{"Banco y Mercado Pago en los asientos", []vista{{"lo que pasó", e.transferencias + e.mercadoPago}, {"Asientos: Banco (los dos circuitos)", cuenta("blanco+negro", "1.1.02")}}},
		{"Tarjeta de débito", []vista{{"lo que pasó", e.debito}, {"Cobranzas", porMedio("tarjeta_debito")}, {"Inicio: tarjetas", en(plata, "tarjetas")},
			{"Tarjetas sin liquidar", tsl}, {"Cierre del mes: tarjetas sin liquidar", en(cierre, "tarjetasSinLiquidar")}, {"Asientos: Tarjetas a acreditar", cuenta("blanco", "1.1.13")},
			{"Caja: cierre del lunes", cierreDe(turno("Casa Central", "Ana", 1), "debito", false)}}},
		{"Cheques en cartera", []vista{{"lo que pasó", 200000}, {"Cobranzas", porMedio("cheque")}, {"Inicio: cheques", en(plata, "cheques.total")},
			{"Cheques: en cartera", sumaCheques("cartera", "recibido")}, {"Asientos: Valores a depositar", cuenta("blanco", "1.1.04")}}},
		{"Cheque rechazado", []vista{{"lo que pasó", 48400}, {"Cheques: rechazados", sumaCheques("rechazado", "recibido")},
			{"Paquete: cheques", filaDe("4-cheques", "00067890", 7)}}},
		{"Cheques rechazados (cuántos)", []vista{{"lo que pasó", 1}, {"Para hoy", pendiente("cheques-rechazados")}}},
		{"E-cheq entregado al proveedor", []vista{{"lo que pasó", 1000000}, {"Cheques: entregados", sumaCheques("", "entregado")},
			{"Asientos: Cheques diferidos a pagar", -cuenta("blanco", "2.1.07")}}},
		{"Efectivo (cajones y caja fuerte)", []vista{{"lo que pasó", e.efectivo},
			{"Inicio: cajas + caja fuerte", r2(en(plata, "efectivo") + en(plata, "cajaFuerte"))},
			{"Cobranzas en efectivo + fondos − devolución − faltante", r2(efectivoCobrado + 30000 - 45980 - 500)},
			{"Asientos: Caja (los dos circuitos)", cuenta("blanco+negro", "1.1.01")}}},
		{"Caja fuerte", []vista{{"lo que pasó", 80000}, {"Caja: cajas fuertes", en(fuertes, "[sucursal=Casa Central].saldo")}, {"Inicio", en(plata, "cajaFuerte")}}},
		{"Faltante de caja", []vista{{"lo que pasó", -500}, {"Caja: Σ diferencias de los turnos", sumaDiferencias},
			{"Caja: diferencias por persona", -en(diferencias, "[nombre=Ana].faltante")}, {"Paquete: cajas", totalDe("5-cajas", 5)},
			{"Asientos: Diferencias de caja", -cuenta("blanco", "5.1.12")}}},
		{"Efectivo de ventas del turno del lunes", []vista{{"lo que pasó", 141960}, {"Caja: cierre por medio", cierreDe(turno("Casa Central", "Ana", 1), "efectivo", false)},
			{"Caja: ventas del turno", en(turno("Casa Central", "Ana", 1), "ventas")}}},
		{"Cobros y devoluciones listados", []vista{{"lo que pasó", e.recibos + 2}, {"Cobranzas: cobros", cobros("recibo", "en-linea")},
			{"Cobranzas: «N cobros» de la tarjeta", en(cobranzas, "total") - en(cobranzas, "devoluciones")}}},
		{"Devuelto por la caja", []vista{{"lo que pasó", 45980}, {"Cobranzas: devuelto, aparte", en(cobranzas, "devuelto")},
			{"Caja: devoluciones del turno del martes", -en(turno("Casa Central", "Ana", 0), "devoluciones")}, {"Inicio: devoluciones", en(numeros, "devoluciones.total")}}},

		// --- Stock
		{"Placas en el galpón de Casa Central", []vista{{"lo que pasó", e.fisicoCentral}, {"Stock", en(grilla, "filas["+placa+"].sucursales[nombre=Casa Central].qty")},
			{"Paquete: existencias", filaDeDos(paq["10-existencias"], "Casa Central", "Fenólico", 4)}}},
		{"Placas reservadas en Casa Central", []vista{{"lo que pasó", e.reservadoCentral}, {"Stock", en(grilla, "filas["+placa+"].sucursales[nombre=Casa Central].reservado")}}},
		{"Placas en el Aserradero", []vista{{"lo que pasó", e.fisicoAserradero}, {"Stock", en(grilla, "filas["+placa+"].sucursales[nombre=Aserradero].qty")},
			{"Paquete: existencias", filaDeDos(paq["10-existencias"], "Aserradero", "Fenólico", 4)}}},
		{"Placas en el galpón (las dos sucursales)", []vista{{"lo que pasó", e.fisicoCentral + e.fisicoAserradero},
			{"Comprado y vendido: stock", en(compradoVendido, "filas["+placa+"].stock")}}},
		{"Placas disponibles", []vista{{"lo que pasó", e.fisicoCentral + e.fisicoAserradero - e.reservadoCentral},
			{"Stock: total de la fila", en(grilla, "filas["+placa+"].total")}}},
		{"Rotura", []vista{{"lo que pasó", 25000}, {"Stock: pérdidas del año", en(perdidas, "total")},
			{"Asientos: Diferencias de inventario", cuenta("blanco", "5.1.14")}}},
		{"Mercadería al costo", []vista{{"lo que pasó", e.mercaderia},
			{"Asientos: Mercaderías (los dos circuitos)", cuenta("blanco+negro", "1.2.01")},
			// Criterio (docs/cuadre-de-los-numeros.md): las existencias son lo
			// que hay en el galpón, también lo vendido en acopio que el cliente
			// no retiró; los asientos ya lo sacaron de Mercaderías al venderlo.
			{"Paquete: existencias − acopio sin retirar al costo", r2(totalDe("10-existencias", 6) - e.acopioSinRetirar*25000)}}},

		// --- Para hoy e Inicio
		{"Pedidos sin entregar", []vista{{"lo que pasó", 3}, {"Inicio", en(metricas, "pedidosSinEntregar")},
			{"Para hoy: por preparar + listos", pendiente("preparar") + pendiente("entregar")},
			{"Sucursales: sin entregar", suma(sucursales, "", "pedidosAbiertos")}}},
	})
	_ = cobros
}

// filaDeDos es la columna `col` del renglón que empieza con `a` y `b`.
func filaDeDos(filas [][]string, a, b string, col int) float64 {
	for _, f := range filas {
		if len(f) > col && f[0] == a && f[1] == b {
			v, _ := strconv.ParseFloat(f[col], 64)
			return v
		}
	}
	return nan()
}

// esperado es lo que pasó en la semana, contado a mano desde las ventas.
type esperado struct {
	vendido, central, aserradero, ana, beto, gomez float64
	placas, costo, facturado, comprado             float64
	debeGomez                                      float64
	transferencias, mercadoPago, debito, efectivo  float64
	recibos                                        float64
	fisicoCentral, reservadoCentral                float64
	fisicoAserradero, mercaderia                   float64
	acopioSinRetirar                               float64
}

// cajaAbierta cruza el turno abierto: el arqueo del mostrador, la caja del
// panel y Plata hoy del Inicio.
func (s *semana) cajaAbierta(t *testing.T, turno string, efectivo, debito float64) {
	t.Helper()
	ctx := s.ctx
	p, err := s.mos.Pantalla(ctx, s.central, s.ana.UserID)
	pantalla := arbol(t, p, err)
	suc, err := s.pan.SucursalesConCaja(ctx)
	panel := arbol(t, suc, err)
	ph, err := s.rep.PlataHoy(ctx, time.Now())
	plata := arbol(t, ph, err)
	cierre := func(medio string) float64 {
		total := 0.0
		for _, c := range pantalla.(map[string]any)["cierre"].([]any) {
			m := c.(map[string]any)
			if m["medioPago"] == medio {
				total = r2(total + m["total"].(float64))
			}
		}
		return total
	}
	s.cruzar(t, []cruce{
		{"Efectivo en el cajón (turno abierto)", []vista{{"lo que pasó", efectivo}, {"Mostrador: arqueo", en(pantalla, "turno.esperado")},
			{"Caja: sucursales", en(panel, "[nombre=Casa Central].esperado")}, {"Inicio: plata hoy", en(plata, "cajas[sucursal=Casa Central].esperado")},
			{"Suma de los movimientos", s.esperadoDelTurno(t, turno)}}},
		{"Débito del turno abierto", []vista{{"lo que pasó", debito}, {"Mostrador: cierre por medio", cierre("debito")}, {"Inicio: tarjetas", en(plata, "tarjetas")}}},
	})
}
