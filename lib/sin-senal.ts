/**
 * Cuando el pedido no llega al servidor (objeciones de los empleados, E-08,
 * E-14, E-15 y E-19).
 *
 * En el galpón el wifi no llega a todos lados y en la ruta la señal va y
 * viene. Una acción del servidor que no sale tira una excepción en el
 * navegador, y sin atajarla la pantalla entera pasaba a «Algo salió mal»:
 * quien tocó «Terminado», «Marcar entregado» o «Anotar» no sabía si había
 * quedado, y la firma que el cliente acababa de hacer se perdía.
 *
 * Con esto, la falla de red vuelve como un error más, con las palabras de
 * siempre, y lo que estaba en pantalla queda como estaba para volver a tocar.
 * Lo demás (una redirección de Next, un error de verdad) sigue su camino.
 */
export const SIN_SENAL = "No hay señal y no se guardó. Volvé a tocar cuando vuelva.";

/** ¿Es una falla de red y no un error del servidor? */
export function esFallaDeRed(e: unknown): boolean {
  if (typeof navigator !== "undefined" && navigator.onLine === false) return true;
  // fetch tira TypeError cuando no hay red: «Failed to fetch» en Chrome,
  // «Load failed» en Safari, «NetworkError…» en Firefox.
  return e instanceof TypeError && /fetch|load failed|network/i.test(e.message);
}

/**
 * Corre la acción y, si no hubo señal, devuelve `{ error: SIN_SENAL }`. Las
 * acciones de estas pantallas ya contestan `{ ok?, error? }`, así que quien
 * llama trata la falta de señal como cualquier otro error.
 */
export async function conSenal<T extends { error?: string }>(fn: () => Promise<T>): Promise<T> {
  try {
    return await fn();
  } catch (e) {
    if (esFallaDeRed(e)) return { error: SIN_SENAL } as T;
    throw e;
  }
}
