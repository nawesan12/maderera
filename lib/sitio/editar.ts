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

/** Un origen que no existe: para resolver una ruta sin depender de dónde corre. */
const ORIGEN_DE_PRUEBA = "https://sitio.invalid";

/**
 * Una dirección del sitio (que empieza con «/» y no sale del origen), o
 * undefined. Es la que se abre en la vista previa del editor y la que viaja
 * en `?ver=`.
 *
 * Mirar solo el principio no alcanza (revisión de seguridad, 22/12/2026):
 * `/\t/malo.com` pasaba `^\/(?![/\\])`, y el navegador saca el tabulador
 * y abre `//malo.com`, otro origen. Se rechazan los caracteres de control y
 * la barra invertida, y la dirección resuelta tiene que quedar en el mismo
 * origen.
 */
export function rutaDelSitio(r: string | undefined | null): string | undefined {
  if (typeof r !== "string" || !r.startsWith("/") || r.length > 2000) return undefined;
  if (/[\u0000-\u001f\u007f\\]/.test(r)) return undefined;
  try {
    const u = new URL(r, ORIGEN_DE_PRUEBA);
    if (u.origin !== ORIGEN_DE_PRUEBA) return undefined;
    return u.pathname + u.search + u.hash;
  } catch {
    return undefined;
  }
}

/**
 * El enlace a una página de Textos y fotos del sitio. Con `ver`, la
 * dirección exacta de donde se viene (la ficha de un producto, una
 * sucursal): la vista previa del editor abre esa y no una cualquiera.
 */
export function enlaceATextos(seccion: string, ver?: string): string {
  const base = `${RUTA_DE_TEXTOS}?seccion=${encodeURIComponent(seccion)}`;
  const ruta = rutaDelSitio(ver);
  return ruta ? `${base}&ver=${encodeURIComponent(ruta)}` : base;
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
  "/preguntas-frecuentes": { seccion: "informacion", otras: [SUCURSALES, ENVIOS, PROMOCIONES, REGLAS] },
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
