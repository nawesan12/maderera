import "server-only";

import { readdir, readFile } from "node:fs/promises";
import path from "node:path";
import { cache } from "react";
import type { RolStaff } from "@/lib/roles";

/**
 * El manual de uso (28/11/2026): una página por pregunta, con pasos
 * numerados y la captura de cada paso. Reemplaza a las guías largas de
 * `docs/GUIAS`, que nadie leía de punta a punta.
 *
 * Las páginas son archivos (`docs/MANUAL/<NN-sección>/<NN-pregunta>.md`) y no
 * filas: se corrigen junto con la pantalla que describen. El formato está en
 * `docs/MANUAL/LEEME.md`, y se lee estructurado (pasos, «Ojo», «Ver también»)
 * en vez de pasarlo por un Markdown genérico, para que cada página se dibuje
 * igual que las demás.
 */

const CARPETA = path.join(process.cwd(), "docs", "MANUAL");

/** Las secciones, en el orden en que se recorre el trabajo. */
export const SECCIONES: Record<string, string> = {
  pantallas: "Las pantallas",
  empezar: "Para empezar",
  mostrador: "El mostrador",
  "presupuestos-y-pedidos": "Presupuestos y pedidos",
  cortes: "Cortes",
  facturar: "Facturar",
  cobrar: "Cobrar",
  caja: "La caja",
  clientes: "Clientes",
  stock: "Stock y depósito",
  compras: "Compras y proveedores",
  "precios-y-productos": "Precios y productos",
  whatsapp: "WhatsApp",
  "fin-de-mes": "Fin de mes",
  administrar: "Administrar",
  "si-algo-sale-mal": "Si algo sale mal",
};

export interface Paso {
  /** El texto del paso, con **negritas** sin convertir. */
  texto: string;
  imagen: string | null;
}

export interface PaginaDelManual {
  slug: string;
  /**
   * «pregunta» (¿Cómo facturo un pedido?, con pasos) o «pantalla» (qué es y
   * para qué sirve cada pantalla del panel, con sus partes): Nahuel pidió que
   * el manual explique también cada página (28/11/2026).
   */
  tipo: "pregunta" | "pantalla";
  /** La pregunta, o el nombre de la pantalla. */
  pregunta: string;
  /** La dirección de la pantalla («/admin/pedidos»), solo en las pantallas. */
  ruta: string | null;
  /** Para qué sirve la pantalla, en una o dos oraciones. */
  descripcion: string | null;
  /** La captura de la pantalla entera. */
  imagen: string | null;
  /** Lo que hay en la pantalla: «**Nombre**: para qué». */
  partes: string[];
  seccion: string;
  orden: number;
  /** Los puestos que la usan; `null` es todo el personal. */
  para: RolStaff[] | null;
  pasos: Paso[];
  ojo: string | null;
  verTambien: { texto: string; slug: string }[];
}

export interface SeccionDelManual {
  slug: string;
  titulo: string;
  paginas: PaginaDelManual[];
}

function leerRoles(texto: string | undefined): RolStaff[] | null {
  if (!texto) return null;
  const roles = texto
    .split(",")
    .map((r) => r.trim())
    .filter(Boolean) as RolStaff[];
  return roles.length ? roles : null;
}

/** Lee una página. Exportada para las pruebas. */
export function leerPagina(crudo: string, slug: string, seccion: string, orden: number): PaginaDelManual {
  const coincide = crudo.match(/^---\n([\s\S]*?)\n---\n?([\s\S]*)$/);
  const datos: Record<string, string> = {};
  for (const linea of (coincide?.[1] ?? "").split("\n")) {
    const corte = linea.indexOf(":");
    if (corte > 0) datos[linea.slice(0, corte).trim()] = linea.slice(corte + 1).trim();
  }
  const cuerpo = coincide ? coincide[2] : crudo;

  const pasos: Paso[] = [];
  const partes: string[] = [];
  const descripcion: string[] = [];
  let imagenSuelta: string | null = null;
  let ojo: string | null = null;
  const verTambien: { texto: string; slug: string }[] = [];

  for (const cruda of cuerpo.split("\n")) {
    const linea = cruda.trim();
    if (!linea) continue;
    const paso = linea.match(/^\d+\.\s+(.*)$/);
    const imagen = linea.match(/^!\[[^\]]*\]\(([^)\s]+)\)$/);
    const parte = linea.match(/^[-*]\s+(.*)$/);
    if (paso) {
      pasos.push({ texto: paso[1], imagen: null });
    } else if (parte) {
      partes.push(parte[1]);
    } else if (imagen) {
      if (pasos.length && !pasos[pasos.length - 1].imagen) pasos[pasos.length - 1].imagen = imagen[1];
      else if (!pasos.length && !imagenSuelta) imagenSuelta = imagen[1];
    } else if (/^>\s*/.test(linea)) {
      const texto = linea.replace(/^>\s*(Ojo:\s*)?/i, "");
      ojo = texto.charAt(0).toUpperCase() + texto.slice(1);
    } else if (/^Ver también:/i.test(linea)) {
      for (const m of linea.matchAll(/\[([^\]]+)\]\(([^)\s]+)\)/g)) {
        verTambien.push({ texto: m[1], slug: m[2].replace(/^.*\//, "") });
      }
    } else if (pasos.length) {
      // Un renglón suelto sigue al paso anterior.
      pasos[pasos.length - 1].texto += " " + linea;
    } else if (!partes.length) {
      descripcion.push(linea);
    }
  }

  const esPantalla = Boolean(datos.pantalla);
  return {
    slug,
    tipo: esPantalla ? "pantalla" : "pregunta",
    pregunta: datos.pantalla || datos.pregunta || slug.replace(/-/g, " "),
    ruta: datos.ruta || null,
    descripcion: descripcion.length ? descripcion.join(" ") : null,
    imagen: imagenSuelta,
    partes,
    seccion,
    orden,
    para: leerRoles(datos.para),
    pasos,
    ojo,
    verTambien,
  };
}

const numero = (nombre: string) => Number(nombre.match(/^(\d+)-/)?.[1] ?? 99);
const sinNumero = (nombre: string) => nombre.replace(/^\d+-/, "").replace(/\.md$/, "");

const todoElManual = cache(async (): Promise<SeccionDelManual[]> => {
  let carpetas: string[];
  try {
    carpetas = (await readdir(CARPETA, { withFileTypes: true })).filter((d) => d.isDirectory()).map((d) => d.name);
  } catch {
    return [];
  }
  const secciones = await Promise.all(
    carpetas
      .sort((a, b) => numero(a) - numero(b))
      .map(async (carpeta) => {
        const seccion = sinNumero(carpeta);
        const archivos = (await readdir(path.join(CARPETA, carpeta))).filter((a) => a.endsWith(".md"));
        const paginas = await Promise.all(
          archivos.map(async (archivo) =>
            leerPagina(await readFile(path.join(CARPETA, carpeta, archivo), "utf8"), sinNumero(archivo), seccion, numero(archivo)),
          ),
        );
        return {
          slug: seccion,
          titulo: SECCIONES[seccion] ?? seccion.replace(/-/g, " "),
          paginas: paginas.sort((a, b) => a.orden - b.orden || a.pregunta.localeCompare(b.pregunta)),
        };
      }),
  );
  return secciones.filter((s) => s.paginas.length > 0);
});

/** El admin abre todas: también las del contador, que le sirven igual. */
export function paginaVisible(pagina: PaginaDelManual, rol: RolStaff | null): boolean {
  return rol === null || rol === "admin" || pagina.para === null || pagina.para.includes(rol);
}

/** El manual de ese puesto; `null` lo trae entero. */
export async function manualPara(rol: RolStaff | null): Promise<SeccionDelManual[]> {
  return (await todoElManual())
    .map((s) => ({ ...s, paginas: s.paginas.filter((p) => paginaVisible(p, rol)) }))
    .filter((s) => s.paginas.length > 0);
}

/** Una página con la anterior y la siguiente del manual de ese puesto. */
export async function paginaDelManual(slug: string, rol: RolStaff | null) {
  const todas = (await manualPara(rol)).flatMap((s) => s.paginas);
  const i = todas.findIndex((p) => p.slug === slug);
  if (i === -1) return null;
  return { pagina: todas[i], anterior: todas[i - 1] ?? null, siguiente: todas[i + 1] ?? null };
}

function normalizar(texto: string): string {
  return texto.normalize("NFD").replace(/[\u0300-\u036f]/g, "").toLowerCase();
}

// Las de la pregunta que no dicen qué se busca: con «nos», «¿quién nos debe
// plata?» traía «Nosotros y marcas» (20/12/2026).
const VACIAS = new Set([
  "como", "que", "con", "por", "para", "los", "las", "del", "una", "uno", "hago", "hacer", "cuando", "donde",
  "nos", "les", "quien", "quienes", "cual", "cuales", "cuanto", "cuanta", "cuantos", "hay", "esta", "este", "esa", "ese",
  "mis", "sus", "tus", "mas", "pero", "algo", "tengo", "tiene", "puedo",
]);

/**
 * Las preguntas que hablan de lo que se busca: primero las que lo tienen en la
 * pregunta, después en los pasos. Cada palabra cuenta desde el principio de
 * una palabra del texto («cheque» encuentra «cheques»).
 */
export async function buscarEnElManual(termino: string, rol: RolStaff | null): Promise<PaginaDelManual[]> {
  const palabras = normalizar(termino)
    .split(/[^a-z0-9ñ]+/)
    .filter((p) => p.length >= 3 && !VACIAS.has(p));
  if (palabras.length === 0) return [];
  const empieza = (texto: string, p: string) => new RegExp(`(^|[^a-z0-9ñ])${p}`).test(texto);
  return (await manualPara(rol))
    .flatMap((s) => s.paginas)
    .map((pagina) => {
      const pregunta = normalizar(pagina.pregunta);
      const resto = normalizar(pagina.pasos.map((p) => p.texto).join(" ") + " " + (pagina.ojo ?? ""));
      // Por la raíz (las primeras cinco letras): «facturar» encuentra
      // «facturo» y «factura». Gana la que más palabras tiene en la pregunta.
      let puntos = 0;
      for (const p of palabras) {
        const raiz = p.slice(0, 5);
        if (empieza(pregunta, raiz)) puntos += 3;
        else if (empieza(resto, raiz)) puntos += 1;
      }
      return { pagina, puntos };
    })
    .filter((r) => r.puntos > 0)
    .sort((a, b) => b.puntos - a.puntos)
    .map((r) => r.pagina);
}
