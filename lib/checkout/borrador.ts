/**
 * Lo elegido y lo tipeado en la compra, en el navegador mientras dura la
 * pestaña: volver del carrito, recargar o ir y venir de Mercado Pago no lo
 * borra (el rediseño del checkout, 26/12/2026). Nada de esto es plata ni sale
 * de acá: Go vuelve a leer todo del carrito al confirmar. Se olvida cuando el
 * pedido queda hecho (el seguimiento lo borra).
 */
export const GUARDADO = "mjbj.compra.v1";

export interface Borrador {
  entrega: "retiro" | "envio";
  sucursalId: string;
  zonaId: string;
  direccionId: string;
  direccion: string;
  medioPago: string;
  nombre: string;
  telefono: string;
  email: string;
  notas: string;
}

export function leerBorrador(): Partial<Borrador> {
  try {
    const crudo = sessionStorage.getItem(GUARDADO);
    return crudo ? (JSON.parse(crudo) as Partial<Borrador>) : {};
  } catch {
    return {};
  }
}

export function guardarBorrador(b: Borrador) {
  try {
    sessionStorage.setItem(GUARDADO, JSON.stringify(b));
  } catch {
    // Navegación privada o sin lugar: se sigue sin guardar.
  }
}

export function olvidarBorrador() {
  try {
    sessionStorage.removeItem(GUARDADO);
  } catch {
    // Idem.
  }
}
