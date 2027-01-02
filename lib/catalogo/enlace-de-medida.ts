import type { FraccionQueSeVende, Presentacion } from "@/lib/ventas/forma-de-venta";

/*
 * El enlace a una ficha con la medida y la parte ya elegidas:
 * `/catalogo/melamina-blanca#medida=PLA-MEL-BLA-15&parte=1-2`.
 *
 * Lo usa el catálogo de Meta: cada medida y cada fracción es un artículo con
 * su precio, y todos llevaban a la ficha sin elegir nada (la entera de la
 * primera medida, a otro precio). Va en el hash y no en la dirección para que
 * la ficha siga siendo una sola página cacheada; la lee el selector después
 * de hidratar.
 */

/** La presentación de la ficha para cada fracción del catálogo: la primera partida, como al tocarla. */
const PRESENTACION_DE: Record<FraccionQueSeVende, Exclude<Presentacion, null>> = {
  "1/2": "media_largo",
  "1/3": "1/3-largo",
  "2/3": "2/3-largo",
  "1/4": "1/4-largo",
  "3/4": "3/4-largo",
};

export function enlaceDeMedida(slug: string, sku?: string | null, fraccion?: FraccionQueSeVende | null): string {
  const partes = new URLSearchParams();
  if (sku) partes.set("medida", sku);
  if (fraccion) partes.set("parte", fraccion.replace("/", "-"));
  const hash = partes.toString();
  return `/catalogo/${slug}${hash ? `#${hash}` : ""}`;
}

export function eleccionDelEnlace<V extends { sku: string }>(
  hash: string,
  variantes: V[],
): { medida: V | null; presentacion: Presentacion } {
  const partes = new URLSearchParams(hash.replace(/^#/, ""));
  const sku = partes.get("medida");
  const medida = sku ? (variantes.find((v) => v.sku === sku) ?? null) : null;
  const parte = partes.get("parte")?.replace("-", "/") as FraccionQueSeVende | undefined;
  const presentacion = parte && parte in PRESENTACION_DE ? PRESENTACION_DE[parte] : null;
  return { medida, presentacion };
}
