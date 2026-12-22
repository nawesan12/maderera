/**
 * «Editar esta página» (20/12/2026): desde cualquier página del sitio, quien
 * edita el contenido llega a la parte del panel que la cambia. La clienta no
 * tenía cómo saber dónde estaba un texto: veía «Seguí tu pedido» en el sitio
 * y tenía que adivinar que vivía en «Ingresar y crear cuenta».
 *
 * Es una tabla pura —ruta del sitio → página de Textos y fotos y las otras
 * pantallas que también la cambian— para poder probarla sin navegador.
 */

export interface DestinoDeEdicion {
  /** Qué dice el enlace. */
  nombre: string;
  /** A dónde va (siempre del panel). */
  href: string;
}

export interface EdicionDeLaPagina {
  /** El `id` de la página en Textos y fotos del sitio (lib/sitio/editables). */
  seccion: string;
  /** Lo que se cambia en otras pantallas del panel: el carrusel, las sucursales… */
  otras: DestinoDeEdicion[];
}

export const RUTA_DE_TEXTOS = "/admin/contenido/textos";

/**
 * El enlace a una página de Textos y fotos del sitio. Con `ver`, la
 * dirección exacta de donde se viene (la ficha de un producto, una
 * sucursal): la vista previa del editor abre esa y no una cualquiera.
 */
export function enlaceATextos(seccion: string, ver?: string): string {
  const base = `${RUTA_DE_TEXTOS}?seccion=${encodeURIComponent(seccion)}`;
  return ver && ver.startsWith("/") && !ver.startsWith("//") ? `${base}&ver=${encodeURIComponent(ver)}` : base;
}

const CARRUSEL = { nombre: "Carrusel de la portada", href: "/admin/contenido/carrusel" };
const BANNERS = { nombre: "Banners y avisos de promoción", href: "/admin/contenido/banners" };
const PROMOCIONES = { nombre: "Promociones bancarias", href: "/admin/contenido/promociones" };
const RESENAS = { nombre: "Reseñas del negocio", href: "/admin/contenido/resenas-negocio" };
const TIENDA = { nombre: "Tienda, secciones y cupón", href: "/admin/contenido" };
const NOSOTROS = { nombre: "Nosotros y marcas", href: "/admin/contenido/nosotros" };
const RUBROS = { nombre: "Categorías y subcategorías", href: "/admin/productos/rubros" };
const PRODUCTOS = { nombre: "Productos (fotos, nombres y precios)", href: "/admin/productos" };
const SUCURSALES = { nombre: "Sucursales (teléfono, horario, dirección)", href: "/admin/sucursales" };
const ENVIOS = { nombre: "Zonas de envío", href: "/admin/envios" };
const EVENTOS = { nombre: "Eventos", href: "/admin/eventos" };
const DOCUMENTACION = { nombre: "Documentación", href: "/admin/documentacion" };
const MOLDAVA = { nombre: "Catálogo Moldava", href: "/admin/catalogo-moldava" };
const REGLAS = { nombre: "Reglas del negocio (medios de pago, descuentos)", href: "/admin/reglas" };

/** Por prefijo de ruta, el más largo gana. El orden no importa. */
const TABLA: Record<string, EdicionDeLaPagina> = {
  "/": { seccion: "portada", otras: [CARRUSEL, BANNERS, PROMOCIONES, RESENAS, TIENDA] },
  "/catalogo": { seccion: "catalogo", otras: [RUBROS, PRODUCTOS, BANNERS] },
  "/corte": { seccion: "corte", otras: [PRODUCTOS] },
  "/stock": { seccion: "stock", otras: [PRODUCTOS, SUCURSALES] },
  "/carrito": { seccion: "carrito", otras: [REGLAS] },
  "/carrito/confirmar": { seccion: "compra", otras: [ENVIOS, REGLAS, SUCURSALES] },
  "/pedido": { seccion: "compra", otras: [] },
  "/mi-cuenta": { seccion: "cuenta", otras: [] },
  "/ingresar": { seccion: "acceso", otras: [] },
  "/registro": { seccion: "acceso", otras: [] },
  "/moldava": { seccion: "moldava", otras: [MOLDAVA, PRODUCTOS] },
  "/profesionales": { seccion: "profesionales", otras: [EVENTOS] },
  "/eventos": { seccion: "eventos", otras: [EVENTOS] },
  "/nosotros": { seccion: "nosotros", otras: [NOSOTROS, RESENAS] },
  "/sucursales": { seccion: "sucursales", otras: [SUCURSALES, RESENAS] },
  "/contacto": { seccion: "contacto", otras: [SUCURSALES] },
  "/cambios-y-devoluciones": { seccion: "cambios", otras: [] },
  "/documentacion": { seccion: "documentacion", otras: [DOCUMENTACION] },
  "/baja": { seccion: "baja", otras: [] },
};

/** La ficha de un producto tiene su página en Textos y fotos, aparte del catálogo. */
const FICHA: EdicionDeLaPagina = { seccion: "ficha", otras: [PRODUCTOS, RUBROS] };

/** Lo que está en todas las páginas: el menú, el pie, los flotantes y el asistente. */
export const EN_TODAS: DestinoDeEdicion[] = [
  { nombre: "Menú y barra de arriba", href: enlaceATextos("menu") },
  { nombre: "Pie de página", href: enlaceATextos("pie") },
  { nombre: "Botones flotantes y avisos", href: enlaceATextos("avisos") },
  { nombre: "Asistente «Te ayudo a elegir»", href: enlaceATextos("asistente") },
];

/** Qué se edita y dónde, para una ruta del sitio. */
export function edicionDe(ruta: string): EdicionDeLaPagina {
  const limpia = ruta.split(/[?#]/)[0]!.replace(/\/+$/, "") || "/";
  if (/^\/catalogo\/[^/]+$/.test(limpia)) return FICHA;
  let mejor: string | null = null;
  for (const prefijo of Object.keys(TABLA)) {
    const cubre = prefijo === "/" ? limpia === "/" : limpia === prefijo || limpia.startsWith(`${prefijo}/`);
    if (cubre && (mejor === null || prefijo.length > mejor.length)) mejor = prefijo;
  }
  // Una dirección que no es de ninguna página es la de «no encontrada».
  return mejor ? TABLA[mejor]! : { seccion: "no-encontrada", otras: [] };
}
