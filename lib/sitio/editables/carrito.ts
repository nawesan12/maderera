import type { CampoEditable, PaginaEditable } from "./tipos";

/**
 * El carrito y la compra (20/12/2026: «control total de todo»). Hasta acá lo
 * único editable de la compra eran el aviso del retiro y la cuenta del
 * pedido; el resto —los botones, los pasos, los medios de pago— estaba
 * escrito en el código.
 *
 * Va en grupos con nombre, como el catálogo: casi todo es de cliente y
 * recibe el grupo ya resuelto por props.
 */

function c(clave: string, etiqueta: string, porDefecto: string, ayuda?: string): CampoEditable {
  return ayuda ? { clave, etiqueta, porDefecto, ayuda } : { clave, etiqueta, porDefecto };
}

const CON_N = "{n} es la cantidad.";

// --- El carrito ---

export const CARRITO = {
  titulo: c("carrito.titulo", "Título", "Tu carrito"),
  nada: c("carrito.nada", "Debajo del título, sin nada", "Todavía no agregaste nada."),
  unProducto: c("carrito.un-producto", "Un producto", "1 producto"),
  productos: c("carrito.productos", "Varios productos", "{n} productos", CON_N),
  unCorte: c("carrito.un-corte", "Un corte", "1 corte a medida"),
  cortes: c("carrito.cortes", "Varios cortes", "{n} cortes a medida", CON_N),
  vacioTitulo: c("carrito.vacio.titulo", "Carrito vacío: título", "Tu carrito está vacío"),
  vacioTexto: c("carrito.vacio.texto", "Carrito vacío: texto", "Agregá los productos que necesites del catálogo."),
  recibido: c("carrito.recibido", "Después de pedir un presupuesto", "Recibimos tu pedido {numero}", "{numero} es el del presupuesto."),
  verCatalogo: c("carrito.ver-catalogo", "Botón al catálogo", "Ver el catálogo"),
  verCatalogoEnlace: c("carrito.ver-catalogo.enlace", "A dónde lleva ese botón", "/catalogo"),
  lista: c("carrito.lista", "Aviso de la lista de precios", "Estás viendo {lista}", "{lista} es el nombre de la lista del cliente."),
  ahorro: c("carrito.ahorro", "Ahorro por cantidad", "y ya llevás {monto} de ahorro por cantidad", "{monto} es lo que ahorra."),
  precioCambio: c("carrito.precio-cambio", "Cambió el precio de uno", "El precio de un producto cambió desde que lo agregaste."),
  preciosCambiaron: c("carrito.precios-cambiaron", "Cambió el precio de varios", "Cambió el precio de {n} productos desde que los agregaste.", CON_N),
  actualizar: c("carrito.actualizar", "Botón para actualizar precios", "Actualizar precios"),
  corte: c("carrito.corte", "Renglón de un corte", "Corte a medida — {material}", "{material} es la placa."),
  pieza: c("carrito.pieza", "Pieza", "pieza"),
  piezas: c("carrito.piezas", "Piezas", "piezas"),
  aCotizar: c("carrito.a-cotizar", "Producto sin precio", "A cotizar"),
  aConsultar: c("carrito.a-consultar", "Importe sin precio", "A consultar"),
  porCantidad: c("carrito.por-cantidad", "Descuento por cantidad", "−{porcentaje}% por cantidad", "{porcentaje} es el descuento."),
  deLaCalculadora: c("carrito.origen.calculadora", "Vino de la calculadora", "De la calculadora"),
  deUnPedido: c("carrito.origen.repetido", "Vino de un pedido anterior", "De un pedido anterior"),
  aMedida: c("carrito.origen.medida", "Vino a medida", "A medida"),
  seguir: c("carrito.seguir", "Botón para seguir comprando", "Seguir agregando"),
  vaciar: c("carrito.vaciar", "Botón para vaciar", "Vaciar carrito"),
  resumen: c("carrito.resumen", "Título del resumen", "Resumen"),
  envio: c("carrito.envio", "Envío", "Envío"),
  envioDetalle: c("carrito.envio-detalle", "Al lado de envío", "se calcula al finalizar"),
  total: c("carrito.total", "Total", "Total estimado"),
  continuar: c("carrito.continuar", "Botón principal", "Continuar con el pedido"),
  whatsapp: c("carrito.whatsapp", "Botón de WhatsApp", "Pedirlo por WhatsApp"),
  mensajeWhatsapp: c(
    "carrito.whatsapp.mensaje.parrafo",
    "Mensaje que llega por WhatsApp",
    "Hola! Quiero un presupuesto por:\n\n{detalle}\n\nGracias.",
    "{detalle} es la lista de lo que hay en el carrito.",
  ),
  letraChica: c(
    "carrito.letra-chica.parrafo",
    "Letra chica del resumen",
    "Los precios pueden variar hasta confirmar el pedido. Para cortes a medida y productos especiales te pasamos la cotización por WhatsApp.",
  ),
  profesionalTitulo: c("carrito.profesional.titulo", "Aviso a profesionales: título", "¿Sos profesional?"),
  profesionalTexto: c("carrito.profesional.texto", "Aviso a profesionales: texto", "Con cuenta habilitada este carrito sale con tu lista de precios."),
  profesionalMostrar: c("carrito.profesional.mostrar", "Mostrar el aviso a profesionales", "si"),
  complementos: c("carrito.complementos", "Título de «también vas a necesitar»", "También vas a necesitar"),
  complementosMostrar: c("carrito.complementos.mostrar", "Mostrar «también vas a necesitar»", "si"),
} satisfies Record<string, CampoEditable>;

export const PEDIR_PRESUPUESTO = {
  abrir: c("carrito.pedir.abrir", "Botón para abrirlo", "Pedir presupuesto por escrito"),
  mostrar: c("carrito.pedir.mostrar", "Ofrecer el presupuesto por escrito", "si"),
  titulo: c("carrito.pedir.titulo", "Título", "Pedir el presupuesto"),
  demora: c("carrito.pedir.demora", "Cuándo se contesta", "Te lo contestamos el mismo día, dentro del horario de atención."),
  obligatorios: c("carrito.pedir.obligatorios", "Aviso de campos obligatorios", "Los campos con * hay que completarlos."),
  express: c("carrito.pedir.express", "Aviso al profesional", "Entra por la cola express"),
  nombre: c("carrito.pedir.nombre", "Campo nombre", "Nombre"),
  correo: c("carrito.pedir.correo", "Campo correo", "Correo"),
  telefono: c("carrito.pedir.telefono", "Campo teléfono", "Teléfono"),
  sucursal: c("carrito.pedir.sucursal", "Campo sucursal", "Sucursal"),
  cualquiera: c("carrito.pedir.cualquiera", "Sucursal sin elegir", "La que quede mejor"),
  motivos: c("carrito.pedir.motivos", "Pregunta de los motivos", "¿Alguno de estos aplica?"),
  motivoVolumen: c("carrito.pedir.motivo.volumen", "Motivo: volumen", "Compra por volumen"),
  motivoFlete: c("carrito.pedir.motivo.flete", "Motivo: flete", "Flete especial o fuera de Mar del Plata"),
  motivoFabricacion: c("carrito.pedir.motivo.fabricacion", "Motivo: fabricación", "Fabricación a pedido o medida especial"),
  motivoObra: c("carrito.pedir.motivo.obra", "Motivo: obra", "Obra completa"),
  motivoFacturaA: c("carrito.pedir.motivo.factura-a", "Motivo: factura A", "Necesito factura A (el CUIT va en las notas)"),
  cuando: c("carrito.pedir.cuando", "Campo de la fecha", "¿Para cuándo lo necesitás?"),
  notas: c("carrito.pedir.notas", "Campo de notas", "Algo que tengamos que saber"),
  notasEjemplo: c("carrito.pedir.notas-ejemplo", "Ejemplo dentro de las notas", "Medidas especiales, quién retira, forma de pago…"),
  enviar: c("carrito.pedir.enviar", "Botón para enviar", "Enviar el pedido"),
  enviando: c("carrito.pedir.enviando", "Mientras se envía", "Enviando…"),
  cancelar: c("carrito.pedir.cancelar", "Botón para cancelar", "Cancelar"),
} satisfies Record<string, CampoEditable>;

export const SEO_CARRITO = {
  titulo: c("carrito.seo.titulo", "Título en Google y en la pestaña", "Presupuesto Online Sin Cargo"),
  descripcion: c(
    "carrito.seo.descripcion.parrafo",
    "Descripción en Google",
    "Armá tu lista de materiales y recibí un presupuesto sin cargo por email o WhatsApp. Retirá en Casa Central o Aserradero en Mar del Plata.",
  ),
  compartir: c(
    "carrito.seo.compartir.parrafo",
    "Descripción al compartir el enlace",
    "Presupuestos sin cargo para tu obra. Armá tu lista online y recibí respuesta en 24hs.",
  ),
} satisfies Record<string, CampoEditable>;

export const PAGINA_CARRITO: PaginaEditable = {
  id: "carrito",
  titulo: "Carrito",
  ruta: "/carrito",
  secciones: [
    {
      id: "encabezado",
      titulo: "Encabezado y carrito vacío",
      campos: [
        CARRITO.titulo,
        CARRITO.nada,
        CARRITO.unProducto,
        CARRITO.productos,
        CARRITO.unCorte,
        CARRITO.cortes,
        CARRITO.vacioTitulo,
        CARRITO.vacioTexto,
        CARRITO.recibido,
        CARRITO.verCatalogo,
        CARRITO.verCatalogoEnlace,
      ],
    },
    {
      id: "renglones",
      titulo: "Lo que hay en el carrito",
      campos: [
        CARRITO.lista,
        CARRITO.ahorro,
        CARRITO.precioCambio,
        CARRITO.preciosCambiaron,
        CARRITO.actualizar,
        CARRITO.corte,
        CARRITO.pieza,
        CARRITO.piezas,
        CARRITO.aCotizar,
        CARRITO.aConsultar,
        CARRITO.porCantidad,
        CARRITO.deLaCalculadora,
        CARRITO.deUnPedido,
        CARRITO.aMedida,
        CARRITO.seguir,
        CARRITO.vaciar,
      ],
    },
    {
      id: "resumen",
      titulo: "Resumen y botones",
      campos: [
        CARRITO.resumen,
        CARRITO.envio,
        CARRITO.envioDetalle,
        CARRITO.total,
        CARRITO.continuar,
        CARRITO.whatsapp,
        CARRITO.mensajeWhatsapp,
        CARRITO.letraChica,
      ],
    },
    {
      id: "profesional",
      titulo: "Aviso a profesionales",
      campos: [CARRITO.profesionalMostrar, CARRITO.profesionalTitulo, CARRITO.profesionalTexto],
    },
    { id: "pedir", titulo: "Pedir presupuesto por escrito", campos: Object.values(PEDIR_PRESUPUESTO) },
    { id: "complementos", titulo: "También vas a necesitar", campos: [CARRITO.complementosMostrar, CARRITO.complementos] },
    { id: "buscadores", titulo: "Google", campos: Object.values(SEO_CARRITO) },
  ],
};

// --- Finalizar la compra ---

export const COTIZAR = {
  uno: c("compra.cotizar.uno", "Título con un producto", "Este producto se cotiza"),
  varios: c("compra.cotizar.varios", "Título con varios", "Estos productos se cotizan"),
  texto: c(
    "compra.cotizar.texto.parrafo",
    "Texto",
    "Se cortan a medida o se traen por encargo, así que el precio lo pasamos a mano. Mandanos el detalle y te lo cotizamos hoy.",
  ),
  whatsapp: c("compra.cotizar.whatsapp", "Botón de WhatsApp", "Pedir la cotización por WhatsApp"),
  mensaje: c("compra.cotizar.mensaje.parrafo", "Mensaje que llega por WhatsApp", "Hola! Quisiera cotizar:\n{detalle}", "{detalle} es la lista de productos."),
  quitar: c("compra.cotizar.quitar", "Botón para seguir sin ellos", "Quitarlos y seguir con el resto"),
  volver: c("compra.cotizar.volver", "Botón para volver", "Volver al presupuesto"),
} satisfies Record<string, CampoEditable>;

export const FINALIZAR = {
  volver: c("compra.volver", "Enlace para volver", "Volver al carrito"),
  titulo: c("compra.titulo", "Título", "Finalizar compra"),
  bajada: c("compra.bajada", "Debajo del título", "Cómo lo recibís, tus datos y cómo pagás."),
} satisfies Record<string, CampoEditable>;

/** Los textos del formulario de la compra (componente de cliente). */
export const FORMULARIO_COMPRA = {
  pasoDatos: c("compra.datos.titulo", "Paso 2: título", "Tus datos"),
  nombre: c("compra.datos.nombre", "Campo nombre", "Nombre y apellido"),
  telefono: c("compra.datos.telefono", "Campo teléfono", "Teléfono"),
  telefonoEjemplo: c("compra.datos.telefono-ejemplo", "Ejemplo de teléfono", "223 555-1234"),
  correo: c("compra.datos.correo", "Campo correo", "Correo"),
  correoAyuda: c("compra.datos.correo-ayuda", "Debajo del correo", "Te mandamos ahí la confirmación del pedido."),
  pasoEntrega: c("compra.entrega.titulo", "Paso 1: título", "Cómo lo recibís"),
  retiro: c("compra.entrega.retiro", "Retiro: título", "Retiro en sucursal"),
  retiroDetalle: c("compra.entrega.retiro-detalle", "Retiro: detalle", "Sin costo"),
  envio: c("compra.entrega.envio", "Envío: título", "Envío a domicilio"),
  envioDetalle: c("compra.entrega.envio-detalle", "Envío: detalle", "Según la zona"),
  aCotizar: c("compra.entrega.a-cotizar", "Zona a cotizar", "A cotizar"),
  sinCargo: c("compra.entrega.sin-cargo", "Envío gratis", "Sin cargo"),
  gratisDesde: c("compra.entrega.gratis-desde", "Desde cuánto es gratis", "Gratis desde {monto}", "{monto} es el mínimo de la zona."),
  fleteAlConfirmar: c("compra.entrega.flete", "Zona a cotizar elegida", "Te pasamos el costo del flete al confirmar"),
  direcciones: c("compra.entrega.direcciones", "Direcciones guardadas", "Tus direcciones"),
  otraDireccion: c("compra.entrega.otra", "Otra dirección: título", "Otra dirección"),
  otraDireccionDetalle: c("compra.entrega.otra-detalle", "Otra dirección: detalle", "La escribo abajo"),
  direccion: c("compra.entrega.direccion", "Campo dirección", "Dirección de entrega"),
  direccionEjemplo: c("compra.entrega.direccion-ejemplo", "Ejemplo de dirección", "Calle, número, piso y depto"),
  pasoPago: c("compra.pago.titulo", "Paso 3: título", "Cómo pagás"),
  mercadoPago: c("compra.pago.mercado-pago", "Mercado Pago: título", "Mercado Pago"),
  mercadoPagoDetalle: c("compra.pago.mercado-pago-detalle", "Mercado Pago: detalle", "Tarjeta, dinero en cuenta o cuotas"),
  mercadoPagoMostrar: c("compra.pago.mercado-pago.mostrar", "Ofrecer Mercado Pago", "si"),
  transferencia: c("compra.pago.transferencia", "Transferencia: título", "Transferencia bancaria"),
  transferenciaDetalle: c("compra.pago.transferencia-detalle", "Transferencia: detalle", "Te pasamos los datos al confirmar"),
  transferenciaMostrar: c("compra.pago.transferencia.mostrar", "Ofrecer transferencia", "si"),
  debito: c("compra.pago.debito", "Débito: título", "Tarjeta de débito"),
  debitoDetalle: c("compra.pago.debito-detalle", "Débito: detalle", "Al retirar o contra entrega"),
  debitoMostrar: c("compra.pago.debito.mostrar", "Ofrecer débito", "si"),
  efectivo: c("compra.pago.efectivo", "Efectivo: título", "Efectivo"),
  efectivoDetalle: c("compra.pago.efectivo-detalle", "Efectivo: detalle", "Al retirar o contra entrega"),
  efectivoMostrar: c("compra.pago.efectivo.mostrar", "Ofrecer efectivo", "si"),
  cuentaCorriente: c("compra.pago.cuenta", "Cuenta corriente: título", "Cuenta corriente"),
  cuentaDisponible: c("compra.pago.cuenta-disponible", "Cuenta corriente: disponible", "Tenés {monto} disponibles", "{monto} es lo que le queda."),
  saldoAFavor: c("compra.pago.saldo", "Saldo a favor: título", "Con mi saldo a favor"),
  saldoDisponible: c("compra.pago.saldo-disponible", "Saldo a favor: cuánto", "Tenés {monto} a favor", "{monto} es el saldo."),
  saldoNoAlcanza: c(
    "compra.pago.saldo-no-alcanza",
    "Saldo a favor que no alcanza",
    "Tenés {monto} a favor, que no alcanzan para esta compra. En el mostrador lo podés combinar con otro medio.",
    "{monto} es el saldo.",
  ),
  superaCredito: c(
    "compra.pago.supera",
    "Pedido que supera el crédito",
    "Este pedido supera tu crédito disponible por {monto}. Elegí otro medio de pago o escribinos para ampliarlo.",
    "{monto} es lo que se pasa.",
  ),
  faltaMedio: c("compra.pago.falta", "Si no eligió cómo pagar", "Elegí cómo pagás."),
  pasoNotas: c("compra.notas.titulo", "Paso 4: título", "Algo que tengamos que saber"),
  notasEjemplo: c("compra.notas.ejemplo", "Ejemplo dentro de las notas", "Horarios de entrega, referencias del lugar, medidas especiales…"),
  tuPedido: c("compra.resumen.titulo", "Título del resumen", "Tu pedido"),
  envioResumen: c("compra.resumen.envio", "Envío", "Envío"),
  retirasVos: c("compra.resumen.retiras", "Envío, si retira", "Retirás vos"),
  total: c("compra.resumen.total", "Total", "Total"),
  confirmar: c("compra.resumen.confirmar", "Botón para confirmar", "Confirmar pedido"),
  confirmando: c("compra.resumen.confirmando", "Mientras confirma", "Confirmando…"),
  letraChica: c(
    "compra.resumen.letra-chica.parrafo",
    "Letra chica",
    "Al confirmar te contactamos para coordinar el pago y la entrega. No se cobra nada en este paso.",
  ),
  // El rediseño del checkout (26/12/2026).
  letraChicaMercadoPago: c(
    "compra.resumen.letra-chica-mp.parrafo",
    "Letra chica, si paga con Mercado Pago",
    "Al confirmar te llevamos a pagar. El pedido queda reservado hasta que se acredite.",
  ),
  stockTodo: c("compra.entrega.stock-todo", "Sucursal con todo", "Tiene todo"),
  listoDesde: c(
    "compra.entrega.listo-desde",
    "Cuándo está listo para retirar",
    "Listo {dia} desde las {hora} h",
    "{dia} es «hoy», «mañana» o «el lunes»; {hora}, la hora en punto.",
  ),
  conCorte: c("compra.entrega.con-corte", "Con un corte en el carrito", "El corte se hace por turno: te avisamos cuando esté"),
  fleteExplicado: c(
    "compra.entrega.flete-explicado",
    "Zona a cotizar: explicación",
    "El flete depende del volumen y la distancia. Te pasamos el costo antes de despachar.",
  ),
  envioCoordinamos: c("compra.entrega.coordinamos", "Envío: cuándo", "Coordinamos el día de entrega por WhatsApp"),
  agregarNota: c("compra.notas.agregar", "Botón para sumar una nota", "Agregar una nota"),
  sacarNota: c("compra.notas.sacar", "Botón para sacar la nota", "Sin nota"),
  cambiarDatos: c("compra.datos.cambiar", "Botón para cambiar los datos", "Cambiar"),
  verDetalle: c("compra.resumen.ver", "Teléfono: abrir el detalle", "Ver detalle"),
  ocultarDetalle: c("compra.resumen.ocultar", "Teléfono: cerrar el detalle", "Ocultar detalle"),
  ahorroVolumen: c("compra.resumen.ahorro", "Ahorro por cantidad", "Incluye {monto} de ahorro por cantidad", "{monto} es lo que ahorra."),
  revisa: c("compra.errores.revisa", "Arriba de todo, si falta algo", "Revisá lo marcado para seguir."),
  sinPermisoTitulo: c("compra.sin-permiso.titulo", "Persona sin permiso para pedir: título", "Para comprar te falta un permiso"),
  sinPermisoTexto: c(
    "compra.sin-permiso.texto",
    "Persona sin permiso para pedir: texto",
    "Estás en la cuenta de {cuenta} y todavía no te dejó hacer pedidos. Pedíselo desde «Personas con acceso».",
    "{cuenta} es el titular.",
  ),
} satisfies Record<string, CampoEditable>;

const F = FORMULARIO_COMPRA;

/** Las secciones nuevas de «Compra y pedido» (van antes de las que ya estaban). */
export const SECCIONES_DE_LA_COMPRA = [
  { id: "encabezado", titulo: "Encabezado", campos: Object.values(FINALIZAR) },
  { id: "cotizar", titulo: "Productos que se cotizan", campos: Object.values(COTIZAR) },
  { id: "datos", titulo: "Paso 2: tus datos", campos: [F.pasoDatos, F.nombre, F.telefono, F.telefonoEjemplo, F.correo, F.correoAyuda] },
  {
    id: "entrega",
    titulo: "Paso 1: cómo lo recibís",
    campos: [
      F.pasoEntrega,
      F.retiro,
      F.retiroDetalle,
      F.envio,
      F.envioDetalle,
      F.aCotizar,
      F.sinCargo,
      F.gratisDesde,
      F.fleteAlConfirmar,
      F.direcciones,
      F.otraDireccion,
      F.otraDireccionDetalle,
      F.direccion,
      F.direccionEjemplo,
    ],
  },
  {
    id: "medios",
    titulo: "Paso 3: medios de pago",
    campos: [
      F.pasoPago,
      F.mercadoPagoMostrar,
      F.mercadoPago,
      F.mercadoPagoDetalle,
      F.transferenciaMostrar,
      F.transferencia,
      F.transferenciaDetalle,
      F.debitoMostrar,
      F.debito,
      F.debitoDetalle,
      F.efectivoMostrar,
      F.efectivo,
      F.efectivoDetalle,
      F.cuentaCorriente,
      F.cuentaDisponible,
      F.saldoAFavor,
      F.saldoDisponible,
      F.saldoNoAlcanza,
      F.superaCredito,
      F.faltaMedio,
    ],
  },
  { id: "notas", titulo: "Notas", campos: [F.pasoNotas, F.notasEjemplo, F.agregarNota, F.sacarNota] },
  {
    id: "resumen",
    titulo: "Resumen y confirmar",
    campos: [
      F.tuPedido,
      F.envioResumen,
      F.retirasVos,
      F.total,
      F.ahorroVolumen,
      F.verDetalle,
      F.ocultarDetalle,
      F.confirmar,
      F.confirmando,
      F.letraChica,
      F.letraChicaMercadoPago,
    ],
  },
  {
    id: "cuando",
    titulo: "Cuándo lo tenés",
    campos: [F.stockTodo, F.listoDesde, F.conCorte, F.fleteExplicado, F.envioCoordinamos],
  },
  {
    id: "avisos",
    titulo: "Avisos y errores",
    campos: [F.cambiarDatos, F.revisa, F.sinPermisoTitulo, F.sinPermisoTexto],
  },
];
