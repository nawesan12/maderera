/**
 * A dónde puede llevar un botón o un enlace del sitio, para elegirlo de una
 * lista en vez de escribir «/catalogo?cat=placas» (22/12/2026). Las páginas
 * fijas son las mismas que Go acepta al guardar
 * (backend/internal/contenido/enlaces.go, `paginasDelSitio`); los productos,
 * las sucursales y los eventos se buscan aparte.
 */

export interface Destino {
  nombre: string;
  ruta: string;
  /** El grupo en la lista: «Páginas», «Categorías», «Productos»… */
  grupo: string;
}

export const PAGINAS_FIJAS: Destino[] = [
  { nombre: "Portada", ruta: "/" },
  { nombre: "Catálogo", ruta: "/catalogo" },
  { nombre: "Ofertas del catálogo", ruta: "/catalogo?ofertas=1" },
  { nombre: "Corte a medida", ruta: "/corte" },
  { nombre: "Moldava", ruta: "/moldava" },
  { nombre: "Profesionales", ruta: "/profesionales" },
  { nombre: "Eventos", ruta: "/eventos" },
  { nombre: "Sucursales", ruta: "/sucursales" },
  { nombre: "Contacto", ruta: "/contacto" },
  { nombre: "Nosotros", ruta: "/nosotros" },
  { nombre: "Stock en sucursal", ruta: "/stock" },
  { nombre: "Documentación", ruta: "/documentacion" },
  { nombre: "Cambios y devoluciones", ruta: "/cambios-y-devoluciones" },
  { nombre: "Carrito y presupuesto", ruta: "/carrito" },
  { nombre: "Crear una cuenta", ruta: "/registro" },
  { nombre: "Ingresar", ruta: "/ingresar" },
  { nombre: "Mi cuenta", ruta: "/mi-cuenta" },
].map((d) => ({ ...d, grupo: "Páginas del sitio" }));

/** Para comparar direcciones: sin la barra del final y en minúsculas. */
function limpia(ruta: string): string {
  const r = ruta.trim();
  if (!r.startsWith("/")) return r;
  return (r.length > 1 ? r.replace(/\/+$/, "") : r).toLowerCase();
}

/**
 * El nombre de una dirección, si es de una lista conocida: «/moldava» es
 * «Moldava». Null si no se sabe (una de afuera, o un producto que no se
 * cargó todavía).
 */
export function nombreDelDestino(ruta: string, conocidos: Destino[] = []): Destino | null {
  const r = limpia(ruta);
  return [...PAGINAS_FIJAS, ...conocidos].find((d) => limpia(d.ruta) === r) ?? null;
}

/** Cómo llamar a una dirección de afuera: «Google Maps», «WhatsApp», o el dominio. */
export function nombreDeAfuera(ruta: string): string {
  const r = ruta.trim();
  if (/^mailto:/i.test(r)) return "Un correo";
  if (/^tel:/i.test(r)) return "Una llamada";
  try {
    const url = new URL(r);
    const host = url.hostname.replace(/^www\./, "");
    if (host === "wa.me" || host.endsWith("whatsapp.com")) return "WhatsApp";
    if ((/(^|\.)google\.[a-z.]+$/.test(host) && url.pathname.startsWith("/maps")) || host === "maps.app.goo.gl") return "Google Maps";
    if (host.endsWith("instagram.com")) return "Instagram";
    if (host.endsWith("facebook.com")) return "Facebook";
    return host;
  } catch {
    return "Otro sitio";
  }
}

/** Si la dirección es de otro sitio (https://…, wa.me, un mail). */
export function esDeAfuera(ruta: string): boolean {
  return ruta.trim() !== "" && !ruta.trim().startsWith("/");
}
