/**
 * Cómo se pregunta y cómo se avisa, igual en todas las pantallas.
 *
 * Antes cada diálogo tenía su redacción: «Anular el cheque 00412345»,
 * «¿Cancelar el envío?», «Borrar esta foto»; el botón de no hacer nada decía
 * «Mejor no», «Cancelar», «No anular» o «Todavía no» según la pantalla, y
 * «Cancelar» al lado de «Cancelar el pedido» confundía. Los avisos de éxito
 * decían «Listo.» en una pantalla y «Remito REM-000045 anulado.» en otra.
 *
 * Las reglas:
 *
 * - **La pregunta nombra la cosa**: «¿Anular PED-000123?».
 * - **Lo que no tiene vuelta lo dice**: «No se puede deshacer.».
 * - **El botón de no hacer nada dice «Volver»**, siempre a la izquierda.
 * - **El aviso de éxito dice qué pasó y con qué número**:
 *   «PED-000123 cancelado.».
 *
 * `tests/confirmaciones-iguales.test.ts` las cuida en el código.
 */

/** El botón que cierra el diálogo sin hacer nada. */
export const VOLVER = "Volver";

/** Lo que dice el detalle cuando no hay vuelta atrás. */
export const NO_SE_PUEDE_DESHACER = "No se puede deshacer.";

/** «¿Anular PED-000123?» */
export function pregunta(verbo: string, cosa: string): string {
  const v = verbo.trim();
  return `¿${v.charAt(0).toUpperCase()}${v.slice(1)} ${cosa.trim()}?`;
}

/** «Anular el pago de $ 120.000» → «¿Anular el pago de $ 120.000?». */
export function comoPregunta(titulo: string): string {
  const t = titulo.trim().replace(/[.?]$/, "");
  return t.startsWith("¿") ? `${t}?` : `¿${t}?`;
}

/** Le suma «No se puede deshacer.» a un detalle que todavía no lo dice. */
export function conIrreversible(detalle: string): string {
  const t = detalle.trim();
  if (/no se puede deshacer/i.test(t)) return t;
  if (!t) return NO_SE_PUEDE_DESHACER;
  return `${/[.!?]$/.test(t) ? t : `${t}.`} ${NO_SE_PUEDE_DESHACER}`;
}

/**
 * El aviso de éxito: «PED-000123 cancelado.», y si hace falta lo que sigue:
 * «REM-000045 anulado. La mercadería vuelve al stock.».
 */
export function hecho(numero: string, participio: string, despues?: string): string {
  const base = `${numero.trim()} ${participio.trim()}`.replace(/\.$/, "");
  return despues ? `${base}. ${despues.trim()}` : `${base}.`;
}
