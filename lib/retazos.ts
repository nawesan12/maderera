/**
 * Los retazos (casos del equipo, 25): leer la medida que alguien escribe
 * como la dice en el mostrador. «600x400», «600 x 400», «60 × 40 cm»,
 * «600 por 400»: siempre en milímetros, con el lado largo primero.
 */
export interface MedidaLeida {
  largo: number;
  ancho: number;
  /** Lo que se escribió además de la medida: el material («melamina»). */
  resto: string;
}

const MEDIDA = /(\d{1,4}(?:[.,]\d+)?)\s*(?:x|×|\*|por)\s*(\d{1,4}(?:[.,]\d+)?)\s*(mm|cm|m)?\b/i;

/** Palabras que dicen «busco un retazo» y no son material. */
const DE_RETAZO = /\b(retazos?|retal(?:es)?|sobrantes?|recortes?|pedazos?|de|un|una|para|mm|cm)\b/gi;

export function leerMedida(texto: string): MedidaLeida | null {
  const m = MEDIDA.exec(texto);
  if (!m) return null;
  const unidad = (m[3] ?? "mm").toLowerCase();
  const factor = unidad === "cm" ? 10 : unidad === "m" ? 1000 : 1;
  const a = Math.round(Number(m[1].replace(",", ".")) * factor);
  const b = Math.round(Number(m[2].replace(",", ".")) * factor);
  if (!(a > 0 && b > 0)) return null;
  const resto = (texto.slice(0, m.index) + " " + texto.slice(m.index + m[0].length))
    .replace(DE_RETAZO, " ")
    .replace(/\s+/g, " ")
    .trim();
  return { largo: Math.max(a, b), ancho: Math.min(a, b), resto };
}

/** Si el texto pide un retazo con palabras («retazo», «retal», «sobrante»). */
export function pideRetazo(texto: string): boolean {
  return /\b(retazos?|retal(?:es)?|sobrantes?|recortes?)\b/i.test(texto);
}

/** «1200 × 330 mm». */
export function medidaDeRetazo(largo: number, ancho: number): string {
  return `${largo.toLocaleString("es-AR")} × ${ancho.toLocaleString("es-AR")} mm`;
}
