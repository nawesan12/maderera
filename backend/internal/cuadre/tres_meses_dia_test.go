package cuadre

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"mjbj/internal/checkout"
	"mjbj/internal/compras"
	"mjbj/internal/entregas"
	"mjbj/internal/facturacion"
	"mjbj/internal/mostrador"
	"mjbj/internal/pagos"
	"mjbj/internal/plataforma"
	"mjbj/internal/reportes"
	"mjbj/internal/stock"
	"mjbj/internal/ventas"
	"mjbj/internal/ventas/fragmentos"
)

// Lo que pasa cada día además de las ventas del mostrador.

func (m *tresMeses) hora() string {
	return m.reloj.ahora().In(reportes.Argentina).Format("02/01 15:04")
}

// detalle es el error con los errores de cada campo, si es un problema.
func detalle(err error) string {
	var p *plataforma.Problema
	if errors.As(err, &p) {
		return fmt.Sprintf("%s %v", p.Error(), p.Errores)
	}
	return fmt.Sprint(err)
}

// compras: martes y viernes llega mercadería a Casa Central con su factura;
// alguna factura llega días después (la recepción queda sin factura y el
// cierre la reclama).
func (m *tresMeses) compras(t *testing.T, dia time.Time) {
	t.Helper()
	if !(dia.Weekday() == time.Tuesday || dia.Weekday() == time.Friday || m.cantidades.compras == 0) {
		return
	}
	for i, prov := range m.proveedores {
		var lineas []any
		neto := 0.0
		for j, p := range m.productos {
			// Cada proveedor trae lo suyo: el primero las placas, el
			// segundo las maderas, el tercero los herrajes.
			if j%3 != i && !(i == 0 && j == 0) {
				continue
			}
			hay := m.num(t, `select coalesce(sum(qty), 0)::float8 from inventory where variant_id = $1`, p.variante)
			if hay >= p.minimo*1.25 {
				continue
			}
			cant := p.objetivo*1.25 - hay
			costo := r2(p.costo * (1 + float64(m.entre(-3, 5))/100))
			lineas = append(lineas, map[string]any{"variantId": p.variante, "cantidad": cant, "costoUnitario": costo, "alicuotaIva": 21})
			neto = r2(neto + cant*costo)
		}
		if len(lineas) == 0 {
			continue
		}
		m.numeroFactura++
		numero := 7000 + m.numeroFactura
		rec, err := m.com.CrearRecepcion(m.ctx, m.admin, mapa(t, map[string]any{"supplierId": prov, "branchId": m.central,
			"numeroRemito": fmt.Sprintf("0001-%08d", 5000+m.numeroFactura), "lineas": lineas}))
		if err != nil {
			fallo(t, err)
		}
		if _, _, err := m.com.ConfirmarRecepcion(m.ctx, m.admin, rec); err != nil {
			fallo(t, err)
		}
		for _, l := range lineas {
			x := l.(map[string]any)
			m.fisico[[2]string{x["variantId"].(string), m.central}] += x["cantidad"].(float64)
		}
		m.cantidades.compras++
		cargar := func() {
			percepcion := 0.0
			if i == 1 {
				percepcion = r2(neto * 0.03) // Aserradero Misiones percibe IIBB
			}
			if _, _, err := m.com.CargarFactura(m.ctx, m.admin, mapa(t, map[string]any{"supplierId": prov, "tipo": "factura_a", "puntoVenta": 4 + i,
				"numero": numero, "fechaEmision": m.reloj.ahora().In(reportes.Argentina).Format("2006-01-02"), "neto": neto,
				"iva21": r2(neto * 0.21), "iva105": 0, "iva27": 0, "exento": 0, "percepciones": percepcion, "receiptId": rec})); err != nil {
				fallo(t, err)
			}
		}
		if m.azar(0.85) {
			cargar()
		} else {
			m.facturasQueLlegan = append(m.facturasQueLlegan, cargar)
		}
	}
}

// trasladar: los lunes el camión lleva al Aserradero lo que le falta.
func (m *tresMeses) trasladar(t *testing.T, dia time.Time) {
	t.Helper()
	var renglones []stock.RenglonDeTraslado
	for _, p := range m.productos {
		hay := m.fisico[[2]string{p.variante, m.aserradero}]
		quiere := p.objetivo / 4
		disp := m.disponible(t, p.variante, m.central)
		if hay >= quiere/2 {
			continue
		}
		cant := quiere - hay
		if cant > disp-p.minimo/2 {
			cant = float64(int(disp - p.minimo/2))
		}
		if cant <= 0 {
			continue
		}
		renglones = append(renglones, stock.RenglonDeTraslado{VariantID: p.variante, Cantidad: strconv.FormatFloat(cant, 'f', -1, 64)})
	}
	if len(renglones) == 0 {
		return
	}
	tr, err := m.sto.CrearTraslado(m.ctx, m.admin, stock.FormTraslado{OrigenID: m.central, DestinoID: m.aserradero, Nota: "Para la semana", Renglones: renglones, Clave: clave()})
	if err != nil {
		fallo(t, err)
	}
	m.a(t, dia, 10, 30) // llega a media mañana
	if err := m.sto.RecibirTraslado(m.ctx, m.beto, tr.ID, stock.RecepcionDeTraslado{Renglones: renglones}); err != nil {
		fallo(t, err)
	}
	for _, r := range renglones {
		q, _ := strconv.ParseFloat(r.Cantidad, 64)
		m.fisico[[2]string{r.VariantID, m.central}] -= q
		m.fisico[[2]string{r.VariantID, m.aserradero}] += q
	}
	m.cantidades.traslados++
}

// cobranzas: algún cliente con deuda paga a cuenta (transferencia, cheque o
// efectivo en Casa Central).
func (m *tresMeses) cobranzas(t *testing.T, dia time.Time) {
	t.Helper()
	for _, c := range m.clientes {
		if !m.azar(0.12) {
			continue
		}
		saldo, err := m.mos.SaldoDeCuenta(m.ctx, c.id)
		if err != nil {
			fallo(t, err)
		}
		if saldo < 1000 {
			continue
		}
		paga := r2(saldo * []float64{1, 0.5, 0.3}[m.r.IntN(3)])
		var partesJSON string
		sucursal := ""
		switch x := m.r.Float64(); {
		case x < 0.45:
			partesJSON = partes(t, map[string]any{"medio": "transferencia", "importe": fmt.Sprint(paga), "referencia": "TR-" + clave()[24:]})
		case x < 0.85:
			m.numeroCheque++
			m.cantidades.cheques++
			partesJSON = partes(t, map[string]any{"medio": "cheque", "importe": fmt.Sprint(paga), "cheque": map[string]any{
				"numero": fmt.Sprintf("%08d", 20000000+m.numeroCheque), "banco": []string{"Nación", "Provincia", "Galicia", "Macro"}[m.r.IntN(4)],
				"fechaPago": dia.AddDate(0, 0, m.entre(0, 45)).Format("2006-01-02")}})
		default:
			partesJSON = partes(t, map[string]any{"medio": "efectivo", "importe": fmt.Sprint(paga)})
			sucursal = m.central
		}
		var err2 error
		if sucursal != "" {
			_, err2 = m.cob.CobrarAClienteEn(m.ctx, m.ana, c.id, "", "Pago a cuenta", partesJSON, clave(), sucursal)
		} else {
			_, err2 = m.cob.CobrarACliente(m.ctx, m.admin, c.id, "", "Pago a cuenta", partesJSON, clave())
		}
		if err2 != nil {
			t.Errorf("%s: el cobro a %s: %v", m.hora(), c.nombre, err2)
			continue
		}
		m.cantidades.recibos++
	}
}

// senasDelDia: un pedido por teléfono con seña, y los que ya están listos se
// pagan, se facturan y se retiran.
func (m *tresMeses) senasDelDia(t *testing.T, dia time.Time) {
	t.Helper()
	var quedan []sena
	for _, s := range m.senas {
		if s.listo.After(m.reloj.ahora()) {
			quedan = append(quedan, s)
			continue
		}
		saldo := r2(s.total - s.adelanto)
		if saldo > 0 {
			if _, err := m.cob.CobrarPedido(m.ctx, m.ana, s.pedido, partes(t, map[string]any{"medio": "transferencia", "importe": fmt.Sprint(saldo),
				"referencia": "TR-" + clave()[24:]}), clave(), m.central); err != nil {
				t.Errorf("%s: el saldo de la seña: %s", m.hora(), detalle(err))
				quedan = append(quedan, s)
				continue
			}
		}
		m.facturarPedido(t, s.pedido)
		m.entregarTodo(t, s.pedido, m.central, false)
	}
	m.senas = quedan
	if !m.azar(0.5) {
		return
	}
	c := m.elegirCliente(false, false)
	ls := m.lineas(t, m.central, 2)
	if len(ls) == 0 {
		return
	}
	var lineas []any
	for _, l := range ls {
		lineas = append(lineas, mapa(t, map[string]any{"variantId": *l.VariantID, "descripcion": l.Descripcion, "unidad": l.Unidad, "cantidad": l.Cantidad,
			"precioUnitario": l.PrecioUnitario}))
	}
	r, err := m.ped.CrearPresupuesto(m.ctx, m.ana, mapa(t, map[string]any{"customerId": c.id, "contactoNombre": c.nombre, "branchId": m.central, "diasValidez": 7}), lineas, true)
	if err != nil {
		fallo(t, err)
	}
	total := m.num(t, `select total::float8 from orders where id = $1`, r.ID)
	adelanto := r2(float64(int(total*0.4/1000)) * 1000)
	if adelanto <= 0 {
		adelanto = r2(total / 2)
	}
	medio := "efectivo"
	if m.azar(0.4) {
		medio = "transferencia"
	}
	parte := map[string]any{"medio": medio, "importe": fmt.Sprint(adelanto)}
	if medio == "transferencia" {
		parte["referencia"] = "TR-" + clave()[24:]
	}
	if _, err := m.cob.CobrarPedido(m.ctx, m.ana, r.ID, partes(t, parte), clave(), m.central); err != nil {
		t.Errorf("%s: la seña: %s", m.hora(), detalle(err))
		return
	}
	m.senas = append(m.senas, sena{pedido: r.ID, cliente: c.id, total: total, adelanto: adelanto, listo: dia.AddDate(0, 0, m.entre(2, 6))})
	m.cantidades.senas++
}

// facturarPedido factura un pedido entero y lo manda a ARCA (si está).
func (m *tresMeses) facturarPedido(t *testing.T, pedido string) {
	t.Helper()
	f, err := m.fac.FacturarPedido(m.ctx, m.ana, pedido)
	if err != nil {
		t.Errorf("%s: facturar el pedido: %s", m.hora(), detalle(err))
		return
	}
	if m.arcaCaido {
		m.cantidades.sinCae++
		return
	}
	if _, err := m.fac.Autorizar(m.ctx, f); err != nil {
		t.Errorf("%s: autorizar la factura del pedido: %s", m.hora(), detalle(err))
	}
	if m.num(t, `select count(*)::float8 from invoices i join customers c on c.id = i.customer_id where i.id = $1 and c.condicion_iva = 'responsable_inscripto'`, f) > 0 {
		m.cantidades.facturasA++
	} else {
		m.cantidades.facturasB++
	}
}

// entregarTodo retira lo que le falta al pedido.
// yaSalio: el corte del mostrador bajó el stock al cobrarse, y su remito no
// lo vuelve a sacar (entregas.SalioConLaVenta).
func (m *tresMeses) entregarTodo(t *testing.T, pedido, suc string, yaSalio bool) {
	t.Helper()
	filas, err := m.pool.Query(m.ctx, `select oi.id::text, oi.variant_id::text, (oi.cantidad - coalesce((select sum(di.cantidad) from delivery_items di
		join deliveries d on d.id = di.delivery_id where di.order_item_id = oi.id and d.estado <> 'anulada'), 0))::float8
		from order_items oi where oi.order_id = $1`, pedido)
	if err != nil {
		fallo(t, err)
	}
	var lineas []entregas.LineaAEntregar
	var variantes []string
	for filas.Next() {
		var id string
		var v *string
		var q float64
		if err := filas.Scan(&id, &v, &q); err != nil {
			fallo(t, err)
		}
		if q > 0 && v != nil {
			lineas = append(lineas, entregas.LineaAEntregar{OrderItemID: id, Cantidad: q})
			variantes = append(variantes, *v)
		}
	}
	filas.Close()
	if len(lineas) == 0 {
		return
	}
	if _, err := m.ent.CrearEntrega(m.ctx, m.ana, entregas.FormRemito{OrderID: pedido, Tipo: "retiro", ReceptorNombre: ptr("Quien retira"),
		ReceptorDocumento: ptr("20111222"), Lineas: lineas}); err != nil {
		t.Errorf("%s: la entrega del pedido: %s", m.hora(), detalle(err))
		return
	}
	if yaSalio {
		return
	}
	for i, l := range lineas {
		m.fisico[[2]string{variantes[i], suc}] -= l.Cantidad
	}
}

// acopiosDelDia: los clientes con acopio retiran una parte.
func (m *tresMeses) acopiosDelDia(t *testing.T, dia time.Time) {
	t.Helper()
	var quedan []acopio
	for _, a := range m.acopios {
		if !m.azar(0.3) {
			quedan = append(quedan, a)
			continue
		}
		var lineas []entregas.LineaAEntregar
		resto := false
		for item, falta := range a.renglones {
			if falta <= 0 {
				continue
			}
			q := float64(int(falta/2 + 0.5))
			if q < 1 {
				q = falta
			}
			lineas = append(lineas, entregas.LineaAEntregar{OrderItemID: item, Cantidad: q})
			a.renglones[item] = falta - q
			if falta-q > 0 {
				resto = true
			}
		}
		if len(lineas) == 0 {
			continue
		}
		if _, err := m.ent.CrearEntrega(m.ctx, m.ana, entregas.FormRemito{OrderID: a.pedido, Tipo: "retiro", ReceptorNombre: ptr("Capataz"),
			ReceptorDocumento: ptr("20333444"), Lineas: lineas}); err != nil {
			t.Errorf("%s: el retiro del acopio: %s", m.hora(), detalle(err))
			quedan = append(quedan, a)
			continue
		}
		for _, l := range lineas {
			v := m.id(t, `select variant_id::text from order_items where id = $1`, l.OrderItemID)
			m.fisico[[2]string{v, a.sucursal}] -= l.Cantidad
		}
		m.cantidades.retirosDeAcopio++
		if resto {
			quedan = append(quedan, a)
		}
	}
	m.acopios = quedan
}

// cortesDelDia: un corte vendido en el mostrador va a la cola del taller;
// los de la cola avanzan un paso por día y los terminados se retiran.
func (m *tresMeses) cortesDelDia(t *testing.T, dia time.Time) {
	t.Helper()
	var quedan []string
	for _, id := range m.cortesEnCola {
		estado := m.id(t, `select estado::text from cutting_orders where id = $1`, id)
		switch estado {
		case "en-cola", "en-proceso":
			pasadas := []float64{}
			if estado == "en-proceso" {
				pasadas = append(pasadas, float64(m.entre(4, 12)))
			}
			if _, err := m.cor.Avanzar(m.ctx, m.admin, id, estado, false, pasadas...); err != nil {
				t.Errorf("%s: avanzar el corte (%s): %v", m.hora(), estado, err)
			}
			quedan = append(quedan, id)
		case "terminado":
			pedido := m.id(t, `select order_id::text from cutting_orders where id = $1`, id)
			m.entregarTodo(t, pedido, m.central, true)
			if e := m.id(t, `select estado::text from cutting_orders where id = $1`, id); e != "retirado" {
				if _, err := m.cor.Avanzar(m.ctx, m.ana, id, e, false); err != nil {
					t.Errorf("%s: retirar el corte: %s", m.hora(), detalle(err))
				}
			}
		}
	}
	m.cortesEnCola = quedan
	if !m.azar(0.6) {
		return
	}
	// El corte: una placa del rubro placas en cuatro piezas.
	var p producto
	for {
		p = m.productos[m.r.IntN(len(m.productos))]
		if p.cortable {
			break
		}
	}
	if m.disponible(t, p.variante, m.central) < 2 {
		return
	}
	largo, ancho := 2440, 1220
	if p.variante != m.placa {
		largo, ancho = 2600, 1830
	}
	cero := 0
	v := p.variante
	k := mostrador.CorteDeMostrador{VariantID: &v, MaterialDescripcion: p.nombre, PlacaLargoMm: &largo, PlacaAnchoMm: &ancho, Placas: 1,
		Piezas: []mostrador.PiezaDeCorte{{LargoMm: 1100, AnchoMm: 500, Cantidad: 4}}}
	venta := mostrador.VentaPedida{BranchID: m.central, MedioPago: ventas.Efectivo, Comprobante: "fiscal", ContactoNombre: "Cliente del corte",
		Lineas: []ventas.LineaDeVenta{{VariantID: &v, Descripcion: p.nombre, Unidad: p.unidad, Cantidad: 1, PrecioUnitario: p.precio, Corte: &cero}},
		Cortes: []mostrador.CorteDeMostrador{k}}
	hecha, ok := m.venderConCuidado(t, m.ana, venta)
	if !ok {
		return
	}
	m.cantidades.ventas["total"]++
	m.cantidades.porMedio["efectivo (corte)"]++
	m.cantidades.facturasB++
	m.cantidades.cortes++
	// La placa sale del stock con la venta: va al taller.
	m.fisico[[2]string{p.variante, m.central}]--
	id := m.id(t, `select id::text from cutting_orders where order_id = $1`, hecha.pedido)
	m.cortesEnCola = append(m.cortesEnCola, id)
}

// delSitioYElBot: pedidos del sitio y del bot que se pagan con Mercado Pago
// (el aviso llega a veces repetido, a veces al otro día) y se retiran días
// después.
func (m *tresMeses) delSitioYElBot(t *testing.T, dia time.Time) {
	t.Helper()
	var quedan []delSitio
	for _, d := range m.delSitio {
		if d.retira.After(m.reloj.ahora()) {
			quedan = append(quedan, d)
			continue
		}
		if e := m.id(t, `select estado_pago::text from orders where id = $1`, d.pedido); e != "pagado" {
			quedan = append(quedan, d)
			continue
		}
		m.entregarTodo(t, d.pedido, m.central, false)
		m.facturarPedido(t, d.pedido)
	}
	m.delSitio = quedan
	for k := m.entre(0, 3); k > 0; k-- {
		var p producto
		for {
			p = m.productos[m.r.IntN(len(m.productos))]
			if p.unidad != "unidad" || p.precio > 1000 {
				break
			}
		}
		cant := float64(m.entre(1, 4))
		if m.disponible(t, p.variante, m.central) < cant+2 {
			continue
		}
		var numero, token, pedido string
		bot := m.azar(0.4)
		if bot {
			c, motivo, err := m.tie.PedidoPorWhatsapp(m.ctx, checkout.PedidoPorWhatsapp{Nombre: "Cliente del bot", Telefono: fmt.Sprintf("+54922355%05d", m.entre(10000, 99999)),
				Entrega: "retiro", SucursalSlug: "casa-central", Lineas: []checkout.LineaPorWhatsapp{{VarianteID: p.variante, Cantidad: cant, Unidad: p.unidad}}})
			if err != nil || motivo != "" {
				t.Errorf("%s: el pedido del bot: %v %q", m.hora(), err, motivo)
				continue
			}
			numero, token = c.Numero, c.Token
			m.cantidades.delBot++
		} else {
			r, err := m.tie.Agregar(m.ctx, checkout.Quien{}, map[string]any{"variantId": p.variante, "descripcion": p.nombre, "cantidad": cant})
			if err != nil || r.Error != "" {
				t.Errorf("%s: el carrito: %v %+v", m.hora(), err, r)
				continue
			}
			c, err := m.tie.Confirmar(m.ctx, checkout.Quien{Token: r.TokenNuevo}, fmt.Sprintf("10.0.%d.%d", m.r.IntN(250), m.r.IntN(250)), map[string]any{"nombre": "Cliente del sitio",
				"email": fmt.Sprintf("web%d@cuadre.test", m.cantidades.delSitio), "telefono": "2235551234", "entrega": "retiro", "sucursalId": m.central, "medioPago": "mercado_pago"})
			if err != nil {
				t.Errorf("%s: confirmar en el sitio: %s", m.hora(), detalle(err))
				continue
			}
			numero, token, pedido = c.Numero, c.Token, c.PedidoID
			m.cantidades.delSitio++
		}
		// Uno de cada diez no se paga nunca (vence a las 48 horas).
		if m.azar(0.1) {
			continue
		}
		cobro, err := m.pag.PagarPedido(m.ctx, numero, token, nil)
		if err != nil {
			fallo(t, err)
		}
		m.exec(t, `update payments set proveedor = 'mercado_pago' where id = $1`, cobro.PagoID)
		monto := m.num(t, `select monto::float8 from payments where id = $1`, cobro.PagoID)
		aviso := avisoTarde{pago: cobro.PagoID, numero: numero, monto: monto, cuando: m.reloj.ahora()}
		switch x := m.r.Float64(); {
		case x < 0.15:
			// El aviso llega al otro día (o, a fin de mes, con el mes ya cerrado).
			aviso.cuando = m.reloj.ahora().Add(time.Duration(m.entre(14, 30)) * time.Hour)
			m.avisosTarde = append(m.avisosTarde, aviso)
			m.cantidades.avisosTarde++
		default:
			m.acreditar(t, aviso)
			if x < 0.30 { // repetido
				m.acreditar(t, aviso)
				m.cantidades.avisosRepetidos++
			}
		}
		if pedido == "" {
			pedido = m.id(t, `select id::text from orders where numero = $1`, numero)
		}
		m.delSitio = append(m.delSitio, delSitio{pedido: pedido, numero: numero, retira: dia.AddDate(0, 0, m.entre(1, 3)), bot: bot})
	}
}

func (m *tresMeses) acreditar(t *testing.T, a avisoTarde) {
	t.Helper()
	monto := a.monto
	if _, err := m.pag.Acreditar(m.ctx, a.pago, &pagos.PagoRemoto{ID: "mp-" + a.numero, Estado: pagos.Aprobado, Monto: &monto, Medio: ptr("account_money"), Crudo: []byte(`{}`)}); err != nil {
		t.Errorf("%s: el aviso de Mercado Pago de %s: %v", m.hora(), a.numero, err)
	}
}

// avisosDeMercadoPago son los avisos que llegan tarde.
func (m *tresMeses) avisosDeMercadoPago(t *testing.T, dia time.Time) {
	t.Helper()
	var quedan []avisoTarde
	for _, a := range m.avisosTarde {
		if a.cuando.After(m.reloj.ahora()) {
			quedan = append(quedan, a)
			continue
		}
		m.acreditar(t, a)
	}
	m.avisosTarde = quedan
}

// devolucion: alguien vuelve con algo comprado con Factura B en efectivo:
// nota de crédito y la plata sale de la caja.
func (m *tresMeses) devolucion(t *testing.T, dia time.Time) {
	t.Helper()
	if !m.azar(0.5) || len(m.facturasB) == 0 {
		return
	}
	i := m.r.IntN(len(m.facturasB))
	f := m.facturasB[i]
	m.facturasB = append(m.facturasB[:i], m.facturasB[i+1:]...)
	if m.num(t, `select count(*)::float8 from invoices where id = $1 and cae is not null`, f.invoice) == 0 || m.arcaCaido {
		return
	}
	var item, variante string
	var cant float64
	if err := m.pool.QueryRow(m.ctx, `select ii.id::text, coalesce(oi.variant_id::text, ''), ii.cantidad::float8 from invoice_items ii
		join invoices i on i.id = ii.invoice_id
		left join order_items oi on oi.order_id = i.order_id and oi.descripcion = ii.descripcion
		where ii.invoice_id = $1 order by ii.orden limit 1`, f.invoice).Scan(&item, &variante, &cant); err != nil {
		fallo(t, err)
	}
	devuelve := float64(int(cant/2 + 0.5))
	if devuelve < 1 {
		devuelve = cant
	}
	if devuelve > cant {
		devuelve = cant
	}
	// La plata sale del cajón: si no alcanza sin tocar el fondo, vuelve otro día.
	importe, err := m.fac.CalcularDevolucion(m.ctx, f.invoice, []facturacion.RenglonADevolver{{ItemID: item, Cantidad: devuelve, AlStock: true}})
	if err != nil {
		t.Errorf("%s: calcular la devolución: %s", m.hora(), detalle(err))
		return
	}
	if m.esperadoDelTurno(t, m.turno[f.sucursal]) < importe+21000 {
		return
	}
	dev, err := m.fac.DevolucionParcial(m.ctx, m.ana.UserID, facturacion.PedidoDeDevolucion{InvoiceID: f.invoice, Clave: clave(),
		Destino: facturacion.DevolverPorCaja, Motivo: "No le sirvió", BranchID: f.sucursal,
		Renglones: []facturacion.RenglonADevolver{{ItemID: item, Cantidad: devuelve, AlStock: true}}})
	if err != nil {
		t.Errorf("%s: la devolución: %s", m.hora(), detalle(err))
		return
	}
	_ = dev
	if variante != "" {
		m.fisico[[2]string{variante, f.sucursal}] += devuelve
	}
	m.cantidades.devoluciones++
}

// stockDelDia: se rompe algo, o se cuenta un estante y no da.
func (m *tresMeses) stockDelDia(t *testing.T, dia time.Time) {
	t.Helper()
	slug := map[string]string{m.central: "casa-central", m.aserradero: "aserradero"}
	if m.azar(0.2) {
		p := m.productos[m.r.IntN(len(m.productos))]
		suc := m.central
		if m.azar(0.3) {
			suc = m.aserradero
		}
		if m.disponible(t, p.variante, suc) >= 1 {
			if _, err := m.sto.AjustarCon(m.ctx, m.admin, stock.Ajuste{Variante: p.variante, Sucursal: slug[suc], Delta: -1, Motivo: "rotura"}); err != nil {
				fallo(t, err)
			}
			m.fisico[[2]string{p.variante, suc}]--
			m.cantidades.roturas++
		}
	}
	if m.azar(0.1) {
		p := m.productos[m.r.IntN(len(m.productos))]
		hay := m.fisico[[2]string{p.variante, m.central}]
		contado := hay + float64(m.entre(-3, 2))
		if contado < 0 || m.disponible(t, p.variante, m.central) < 4 {
			return
		}
		if _, err := m.sto.AjustarCon(m.ctx, m.admin, stock.Ajuste{Variante: p.variante, Sucursal: "casa-central", Contado: &contado, Motivo: "conteo"}); err != nil {
			fallo(t, err)
		}
		m.fisico[[2]string{p.variante, m.central}] = contado
		m.cantidades.conteos++
	}
}

// gastos: un flete o la limpieza, pagados del cajón de Casa Central; algún
// gasto se carga días después con la fecha de un turno ya arqueado.
func (m *tresMeses) gastos(t *testing.T, dia time.Time) {
	t.Helper()
	if !m.azar(0.3) {
		return
	}
	importe := float64(m.entre(3, 25)) * 1000
	fecha := dia
	tardio := m.azar(0.2) && dia.Day() > 3
	if tardio {
		fecha = dia.AddDate(0, 0, -1)
		if !esHabil(fecha) {
			return
		}
	}
	if !tardio && m.esperadoDelTurno(t, m.turno[m.central]) < importe+21000 {
		return
	}
	if _, motivo, err := m.com.CargarGasto(m.ctx, m.admin, mapa(t, map[string]any{"fecha": fecha.Format("2006-01-02"), "categoria": []string{"flete", "mantenimiento", "otros"}[m.r.IntN(3)],
		"descripcion": "Del cajón", "importe": importe, "medio": "efectivo", "branchId": m.central})); err != nil || motivo != "" {
		t.Errorf("%s: el gasto: %s %q", m.hora(), detalle(err), motivo)
		return
	}
	if tardio {
		// La plata ya había salido del cajón ayer, antes de contar: lo que se
		// contó ya la tenía de menos, y el gasto lo explica.
		m.diferencia = r2(m.diferencia + importe)
	}
	m.cantidades.gastos++
}

// cheques: los de la cartera con fecha se depositan; los depositados hace
// dos días se acreditan o rebotan.
func (m *tresMeses) cheques(t *testing.T, dia time.Time) {
	t.Helper()
	var quedan []chequeDepositado
	for _, d := range m.depositados {
		if m.reloj.ahora().Sub(d.cuando) < 40*time.Hour {
			quedan = append(quedan, d)
			continue
		}
		nuevo := "acreditado"
		if m.azar(0.08) {
			nuevo = "rechazado"
		}
		if _, err := m.cob.CambiarEstado(m.ctx, m.admin, d.id, nuevo, "Sin fondos"); err != nil {
			t.Errorf("%s: el cheque %s: %v", m.hora(), nuevo, err)
			continue
		}
		if nuevo == "rechazado" {
			m.cantidades.rechazados++
		} else {
			m.cantidades.acreditados++
		}
	}
	m.depositados = quedan
	// Los e-cheqs propios que llegan a su fecha se debitan del banco.
	emitidos, err := m.pool.Query(m.ctx, `select id::text from cheques where sentido = 'entregado' and estado = 'entregado'
		and (fecha_pago at time zone 'America/Argentina/Buenos_Aires')::date <= (now() at time zone 'America/Argentina/Buenos_Aires')::date`)
	if err != nil {
		fallo(t, err)
	}
	var vencen []string
	for emitidos.Next() {
		var id string
		_ = emitidos.Scan(&id)
		vencen = append(vencen, id)
	}
	emitidos.Close()
	for _, id := range vencen {
		if _, err := m.cob.CambiarEstado(m.ctx, m.admin, id, "acreditado", ""); err != nil {
			t.Errorf("%s: debitar el e-cheq: %s", m.hora(), detalle(err))
		}
	}
	filas, err := m.pool.Query(m.ctx, `select id::text from cheques where sentido = 'recibido' and estado = 'cartera'
		and (fecha_pago at time zone 'America/Argentina/Buenos_Aires')::date <= (now() at time zone 'America/Argentina/Buenos_Aires')::date order by fecha_pago`)
	if err != nil {
		fallo(t, err)
	}
	var ids []string
	for filas.Next() {
		var id string
		_ = filas.Scan(&id)
		ids = append(ids, id)
	}
	filas.Close()
	for _, id := range ids {
		if !m.azar(0.6) {
			continue
		}
		if _, err := m.cob.CambiarEstado(m.ctx, m.admin, id, "depositado", ""); err != nil {
			t.Errorf("%s: depositar el cheque: %s", m.hora(), detalle(err))
			continue
		}
		m.depositados = append(m.depositados, chequeDepositado{id: id, cuando: m.reloj.ahora()})
	}
}

// pagarAProveedores: los miércoles (o el último día hábil del mes) se paga
// lo vencido, con retención de IIBB, por transferencia, e-cheq y algún
// cheque de la cartera endosado.
func (m *tresMeses) pagarAProveedores(t *testing.T, dia time.Time) {
	t.Helper()
	if dia.Weekday() != time.Wednesday {
		return
	}
	// Lo que hay en el banco (el blanco), menos los e-cheqs que todavía no se
	// debitaron: no se paga más que eso (el banco no queda en rojo).
	_, blanco := m.saldosHasta(t, m.reloj.ahora().Add(time.Minute))
	pendientes := m.num(t, `select coalesce(sum(importe), 0)::float8 from cheques where sentido = 'entregado' and estado = 'entregado'`)
	presupuesto := r2((blanco[reportes.Cuentas.Banco] - pendientes) * 0.8)
	for _, prov := range m.proveedores {
		if presupuesto < 100000 {
			break
		}
		filas, err := m.pool.Query(m.ctx, `select f.id::text, (f.total - coalesce((select sum(i.importe) from supplier_payment_allocations i
			join supplier_payments p on p.id = i.payment_id where i.purchase_invoice_id = f.id and p.anulado_at is null), 0))::float8
			from purchase_invoices f where f.supplier_id = $1 and f.anulada_at is null order by f.fecha_emision`, prov)
		if err != nil {
			fallo(t, err)
		}
		var imput []any
		total := 0.0
		for filas.Next() {
			var id string
			var saldo float64
			_ = filas.Scan(&id, &saldo)
			if saldo > 0.01 && total+saldo <= presupuesto*1.4 {
				imput = append(imput, map[string]any{"purchaseInvoiceId": id, "importe": r2(saldo)})
				total = r2(total + saldo)
			}
		}
		filas.Close()
		if total == 0 {
			continue
		}
		// La retención, como la calcula la pantalla del pago.
		sims, err := m.com.SimularRetenciones(m.ctx, prov, nil, []compras.RetencionPedida{{RegimenID: m.regimen, Base: total}})
		if err != nil {
			fallo(t, err)
		}
		retencion := 0.0
		for _, x := range sims {
			retencion = r2(retencion + x.Retencion)
		}
		neto := r2(total - retencion)
		var ps []any
		resto := neto
		// Un cheque de la cartera, del blanco, endosado.
		var cheque string
		var importe float64
		_ = m.pool.QueryRow(m.ctx, `select c.id::text, c.importe::float8 from cheques c where c.sentido = 'recibido' and c.estado = 'cartera'
			and c.importe < $1 and `+fragmentos.CircuitoDelCheque("c")+` = 'blanco' order by c.fecha_pago limit 1`, resto*0.6).Scan(&cheque, &importe)
		if cheque != "" && m.azar(0.6) {
			ps = append(ps, map[string]any{"medio": "cheque", "importe": importe, "chequeId": cheque, "cheque": nil})
			resto = r2(resto - importe)
		}
		if resto > 500000 && m.azar(0.6) {
			e := r2(float64(int(resto*0.3/1000)) * 1000)
			m.numeroCheque++
			ps = append(ps, map[string]any{"medio": "echeq", "importe": e, "cheque": map[string]any{"tipo": "echeq",
				"numero": fmt.Sprintf("%08d", 30000000+m.numeroCheque), "fechaPago": dia.AddDate(0, 0, 30).Format("2006-01-02") + "T12:00:00.000Z"}})
			resto = r2(resto - e)
			m.cantidades.echeqs++
		}
		ps = append(ps, map[string]any{"medio": "transferencia", "importe": resto})
		presupuesto = r2(presupuesto - resto)
		r, err := m.com.PagarAProveedor(m.ctx, m.admin, mapa(t, map[string]any{"supplierId": prov, "total": total, "medio": "transferencia",
			"referencia": "TR-P" + clave()[28:], "retenciones": []any{map[string]any{"regimenId": m.regimen, "base": total}},
			"imputaciones": imput, "partes": ps}))
		if err != nil {
			t.Errorf("%s: el pago al proveedor: %s", m.hora(), detalle(err))
			continue
		}
		_ = r
		m.cantidades.pagosProveedor++
		m.cantidades.retenciones++
		if cheque != "" && len(ps) > 1 && ps[0].(map[string]any)["chequeId"] != nil {
			m.cantidades.endosados++
		}
	}
}

// depositar: los viernes la caja fuerte va al banco.
func (m *tresMeses) depositar(t *testing.T) {
	t.Helper()
	fuertes, err := m.pan.CajasFuertes(m.ctx)
	if err != nil {
		fallo(t, err)
	}
	for _, f := range fuertes {
		if f.Saldo < 10000 {
			continue
		}
		monto := r2(float64(int(f.Saldo*0.9/1000)) * 1000)
		if _, err := m.pan.DepositarDeLaCajaFuerte(m.ctx, m.admin, f.BranchID, monto, "Depósito", clave()); err != nil {
			t.Errorf("%s: depositar la caja fuerte: %s", m.hora(), detalle(err))
			continue
		}
		m.cantidades.depositos++
	}
}

// liquidarTarjetas: los lunes llega la liquidación de lo de hace una semana.
func (m *tresMeses) liquidarTarjetas(t *testing.T, dia time.Time) {
	t.Helper()
	hasta := time.Date(dia.Year(), dia.Month(), dia.Day(), 0, 0, 0, 0, reportes.Argentina).AddDate(0, 0, -6)
	sin, err := m.rep.TarjetasSinLiquidar(m.ctx, hasta)
	if err != nil {
		fallo(t, err)
	}
	if sin < 1000 {
		return
	}
	if err := m.rep.CargarLiquidacion(m.ctx, reportes.Liquidacion{Fecha: m.reloj.ahora(), Bruto: sin, Comision: r2(sin * 0.018), Referencia: "LIQ-" + dia.Format("0102")}, m.admin.UserID); err != nil {
		t.Errorf("%s: la liquidación: %s", m.hora(), detalle(err))
		return
	}
	m.cantidades.liquidaciones++
}

// cerrarElMes es el cierre del contador: mira los pendientes, resuelve lo
// que tiene arreglo (la factura de compra que faltaba, el CAE), explica lo
// demás, cierra y exporta el paquete.
func (m *tresMeses) cerrarElMes(t *testing.T, dia time.Time, mes string) {
	t.Helper()
	m.a(t, dia, 7, 30)
	for _, cargar := range m.facturasQueLlegan {
		cargar()
	}
	m.facturasQueLlegan = nil
	m.reintentarCAE(t)
	p := reportes.PeriodoDelCierre(mes, m.reloj.ahora())
	pend, err := m.rep.PendientesDelCierre(m.ctx, p.Desde, p.Hasta)
	if err != nil {
		t.Fatalf("cierre de %s: los pendientes: %v", mes, err)
	}
	for _, x := range pend {
		t.Logf("cierre de %s: %s (%d) — %s", mes, x.Titulo, x.Cantidad, x.Detalle)
		if raro(x) {
			t.Errorf("cierre de %s: pendiente raro: %+v", mes, x)
		}
	}
	if _, err := m.rep.CerrarElMes(m.ctx, mes, true, m.admin.UserID, "Contador"); err != nil {
		t.Fatalf("cierre de %s: cerrar: %v", mes, err)
	}
	m.cerrados = append(m.cerrados, mes)
	m.cantidades.cierres++
	paq, err := m.paquete(t, p)
	if err != nil {
		t.Fatalf("cierre de %s: el paquete: %v", mes, err)
	}
	as, congelado, err := m.rep.AsientosDelMes(m.ctx, p)
	if err != nil || !congelado {
		t.Fatalf("los asientos de %s: %v congelados %v", mes, err, congelado)
	}
	m.paqueteDaSusAsientos(t, mes, p, paq)
	m.congelados[mes] = mesCongelado{blanco: reportes.CsvAsientos(as, "blanco"), negro: reportes.CsvAsientos(as, reportes.CircuitoNegro), paquete: paq}
}

// paqueteDaSusAsientos: los deudores y las cuentas a pagar del paquete de un
// mes cerrado son los de sus asientos (revisión del paquete del contador,
// 27/12/2026): «Con CAE» es Deudores por ventas (1.1.03) al fin del mes, y
// las cuentas a pagar, Proveedores (2.1.01) más lo recibido con remito y sin
// factura, que todavía no tiene asiento (compras.LaDeudaNaceConElRemito).
// Antes las cuentas a pagar cortaban por cuándo se cargó cada cosa, y las
// facturas de compra que el contador carga en el cierre con fecha del mes
// estaban en los asientos y el libro IVA compras y no en ellas.
func (m *tresMeses) paqueteDaSusAsientos(t *testing.T, mes string, p reportes.PeriodoMensual, paq map[string][][]string) {
	t.Helper()
	_, blanco := m.saldosHasta(t, p.Hasta)
	columna := func(filas [][]string, nombre string) int {
		for i, c := range filas[0] {
			if c == nombre {
				return i
			}
		}
		t.Fatalf("cierre de %s: no hay columna %q en %v", mes, nombre, filas[0])
		return -1
	}
	numero := func(c string) float64 {
		v, _ := strconv.ParseFloat(c, 64)
		return v
	}
	deudores := paq["7-deudores"]
	if c := numero(deudores[len(deudores)-1][columna(deudores, "Con CAE (1.1.03)")]); !cerca(c, blanco[reportes.Cuentas.Deudores]) {
		t.Errorf("cierre de %s: los deudores con CAE del paquete suman %v y Deudores de los asientos %v", mes, c, blanco[reportes.Cuentas.Deudores])
	}
	aPagar := paq["8-cuentas-a-pagar"]
	saldo, comprobante := columna(aPagar, "Saldo"), columna(aPagar, "Comprobante")
	remitos := 0.0
	for _, f := range aPagar[1 : len(aPagar)-1] {
		if strings.HasPrefix(f[comprobante], "Remito ") {
			remitos = r2(remitos + numero(f[saldo]))
		}
	}
	if total := numero(aPagar[len(aPagar)-1][saldo]); !cerca(r2(total-remitos), -blanco[reportes.Cuentas.Proveedores]) {
		t.Errorf("cierre de %s: las cuentas a pagar del paquete suman %v (%v de remitos sin factura) y Proveedores de los asientos %v",
			mes, total, remitos, -blanco[reportes.Cuentas.Proveedores])
	}
}
