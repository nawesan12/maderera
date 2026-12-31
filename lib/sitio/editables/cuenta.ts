import type { CampoEditable, SeccionEditable } from "./tipos";

/**
 * Mi cuenta, la parte del cliente (20/12/2026: «control total de todo»): el
 * menú, el saludo, la bienvenida, los títulos de cada pantalla y lo que dice
 * cuando todavía no hay nada. Las cifras, los estados de un comprobante y los
 * avisos de la API no se tocan desde acá.
 */

function c(clave: string, etiqueta: string, porDefecto: string, ayuda?: string): CampoEditable {
  return ayuda ? { clave, etiqueta, porDefecto, ayuda } : { clave, etiqueta, porDefecto };
}

/** El menú de la cuenta (componente de cliente). */
export const MENU_CUENTA = {
  resumen: c("cuenta.menu.resumen", "Resumen", "Resumen"),
  pedidos: c("cuenta.menu.pedidos", "Pedidos", "Pedidos"),
  presupuestos: c("cuenta.menu.presupuestos", "Presupuestos", "Presupuestos"),
  facturas: c("cuenta.menu.facturas", "Facturas", "Facturas"),
  movimientos: c("cuenta.menu.movimientos", "Movimientos", "Movimientos"),
  cuentaCorriente: c("cuenta.menu.cuenta-corriente", "Cuenta corriente", "Cuenta corriente"),
  cuentaCorta: c("cuenta.menu.cuenta-corta", "Cuenta corriente, en el teléfono", "Cuenta"),
  resenas: c("cuenta.menu.resenas", "Reseñas", "Reseñas"),
  direcciones: c("cuenta.menu.direcciones", "Direcciones", "Direcciones"),
  datos: c("cuenta.menu.datos", "Mis datos", "Mis datos"),
  personas: c("cuenta.menu.personas", "Personas con acceso (solo el titular)", "Personas con acceso"),
  mayorista: c("cuenta.menu.mayorista", "Pedido mayorista (solo revendedores con lista mayorista)", "Pedido mayorista"),
  mayoristaCorto: c("cuenta.menu.mayorista-corto", "Pedido mayorista, en el teléfono", "Mayorista"),
  mas: c("cuenta.menu.mas", "Botón «Más» del teléfono", "Más"),
} satisfies Record<string, CampoEditable>;

export const ENCABEZADO_CUENTA = {
  hola: c("cuenta.hola", "Arriba del nombre", "Hola,"),
  salir: c("cuenta.salir", "Botón para salir", "Cerrar sesión"),
  saliendo: c("cuenta.saliendo", "Mientras sale", "Cerrando…"),
  equipo: c("cuenta.equipo", "Aviso al personal", "Estás con una cuenta del equipo. Esta es la vista del cliente."),
  equipoPanel: c("cuenta.equipo.panel", "Enlace al panel", "Ir al panel"),
  saldo: c("cuenta.saldo", "Título del saldo", "Tu saldo"),
  debe: c("cuenta.saldo.debe", "Saldo que se debe", "Pendiente de pago"),
  aFavor: c("cuenta.saldo.a-favor", "Saldo a favor", "A tu favor"),
  sinDeuda: c("cuenta.saldo.sin-deuda", "Saldo en cero", "Sin deuda"),
  alDia: c("cuenta.saldo.al-dia", "Saldo en cero (resumen)", "Estás al día"),
} satisfies Record<string, CampoEditable>;

export const INICIO_CUENTA = {
  esperan: c("cuenta.inicio.esperan", "Presupuestos que esperan respuesta", "Esperan tu respuesta"),
  cuentaCorriente: c("cuenta.inicio.cuenta", "Título de la cuenta corriente", "Cuenta corriente"),
  sinEntregar: c("cuenta.inicio.sin-entregar", "Pedidos sin entregar", "{monto} de pedidos sin entregar", "{monto} es el importe."),
  enRevision: c("cuenta.inicio.en-revision", "Pagos en revisión", "{monto} en revisión", "{monto} es el importe."),
  verMovimientos: c("cuenta.inicio.ver-movimientos", "Enlace a los movimientos", "Ver movimientos"),
  pausada: c("cuenta.inicio.pausada", "Cuenta pausada", "Cuenta corriente pausada"),
  disponible: c("cuenta.inicio.disponible", "Crédito disponible", "Disponible para comprar"),
  excedido: c("cuenta.inicio.excedido", "Límite superado", "Superaste tu límite"),
  enCurso: c("cuenta.inicio.en-curso", "Pedidos en curso", "Pedidos en curso"),
  tusPedidos: c("cuenta.inicio.tus-pedidos", "Sin pedidos en curso", "Tus pedidos"),
  verTodos: c("cuenta.inicio.ver-todos", "Enlace para ver todos", "Ver todos"),
  ultimo: c("cuenta.inicio.ultimo", "Sin pedidos en curso: texto", "No tenés pedidos en curso. El último fue {numero}.", "{numero} es el del último pedido."),
  ninguno: c("cuenta.inicio.ninguno", "Sin ningún pedido", "Todavía no hiciste ningún pedido."),
  acceso1: c("cuenta.inicio.acceso1.titulo", "Acceso 1: título", "Seguir comprando"),
  acceso1Texto: c("cuenta.inicio.acceso1.texto", "Acceso 1: texto", "Todo el catálogo, por rubro y por medida"),
  acceso1Enlace: c("cuenta.inicio.acceso1.enlace", "Acceso 1: a dónde lleva", "/catalogo"),
  acceso2: c("cuenta.inicio.acceso2.titulo", "Acceso 2: título", "Pedir un corte a medida"),
  acceso2Texto: c("cuenta.inicio.acceso2.texto", "Acceso 2: texto", "Mandanos el despiece y lo cortamos {donde}", "{donde} es dónde se corta."),
  acceso2Enlace: c("cuenta.inicio.acceso2.enlace", "Acceso 2: a dónde lleva", "/corte"),
  acceso3: c("cuenta.inicio.acceso3.titulo", "Acceso 3: título", "Mis presupuestos"),
  acceso3Texto: c("cuenta.inicio.acceso3.texto", "Acceso 3: texto", "Los que pediste y los que te pasamos"),
  acceso3Enlace: c("cuenta.inicio.acceso3.enlace", "Acceso 3: a dónde lleva", "/mi-cuenta/presupuestos"),
  accesosMostrar: c("cuenta.inicio.accesos.mostrar", "Mostrar los tres accesos", "si"),
} satisfies Record<string, CampoEditable>;

export const BIENVENIDA = {
  titulo: c("cuenta.bienvenida.titulo", "Título", "Te damos la bienvenida, {nombre}", "{nombre} es el del cliente."),
  tituloSinNombre: c("cuenta.bienvenida.titulo-sin-nombre", "Título, sin nombre", "Te damos la bienvenida"),
  paso1: c("cuenta.bienvenida.paso1", "Con tienda, paso 1", "Armá tu presupuesto"),
  paso1Texto: c("cuenta.bienvenida.paso1-texto", "Con tienda, paso 1: texto", "Sumá productos del catálogo o pedí un corte a medida."),
  paso2: c("cuenta.bienvenida.paso2", "Con tienda, paso 2", "Confirmá el pedido"),
  paso2Texto: c("cuenta.bienvenida.paso2-texto", "Con tienda, paso 2: texto", "Elegís retiro en sucursal o envío, y cómo lo querés abonar."),
  paso3: c("cuenta.bienvenida.paso3", "Con tienda, paso 3", "Seguilo desde acá"),
  paso3Texto: c("cuenta.bienvenida.paso3-texto", "Con tienda, paso 3: texto", "Te mostramos en qué etapa está hasta que lo tenés en la obra."),
  sinTienda1: c("cuenta.bienvenida.sin-tienda1", "Sin tienda, paso 1", "Elegí del catálogo"),
  sinTienda1Texto: c("cuenta.bienvenida.sin-tienda1-texto", "Sin tienda, paso 1: texto", "Medidas, maderas y placas que trabajamos."),
  sinTienda2: c("cuenta.bienvenida.sin-tienda2", "Sin tienda, paso 2", "Consultanos"),
  sinTienda2Texto: c("cuenta.bienvenida.sin-tienda2-texto", "Sin tienda, paso 2: texto", "Por WhatsApp te pasamos precio y disponibilidad."),
  sinTienda3: c("cuenta.bienvenida.sin-tienda3", "Sin tienda, paso 3", "Seguilo desde acá"),
  sinTienda3Texto: c("cuenta.bienvenida.sin-tienda3-texto", "Sin tienda, paso 3: texto", "Los presupuestos y pedidos que te armemos aparecen en tu cuenta."),
  whatsapp: c("cuenta.bienvenida.whatsapp", "Botón de WhatsApp", "Consultar por WhatsApp"),
  catalogo: c("cuenta.bienvenida.catalogo", "Botón del catálogo", "Ver el catálogo"),
  corte: c("cuenta.bienvenida.corte", "Botón del corte", "Pedir un corte a medida"),
  mostrador: c("cuenta.bienvenida.mostrador", "¿Ya comprás en el mostrador?: título", "¿Ya comprás en el mostrador?"),
  mostradorTexto: c(
    "cuenta.bienvenida.mostrador-texto",
    "¿Ya comprás en el mostrador?: texto",
    "Si tenés cuenta corriente con nosotros, escribinos y la vinculamos con esta cuenta web para que veas tu saldo y tu historial acá.",
  ),
  mostradorBoton: c("cuenta.bienvenida.mostrador-boton", "¿Ya comprás en el mostrador?: enlace", "Escribirnos por WhatsApp"),
} satisfies Record<string, CampoEditable>;

/** Los títulos y lo que dice cada pantalla vacía. */
export const PANTALLAS_CUENTA = {
  pedidos: c("cuenta.pedidos.titulo", "Pedidos: título", "Mis pedidos"),
  pedidosEnCurso: c("cuenta.pedidos.en-curso", "Pedidos: en curso", "En curso"),
  pedidosVacio: c("cuenta.pedidos.vacio", "Pedidos, sin ninguno: título", "Todavía no hay pedidos"),
  pedidosVacioTexto: c(
    "cuenta.pedidos.vacio-texto",
    "Pedidos, sin ninguno: texto",
    "Cuando hagas tu primera compra vas a poder seguirla desde acá, etapa por etapa.",
  ),
  presupuestos: c("cuenta.presupuestos.titulo", "Presupuestos: título", "Mis presupuestos"),
  presupuestosOtro: c("cuenta.presupuestos.otro", "Presupuestos: botón para pedir otro", "Pedir otro"),
  presupuestosEsperan: c("cuenta.presupuestos.esperan", "Presupuestos que esperan respuesta", "Esperan tu respuesta"),
  presupuestosPreparando: c("cuenta.presupuestos.preparando", "Presupuestos en preparación", "Los estamos preparando"),
  presupuestosAnteriores: c("cuenta.presupuestos.anteriores", "Presupuestos anteriores", "Anteriores"),
  presupuestosVacio: c("cuenta.presupuestos.vacio", "Presupuestos, sin ninguno: título", "Todavía no hay presupuestos"),
  presupuestosVacioTienda: c(
    "cuenta.presupuestos.vacio-tienda",
    "Presupuestos, sin ninguno (con tienda)",
    "Armá uno desde el catálogo y te pasamos el precio cerrado.",
  ),
  presupuestosVacioSinTienda: c(
    "cuenta.presupuestos.vacio-sin-tienda",
    "Presupuestos, sin ninguno (sin tienda)",
    "Pedilo por WhatsApp y te pasamos el precio cerrado.",
  ),
  presupuestosMensaje: c("cuenta.presupuestos.mensaje", "Mensaje para pedir uno por WhatsApp", "Hola! Quería pedir un presupuesto de..."),
  facturas: c("cuenta.facturas.titulo", "Facturas: título", "Mis comprobantes"),
  facturasVacio: c("cuenta.facturas.vacio", "Facturas, sin ninguna: título", "Todavía no hay facturas"),
  facturasVacioTexto: c(
    "cuenta.facturas.vacio-texto",
    "Facturas, sin ninguna: texto",
    "Cuando te facturemos una compra, la vas a poder ver y descargar desde acá.",
  ),
  facturasVacioBoton: c("cuenta.facturas.vacio-boton", "Facturas, sin ninguna: botón", "Ver mis pedidos"),
  movimientos: c("cuenta.movimientos.titulo", "Movimientos: título", "Movimientos"),
  movimientosVacio: c("cuenta.movimientos.vacio", "Movimientos, sin ninguno: título", "Todavía no hay movimientos"),
  movimientosVacioTexto: c("cuenta.movimientos.vacio-texto", "Movimientos, sin ninguno: texto", "Acá vas a ver lo que compres y lo que pagues."),
  cuentaCorriente: c("cuenta.corriente.titulo", "Cuenta corriente: título", "Cuenta corriente"),
  sinCuenta: c("cuenta.corriente.sin", "Sin cuenta corriente: título", "No tenés cuenta corriente"),
  sinCuentaTexto: c(
    "cuenta.corriente.sin-texto",
    "Sin cuenta corriente: texto",
    "La cuenta corriente es para clientes habilitados: comprás y abonás después, dentro de un límite acordado. Si te interesa, escribinos y lo vemos.",
  ),
  sinCuentaBoton: c("cuenta.corriente.sin-boton", "Sin cuenta corriente: botón", "Consultar por cuenta corriente"),
  resenas: c("cuenta.resenas.titulo", "Reseñas: título", "Reseñas"),
  resenasBajada: c(
    "cuenta.resenas.bajada",
    "Reseñas: debajo del título",
    "Contá qué te pareció lo que compraste. Publicamos las reseñas después de leerlas.",
  ),
  resenasVacio: c("cuenta.resenas.vacio", "Reseñas, sin nada: título", "Todavía no hay nada que reseñar"),
  resenasVacioTexto: c(
    "cuenta.resenas.vacio-texto",
    "Reseñas, sin nada: texto",
    "Vas a poder reseñar los productos de tus pedidos cuando los recibas.",
  ),
  direcciones: c("cuenta.direcciones.titulo", "Direcciones: título", "Mis direcciones"),
  datos: c("cuenta.datos.titulo", "Mis datos: título", "Mis datos"),
  verCatalogo: c("cuenta.ver-catalogo", "Botón «Ver el catálogo» de las pantallas vacías", "Ver el catálogo"),
  consultarWhatsapp: c("cuenta.consultar-whatsapp", "Botón «Consultar por WhatsApp» de las pantallas vacías", "Consultar por WhatsApp"),
} satisfies Record<string, CampoEditable>;

const P = PANTALLAS_CUENTA;

/**
 * El pedido mayorista de Moldava (casos de la cuarta tanda, 66): lo ve solo
 * el revendedor con una lista mayorista en su ficha.
 */
export const PEDIDO_MAYORISTA = {
  titulo: c("cuenta.mayorista.titulo", "Título", "Pedido mayorista de Moldava"),
  minimo: c("cuenta.mayorista.minimo", "Antes del monto del pedido mínimo", "Pedido mínimo"),
  buscar: c("cuenta.mayorista.buscar", "Buscador", "Buscar moldura o código"),
  consultar: c("cuenta.mayorista.consultar", "Producto sin precio", "A consultar"),
  faltan: c("cuenta.mayorista.faltan", "Lo que falta para el mínimo (antes del monto)", "Faltan"),
  seguir: c("cuenta.mayorista.seguir", "Botón para pasar a la entrega", "Seguir con la entrega"),
  envio: c("cuenta.mayorista.envio", "Opción de entrega en la gira", "Que lo lleve el camión"),
  retiro: c("cuenta.mayorista.retiro", "Opción de retiro", "Lo retiro en el aserradero"),
  direccion: c("cuenta.mayorista.direccion", "Campo de la dirección", "Dirección de entrega"),
  notas: c("cuenta.mayorista.notas", "Campo de notas", "Algo más que tengamos que saber"),
  mandar: c("cuenta.mayorista.mandar", "Botón para mandar el pedido", "Mandar el pedido"),
  volver: c("cuenta.mayorista.volver", "Botón para volver a la lista", "Volver a la lista"),
  listo: c("cuenta.mayorista.listo", "Pedido recibido: título", "Recibimos tu pedido"),
  listoTexto: c("cuenta.mayorista.listo.parrafo", "Pedido recibido: texto", "Te avisamos cuando lo confirmemos y en qué gira sale."),
  verPedidos: c("cuenta.mayorista.ver-pedidos", "Pedido recibido: botón", "Ver mis pedidos"),
} satisfies Record<string, CampoEditable>;

/**
 * Personas con acceso a la cuenta (casos del portal y el reparto, 6): el
 * titular invita a su empleado y elige qué puede hacer.
 */
export const PERSONAS_CUENTA = {
  titulo: c("cuenta.personas.titulo", "Título", "Personas con acceso"),
  bajada: c(
    "cuenta.personas.bajada",
    "Bajada",
    "Cada una entra con su correo y ve solo lo que le dejes.",
  ),
  invitar: c("cuenta.personas.invitar", "Botón para abrir el formulario", "Invitar a alguien"),
  nombre: c("cuenta.personas.nombre", "Campo del nombre", "Nombre"),
  correo: c("cuenta.personas.correo", "Campo del correo", "Correo"),
  telefono: c("cuenta.personas.telefono", "Campo del celular", "Celular (opcional)"),
  mandar: c("cuenta.personas.mandar", "Botón para mandar la invitación", "Mandar invitación"),
  avisar: c("cuenta.personas.avisar", "Botón para avisarle por WhatsApp", "Avisarle por WhatsApp"),
  avisoWhatsapp: c(
    "cuenta.personas.aviso-whatsapp",
    "Mensaje de WhatsApp a la persona invitada",
    "Hola {nombre}, te invité a la cuenta de {cuenta} en la maderera. Te llegó un correo a {correo}: tocá «Aceptar y entrar».",
    "{nombre}, {cuenta} y {correo} se completan solos.",
  ),
  precios: c("cuenta.personas.precios", "Permiso: precios", "Ver precios"),
  pedidos: c("cuenta.personas.pedidos", "Permiso: pedidos", "Hacer pedidos y presupuestos"),
  cuenta: c("cuenta.personas.cuenta", "Permiso: cuenta", "Ver la cuenta y las facturas"),
  pagar: c("cuenta.personas.pagar", "Permiso: pagar", "Pagar"),
  pendiente: c("cuenta.personas.pendiente", "Todavía no aceptó", "Falta que acepte la invitación"),
  sacar: c("cuenta.personas.sacar", "Botón para sacar el acceso", "Sacar acceso"),
  confirmarSacar: c("cuenta.personas.confirmar-sacar", "Pregunta antes de sacar", "¿Le sacamos el acceso a {nombre}?", "{nombre} es el de la persona."),
  vacio: c("cuenta.personas.vacio", "Sin nadie: título", "Solo vos entrás a esta cuenta"),
  vacioTexto: c(
    "cuenta.personas.vacio-texto",
    "Sin nadie: texto",
    "Invitá a quien retira o encarga por vos. Entra con su correo, sin tu clave.",
  ),
  cuentaDe: c("cuenta.personas.cuenta-de", "Aviso a la persona invitada", "Estás en la cuenta de {cuenta}", "{cuenta} es la del titular."),
  cambiar: c("cuenta.personas.cambiar", "Botón para cambiar de cuenta", "Cambiar de cuenta"),
  pedidoPor: c("cuenta.personas.pedido-por", "Quién hizo un pedido o presupuesto", "Pedido por {nombre}", "{nombre} es el de la persona."),
  sinPermiso: c("cuenta.personas.sin-permiso", "Pantalla que no le dejaron ver", "El titular de la cuenta no te dio acceso a esto."),
  sinPrecios: c(
    "cuenta.personas.sin-precios",
    "Aviso a quien no ve precios",
    "Seguís los pedidos, sin importes. Para ver precios o pedir, hablá con {cuenta}.",
    "{cuenta} es la del titular.",
  ),
  sinPedidos: c(
    "cuenta.personas.sin-pedidos",
    "Aviso a quien ve precios pero no pide",
    "Ves los precios. Para pedir, hablá con {cuenta}.",
    "{cuenta} es la del titular.",
  ),
} satisfies Record<string, CampoEditable>;

/** Las secciones de «Mi cuenta» (van después de «Confirmar el correo»). */
export const SECCIONES_DE_LA_CUENTA: SeccionEditable[] = [
  { id: "menu", titulo: "Menú de la cuenta", campos: Object.values(MENU_CUENTA) },
  { id: "encabezado", titulo: "Saludo, saldo y salir", campos: Object.values(ENCABEZADO_CUENTA) },
  { id: "inicio", titulo: "Resumen", campos: Object.values(INICIO_CUENTA) },
  { id: "bienvenida", titulo: "Bienvenida (cuenta nueva)", campos: Object.values(BIENVENIDA) },
  { id: "pedidos", titulo: "Pedidos", ruta: "/mi-cuenta/pedidos", campos: [P.pedidos, P.pedidosEnCurso, P.pedidosVacio, P.pedidosVacioTexto] },
  {
    id: "presupuestos",
    titulo: "Presupuestos",
    ruta: "/mi-cuenta/presupuestos",
    campos: [
      P.presupuestos,
      P.presupuestosOtro,
      P.presupuestosEsperan,
      P.presupuestosPreparando,
      P.presupuestosAnteriores,
      P.presupuestosVacio,
      P.presupuestosVacioTienda,
      P.presupuestosVacioSinTienda,
      P.presupuestosMensaje,
    ],
  },
  { id: "facturas", titulo: "Facturas", ruta: "/mi-cuenta/comprobantes", campos: [P.facturas, P.facturasVacio, P.facturasVacioTexto, P.facturasVacioBoton] },
  { id: "movimientos", titulo: "Movimientos", ruta: "/mi-cuenta/movimientos", campos: [P.movimientos, P.movimientosVacio, P.movimientosVacioTexto] },
  { id: "corriente", titulo: "Cuenta corriente", ruta: "/mi-cuenta/cuenta-corriente", campos: [P.cuentaCorriente, P.sinCuenta, P.sinCuentaTexto, P.sinCuentaBoton] },
  { id: "resenas", titulo: "Reseñas", ruta: "/mi-cuenta/resenas", campos: [P.resenas, P.resenasBajada, P.resenasVacio, P.resenasVacioTexto] },
  { id: "mayorista", titulo: "Pedido mayorista", ruta: "/mi-cuenta/moldava", campos: Object.values(PEDIDO_MAYORISTA) },
  { id: "otras", titulo: "Direcciones, datos y botones comunes", ruta: "/mi-cuenta/datos", campos: [P.direcciones, P.datos, P.verCatalogo, P.consultarWhatsapp] },
  { id: "personas", titulo: "Personas con acceso", ruta: "/mi-cuenta/personas", campos: Object.values(PERSONAS_CUENTA) },
];
