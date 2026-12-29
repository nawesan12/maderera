/**
 * Dónde se anula el recibo vivo de un pedido, que frena la cancelación.
 *
 * Con cliente, en su ficha: ahí está la cuenta a la que vuelve la deuda. Sin
 * cliente no hay ficha, y el diálogo de cancelar decía «primero anulalo» sin
 * decir dónde (recorrido del 29/12/2026): esos recibos se anulan desde la
 * ficha del pedido, con los mismos permisos que la del cliente (los roles que
 * manejan plata; Go pide el PIN de un admin a los demás).
 */
export type DondeSeAnula = { en: "cliente"; href: string } | { en: "pedido" } | null;

/** El id del bloque de recibos de la ficha del pedido: el diálogo lleva ahí. */
export const RECIBOS_DEL_PEDIDO = "recibos-del-pedido";

export function dondeSeAnulanLosRecibos({
  customerId,
  manejaPlata,
}: {
  customerId: string | null | undefined;
  manejaPlata: boolean;
}): DondeSeAnula {
  if (customerId) return { en: "cliente", href: `/admin/clientes/${customerId}` };
  return manejaPlata ? { en: "pedido" } : null;
}

/** La ficha del pedido ofrece «Anular» en sus recibos: solo los sin cliente. */
export function seAnulanEnElPedido(p: { customerId: string | null | undefined; manejaPlata: boolean }): boolean {
  return dondeSeAnulanLosRecibos(p)?.en === "pedido";
}
