import type { CampoEditable, PaginaEditable } from "./tipos";
import { SECCIONES_DE_LA_COMPRA } from "./carrito";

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

export const PAGINA_CUENTA: PaginaEditable = {
  id: "cuenta",
  titulo: "Mi cuenta",
  ruta: "/mi-cuenta",
  secciones: [{ id: "correo", titulo: "Confirmar el correo", campos: Object.values(CONFIRMAR_CORREO) }],
};

export const PAGINA_COMPRA: PaginaEditable = {
  id: "compra",
  titulo: "Compra y pedido",
  ruta: "/carrito/confirmar",
  secciones: [
    ...SECCIONES_DE_LA_COMPRA,
    { id: "retiro", titulo: "Retiro en sucursal", campos: Object.values(RETIRO) },
    { id: "pedido", titulo: "La cuenta del pedido", campos: Object.values(CUENTA_DEL_PEDIDO) },
    { id: "cuenta", titulo: "Crear cuenta, en un pedido sin cuenta", campos: Object.values(CUENTA_NUEVA_DEL_PEDIDO) },
  ],
};
