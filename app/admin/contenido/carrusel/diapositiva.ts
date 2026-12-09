/**
 * Una diapositiva del carrusel de la portada, como la edita el panel: un
 * banner de ubicación `portada` con las fechas como las pide un
 * `<input type="date">` y el enlace como texto.
 *
 * Módulo propio, sin `"use server"` ni React: lo usan la página, las acciones
 * y el editor, y se prueba solo (tests/carrusel.test.ts).
 */

import { normalizarEnlace, posicionDe, type PosicionTexto } from "@/lib/banner-texto";

export type Modo = "texto" | "imagen";

export interface Diapositiva {
  id: string;
  modo: Modo;
  etiqueta: string;
  titulo: string;
  bajada: string;
  enlace: string;
  textoEnlace: string;
  imagenUrl: string | null;
  imagenMovilUrl: string | null;
  posicionTexto: PosicionTexto;
  /** «2026-12-15», o vacío. */
  desde: string;
  hasta: string;
  orden: number;
  activo: boolean;
}

/** Lo que manda la API de Go (`BannerCompleto`), con las fechas ya como texto del día. */
export interface BannerDeLaApi {
  id: string;
  etiqueta: string;
  titulo: string;
  bajada: string;
  enlace: string | null;
  textoEnlace: string;
  imagenUrl: string | null;
  imagenMovilUrl: string | null;
  posicionTexto: string;
  desde: string;
  hasta: string;
  orden: number;
  activo: boolean;
}

export function diapositivaDe(b: BannerDeLaApi): Diapositiva {
  return {
    id: b.id,
    // Sin título y con imagen es la pieza sola: así la dibuja el sitio.
    modo: !b.titulo && b.imagenUrl ? "imagen" : "texto",
    etiqueta: b.etiqueta,
    titulo: b.titulo,
    bajada: b.bajada,
    enlace: b.enlace ?? "",
    textoEnlace: b.textoEnlace,
    imagenUrl: b.imagenUrl,
    imagenMovilUrl: b.imagenMovilUrl,
    posicionTexto: posicionDe(b.posicionTexto),
    desde: b.desde,
    hasta: b.hasta,
    orden: b.orden,
    activo: b.activo,
  };
}

export type Estado = "al_aire" | "programada" | "vencida" | "apagada";

/**
 * Si sale hoy en la portada. Las fechas son días de Buenos Aires: «desde»
 * arranca a las 00:00 y «hasta» termina a las 23:59 (lo mismo que Go).
 * `hoy` es «2026-12-09»: las dos se comparan como texto.
 */
export function estadoDe(d: Pick<Diapositiva, "activo" | "desde" | "hasta">, hoy: string): Estado {
  if (!d.activo) return "apagada";
  if (d.desde && d.desde > hoy) return "programada";
  if (d.hasta && d.hasta < hoy) return "vencida";
  return "al_aire";
}

export const ESTADOS: Record<Estado, { texto: string; clave: string }> = {
  // `clave` es la de EtiquetaEstado: los mismos colores que el resto del panel.
  al_aire: { texto: "Al aire", clave: "al_aire" },
  programada: { texto: "Programada", clave: "banner_programado" },
  vencida: { texto: "Vencida", clave: "fuera_de_fecha" },
  apagada: { texto: "Apagada", clave: "apagado" },
};

/** «15/12». */
function dia(fecha: string): string {
  const [, m, d] = fecha.split("-");
  return `${d}/${m}`;
}

/** «15/12 al 31/12», «desde el 15/12», «hasta el 31/12» o «Sin fechas». */
export function vigencia(d: Pick<Diapositiva, "desde" | "hasta">): string {
  if (d.desde && d.hasta) return `${dia(d.desde)} al ${dia(d.hasta)}`;
  if (d.desde) return `desde el ${dia(d.desde)}`;
  if (d.hasta) return `hasta el ${dia(d.hasta)}`;
  return "Sin fechas";
}

/** Cómo se llama una diapositiva en la tira y en los avisos. */
export function nombreDe(d: Pick<Diapositiva, "modo" | "titulo" | "bajada">, indice: number): string {
  const texto = d.modo === "texto" ? d.titulo.trim() : d.bajada.trim();
  return texto || (d.modo === "imagen" ? `Imagen ${indice + 1}` : `Diapositiva ${indice + 1}`);
}

export type Campo = "titulo" | "imagen" | "enlace" | "hasta" | "bajada" | "etiqueta" | "textoEnlace";
export type Problemas = Partial<Record<Campo, string>>;

export const LARGOS = { titulo: 120, bajada: 200, etiqueta: 30, enlace: 300, textoEnlace: 40 } as const;

export const ENLACE_MALO = "Poné una dirección del sitio (/catalogo…) o una completa (https://…).";

/**
 * Lo mismo que va a revisar Go, antes de mandar. Una diapositiva con algún
 * problema no se guarda: queda «Sin guardar», con el error junto al campo.
 */
export function problemasDe(d: Diapositiva, tieneImagen: boolean): Problemas {
  const p: Problemas = {};
  if (d.modo === "texto" && d.titulo.trim().length < 2) p.titulo = "Poné el título.";
  if (d.modo === "imagen" && !tieneImagen) p.imagen = "Subí la imagen.";
  if (normalizarEnlace(d.enlace) === null) p.enlace = ENLACE_MALO;
  if (d.desde && d.hasta && d.hasta < d.desde) p.hasta = "Termina antes de empezar.";
  return p;
}

/** Mueve el de `desde` a `hacia`, corriendo los del medio. */
export function mover<T>(lista: readonly T[], desde: number, hacia: number): T[] {
  const copia = [...lista];
  const [x] = copia.splice(desde, 1);
  copia.splice(hacia, 0, x);
  return copia;
}

/** «2026-12-09» en Buenos Aires: el «hoy» de las fechas del carrusel. */
export function hoyEnArgentina(ahora = new Date()): string {
  return ahora.toLocaleDateString("en-CA", { timeZone: "America/Argentina/Buenos_Aires" });
}

/** Suma días a una fecha «AAAA-MM-DD» (sin husos: es un día del calendario). */
export function sumarDias(fecha: string, dias: number): string {
  const [a, m, d] = fecha.split("-").map(Number);
  const f = new Date(Date.UTC(a, m - 1, d + dias));
  return f.toISOString().slice(0, 10);
}

/** El último día del mes de `fecha`. */
export function finDeMes(fecha: string): string {
  const [a, m] = fecha.split("-").map(Number);
  return new Date(Date.UTC(a, m, 0)).toISOString().slice(0, 10);
}
