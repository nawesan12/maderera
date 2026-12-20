import type { StaticImageData } from "next/image";

/**
 * Lo editable del sitio (17/12/2026: la clienta, «tiene que poder editar
 * absolutamente toda la plataforma»).
 *
 * Cada texto, foto o enlace público tiene una clave y su valor de siempre,
 * que es lo que muestra el sitio mientras nadie lo cambie. Lo que la clienta
 * cambia se guarda por clave (backend/internal/contenido/textos.go); borrarlo
 * es «Volver al original».
 *
 * **El tipo sale del final de la clave**, igual que en Go:
 * - `.imagen`: una foto (su valor de siempre es una importada del repo).
 * - `.enlace`: una dirección del sitio (`/catalogo`) o completa (`https://…`).
 * - `.parrafo`: texto largo, con saltos de línea.
 * - `.mostrar`: un interruptor, «si» o «no» (mostrar u ocultar algo: un medio
 *   de pago, una sección).
 * - el resto: texto corto (títulos, botones, etiquetas).
 */
export type TipoEditable = "texto" | "parrafo" | "imagen" | "enlace" | "interruptor";

export function tipoDe(clave: string): TipoEditable {
  if (clave.endsWith(".mostrar")) return "interruptor";
  if (clave.endsWith(".imagen")) return "imagen";
  if (clave.endsWith(".enlace")) return "enlace";
  if (clave.endsWith(".parrafo")) return "parrafo";
  return "texto";
}

export interface CampoEditable {
  clave: string;
  /** Cómo se llama en el panel: «Título», «Texto del botón». */
  etiqueta: string;
  /** Lo que muestra el sitio si nadie lo cambió. */
  porDefecto: string | StaticImageData;
  /** Una pista corta, si hace falta (por ejemplo, qué reemplaza {anios}). */
  ayuda?: string;
}

export interface SeccionEditable {
  id: string;
  titulo: string;
  campos: CampoEditable[];
  /**
   * Dónde se ve esta sección, si no es la página de arriba (la ficha de la
   * sucursal, el seguimiento de un pedido): para su «Ver en el sitio».
   */
  ruta?: string;
}

export interface PaginaEditable {
  id: string;
  titulo: string;
  /** Dónde se ve, para el botón «Ver en el sitio». */
  ruta: string;
  secciones: SeccionEditable[];
}

/** La dirección de una foto de siempre, para mostrarla en el panel. */
export function rutaDeImagen(v: string | StaticImageData): string {
  return typeof v === "string" ? v : v.src;
}
