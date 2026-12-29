import { formatearImporte } from "@/lib/formato";

/**
 * Qué pasa si se acredita `entro` de una transferencia: lo de más que queda a
 * favor (o se devuelve), lo que el pedido sigue debiendo, o que queda pagado. Go hace la misma
 * cuenta (pagos.ConciliarPor); esto es para verlo antes de tocar.
 */
export function loQueQueda(
  entro: number,
  falta: number | null | undefined,
  { pedido, conCliente }: { pedido: string | null; conCliente: boolean },
): string | null {
  if (falta === null || falta === undefined || !(entro > 0)) return null;
  // Sin deuda (o con saldo a favor), todo lo que entró es de más.
  const resto = Math.round((entro - Math.max(falta, 0)) * 100) / 100;
  if (resto > 0.005) {
    return conCliente
      ? `Le quedan ${formatearImporte(resto)} a favor en la cuenta corriente.`
      : `Son ${formatearImporte(resto)} de más y el pedido no tiene cliente: hay que devolvérselos.`;
  }
  // De menos o justo también se dice: sin la línea, «lo mismo» no se
  // distinguía de un campo que no calculó nada (recorrido del 29/12).
  if (resto < -0.005) {
    return pedido
      ? `${pedido} queda debiendo ${formatearImporte(-resto)}.`
      : `Sigue debiendo ${formatearImporte(-resto)} en la cuenta corriente.`;
  }
  return pedido ? `${pedido} queda pagado.` : "La cuenta corriente queda en cero.";
}
