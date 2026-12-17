import type { PaginaEditable, SeccionEditable } from "@/lib/sitio/editables/tipos";
import { tipoDe } from "@/lib/sitio/editables/tipos";
import type { Textos } from "@/lib/sitio/textos";

/**
 * Los textos de unas páginas o secciones del registro, ya resueltos, por
 * clave: lo que reciben por props los componentes de cliente (el menú, el
 * flotante, el cupón), que no pueden leer la API. Las fotos no van: cada una
 * se pasa aparte con `tx.imagen`.
 */
export function textosDe(tx: Textos, ...grupos: (PaginaEditable | SeccionEditable)[]): Record<string, string> {
  const campos = grupos.flatMap((g) => ("secciones" in g ? g.secciones.flatMap((s) => s.campos) : g.campos));
  return Object.fromEntries(campos.filter((c) => tipoDe(c.clave) !== "imagen").map((c) => [c.clave, tx.t(c.clave)]));
}
