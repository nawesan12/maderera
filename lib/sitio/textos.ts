import "server-only";

import type { StaticImageData } from "next/image";
import { cachearPublico, ETIQUETAS } from "@/lib/cache-publico";
import { apiPublica, datos } from "@/lib/api/servidor";
import { CAMPOS } from "@/lib/sitio/editables";

/**
 * Lo que la clienta cambió de los textos, fotos y enlaces del sitio, por
 * clave. Se comparte entre visitas como el resto del contenido y se invalida
 * al guardar. Si la API no contesta, el sitio sale con sus valores de siempre.
 */
export const textosGuardados = cachearPublico(
  async (): Promise<Record<string, string>> => datos(await apiPublica.GET("/api/v1/contenido/textos")),
  ["textos-del-sitio"],
  ETIQUETAS.contenido,
);

export interface Textos {
  /** El texto (o enlace) de una clave: el cambiado o el de siempre. */
  t: (clave: string) => string;
  /** La foto de una clave: la subida o la de siempre (importada, con su blur). */
  imagen: (clave: string) => string | StaticImageData;
  /** Reemplaza {nombre} por su valor: «Más de {anios} años». */
  con: (clave: string, valores: Record<string, string | number>) => string;
  /** Un interruptor «.mostrar»: si está prendido. */
  muestra: (clave: string) => boolean;
}

function campo(clave: string) {
  const c = CAMPOS.get(clave);
  if (!c) throw new Error(`Falta «${clave}» en lib/sitio/editables`);
  return c;
}

/** Los textos del sitio, listos para leer en un componente de servidor. */
export async function textos(): Promise<Textos> {
  const guardados = await textosGuardados().catch(() => ({}) as Record<string, string>);
  const t = (clave: string) => {
    const c = campo(clave);
    return guardados[clave] ?? (typeof c.porDefecto === "string" ? c.porDefecto : c.porDefecto.src);
  };
  return {
    t,
    imagen: (clave) => guardados[clave] ?? campo(clave).porDefecto,
    con: (clave, valores) => t(clave).replace(/\{(\w+)\}/g, (m, k: string) => (k in valores ? String(valores[k]) : m)),
    muestra: (clave) => t(clave) !== "no",
  };
}
