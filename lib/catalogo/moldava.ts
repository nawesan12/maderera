/**
 * Las tres líneas principales de Moldava: contramarcos, zócalos y listonería.
 *
 * Lo pidió la clienta el 8/12/2026: que sean lo primero de /moldava. **Son
 * constantes y no filas** (las tres no cambian), pero lo que tiene cada una sí
 * sale de la base: los rubros de Molduras que tienen algo cargado.
 *
 * Cada línea nombra los slugs de rubro que la representan, en orden de
 * preferencia. «Marcos» está detrás de «Contramarcos» porque hoy el rubro se
 * llama así y lo que tiene es el juego de contramarco de la puerta; si un día
 * se carga un rubro «Contramarcos», gana ese sin tocar nada.
 *
 * **Una línea sin rubro no desaparece ni lleva a un listado vacío**: lleva a
 * toda la categoría Molduras, que es la línea Moldava completa. Un enlace a
 * `?rubro=listoneria` sin el rubro cargado abre «no hay productos» y no se
 * indexa (`resolverFiltro` en app/(public)/catalogo/page.tsx); con la
 * categoría entera, la persona igual ve los listones que haya sueltos y la
 * página es la buena para los buscadores.
 */

/** La categoría del catálogo donde vive la línea Moldava. */
export const CATEGORIA_MOLDAVA = "molduras";

export type ClaveDeLinea = "contramarcos" | "zocalos" | "listoneria";

export interface LineaPrincipal {
  clave: ClaveDeLinea;
  nombre: string;
  /** Los slugs de rubro que la representan, el primero que exista gana. */
  rubros: readonly string[];
}

export const LINEAS_PRINCIPALES: readonly LineaPrincipal[] = [
  { clave: "contramarcos", nombre: "Contramarcos", rubros: ["contramarcos", "contramarco", "marcos"] },
  { clave: "zocalos", nombre: "Zócalos", rubros: ["zocalos", "zocalo"] },
  { clave: "listoneria", nombre: "Listonería", rubros: ["listoneria", "listones", "liston"] },
];

/** `/catalogo?cat=molduras` o `/catalogo?cat=molduras&rubro=zocalos`. */
export function enlaceDeMolduras(rubro?: string): string {
  return rubro
    ? `/catalogo?cat=${CATEGORIA_MOLDAVA}&rubro=${encodeURIComponent(rubro)}`
    : `/catalogo?cat=${CATEGORIA_MOLDAVA}`;
}

export interface DestinoDeLinea {
  href: string;
  /** El rubro que la representa, o null si todavía no hay ninguno cargado. */
  rubro: string | null;
  /** Cuántos productos tiene el rubro; null si lleva a la categoría entera. */
  cantidad: number | null;
}

/** A dónde lleva cada línea, con los rubros de Molduras que tienen algo cargado. */
export function destinoDeLinea(
  linea: LineaPrincipal,
  rubros: readonly { slug: string; productCount: number }[],
): DestinoDeLinea {
  for (const slug of linea.rubros) {
    const r = rubros.find((x) => x.slug === slug && x.productCount > 0);
    if (r) return { href: enlaceDeMolduras(r.slug), rubro: r.slug, cantidad: r.productCount };
  }
  return { href: enlaceDeMolduras(), rubro: null, cantidad: null };
}
