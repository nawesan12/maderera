/**
 * Las medidas como las lee quien compra: en metros (8/12/2026, la clienta:
 * «para los usuarios finales, metros»). Por dentro todo sigue en milímetros;
 * esto es solo cómo se escribe en el sitio. Lógica pura: la usan páginas del
 * servidor y del navegador.
 */

/**
 * Milímetros escritos en metros, como los lee quien compra: 2600 → «2,60»,
 * 606 → «0,606», 700 → «0,70». Dos decimales siempre, tres si hacen falta.
 */
export function metros(mm: number): string {
  return (mm / 1000).toLocaleString("es-AR", { minimumFractionDigits: 2, maximumFractionDigits: 3, useGrouping: false });
}

/** «2,60 × 1,83 m». */
export function medidaEnMetros(largoMm: number, anchoMm: number): string {
  return `${metros(largoMm)} × ${metros(anchoMm)} m`;
}

/**
 * Las medidas de una descripción del catálogo, en metros: «Melamina — 2600 ×
 * 1830 mm — 18mm» → «Melamina — 2,60 × 1,83 m — 18mm». El espesor queda en
 * milímetros, que es como se nombra en el rubro.
 */
export function descripcionEnMetros(texto: string): string {
  return texto.replace(/(\d{3,5})\s*[xX×]\s*(\d{3,5})\s*mm/g, (_m, a: string, b: string) => medidaEnMetros(Number(a), Number(b)));
}

