import type { CampoEditable, PaginaEditable } from "./tipos";
import { SECCIONES_DE_LA_COMPRA } from "./carrito";
import { SECCIONES_DE_LA_CUENTA } from "./cuenta";

export type { TextosDe } from "./catalogo";

/**
 * Lo que agregó la coherencia del 17/12/2026 a la compra y al pedido: el
 * aviso del retiro en una sucursal que no tiene todo, y cómo se dice el
 * subtotal cuando el descuento ya está en los precios.
 *
 * Va en grupos con nombre, como el catálogo: el formulario de la compra es
 * un componente de cliente y recibe el grupo resuelto por props.
 */

function c(clave: string, etiqueta: string, porDefecto: string, ayuda?: string): CampoEditable {
  return ayuda ? { clave, etiqueta, porDefecto, ayuda } : { clave, etiqueta, porDefecto };
}

export const RETIRO = {
  noTieneTodo: c("compra.retiro.no-tiene-todo", "Sucursal que no tiene todo", "No tiene todo lo que pediste"),
  falta: c("compra.retiro.falta", "Qué le falta", "Falta: {productos}", "{productos} son los productos que no hay ahí."),
} satisfies Record<string, CampoEditable>;

export const CUENTA_DEL_PEDIDO = {
  sinDescuento: c(
    "compra.pedido.sin-descuento",
    "Lo que sumaba antes del descuento",
    "Sin descuento",
    "Cuando el descuento por medio de pago ya está en el precio de cada producto.",
  ),
  subtotal: c("compra.pedido.subtotal", "Subtotal", "Subtotal"),
} satisfies Record<string, CampoEditable>;

/**
 * La invitación a crear la cuenta, en la página de un pedido hecho sin
 * cuenta. Desde el 17/12/2026 el pedido sí se suma solo a la cuenta que se
 * crea con el mismo correo, **cuando la persona confirma ese correo**
 * (backend/internal/auth/verificar.go): antes lo unía el local a mano y el
 * texto no podía prometerlo.
 */
export const CUENTA_NUEVA_DEL_PEDIDO = {
  titulo: c("compra.pedido.cuenta.titulo", "Título", "Creá tu cuenta para la próxima"),
  texto: c(
    "compra.pedido.cuenta.texto",
    "Texto",
    "Con este mismo correo, este pedido pasa a tu cuenta cuando lo confirmes, y los próximos quedan ahí sin anotar números.",
  ),
  boton: c("compra.pedido.cuenta.boton", "Botón", "Crear cuenta"),
} satisfies Record<string, CampoEditable>;

/**
 * «Confirmá tu correo», arriba de Mi cuenta mientras la cuenta no lo
 * confirmó (17/12/2026): recién al abrir el link lo que se compró sin cuenta
 * con ese correo pasa a la cuenta.
 */
export const CONFIRMAR_CORREO = {
  titulo: c("cuenta.correo.titulo", "Título", "Confirmá tu correo"),
  texto: c(
    "cuenta.correo.texto",
    "Texto",
    "Te mandamos un link a {correo}. Abrilo y, si hiciste pedidos sin cuenta con ese correo, pasan a tu cuenta.",
    "{correo} es el de la cuenta.",
  ),
  reenviar: c("cuenta.correo.reenviar", "Botón para mandarlo otra vez", "Mandármelo de nuevo"),
  reenviado: c("cuenta.correo.reenviado", "Después de mandarlo", "Listo, revisá tu correo (y la carpeta de spam)."),
  confirmado: c("cuenta.correo.confirmado", "Al volver del link", "Confirmaste tu correo."),
} satisfies Record<string, CampoEditable>;


/**
 * El seguimiento del pedido (/pedido/…): el título según la etapa, la
 * entrega y los botones de abajo (20/12/2026).
 */
export const SEGUIMIENTO = {
  pestana: c("pedido.pestana", "Título en la pestaña", "Pedido {numero}", "{numero} es el del pedido."),
  pedido: c("pedido.numero", "Debajo del título", "Pedido {numero}", "{numero} es el del pedido."),
  recibido: c("pedido.estado.recibido", "Recién hecho: título", "Listo, recibimos tu pedido"),
  recibidoBajada: c(
    "pedido.estado.recibido-bajada",
    "Recién hecho: debajo",
    "Guardá el número {numero}. Te escribimos para coordinar.",
    "{numero} es el del pedido.",
  ),
  preparando: c("pedido.estado.preparando", "Preparando", "Estamos preparando tu pedido"),
  listoRetiro: c("pedido.estado.listo-retiro", "Listo para retirar", "Listo para retirar"),
  listoRetiroBajada: c("pedido.estado.listo-retiro-bajada", "Listo para retirar: debajo", "En {sucursal}", "{sucursal} es dónde se retira."),
  listoEnvio: c("pedido.estado.listo-envio", "Listo para enviar", "Listo, sale para la entrega"),
  enCamino: c("pedido.estado.en-camino", "En camino", "Tu pedido está en camino"),
  porFirmar: c("pedido.estado.por-firmar", "Falta la firma", "Falta firmar el remito"),
  retirado: c("pedido.estado.retirado", "Retirado", "Retirado{dia}", "{dia} es « el 3/12»."),
  entregado: c("pedido.estado.entregado", "Entregado", "Entregado{dia}", "{dia} es « el 3/12»."),
  cancelado: c("pedido.estado.cancelado", "Cancelado", "Pedido cancelado"),
  vencido: c("pedido.estado.vencido", "Venció sin pagar: título", "Este pedido venció"),
  vencidoBajada: c(
    "pedido.estado.vencido-bajada",
    "Venció sin pagar: debajo",
    "No se acreditó el pago a tiempo y liberamos la mercadería. Si todavía lo querés, armalo de nuevo desde el catálogo o escribinos por WhatsApp y te lo preparamos.",
  ),
  // Lo que falta pagar o no se aprobó (la tienda encendida, 26/12/2026): la
  // cabecera decía «Listo, recibimos tu pedido» con el tilde verde a un
  // pago rechazado.
  faltaPagar: c("pedido.estado.falta-pagar", "Falta pagar: título", "Falta el pago"),
  faltaPagarBajada: c(
    "pedido.estado.falta-pagar-bajada",
    "Falta pagar: debajo",
    "Pedido {numero}. Lo reservamos hasta que se acredite.",
    "{numero} es el del pedido.",
  ),
  pagoRechazado: c("pedido.estado.pago-rechazado", "Pago no aprobado: título", "El pago no se aprobó"),
  pagoRechazadoBajada: c(
    "pedido.estado.pago-rechazado-bajada",
    "Pago no aprobado: debajo",
    "Pedido {numero}. Probá de nuevo con otra tarjeta o medio.",
    "{numero} es el del pedido.",
  ),
  pagoTarde: c(
    "pedido.estado.pago-tarde-bajada",
    "Pagó después de que venció: debajo",
    "Tu pago llegó después de que el pedido venció. Te lo devolvemos por el mismo medio, o escribinos por WhatsApp si lo querés igual.",
  ),
  descuento: c("pedido.descuento", "Renglón del descuento", "Descuento"),
  descuentoTransferencia: c(
    "pedido.descuento-transferencia",
    "Descuento por transferencia",
    "{porcentaje}% por transferencia",
    "{porcentaje} es el descuento.",
  ),
  // Lo que ya se llevó de un renglón partido (recorrido del reparto, 29/12/2026).
  recibiste: c("pedido.recibiste", "Renglón entregado en parte", "Recibiste {cantidad}", "{cantidad} es lo que ya se llevó, por ejemplo «4»."),
  recibisteTodo: c("pedido.recibiste-todo", "Renglón ya entregado (con el resto por llegar)", "Ya lo recibiste"),
  envio: c("pedido.envio", "Envío", "Envío"),
  total: c("pedido.total", "Total", "Total"),
  entrega: c("pedido.entrega", "Título de la entrega", "Entrega"),
  factura: c("pedido.factura", "Título de la factura pedida", "Factura"),
  retiras: c("pedido.retiras", "Retira en", "Retirás en"),
  reparto: c("pedido.reparto", "Con envío: el día del reparto", "Sale en el reparto del {dia}", "{dia} es el día del viaje, por ejemplo «mar 22/12»."),
  paradasAntes: c(
    "pedido.paradas-antes",
    "En camino: paradas antes",
    "El camión tiene {paradas} antes de la tuya",
    "{paradas} es «1 parada» o «3 paradas».",
  ),
  proximaParada: c("pedido.proxima-parada", "En camino: es la próxima", "Sos la próxima parada del camión"),
  retiraste: c("pedido.retiraste", "Ya retiró en", "Retiraste en"),
  desdeTuCuenta: c("pedido.desde-tu-cuenta", "Con sesión", "Seguí este pedido desde tu cuenta"),
  entraATuCuenta: c("pedido.entra-a-tu-cuenta", "Con cuenta, sin sesión", "Entrá a tu cuenta para seguirlo"),
  cortes: c("pedido.cortes", "Título de los cortes del taller", "En el taller"),
  corteAntes: c("pedido.corte.antes", "Corte en la cola", "Hay {antes} antes", "{antes} son los trabajos que se cortan primero."),
  corteProximo: c("pedido.corte.proximo", "Corte que sigue", "Es el próximo"),
  corteMaquina: c("pedido.corte.maquina", "Corte en la máquina", "Lo estamos cortando"),
  corteSale: c("pedido.corte.sale", "Día estimado", "Sale el {dia}, más o menos", "{dia} es «jueves 24/12»."),
  corteSaleHoy: c("pedido.corte.sale-hoy", "Sale hoy", "Sale hoy, más o menos"),
  corteSaleManana: c("pedido.corte.sale-manana", "Sale mañana", "Sale mañana, más o menos"),
  corteListo: c("pedido.corte.listo", "Corte terminado", "Listo"),
  corteRetirado: c("pedido.corte.retirado", "Corte retirado", "Retirado"),
  whatsapp: c("pedido.whatsapp", "Botón de WhatsApp", "Escribirnos por WhatsApp"),
  mensaje: c("pedido.whatsapp.mensaje", "Mensaje que llega por WhatsApp", "Hola! Consulto por mi pedido {numero}.", "{numero} es el del pedido."),
  seguir: c("pedido.seguir", "Botón para seguir comprando", "Seguir comprando"),
  seguirEnlace: c("pedido.seguir.enlace", "A dónde lleva", "/catalogo"),
  noEncontrado: c("pedido.no-encontrado", "Enlace que no abre: título", "No encontramos ese pedido"),
  noEncontradoBajada: c("pedido.no-encontrado-bajada", "Enlace que no abre: debajo", "Abrilo desde el enlace del correo."),
  noEncontradoMensaje: c(
    "pedido.no-encontrado.mensaje",
    "Enlace que no abre: mensaje de WhatsApp",
    "Hola! No puedo abrir el seguimiento de mi pedido.",
  ),
} satisfies Record<string, CampoEditable>;

/** El bloque de pago del seguimiento (componente de cliente). */
export const PAGO = {
  acreditado: c("pago.acreditado", "Pagado: título", "Pago acreditado"),
  recibimos: c("pago.recibimos", "Pagado: cuánto", "Recibimos {monto}.", "{monto} es lo cobrado."),
  preparando: c("pago.preparando", "Pagado, en preparación", "Ya estamos preparando tu pedido."),
  verificando: c("pago.verificando", "Comprobante en revisión: título", "Estamos verificando tu pago"),
  verificandoEnCurso: c(
    "pago.verificando-en-curso",
    "Comprobante en revisión, pedido en curso",
    "Recibimos el comprobante. Apenas lo vemos en la cuenta te confirmamos y arrancamos con el pedido.",
  ),
  verificandoTexto: c(
    "pago.verificando-texto",
    "Comprobante en revisión, pedido ya entregado",
    "Recibimos el comprobante. Apenas lo vemos en la cuenta te confirmamos.",
  ),
  cuenta: c("pago.cuenta", "A cuenta corriente: título", "Cargado a tu cuenta corriente"),
  cuentaTexto: c("pago.cuenta-texto", "A cuenta corriente: texto", "Lo ves reflejado en el saldo de tu cuenta."),
  alRetirar: c("pago.al-retirar", "Se paga al retirar", "Abonás al retirar o cuando te lo entregamos."),
  mercadoPago: c("pago.mercado-pago", "Mercado Pago: título", "Pagá con Mercado Pago"),
  mercadoPagoTexto: c("pago.mercado-pago-texto", "Mercado Pago: texto", "Tarjeta, dinero en cuenta o efectivo en un punto de pago."),
  noAprobado: c(
    "pago.no-aprobado",
    "Pago anterior rechazado",
    "El pago anterior no se aprobó{motivo}. Podés intentar de nuevo con otro medio.",
    "{motivo} es el motivo, entre paréntesis, si lo hay.",
  ),
  pagar: c("pago.pagar", "Botón para pagar", "Pagar {monto}", "{monto} es lo que falta."),
  abriendo: c("pago.abriendo", "Mientras abre el pago", "Abriendo el pago…"),
  transferi: c("pago.transferi", "Transferencia: título", "Transferí {monto}", "{monto} es lo que falta."),
  referencia: c("pago.referencia", "Transferencia: referencia", "Poné el número {numero} como referencia.", "{numero} es el del pedido."),
  noAcreditado: c("pago.no-acreditado", "Comprobante rechazado", "No pudimos acreditar el pago{motivo}.", "{motivo} es «: » y el motivo, si lo hay."),
  cuanto: c("pago.cuanto", "Campo de cuánto transfirió", "¿Cuánto transferiste?"),
  cuantoAyuda: c(
    "pago.cuanto-ayuda",
    "Debajo de cuánto transfirió",
    "Si transferiste de más, lo de más te queda a favor en tu cuenta o te lo devolvemos.",
  ),
  tope: c(
    "pago.tope",
    "Si informa más de lo que se puede",
    "Si transferiste más de {monto}, avisanos por WhatsApp y lo cargamos nosotros.",
    "{monto} es lo más que se puede informar: el doble de lo que falta, o lo que falta más $ 500.000 (lo que sea menor).",
  ),
  topeAvisar: c("pago.tope-avisar", "Si informa más de lo que se puede: botón", "Avisar por WhatsApp"),
  topeMensaje: c(
    "pago.tope-mensaje",
    "Si informa más de lo que se puede: mensaje de WhatsApp",
    "Hola! Transferí {monto} por el pedido {numero}. Les mando el comprobante.",
    "{monto} es lo que escribió; {numero}, el del pedido.",
  ),
  topeMensajeCuenta: c(
    "pago.tope-mensaje-cuenta",
    "Si informa más de lo que se puede, en la cuenta corriente: mensaje de WhatsApp",
    "Hola! Pagué {monto} de mi cuenta corriente. Les mando el comprobante.",
    "{monto} es lo que escribió.",
  ),
  comprobante: c("pago.comprobante", "Campo del comprobante", "Subí el comprobante"),
  faltaComprobante: c("pago.falta-comprobante", "Si no eligió el comprobante", "Elegí el comprobante: una foto o un PDF."),
  comprobanteAyuda: c("pago.comprobante-ayuda", "Debajo del comprobante", "Imagen o PDF. Lo verificamos contra el extracto antes de confirmar."),
  subiendo: c("pago.subiendo", "Mientras sube", "Subiendo…"),
  informar: c("pago.informar", "Botón para informar el pago", "Informar el pago"),
  pendiente: c("pago.pendiente", "Mercado Pago pendiente: título", "Tu pago está pendiente"),
  pendienteTexto: c(
    "pago.pendiente-texto",
    "Mercado Pago pendiente: texto",
    "Mercado Pago todavía no lo acreditó. Si elegiste pagar en efectivo, se acredita cuando lo abonás. Esta página se actualiza sola.",
  ),
  otraForma: c("pago.otra-forma", "Pago rechazado: botón para transferir", "Pagar con transferencia"),
  cancelado: c("pago.cancelado", "Pedido cancelado: título", "Este pedido está cancelado"),
  canceladoTexto: c(
    "pago.cancelado-texto",
    "Pedido cancelado: texto",
    "No hay nada que pagar. Si todavía lo querés, armá el carrito de nuevo o escribinos.",
  ),
} satisfies Record<string, CampoEditable>;

/** Cambiar la dirección o cancelar un pedido que no salió (casos, 30). */
export const CAMBIOS = {
  titulo: c("cambios.titulo", "Título", "¿Necesitás cambiar algo?"),
  direccion: c("cambios.direccion", "Botón: cambiar la dirección", "Cambiar la dirección"),
  cancelar: c("cambios.cancelar", "Botón: cancelar", "Cancelar el pedido"),
  direccionCampo: c("cambios.direccion-campo", "Campo de la dirección nueva", "Dirección nueva"),
  motivoCampo: c("cambios.motivo-campo", "Campo del motivo", "¿Por qué? (opcional)"),
  pedirDireccion: c("cambios.pedir-direccion", "Botón que manda el cambio", "Pedir el cambio"),
  pedirCancelar: c("cambios.pedir-cancelar", "Botón que manda la cancelación", "Pedir la cancelación"),
  pagado: c("cambios.pagado", "Al cancelar algo pagado", "Ya está pagado: te devolvemos la plata por el mismo medio."),
  volver: c("cambios.volver", "Botón para no cambiar nada", "Dejarlo así"),
  pedisteDireccion: c("cambios.pediste-direccion", "Pidió la dirección", "Pediste cambiar la dirección a {direccion}", "{direccion} es la nueva."),
  pedisteCancelar: c("cambios.pediste-cancelar", "Pidió cancelar", "Pediste cancelar el pedido"),
  esperando: c("cambios.esperando", "Mientras el local lo mira", "Te confirmamos apenas lo veamos."),
  hecha: c("cambios.hecha", "Cuando ya se hizo", "Listo, ya está hecho."),
  descartada: c("cambios.descartada", "Cuando no se pudo", "No se pudo: te escribimos para explicarte."),
} satisfies Record<string, CampoEditable>;

/** La reseña desde el enlace del pedido entregado (casos, 34). */
export const OPINAR = {
  titulo: c("opinar.titulo", "Título", "¿Qué te pareció?"),
  placeholder: c("opinar.placeholder", "Dentro del campo de texto", "Cómo llegó, si era lo que esperabas…"),
  boton: c("opinar.boton", "Botón", "Enviar reseña"),
  enviada: c("opinar.enviada", "Ya opinó", "Enviada"),
} satisfies Record<string, CampoEditable>;

export const PAGINA_CUENTA: PaginaEditable = {
  id: "cuenta",
  titulo: "Mi cuenta",
  ruta: "/mi-cuenta",
  secciones: [{ id: "correo", titulo: "Confirmar el correo", campos: Object.values(CONFIRMAR_CORREO) }, ...SECCIONES_DE_LA_CUENTA],
};

export const PAGINA_COMPRA: PaginaEditable = {
  id: "compra",
  titulo: "Compra y pedido",
  ruta: "/carrito/confirmar",
  secciones: [
    ...SECCIONES_DE_LA_COMPRA,
    { id: "retiro", titulo: "Retiro en sucursal", campos: Object.values(RETIRO) },
    { id: "pedido", titulo: "La cuenta del pedido", campos: Object.values(CUENTA_DEL_PEDIDO) },
    { id: "cuenta", titulo: "Crear cuenta, en un pedido sin cuenta", campos: Object.values(CUENTA_NUEVA_DEL_PEDIDO), ruta: "/mi-cuenta/pedidos" },
    { id: "seguimiento", titulo: "Seguimiento del pedido", campos: Object.values(SEGUIMIENTO), ruta: "/mi-cuenta/pedidos" },
    { id: "pago", titulo: "Pagar un pedido", campos: Object.values(PAGO), ruta: "/muestra/pago" },
    { id: "cambios", titulo: "Cambiar o cancelar un pedido", campos: Object.values(CAMBIOS), ruta: "/mi-cuenta/pedidos" },
    { id: "opinar", titulo: "Opinar de lo que compró", campos: Object.values(OPINAR), ruta: "/mi-cuenta/pedidos" },
  ],
};
