package conector

// Herramienta es una de las cosas que Claude puede pedir.
//
// Las de lectura son una operación GET de los contratos (api/*.yaml): el
// esquema de los parámetros sale del contrato, y la llamada pasa por la
// misma validación y el mismo handler que usa el panel. Pantalla es la del
// panel que muestra esos datos: decide si la herramienta aparece en la lista
// del rol (roles.PuedeEntrar); cuando la ruta deja entrar a otros roles que
// la pantalla (una lista que también usa otra pantalla), va la pantalla con
// esos mismos roles. El permiso de verdad lo vuelve a exigir el
// handler; TestHerramientasConElPermisoDelPanel (cmd/mjbj) controla que las
// dos cosas digan lo mismo para cada rol.
type Herramienta struct {
	Nombre      string
	Titulo      string
	Descripcion string
	// Operacion es la operationId del contrato (solo las de lectura).
	Operacion string
	Pantalla  string
	// Sin son parámetros del contrato que no se ofrecen (los que abren algo
	// o cambian algo, como el ?chat= de la bandeja que marca leída).
	Sin []string
	// Fijos van siempre, sin que Claude los elija.
	Fijos map[string]string
	// Escribe: no es de solo lectura (escritura.go). Destructiva: cambia
	// algo que ya estaba (claude.ai pide confirmación).
	Escribe, Destructiva, Idempotente bool
	// Propia es una herramienta que no es una ruta del panel (las series
	// para gráficos y lo que escribe en dos pasos).
	Propia manejadorPropio
	// Esquema de una propia.
	Esquema map[string]any
	// Parametros completa el esquema que sale del contrato (enum,
	// descripción): el contrato acepta cualquier texto y la pantalla manda
	// siempre uno válido, pero Claude tiene que saber cuáles son.
	Parametros map[string]map[string]any
	// PorOmision va cuando Claude no dice ese parámetro (ventas_por_mes sin
	// período son los últimos meses, no el mes en curso).
	PorOmision map[string]string
	// Dias son los parámetros de fecha y hora que Claude puede mandar como
	// AAAA-MM-DD, y cómo se pasan (diaGuardado, desdeAR, hastaIncluidoAR o
	// hastaAR): el contrato pide un instante, y cada pantalla lo arma
	// según cómo guarda su tabla la fecha.
	Dias map[string]string
	// DelDueno son parámetros que el contador no ve (el circuito B): no
	// salen en su esquema y, si los manda, la herramienta lo dice. La API
	// le contesta lo blanco aunque pida el B, y Claude lo presentaba como
	// los asientos del B.
	DelDueno []string
}

// Cómo se pasa un AAAA-MM-DD a un instante.
const (
	// diaGuardado: la tabla guarda el día a las 0 UTC (gastos, facturas de
	// compra) y el rango incluye las dos puntas.
	diaGuardado = "dia"
	// desdeAR: las 0 h de Argentina de ese día.
	desdeAR = "desde"
	// hastaIncluidoAR: el último instante de ese día en Argentina.
	hastaIncluidoAR = "hasta-incluido"
	// hastaAR: las 0 h de Argentina del día siguiente (el rango no la
	// incluye).
	hastaAR = "hasta"
)

// diasDeLaTabla son desde y hasta de una tabla que guarda días.
var diasDeLaTabla = map[string]string{"desde": diaGuardado, "hasta": diaGuardado}

// enumDe es un parámetro de texto con sus valores posibles.
func enumDe(desc string, valores ...string) map[string]any {
	return map[string]any{"type": "string", "description": desc, "enum": valores}
}

// Los parámetros que repiten los reportes.
var (
	paramPeriodo  = enumDe("mes (este mes, si no se dice), mes-pasado, trimestre (últimos 90 días), anio (este año), anio-pasado, todo, hoy o semana.", "mes", "mes-pasado", "trimestre", "anio", "anio-pasado", "todo", "hoy", "semana")
	paramMes      = map[string]any{"type": "string", "pattern": "^[0-9]{4}-[0-9]{2}$", "description": "El mes, AAAA-MM (si no se dice, el mes en curso)."}
	paramSucursal = map[string]any{"type": "string", "description": "El id de una sucursal (lo devuelve comparar_sucursales); todas si no se dice."}
)

// Los períodos de los reportes, como los dice la pantalla.
const periodos = "Período: hoy, semana, mes (este mes, si no se dice), mes-pasado, trimestre (últimos 90 días), anio, anio-pasado o todo."

// Lecturas son las herramientas de solo lectura: todo el negocio, como lo
// ve el panel. Los montos están en pesos; las fechas, en hora argentina
// salvo que la descripción diga otra cosa.
var Lecturas = []Herramienta{
	// --- buscar ---
	{Nombre: "buscar_en_el_panel", Titulo: "Buscar en todo el panel", Operacion: "BuscarEnElPanel", Pantalla: "/taller",
		Descripcion: "Busca un pedido, cliente, producto, presupuesto o proveedor por nombre, número, teléfono o código, como el buscador de arriba del panel. Empezá por acá si no sabés dónde está algo."},

	// --- el día ---
	{Nombre: "numeros_del_dia", Titulo: "Los números de hoy", Operacion: "NumerosDelDueno", Pantalla: "/admin/caja",
		Descripcion: "Lo que mira la dueña al abrir el panel: lo vendido hoy, lo cobrado, la caja y lo que hay que decidir."},
	{Nombre: "ventas_de_hoy", Titulo: "Ventas de hoy y de la semana", Operacion: "VentasDelDueno", Pantalla: "/admin/caja",
		Descripcion: "Cuánto se vendió hoy, esta semana y este mes, contra el mismo lapso anterior."},
	{Nombre: "ventas_por_sucursal_hoy", Titulo: "Ventas de hoy por sucursal", Operacion: "InicioVentasPorSucursal", Pantalla: "/admin/caja",
		Descripcion: "Lo vendido hoy en cada sucursal."},
	{Nombre: "metricas_del_periodo", Titulo: "Métricas del período", Operacion: "MetricasDelResumen", Pantalla: "/admin/caja",
		Parametros:  map[string]map[string]any{"periodo": paramPeriodo},
		Descripcion: "Ventas, ticket promedio, pedidos y clientes nuevos del período, contra el anterior. " + periodos},
	{Nombre: "pendientes", Titulo: "Lo pendiente de mi puesto", Operacion: "PendientesDelRol", Pantalla: "/taller", Sin: []string{"rol"},
		Descripcion: "Lo que le espera hoy a tu puesto: pedidos para preparar, entregas, cobros, cortes, autorizaciones."},
	{Nombre: "actividad_reciente", Titulo: "Actividad reciente", Operacion: "ActividadReciente", Pantalla: "/admin/caja",
		Descripcion: "Lo último que pasó en el negocio: ventas, cobros, pedidos web."},

	// --- pedidos y presupuestos ---
	{Nombre: "buscar_pedidos", Titulo: "Buscar pedidos", Operacion: "ListarPedidos", Pantalla: "/admin/pedidos",
		Descripcion: "Los pedidos, como la pantalla Pedidos. vista=tablero: lo que está en curso; vista=historial: todos, con desde/hasta (AAAA-MM-DD) y de a páginas. estado filtra (por ejemplo pendiente, preparando, listo, entregado, cancelado o sin-cobrar). busqueda: número (PED-1234), cliente o teléfono."},
	{Nombre: "ver_pedido", Titulo: "Ver un pedido", Operacion: "FichaDePedido", Pantalla: "/admin/pedidos",
		Descripcion: "La ficha de un pedido por su id: renglones, cliente, entrega, cobros, factura y estado."},
	{Nombre: "acopio_del_pedido", Titulo: "Acopio de un pedido", Operacion: "SaldoDeAcopio", Pantalla: "/admin/pedidos",
		Descripcion: "Lo que el cliente compró y todavía no retiró (el acopio) de un pedido."},
	{Nombre: "remitos_del_pedido", Titulo: "Remitos de un pedido", Operacion: "RemitosDelPedido", Pantalla: "/admin/pedidos",
		Descripcion: "Las entregas (remitos) de un pedido, con lo que se llevó cada vez."},
	{Nombre: "cortes_del_pedido", Titulo: "Cortes de un pedido", Operacion: "CortesDelPedido", Pantalla: "/admin/cortes",
		Descripcion: "Los trabajos de corte de un pedido y en qué estado están."},
	{Nombre: "buscar_presupuestos", Titulo: "Buscar presupuestos", Operacion: "ListarPresupuestos", Pantalla: "/admin/presupuestos",
		Descripcion: "Los presupuestos, con su estado y total."},
	{Nombre: "ver_presupuesto", Titulo: "Ver un presupuesto", Operacion: "FichaDePresupuesto", Pantalla: "/admin/presupuestos",
		Descripcion: "La ficha de un presupuesto por su id."},
	{Nombre: "consultas_del_sitio", Titulo: "Consultas del sitio", Operacion: "ListarConsultasWeb", Pantalla: "/admin/consultas",
		Descripcion: "Las consultas que dejaron en el sitio web (contacto, cotizaciones)."},

	// --- clientes ---
	{Nombre: "buscar_clientes", Titulo: "Buscar clientes", Operacion: "ListarClientes", Pantalla: "/admin/clientes",
		Descripcion: "Los clientes con su saldo de cuenta corriente. busqueda: nombre, CUIT o teléfono. Trae dos listas paginadas: «Por cobrar» (los que deben; página con cobrar=N) y «Al día» (pagina=N)."},
	{Nombre: "ver_cliente", Titulo: "Ver un cliente", Operacion: "FichaDeCliente", Pantalla: "/admin/clientes",
		Descripcion: "La ficha de un cliente por su id: datos, condición fiscal, límite de crédito, saldo y vendedor."},
	{Nombre: "cuenta_corriente", Titulo: "Cuenta corriente de un cliente", Operacion: "HistorialDeCliente", Pantalla: "/admin/clientes",
		Descripcion: "Los movimientos de la cuenta corriente de un cliente (compras, pagos, notas de crédito) con el saldo renglón a renglón. periodo: 3m, 6m, 12m o todo."},
	{Nombre: "resumen_de_cuenta", Titulo: "Resumen de cuenta de un cliente", Operacion: "ResumenDeCuenta", Pantalla: "/admin/clientes",
		Descripcion: "Lo que debe un cliente, comprobante por comprobante, con la antigüedad de la deuda."},
	{Nombre: "seguimiento_de_cobranza", Titulo: "Seguimiento de cobranza", Operacion: "ListarGestiones", Pantalla: "/admin/clientes",
		Descripcion: "Las gestiones de cobranza anotadas (llamados, promesas de pago)."},
	{Nombre: "gestiones_vencidas", Titulo: "Gestiones de cobranza vencidas", Operacion: "GestionesVencidas", Pantalla: "/admin/clientes",
		Descripcion: "Las promesas de pago y llamados que ya tendrían que haberse hecho."},
	{Nombre: "clientes_sin_comprar", Titulo: "Clientes que dejaron de comprar", Operacion: "ClientesSinComprar", Pantalla: "/admin/clientes/sin-comprar",
		Descripcion: "Los clientes que compraban y hace N días que no compran."},
	{Nombre: "vendedores", Titulo: "Vendedores", Operacion: "ListarVendedores", Pantalla: "/admin/clientes",
		Descripcion: "Los vendedores con sus clientes asignados."},
	{Nombre: "profesionales", Titulo: "Profesionales", Operacion: "ResumenProfesionales", Pantalla: "/admin/profesionales",
		Descripcion: "El resumen de los profesionales (carpinteros, arquitectos) con cuenta y sus solicitudes."},

	// --- productos, precios y stock ---
	{Nombre: "buscar_productos", Titulo: "Buscar productos", Operacion: "ListarProductos", Pantalla: "/admin/productos",
		Descripcion: "Los productos del catálogo con sus medidas, precio y stock. busqueda: palabras del nombre, la marca, el rubro o el código (SKU) de una medida."},
	{Nombre: "ver_producto", Titulo: "Ver un producto", Operacion: "FichaDeProducto", Pantalla: "/admin/productos",
		Descripcion: "La ficha de un producto por su id: medidas, códigos, precios, costo y stock por sucursal."},
	{Nombre: "categorias", Titulo: "Categorías y rubros", Operacion: "RubrosPorCategoria", Pantalla: "/admin/productos",
		Descripcion: "Las categorías del catálogo con sus rubros."},
	{Nombre: "precios", Titulo: "Grilla de precios", Operacion: "GrillaDePrecios", Pantalla: "/admin/precios",
		Descripcion: "Cada medida con su costo, precio de lista, precio profesional y margen. estado filtra lo que hay que revisar (sin-precio, bajo-costo, poco-margen…)."},
	{Nombre: "listas_de_precios", Titulo: "Listas de precios", Operacion: "ListasDePrecios", Pantalla: "/admin/productos",
		Descripcion: "Las listas de precios (general, profesional y las derivadas) con su porcentaje."},
	{Nombre: "historial_de_precios", Titulo: "Historial de precios", Operacion: "HistorialDePrecios", Pantalla: "/admin/precios",
		Descripcion: "Los últimos cambios de precio: de cuánto a cuánto, quién y por qué (a mano, planilla, lista de proveedor, ajuste)."},
	{Nombre: "stock", Titulo: "Stock", Operacion: "GrillaDeStock", Pantalla: "/admin/stock",
		Descripcion: "El stock de cada medida por sucursal: físico, reservado y disponible (disponible = físico − reservado). estado: sin-stock, reponer, con-stock o negativo."},
	{Nombre: "alertas_de_stock", Titulo: "Alertas de stock", Operacion: "AlertasDeStock", Pantalla: "/admin/stock",
		Descripcion: "Lo que está por debajo del mínimo o en negativo."},
	{Nombre: "movimientos_de_stock", Titulo: "Movimientos de stock", Operacion: "UltimosMovimientos", Pantalla: "/admin/stock",
		Descripcion: "Los últimos movimientos de stock (ventas, recepciones, ajustes, traslados)."},
	{Nombre: "traslados_en_camino", Titulo: "Traslados en camino", Operacion: "TrasladosEnCamino", Pantalla: "/admin/stock",
		Descripcion: "La mercadería que va de una sucursal a otra y todavía no llegó."},
	{Nombre: "perdidas_de_stock", Titulo: "Pérdidas de stock", Operacion: "PerdidasDeStock", Pantalla: "/admin/stock/perdidas",
		Descripcion: "Lo que se perdió o rompió en el año, valorizado."},
	{Nombre: "retazos", Titulo: "Retazos", Operacion: "ListarRetazos", Pantalla: "/admin/retazos",
		Descripcion: "Los retazos de placa que sobraron de los cortes y se pueden volver a usar, con medidas."},

	// --- cobros, caja y cheques ---
	{Nombre: "cobros_online", Titulo: "Cobros con Mercado Pago y transferencias", Operacion: "PanelDePagos", Pantalla: "/admin/pagos",
		Descripcion: "Los pagos de la tienda y del portal (Mercado Pago, transferencias informadas) con su estado."},
	{Nombre: "cobranzas_del_periodo", Titulo: "Cobranzas del período", Operacion: "CobranzasDelPeriodo", Pantalla: "/admin/pagos",
		Parametros:  map[string]map[string]any{"periodo": paramPeriodo},
		Descripcion: "Lo cobrado en el período, por medio de pago (efectivo, transferencia, tarjeta, cheque, Mercado Pago), con los recibos. " + periodos},
	{Nombre: "cheques", Titulo: "Cheques", Operacion: "ListarCheques", Pantalla: "/admin/cheques",
		Descripcion: "Los cheques recibidos y emitidos con su estado (en cartera, depositado, rechazado…). estado=vivos: los que todavía mueven plata."},
	{Nombre: "cheques_en_cartera", Titulo: "Cheques en cartera", Operacion: "ChequesEnCartera", Pantalla: "/admin/caja",
		Descripcion: "Los cheques que tenemos para depositar o endosar, por fecha de cobro."},
	{Nombre: "turnos_de_caja", Titulo: "Turnos de caja cerrados", Operacion: "TurnosCerrados", Pantalla: "/admin/caja",
		Descripcion: "Los cierres de caja del mes (periodo AAAA-MM): quién, cuánto había que tener, cuánto se contó y la diferencia."},
	{Nombre: "emitido_por_caja", Titulo: "Lo emitido por caja", Operacion: "EmitidoPorCaja", Pantalla: "/admin/caja",
		Descripcion: "Las ventas y recibos de cada caja en el mes."},
	{Nombre: "efectivo_fuera_de_caja", Titulo: "Efectivo fuera de caja", Operacion: "EfectivoFueraDeCaja", Pantalla: "/admin/caja",
		Descripcion: "El efectivo que se cobró fuera de un turno de caja (en el reparto, a domicilio)."},
	{Nombre: "anulaciones_por_persona", Titulo: "Anulaciones por persona", Operacion: "AnulacionesPorPersona", Pantalla: "/admin/caja",
		Descripcion: "Las ventas anuladas en el mes, por quién las anuló."},
	{Nombre: "descuentos_por_persona", Titulo: "Descuentos por persona", Operacion: "DescuentosPorPersona", Pantalla: "/admin/caja",
		Descripcion: "Los descuentos que dio cada persona en el mes."},
	{Nombre: "cajas_fuertes", Titulo: "Cajas fuertes", Operacion: "CajasFuertes", Pantalla: "/admin/caja",
		Descripcion: "Lo que hay en cada caja fuerte."},

	// --- compras y proveedores ---
	{Nombre: "proveedores", Titulo: "Proveedores", Operacion: "ListarProveedores", Pantalla: "/admin/proveedores",
		Descripcion: "Los proveedores con lo que les debemos (saldo) y el último movimiento."},
	{Nombre: "ver_proveedor", Titulo: "Ver un proveedor", Operacion: "FichaDeProveedor", Pantalla: "/admin/proveedores",
		Descripcion: "La ficha de un proveedor por su id: datos, cuenta corriente, condiciones y gastos."},
	{Nombre: "perfil_de_lista_del_proveedor", Titulo: "Cómo se lee la lista de un proveedor", Operacion: "PerfilDeLista", Pantalla: "/admin/proveedores",
		Descripcion: "El perfil guardado para leer la lista de precios de un proveedor: qué columna es el código, cuál el precio, si viene sin IVA, el margen y la moneda."},
	{Nombre: "ultima_lista_del_proveedor", Titulo: "Última lista cargada de un proveedor", Operacion: "UltimaListaDeProveedor", Pantalla: "/admin/proveedores",
		Descripcion: "La última lista de precios aplicada de un proveedor (supplierId) y lo que cambió."},
	{Nombre: "ordenes_de_compra", Titulo: "Órdenes de compra", Operacion: "ListarOrdenesDeCompra", Pantalla: "/admin/compras/ordenes",
		Descripcion: "Las órdenes de compra con su estado y lo que falta llegar."},
	{Nombre: "ver_orden_de_compra", Titulo: "Ver una orden de compra", Operacion: "OrdenDeCompra", Pantalla: "/admin/compras/ordenes",
		Descripcion: "Una orden de compra por su id, renglón por renglón."},
	{Nombre: "lo_que_esta_por_llegar", Titulo: "Lo que está por llegar", Operacion: "LoQueEstaPorLlegar", Pantalla: "/admin/stock",
		Descripcion: "La mercadería pedida a proveedores que todavía no llegó."},
	{Nombre: "para_reponer", Titulo: "Para reponer", Operacion: "ParaReponer", Pantalla: "/admin/compras/reponer",
		Descripcion: "Lo que conviene comprar, agrupado por proveedor."},
	{Nombre: "recepciones", Titulo: "Recepciones de mercadería", Operacion: "ListarRecepciones", Pantalla: "/admin/recepciones",
		Descripcion: "Los remitos de proveedores recibidos, con lo que faltó."},
	{Nombre: "facturas_de_compra", Titulo: "Facturas de compra", Operacion: "ListarFacturasDeCompra", Pantalla: "/admin/compras/facturas",
		Dias:        diasDeLaTabla,
		Descripcion: "Las facturas de proveedores con su saldo (estado: pendiente, parcial, pagada…), por proveedor y fechas."},
	{Nombre: "ver_factura_de_compra", Titulo: "Ver una factura de compra", Operacion: "FichaDeFacturaDeCompra", Pantalla: "/admin/compras/facturas",
		Descripcion: "Una factura de compra por su id."},
	{Nombre: "pagos_a_proveedores", Titulo: "Pagos a proveedores", Operacion: "ListarPagosAProveedores", Pantalla: "/admin/compras/pagos",
		Descripcion: "Los pagos hechos a proveedores, con qué se pagó y las retenciones."},
	{Nombre: "gastos", Titulo: "Gastos", Operacion: "ListarGastos", Pantalla: "/admin/compras/gastos",
		Dias:        diasDeLaTabla,
		Descripcion: "Los gastos cargados (luz, sueldos, fletes…), con fechas desde/hasta."},
	{Nombre: "gastos_por_categoria", Titulo: "Gastos por categoría", Operacion: "GastosPorCategoria", Pantalla: "/admin/compras/gastos",
		Dias:        diasDeLaTabla,
		Descripcion: "Los gastos sumados por categoría o por sucursal (por=categoria|sucursal), listos para un gráfico de torta o de barras."},
	{Nombre: "retenciones_sufridas", Titulo: "Retenciones sufridas", Operacion: "RetencionesSufridas", Pantalla: "/admin/cheques",
		Descripcion: "Las retenciones que nos hicieron los clientes."},

	// --- facturación ---
	{Nombre: "resumen_de_facturacion", Titulo: "Resumen de facturación", Operacion: "ResumenDeFacturacion", Pantalla: "/admin/facturacion",
		Dias:        map[string]string{"desde": desdeAR, "hasta": hastaAR},
		Descripcion: "Lo facturado en el período (desde/hasta), por tipo de comprobante, con el IVA."},
	{Nombre: "comprobantes", Titulo: "Facturas y notas emitidas", Operacion: "ListarComprobantesPagina", Pantalla: "/admin/facturacion",
		Dias:        map[string]string{"desde": desdeAR, "hasta": hastaIncluidoAR},
		Descripcion: "Las facturas y notas de crédito emitidas, de a páginas, con su CAE, saldo y cliente."},
	{Nombre: "estado_de_arca", Titulo: "Estado de ARCA", Operacion: "EstadoDeArca", Pantalla: "/admin/facturacion",
		Descripcion: "Si la conexión con ARCA (factura electrónica) está andando y qué quedó pendiente."},
	{Nombre: "libro_iva_ventas", Titulo: "Libro IVA ventas", Operacion: "LibroIvaVentas", Pantalla: "/admin/arca/libro-iva",
		Descripcion: "El libro IVA ventas del mes (periodo AAAA-MM)."},
	{Nombre: "libro_iva_compras", Titulo: "Libro IVA compras", Operacion: "LibroIvaCompras", Pantalla: "/admin/arca/libro-iva-compras",
		Dias:        diasDeLaTabla,
		Descripcion: "El libro IVA compras entre dos fechas (desde y hasta, AAAA-MM-DD, las dos incluidas): para un mes, del 1 al último día."},

	// --- cortes y taller ---
	{Nombre: "cortes", Titulo: "Cola de cortes", Operacion: "ListarCortes", Pantalla: "/admin/cortes",
		Descripcion: "Los trabajos de corte de placa con su estado (en cola, cortando, listo, entregado)."},
	{Nombre: "ver_corte", Titulo: "Ver un corte", Operacion: "FichaDeCorte", Pantalla: "/admin/cortes",
		Descripcion: "Un trabajo de corte por su id: piezas, placas, plano y estado."},
	{Nombre: "mantenimiento_de_maquinas", Titulo: "Mantenimiento de las máquinas", Operacion: "ListarMantenimientos", Pantalla: "/admin/cortes/mantenimiento",
		Descripcion: "Los metros cortados por máquina y cuándo toca el próximo mantenimiento."},

	// --- reparto ---
	{Nombre: "viajes_de_reparto", Titulo: "Viajes de reparto", Operacion: "ViajesDeReparto", Pantalla: "/admin/reparto",
		Descripcion: "Los viajes del reparto con sus entregas."},
	{Nombre: "zonas_de_envio", Titulo: "Zonas de envío", Operacion: "ZonasDeEnvioDelPanel", Pantalla: "/admin/envios",
		Descripcion: "Las zonas de envío con su costo."},

	// --- reportes y cuadre ---
	{Nombre: "reporte_de_ventas", Titulo: "Reporte de ventas", Operacion: "ReporteDeVentas", Pantalla: "/admin/reportes",
		Parametros: map[string]map[string]any{"periodo": paramPeriodo, "sucursal": paramSucursal,
			"corte": enumDe("Por qué se agrupa: producto (si no se dice), rubro, cliente, vendedor, sucursal, canal o elaboracion.",
				"producto", "rubro", "cliente", "vendedor", "sucursal", "canal", "elaboracion")},
		Descripcion: "Lo vendido en el período, agrupado según corte: producto (las 50 medidas más vendidas, el «top productos»), rubro (categoría), cliente, vendedor, sucursal, canal o elaboracion. Cada fila trae total (con IVA), netoVenta (sin IVA), costo y netoCosteado: el margen es netoCosteado − costo. Sirve para gráficos de barras. " + periodos},
	{Nombre: "ventas_por_mes", Titulo: "Ventas mes a mes", Operacion: "VentasPorMes", Pantalla: "/admin/reportes",
		Parametros: map[string]map[string]any{"sucursal": paramSucursal,
			"periodo": enumDe("Acota los meses: todo (si no se dice: los últimos «meses»), anio, anio-pasado, trimestre…", "todo", "anio", "anio-pasado", "trimestre", "mes", "mes-pasado"),
			"meses":   {"type": "integer", "minimum": 1, "maximum": 24, "description": "Cuántos meses para atrás (6 si no se dice)."}},
		PorOmision:  map[string]string{"periodo": "todo"},
		Descripcion: "Lo vendido mes a mes con IVA (los últimos «meses», hasta 24, los vacíos en cero): la serie para un gráfico de líneas."},
	{Nombre: "comparar_sucursales", Titulo: "Comparar sucursales", Operacion: "CompararSucursales", Pantalla: "/admin/reportes/sucursales",
		Parametros:  map[string]map[string]any{"periodo": paramPeriodo},
		Descripcion: "Ventas, cobros, margen y gastos de cada sucursal en el período, lado a lado. " + periodos},
	{Nombre: "productos_que_se_mueven", Titulo: "Lo que se mueve y lo que no", Operacion: "ProductosQueSeMueven", Pantalla: "/admin/reportes/productos",
		Descripcion: "Lo más vendido de los últimos 90 días y lo que tiene stock y no se vendió, con la plata parada."},
	{Nombre: "comprado_y_vendido", Titulo: "Comprado contra vendido", Operacion: "CompradoYVendido", Pantalla: "/admin/reportes/compras-y-ventas",
		Descripcion: "Lo comprado contra lo vendido de cada medida en el mes (periodo AAAA-MM), sin IVA."},
	{Nombre: "reposicion", Titulo: "Reposición", Operacion: "ReporteDeReposicion", Pantalla: "/admin/reportes/reposicion",
		Descripcion: "El stock de cada medida cruzado con lo vendido: lo que hay que comprar y para cuántos días alcanza."},
	{Nombre: "resumen_del_mes", Titulo: "Cierre del mes", Operacion: "ResumenDelMes", Pantalla: "/admin/cierre",
		Descripcion: "El resumen contable del mes (periodo AAAA-MM): ventas, cobros, compras, pagos, IVA y saldos."},
	{Nombre: "pendientes_del_cierre", Titulo: "Pendientes del cierre", Operacion: "PendientesDelCierre", Pantalla: "/admin/cierre",
		Descripcion: "Lo que falta para cerrar el mes (periodo AAAA-MM): comprobantes sin CAE, cajas abiertas, diferencias."},
	{Nombre: "asientos_del_mes", Titulo: "Asientos del mes", Operacion: "AsientosDelPeriodo", Pantalla: "/admin/cierre", DelDueno: []string{"circuito"},
		Descripcion: "Los asientos contables del mes (periodo AAAA-MM) para el estudio."},
	{Nombre: "lo_que_nos_deben", Titulo: "Lo que nos deben (deudores)", Operacion: "DeudoresCsv", Pantalla: "/admin/cierre", Fijos: map[string]string{"formato": "csv"},
		Descripcion: "Todos los clientes que deben, comprobante por comprobante, en CSV (separado por punto y coma). Para el ranking de deuda por cliente."},
	{Nombre: "lo_que_debemos", Titulo: "Lo que debemos (cuentas a pagar)", Operacion: "CuentasAPagarCsv", Pantalla: "/admin/cierre", Fijos: map[string]string{"formato": "csv"},
		Descripcion: "Lo que se les debe a los proveedores, factura por factura, en CSV (separado por punto y coma). Para la deuda por proveedor."},
	{Nombre: "visitas_del_sitio", Titulo: "Visitas del sitio", Operacion: "VisitasDelSitio", Pantalla: "/admin/sitio",
		Descripcion: "Las visitas al sitio web por día (serie para gráfico)."},
	{Nombre: "ventas_por_origen", Titulo: "Ventas por origen", Operacion: "VentasPorOrigen", Pantalla: "/admin/sitio",
		Descripcion: "De dónde vinieron las ventas del sitio (Google, Instagram, WhatsApp…)."},

	// --- bitácora y WhatsApp ---
	{Nombre: "bitacora", Titulo: "Bitácora", Operacion: "ListarBitacora", Pantalla: "/admin/bitacora",
		Descripcion: "Quién hizo qué en el panel: altas, cambios, cobros, anulaciones, importaciones. dias: cuántos días para atrás."},
	{Nombre: "whatsapp_conversaciones", Titulo: "Conversaciones de WhatsApp", Operacion: "AbrirBandeja", Pantalla: "/admin/whatsapp", Sin: []string{"chat"},
		Descripcion: "Las conversaciones recientes de WhatsApp (sin abrir ninguna: no las marca leídas). q busca por nombre, teléfono o lo último dicho; filtro: sin-leer, mias, bot, resueltas…"},
	{Nombre: "whatsapp_conversacion", Titulo: "Leer una conversación de WhatsApp", Operacion: "ObtenerConversacion", Pantalla: "/admin/whatsapp",
		Descripcion: "Los mensajes de una conversación por su id (no la marca leída ni le avisa al cliente)."},
	{Nombre: "resumen_del_bot", Titulo: "Qué hizo el bot hoy", Operacion: "ResumenDelBot", Pantalla: "/admin/whatsapp",
		Descripcion: "Lo que resolvió el bot de WhatsApp hoy: consultas, presupuestos, derivaciones."},
}
