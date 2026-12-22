/**
 * La vista previa del editor de Textos y fotos (22/12/2026): la página real
 * del sitio, en un iframe del mismo origen, donde se encuentra cada texto,
 * foto y enlace editable para resaltarlo, cambiarlo mientras se escribe y
 * saber qué campo es al tocarlo.
 *
 * **No se marca nada en el sitio.** Las páginas públicas se arman de
 * antemano e iguales para todos (ver `lib/dal/visitante.ts`), y las ~450
 * llamadas a `tx.t` devuelven texto, no elementos. Cada cosa se encuentra
 * por lo que muestra: el texto (sin espacios, porque un salto de línea del
 * título sale como `<br>`), la dirección de la foto (que el optimizador de
 * Next lleva en `?url=`) o la del enlace.
 *
 * Lo de este archivo no toca el DOM salvo `indexar` y `ponerTexto`; el resto
 * son funciones puras que se prueban sin navegador.
 */

import { renglones } from "@/lib/sitio/editables/rellenar";
import { tipoDe } from "@/lib/sitio/editables/tipos";

/** La forma de comparar textos: sin ningún espacio ni salto. */
export function clave(texto: string): string {
  return texto.normalize("NFC").replace(/[\s ​]+/g, "");
}

/** Cómo se busca un renglón: igual, o con los {marcadores} como comodín. */
export type Buscador = { igual: string } | { patron: RegExp };

export function buscadorDe(renglon: string): Buscador | null {
  const k = clave(renglon);
  if (k.length === 0) return null;
  if (!/\{\w+\}/.test(k)) return { igual: k };
  const partes = k.split(/\{\w+\}/).map((p) => p.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"));
  // Un marcador solo («{nombre}») encontraría cualquier cosa.
  if (partes.join("").length < 3) return null;
  return { patron: new RegExp(`^${partes.join(".+?")}$`, "u") };
}

/**
 * Los renglones con que un valor aparece en la página. Un «.parrafo» de
 * varios renglones sale como un párrafo o un ítem por renglón; el resto, de
 * una pieza (un título con salto de línea es un solo elemento con `<br>`).
 */
export function renglonesDe(clave: string, valor: string): string[] {
  const tipo = tipoDe(clave);
  if (tipo === "parrafo") {
    const r = renglones(valor);
    return r.length > 0 ? r : [];
  }
  if (tipo === "texto") return valor.trim() ? [valor] : [];
  return [];
}

export function coincide(texto: string, b: Buscador): boolean {
  return "igual" in b ? texto === b.igual : b.patron.test(texto);
}

/** Si la foto de un `<img>` es la de este valor (directa o por el optimizador). */
export function esLaFoto(src: string, valor: string): boolean {
  if (!valor || !src) return false;
  let s = src;
  try {
    s = decodeURIComponent(src);
  } catch {
    /* queda como vino */
  }
  const v = valor.split("?")[0]!;
  return v.length > 4 && s.includes(v);
}

/** Para comparar direcciones de enlaces: sin origen, sin barra final, en minúsculas. */
export function mismaDireccion(href: string, valor: string, origen: string): boolean {
  const limpia = (h: string) => {
    let r = h.trim();
    if (origen && r.startsWith(origen)) r = r.slice(origen.length) || "/";
    if (r.length > 1) r = r.replace(/\/+$/, "");
    return r.toLowerCase();
  };
  return valor.trim() !== "" && limpia(href) === limpia(valor);
}

/** Lo que no se mira: el código, los íconos y el propio botón del editor. */
const FUERA = new Set(["SCRIPT", "STYLE", "NOSCRIPT", "TEMPLATE", "svg", "SVG", "HEAD"]);

/**
 * El índice de una página: cada texto que se ve (sin espacios) → los
 * elementos que lo muestran. Solo cuentan los elementos con texto propio,
 * así un contenedor no se confunde con su título. También van los
 * `placeholder` (los ejemplos de los formularios) y los `alt` de las fotos.
 */
export function indexar(doc: Document): Map<string, Element[]> {
  const indice = new Map<string, Element[]>();
  const sumar = (k: string, el: Element) => {
    if (!k) return;
    const l = indice.get(k);
    if (l) l.push(el);
    else indice.set(k, [el]);
  };
  const recorrer = (el: Element) => {
    if (FUERA.has(el.tagName) || el.hasAttribute("data-editar-esta-pagina")) return;
    let propio = false;
    for (const n of el.childNodes) {
      if (n.nodeType === 3 && n.textContent && n.textContent.trim()) {
        propio = true;
        break;
      }
    }
    if (propio) sumar(clave(el.textContent ?? ""), el);
    const ph = el.getAttribute("placeholder");
    if (ph) sumar(clave(ph), el);
    if (el.tagName === "IMG") {
      const alt = el.getAttribute("alt");
      if (alt) sumar(clave(alt), el);
    }
    for (const h of el.children) recorrer(h);
  };
  if (doc.body) recorrer(doc.body);
  return indice;
}

/** Los elementos que muestran un renglón, según el índice. */
export function buscarRenglon(indice: Map<string, Element[]>, renglon: string): Element[] {
  const b = buscadorDe(renglon);
  if (!b) return [];
  if ("igual" in b) return indice.get(b.igual) ?? [];
  const out: Element[] = [];
  for (const [k, els] of indice) if (b.patron.test(k)) out.push(...els);
  return out;
}

/**
 * Cambia lo que dice un elemento sin romper lo que tiene adentro (un ícono,
 * una flecha). Si el texto está partido por `<br>`, se rearma con un `<br>`
 * por salto. Devuelve false si el elemento es demasiado compuesto (un
 * marcador con un enlace en el medio) y conviene no tocarlo.
 */
export function ponerTexto(el: Element, texto: string): boolean {
  if (el.tagName === "INPUT" || el.tagName === "TEXTAREA") {
    el.setAttribute("placeholder", texto);
    return true;
  }
  const textos = [...el.childNodes].filter((n) => n.nodeType === 3 && n.textContent?.trim());
  const brs = [...el.children].filter((h) => h.tagName === "BR");
  if (textos.length === 1 && brs.length === 0 && !texto.includes("\n")) {
    textos[0]!.textContent = texto;
    return true;
  }
  // Solo texto y saltos: se rearma.
  if (el.children.length === brs.length) {
    const doc = el.ownerDocument;
    el.replaceChildren(
      ...texto.split("\n").flatMap((r, i) => (i === 0 ? [doc.createTextNode(r)] : [doc.createElement("br"), doc.createTextNode(r)])),
    );
    return true;
  }
  return false;
}
