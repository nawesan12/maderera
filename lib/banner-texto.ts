/**
 * Dónde va el texto de un banner del carrusel, y a dónde lleva su enlace.
 *
 * Lo usan el banner del sitio y el editor del panel: la vista previa del
 * editor es el mismo banner, así que las dos tienen que leer la posición igual.
 * Sin `server-only`: el editor es un componente de cliente.
 */

export type Horizontal = "izquierda" | "centro" | "derecha";
export type Vertical = "arriba" | "medio" | "abajo";
export type PosicionTexto = `${Horizontal}-${Vertical}`;

export const HORIZONTALES: readonly Horizontal[] = ["izquierda", "centro", "derecha"];
export const VERTICALES: readonly Vertical[] = ["arriba", "medio", "abajo"];

/** Las nueve, fila por fila: el orden de la grilla del panel. */
export const POSICIONES: readonly PosicionTexto[] = VERTICALES.flatMap((v) =>
  HORIZONTALES.map((h) => `${h}-${v}` as PosicionTexto),
);

/** Donde estuvo siempre, y el valor por omisión de la base (00481). */
export const POSICION_POR_OMISION: PosicionTexto = "izquierda-medio";

/** Lo que llega de la base, ya validado por Go; cualquier otra cosa vuelve al lugar de siempre. */
export function posicionDe(valor: string | null | undefined): PosicionTexto {
  return POSICIONES.includes(valor as PosicionTexto) ? (valor as PosicionTexto) : POSICION_POR_OMISION;
}

export function partes(posicion: PosicionTexto): [Horizontal, Vertical] {
  const [h, v] = posicion.split("-") as [Horizontal, Vertical];
  return [h, v];
}

/** «Arriba a la izquierda», «Al medio, centrado»: para el lector de pantalla. */
export function nombreDePosicion(posicion: PosicionTexto): string {
  const [h, v] = partes(posicion);
  const vertical = { arriba: "Arriba", medio: "Al medio", abajo: "Abajo" }[v];
  const horizontal = { izquierda: "a la izquierda", centro: "centrado", derecha: "a la derecha" }[h];
  return `${vertical}, ${horizontal}`;
}

/**
 * Si el enlace sale del sitio. Esos se abren en otra pestaña: quien toca una
 * promoción de un banco no tiene que perder la tienda.
 */
export function esEnlaceExterno(enlace: string | null | undefined): boolean {
  return !!enlace && /^https?:\/\//i.test(enlace);
}

/**
 * El mismo chequeo que hace Go (`normalizarEnlace`), para avisar antes de
 * mandar: del sitio («/…») o completo («https://…»). «www.» se completa.
 * Devuelve `null` si no sirve.
 */
export function normalizarEnlace(valor: string): string | null {
  const v = valor.trim();
  if (v === "") return "";
  if (/[\s\p{Cc}]/u.test(v)) return null;
  const completo = /^www\./i.test(v) ? `https://${v}` : v;
  if (completo.startsWith("/")) {
    return completo.startsWith("//") || completo.startsWith("/\\") ? null : completo;
  }
  try {
    const u = new URL(completo);
    if ((u.protocol !== "https:" && u.protocol !== "http:") || u.username || u.password || !u.hostname.includes(".")) {
      return null;
    }
    return completo;
  } catch {
    return null;
  }
}
