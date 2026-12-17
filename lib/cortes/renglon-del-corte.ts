/**
 * Cómo se llama el renglón de las pasadas de un corte, igual en el carrito,
 * el mostrador y el corte pasado a pedido (espejo de
 * `cortes.DescripcionDeLasPasadas` en Go).
 *
 * Nombra lo que pidió el cliente —las piezas— y no lo que hace la sierra:
 * «pasadas» es palabra de taller (T4, hallazgo 44). Lo que se cobra sigue
 * siendo por pasada, en la unidad y la cantidad, y el papel del cliente lo
 * dice como «4 cortes» (`cantidadConUnidad`). El carrito decía «Corte a
 * medida — 14 pasadas» y el mostrador «Corte a medida · 6 piezas»
 * (coherencia del 17/12/2026).
 */
export function descripcionDeLasPasadas(piezas: number, numero?: string): string {
  const nombre = piezas === 1 ? "pieza" : "piezas";
  return numero ? `Corte a medida ${numero} · ${piezas} ${nombre}` : `Corte a medida · ${piezas} ${nombre}`;
}
