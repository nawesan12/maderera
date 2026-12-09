/**
 * Un texto armado por bloques: títulos, párrafos, fotos, galerías, citas,
 * botones, separadores y videos. El esquema y su validación viven en Go
 * (backend/internal/bloques); esto es lo que comparten el editor
 * (components/bloques/editor.tsx) y la vista (components/bloques/vista.tsx).
 *
 * No sabe nada de eventos: nació para la crónica de un evento que ya pasó,
 * y sirve igual para una nota o un blog.
 */

export type TipoDeBloque =
  | "titulo"
  | "parrafo"
  | "foto"
  | "galeria"
  | "cita"
  | "boton"
  | "separador"
  | "video";

export interface Bloque {
  id: string;
  tipo: TipoDeBloque;
  nivel?: 2 | 3;
  texto?: string;
  autor?: string;
  url?: string;
  alt?: string;
  epigrafe?: string;
  ancho?: "texto" | "completo";
  fotos?: string[];
  enlace?: string;
  youtube?: string;
}

/** Una foto que el texto puede usar (para un evento, las de su galería). */
export interface FotoDisponible {
  url: string;
  alt: string | null;
}

export function nuevoId(): string {
  return Math.random().toString(36).slice(2, 10) + Date.now().toString(36).slice(-4);
}

export function bloqueVacio(tipo: TipoDeBloque): Bloque {
  const id = nuevoId();
  switch (tipo) {
    case "titulo":
      return { id, tipo, nivel: 2, texto: "" };
    case "foto":
      return { id, tipo, url: "", epigrafe: "", ancho: "texto" };
    case "galeria":
      return { id, tipo, fotos: [] };
    case "boton":
      return { id, tipo, texto: "", enlace: "" };
    case "separador":
      return { id, tipo };
    case "video":
      return { id, tipo, youtube: "" };
    case "cita":
      return { id, tipo, texto: "", autor: "" };
    default:
      return { id, tipo, texto: "" };
  }
}

/** Si el bloque no tiene nada que mostrar (Go lo descarta al guardar). */
export function estaVacio(b: Bloque): boolean {
  switch (b.tipo) {
    case "separador":
      return false;
    case "foto":
      return !b.url;
    case "galeria":
      return !b.fotos?.length;
    case "video":
      return !idDeYoutube(b.youtube ?? "");
    case "boton":
      return !b.texto?.trim() && !b.enlace?.trim();
    default:
      return !b.texto?.trim();
  }
}

/* ------------------------------ marcas del párrafo ------------------------------ */

/**
 * Un pedazo de párrafo: texto con sus marcas. Las tres marcas son
 * **negrita**, _cursiva_ y [texto](enlace); nada de HTML.
 */
export interface Tramo {
  texto: string;
  negrita?: boolean;
  cursiva?: boolean;
  enlace?: string;
}

const ENLACE = /\[([^\]\n]+)\]\(([^)\s]*)\)/g;

/**
 * Parte un párrafo en tramos. Primero los enlaces (su dirección no se lee
 * como marcas: un «_» en una URL no es cursiva), después negrita y cursiva.
 * Un enlace que no es seguro queda como texto.
 */
export function partirMarcas(texto: string): Tramo[] {
  const out: Tramo[] = [];
  let ultimo = 0;
  for (const m of texto.matchAll(ENLACE)) {
    if (m.index > ultimo) out.push(...enfasis(texto.slice(ultimo, m.index)));
    const enlace = enlaceSeguro(m[2]);
    if (enlace) {
      for (const t of enfasis(m[1])) out.push({ ...t, enlace });
    } else {
      out.push(...enfasis(m[0]));
    }
    ultimo = m.index + m[0].length;
  }
  if (ultimo < texto.length) out.push(...enfasis(texto.slice(ultimo)));
  return out;
}

function enfasis(texto: string): Tramo[] {
  const out: Tramo[] = [];
  for (const [i, parte] of texto.split(/\*\*([^*]+)\*\*/).entries()) {
    if (!parte) continue;
    const negrita = i % 2 === 1;
    for (const [j, sub] of parte.split(/(?<![\p{L}\p{N}])_([^_\n]+)_(?![\p{L}\p{N}])/u).entries()) {
      if (!sub) continue;
      out.push({ texto: sub, ...(negrita ? { negrita } : {}), ...(j % 2 === 1 ? { cursiva: true } : {}) });
    }
  }
  return out;
}

/**
 * El mismo criterio que NormalizarEnlace de Go: una dirección del sitio
 * («/…», no «//…») o una de afuera con http(s). Go ya lo validó al guardar;
 * acá se vuelve a mirar porque la vista también arma lo que se está
 * escribiendo, antes de guardarlo.
 */
export function enlaceSeguro(v: string | undefined): string | null {
  const e = (v ?? "").trim();
  if (!e || /[\s\p{Cc}]/u.test(e)) return null;
  if (e.startsWith("/")) return e.startsWith("//") || e.startsWith("/\\") ? null : e;
  const completo = /^www\./i.test(e) ? `https://${e}` : e;
  try {
    const u = new URL(completo);
    if ((u.protocol !== "https:" && u.protocol !== "http:") || u.username || !u.hostname.includes(".")) return null;
    return completo;
  } catch {
    return null;
  }
}

export function esExterno(enlace: string): boolean {
  return !enlace.startsWith("/");
}

/** El id de un video de YouTube a partir de lo que se pegó (como Go). */
export function idDeYoutube(v: string): string | null {
  const t = v.trim();
  if (/^[A-Za-z0-9_-]{11}$/.test(t)) return t;
  let u: URL;
  try {
    u = new URL(t.includes("://") ? t : `https://${t}`);
  } catch {
    return null;
  }
  const host = u.hostname.toLowerCase().replace(/^www\./, "").replace(/^m\./, "");
  let id = "";
  if (host === "youtu.be") id = u.pathname.replace(/^\/+|\/+$/g, "");
  else if (["youtube.com", "youtube-nocookie.com", "music.youtube.com"].includes(host)) {
    if (u.pathname === "/watch") id = u.searchParams.get("v") ?? "";
    else {
      const partes = u.pathname.replace(/^\/+|\/+$/g, "").split("/");
      if (partes.length === 2 && ["shorts", "embed", "live"].includes(partes[0])) id = partes[1];
    }
  }
  return /^[A-Za-z0-9_-]{11}$/.test(id) ? id : null;
}

/** Las fotos que usa un texto, en el orden en que aparecen, sin repetir. */
export function fotosDelTexto(bloques: Bloque[]): string[] {
  const vistas = new Set<string>();
  for (const b of bloques) {
    if (b.tipo === "foto" && b.url) vistas.add(b.url);
    if (b.tipo === "galeria") for (const u of b.fotos ?? []) vistas.add(u);
  }
  return [...vistas];
}
