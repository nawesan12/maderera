import type { TipoEditable } from "./tipos";

/**
 * Un texto del sitio que quedó mucho más largo que el original (casos del
 * contenido, 13; 22/12/2026). Un título de tres palabras que pasa a ser una
 * oración entera no rompe nada en la computadora, pero en el celular empuja
 * la foto, parte un botón en dos renglones o tapa lo de abajo. No se prohíbe
 * —a veces hace falta—: se avisa para mirarlo en el teléfono.
 *
 * Devuelve el aviso, o null si el largo está bien.
 */
export function avisoDeLargo(original: string, nuevo: string, tipo: TipoEditable): string | null {
  const antes = original.trim().length;
  const ahora = nuevo.trim().length;
  if (tipo === "texto") {
    if (ahora > 30 && ahora > Math.max(antes * 1.6, antes + 25)) {
      return "Quedó mucho más largo que el original: mirá cómo se ve en el celular.";
    }
    return null;
  }
  if (tipo === "parrafo") {
    if (ahora > 400 && ahora > antes * 2) {
      return "Quedó el doble de largo que el original: mirá cómo se ve en el celular.";
    }
    return null;
  }
  return null;
}
