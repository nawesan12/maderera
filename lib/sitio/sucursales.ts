import "server-only";

import { ajuste } from "@/lib/dal/contenido";
import { SUCURSAL_DEL_WHATSAPP, SUCURSALES, conWhatsappDelSitio, type SucursalPublicada } from "@/lib/sucursales";
import { textos, type Textos } from "@/lib/sitio/textos";

/**
 * Las sucursales tal como se publican, con lo que la clienta cambió desde
 * el panel (17/12/2026: «editar absolutamente todo lo público»).
 *
 * La constante de `lib/sucursales.ts` sigue siendo la fuente: es el valor de
 * siempre de cada campo y lo que no se edita —el slug, las coordenadas, quién
 * corta—. Encima va lo editado (`sucursal.<slug>.<campo>` en
 * `lib/sitio/editables/general.ts`) y, al final, el WhatsApp principal de
 * Ajustes en la sucursal que lo atiende, que pisa a todo lo demás.
 */

interface FichaEditable {
  slug: string;
  nombre: string;
  direccion: string;
  telefono: string | null;
  whatsapp: string | null;
  email: string | null;
  horario: string | null;
  mapUrl: string | null;
  imagenUrl: string | null;
  foto: { ruta: string; ancho: number; alto: number } | null;
  servicios: string;
  destacados: string;
}

/**
 * Lo editado de una sucursal, encima de sus datos. Una sucursal que no está
 * en la constante (alguien la agregó en la base y no en el código) sale como
 * vino: no tiene claves en el registro.
 */
export function conLoEditado<T extends FichaEditable>(s: T, tx: Textos): T {
  if (!SUCURSALES.some((c) => c.slug === s.slug)) return s;
  const t = (campo: string) => tx.t(`sucursal.${s.slug}.${campo}`);
  const foto = t("foto.imagen");
  return {
    ...s,
    nombre: t("nombre"),
    direccion: t("direccion"),
    telefono: t("telefono"),
    // El de Casa Central no se edita acá: lo pone `conWhatsappDelSitio`.
    whatsapp: s.slug === SUCURSAL_DEL_WHATSAPP ? s.whatsapp : t("whatsapp").replace(/\D/g, ""),
    email: t("email") || null,
    horario: t("horario"),
    mapUrl: t("mapa.enlace") || null,
    imagenUrl: foto,
    // La foto nueva se dibuja con las medidas de la de siempre: el alto lo
    // corrige el navegador (`height: auto`), así que no se deforma.
    foto: s.foto ? { ...s.foto, ruta: foto } : null,
    servicios: t("servicios.parrafo"),
    destacados: t("destacados.parrafo"),
  };
}

/** Las sucursales de la constante, con lo editado y el WhatsApp del sitio. */
export async function sucursalesDelSitio(): Promise<SucursalPublicada[]> {
  const [tx, numero] = await Promise.all([textos(), ajuste("whatsapp_principal")]);
  return conWhatsappDelSitio(
    SUCURSALES.map((s) => conLoEditado(s, tx)),
    numero,
  );
}

/** Una sucursal por su slug, con lo editado. */
export async function sucursalDelSitio(slug: string): Promise<SucursalPublicada | undefined> {
  return (await sucursalesDelSitio()).find((s) => s.slug === slug);
}
