/**
 * Lo que falta de un pedido, antes y después de que salga.
 *
 * - **Antes** («Falta algo», en cada renglón de «Qué lleva»): el depósito,
 *   preparando, encuentra que algo no está. Go baja el físico y la reserva
 *   juntos y el pedido espera mercadería (backend/internal/faltantes).
 * - **Después** («Le faltó algo», arriba): el cliente reclama lo que no se
 *   llevó, y se repone sin cargo con un ajuste del Stock.
 *
 * Los dos miran cantidades distintas del mismo renglón: lo que queda por
 * preparar y lo que ya se llevó. Así no se pisan.
 */

export type MotivoDeFaltante = "rota" | "no_esta" | "mal_contado" | "sin_stock";

/** Por qué falta, en el orden de los botones (faltantes.OrdenDeMotivos en Go). */
export const MOTIVOS_DE_FALTANTE: { valor: MotivoDeFaltante; texto: string }[] = [
  { valor: "rota", texto: "Está rota" },
  { valor: "no_esta", texto: "No está" },
  { valor: "mal_contado", texto: "Se contó mal" },
  { valor: "sin_stock", texto: "Se vendió sin stock" },
];

const redondear = (n: number) => Math.round(n * 1000) / 1000;

/**
 * Lo que propone el diálogo al abrirse: si el galpón no alcanza para lo que
 * lleva, la diferencia y «se vendió sin stock» (no se rompió nada: nunca
 * estuvo); si no, una y que elija por qué.
 */
export function propuestaDeFaltante(
  pendiente: number,
  enElGalpon?: number | null,
): { cantidad: number; motivo: MotivoDeFaltante | null } {
  if (enElGalpon != null && enElGalpon < pendiente - 0.0005) {
    return { cantidad: redondear(pendiente - Math.max(enElGalpon, 0)), motivo: "sin_stock" };
  }
  return { cantidad: Math.min(1, pendiente), motivo: null };
}

/**
 * Lo que queda por preparar de un renglón sin lo que ya se anotó que falta:
 * es lo único que puede faltar todavía.
 */
export function porPreparar(pendiente: number, yaFalta: number): number {
  return Math.max(0, redondear(pendiente - yaFalta));
}

/** ¿Salió algo del pedido? Un remito anulado no cuenta: la mercadería volvió. */
export function seLlevoAlgo(estado: string, remitos: { estado: string }[]): boolean {
  return ["en-camino", "entregado"].includes(estado) || remitos.some((r) => r.estado !== "anulada");
}

/**
 * Lo que se llevó de cada renglón: lo pedido, menos lo que queda por
 * entregar, menos lo devuelto. Sin los renglones en cero. La venta del
 * mostrador que se llevó en el momento no tiene remitos: salió entera.
 *
 * Antes era lo pedido menos lo devuelto: con un remito parcial de 3 sobre 8,
 * «Le faltó algo» ofrecía reponer sin cargo 5 que nunca salieron.
 */
export function loQueSeLlevo(
  items: { id: string; variantId: string | null; descripcion: string; cantidad: number; devuelto?: number | null }[],
  pendientes: { orderItemId: string; pendiente: number }[],
  enElMomento = false,
): { variantId: string; descripcion: string; cantidad: number }[] {
  const queda = new Map(pendientes.map((p) => [p.orderItemId, p.pendiente]));
  return items.flatMap((i) => {
    const devuelto = i.devuelto ?? 0;
    const llevo = redondear(enElMomento ? i.cantidad - devuelto : i.cantidad - (queda.get(i.id) ?? 0) - devuelto);
    return i.variantId && llevo > 0.0005 ? [{ variantId: i.variantId, descripcion: i.descripcion, cantidad: llevo }] : [];
  });
}
