import { esFotoSubida } from "@/app/og/foto-subida";

/**
 * Qué pide `/feeds/meta-foto`. Una sola forma vale: `?src=` con la ruta de una
 * subida, escrita como la arma el catálogo (`lib/meta/catalogo.ts`). Con otro
 * parámetro, el mismo `src` repetido o el `src` escrito de otra manera, cada
 * variante era otra entrada del CDN y otra conversión de sharp: se redirige a
 * la canónica. Sin `src`, o con uno que no es una subida, 400 (revisión,
 * 2/1/2027).
 */
export type PedidoDeFoto =
  | { tipo: "foto"; src: string }
  | { tipo: "redirigir"; a: string }
  | { tipo: "invalido" };

export const RUTA_META_FOTO = "/feeds/meta-foto";

/** Las fotos ya convertidas, guardadas al lado de la subida. */
export const SUFIJO_CONVERTIDA = ".meta.jpg";

export function direccionCanonica(src: string): string {
  return `${RUTA_META_FOTO}?src=${encodeURIComponent(src)}`;
}

export function leerPedidoDeFoto(url: URL): PedidoDeFoto {
  const srcs = url.searchParams.getAll("src");
  const src = srcs[0];
  // Una convertida no se vuelve a convertir: `x.webp.meta.jpg.meta.jpg`…
  if (!esFotoSubida(src) || src.endsWith(SUFIJO_CONVERTIDA)) return { tipo: "invalido" };
  const canonica = direccionCanonica(src);
  if (url.search !== canonica.slice(RUTA_META_FOTO.length)) return { tipo: "redirigir", a: canonica };
  return { tipo: "foto", src };
}
