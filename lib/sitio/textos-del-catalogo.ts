import "server-only";

import { DONDE_SE_CORTA } from "@/lib/sucursales";
import { TEXTOS_DE_CATEGORIA, TEXTOS_DE_RUBRO, type TextoDeCategoria } from "@/lib/textos-categorias";
import { claveDeRubro, clavesDeCategoria, renglones } from "@/lib/sitio/editables/catalogo";
import type { Textos } from "@/lib/sitio/textos";

/**
 * El texto de una categoría, con lo que cambió la clienta. Solo las que
 * tienen texto de siempre (`lib/textos-categorias.ts`) son editables: una
 * categoría nueva de la base sale sin texto, como antes.
 */
export function textoDeCategoria(tx: Textos, slug: string): TextoDeCategoria | undefined {
  if (!Object.hasOwn(TEXTOS_DE_CATEGORIA, slug)) return undefined;
  const k = clavesDeCategoria(slug);
  return {
    titulo: tx.t(k.titulo),
    parrafos: renglones(tx.con(k.parrafos, { donde: DONDE_SE_CORTA.frase })),
    incluye: renglones(tx.t(k.incluye)),
  };
}

/** El párrafo propio de un rubro, si tiene. */
export function textoDeRubro(tx: Textos, slug: string): string | undefined {
  return Object.hasOwn(TEXTOS_DE_RUBRO, slug) ? tx.t(claveDeRubro(slug)) : undefined;
}
