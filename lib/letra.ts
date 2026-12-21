/**
 * Los tamaños de letra del panel (casos de la cuarta tanda, 70). El CSS está
 * en `app/globals.css`, bajo `[data-letra]`: agranda la letra base del
 * documento, y con ella todo lo que se mide en rem (textos, botones, campos,
 * espacios). Los cortes de pantalla no cambian: el teléfono sigue viendo el
 * diseño del teléfono, con todo más grande.
 */
export const TAMANOS_DE_LETRA = [
  { valor: "normal", etiqueta: "Normal", escala: 1 },
  { valor: "grande", etiqueta: "Grande", escala: 1.125 },
  { valor: "muy-grande", etiqueta: "Muy grande", escala: 1.25 },
] as const;

export type TamanoDeLetra = (typeof TAMANOS_DE_LETRA)[number]["valor"];
