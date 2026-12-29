import { formatearImporte } from "@/lib/formato";

/**
 * Qué pasa si se acredita `entro` de una transferencia: lo de más que queda a
 * favor (o se devuelve) y lo que el pedido sigue debiendo. Go hace la misma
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
  if (pedido && resto < -0.005) return `${pedido} queda debiendo ${formatearImporte(-resto)}.`;
  return null;
}
