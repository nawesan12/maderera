import type { CampoEditable, PaginaEditable } from "./tipos";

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
 * cuenta. Decía «Creá tu cuenta y seguí el pedido», pero un pedido sin
 * cuenta no se suma solo a la que se crea después (lo une el local, a mano,
 * por el correo): la promesa no se cumplía.
 */
export const CUENTA_NUEVA_DEL_PEDIDO = {
  titulo: c("compra.pedido.cuenta.titulo", "Título", "Creá tu cuenta para la próxima"),
  texto: c(
    "compra.pedido.cuenta.texto",
    "Texto",
    "Tus próximos pedidos quedan ahí, sin anotar números. Este lo seguís con este enlace.",
  ),
  boton: c("compra.pedido.cuenta.boton", "Botón", "Crear cuenta"),
} satisfies Record<string, CampoEditable>;

export const PAGINA_COMPRA: PaginaEditable = {
  id: "compra",
  titulo: "Compra y pedido",
  ruta: "/carrito/confirmar",
  secciones: [
    { id: "retiro", titulo: "Retiro en sucursal", campos: Object.values(RETIRO) },
    { id: "pedido", titulo: "La cuenta del pedido", campos: Object.values(CUENTA_DEL_PEDIDO) },
    { id: "cuenta", titulo: "Crear cuenta, en un pedido sin cuenta", campos: Object.values(CUENTA_NUEVA_DEL_PEDIDO) },
  ],
};
