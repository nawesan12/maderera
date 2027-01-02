import type { CampoEditable, PaginaEditable, SeccionEditable } from "./tipos";

/**
 * Lo que el editor de Textos y fotos dice de cada cosa, aparte de su nombre
 * (22/12/2026, Nahuel: «el editor no está lo suficientemente detallado,
 * entendible, ni completo, son solo campos de texto»).
 *
 * - **Dónde está**, en palabras: «Arriba de todo, sobre la foto grande». La
 *   etiqueta dice qué es («Título»); esto dice cuál de los veinte títulos.
 * - **Cómo se recorta una foto** en la compu y en el celular, y de qué medida
 *   conviene subirla.
 * - **El orden de las páginas**: lo que más se cambia, primero.
 *
 * Va aparte del registro de cada página para no mezclar lo que el sitio lee
 * (`tx.t`) con lo que solo lee el panel.
 */

/** Dónde se ve cada sección, por `pagina.seccion`. */
const DONDE_SECCION: Record<string, string> = {
  // Portada, de arriba hacia abajo.
  "portada.respaldo": "Arriba de todo, en la foto grande. Sale solo si no hay ningún banner del carrusel vigente.",
  "portada.buscador": "El campo para buscar productos, debajo de la foto grande.",
  "portada.beneficios": "La franja con cuatro frases, debajo de la foto grande. También arriba del catálogo, en la computadora.",
  "portada.resenas": "El bloque de opiniones de clientes, con las estrellas.",
  "portada.ofertas": "La fila de productos en oferta.",
  "portada.categorias": "La grilla de categorías con fotos.",
  "portada.moldava": "La tarjeta grande de Moldava, la primera de la grilla de categorías.",
  "portada.destacados": "La fila de productos que más se venden.",
  "portada.corte": "La banda oscura con la foto de la seccionadora.",
  "portada.como-comprar": "Los tres pasos: elegí, pedí, retirá.",
  "portada.pagos": "Los medios de pago, con los logos de las tarjetas y las promociones de los bancos.",
  "portada.financiacion": "La banda de Banco Provincia, debajo de los medios de pago.",
  "portada.profesionales": "La banda del portal de profesionales, con la foto del fenólico.",
  "portada.historia": "La foto del galpón con «Desde 1981», casi al final.",
  "portada.marcas": "Los logos de las marcas, casi al final.",
  "portada.sucursales": "Las dos sucursales con sus botones, antes del cierre.",
  "portada.cierre": "La última banda de la portada, justo arriba del pie.",
  // El menú y el pie salen en todas las páginas.
  "menu.arriba": "La franja oscura finita, arriba de todo en todas las páginas.",
  "menu.productos": "El desplegable «Productos» del menú, con las fotos de los rubros.",
  "menu.ademas": "La columna «Y además» dentro del desplegable de productos.",
  "menu.enlaces": "Los enlaces del menú (Cortes, Moldava…) y los que se abren con «Más».",
  "menu.botones": "A la derecha del menú: buscar, cuenta y carrito.",
  "menu.telefono": "El menú que se abre con las tres rayitas, en el celular.",
  "pie.marca": "En el pie de todas las páginas, debajo del logo.",
  "pie.productos": "En el pie, la columna «Productos».",
  "pie.navegacion": "En el pie, la columna «Navegación».",
  "pie.contacto": "En el pie, la columna «Contacto».",
  "pie.abajo": "La última línea, abajo de todo de cada página.",
  // Moldava.
  "moldava.encabezado": "Arriba de todo en la página de Moldava, sobre la foto de la estantería.",
  "moldava.catalogo": "El botón para bajar el catálogo en PDF y la ventanita que pide nombre y WhatsApp.",
  "moldava.lineas": "Las tres tarjetas con foto: contramarcos, zócalos y listonería.",
  "moldava.mayorista": "La banda de venta mayorista, con el botón de WhatsApp.",
  "moldava.proceso": "La foto de las puntas de los perfiles, con los tres pasos al lado.",
  "moldava.linea": "Los productos de la línea, al final de la página.",
  // Nosotros.
  "nosotros.donde": "Las sucursales con su mapa, en la página Nosotros.",
  "nosotros.moldava": "El bloque de Moldava con su foto, en la página Nosotros.",
  // Contacto.
  "contacto.encabezado": "Arriba de todo en la página de contacto.",
  "contacto.atajos": "Las tarjetas grandes para ir directo: WhatsApp, cortes, presupuesto.",
  "contacto.formulario": "El formulario «Escribinos», abajo de los atajos.",
  // Sucursales.
  "sucursales.encabezado": "Arriba de todo en Sucursales, sobre la foto del galpón.",
  "sucursales.stock": "El aviso para mirar qué hay en cada sucursal.",
  "sucursales.listado": "Cada sucursal del listado: el botón del mapa y su foto.",
  "sucursales.ficha": "La página de cada sucursal, la que se abre al tocarla.",
  "negocio.negocio": "El nombre y los datos que salen en el pie, en Contacto y en Google.",
  // En todas las páginas.
  "avisos.flotante": "El botón verde de WhatsApp, abajo a la derecha en todas las páginas.",
  "avisos.aviso": "La ventanita que salta al entrar al sitio, si está prendida.",
  "avisos.cupon": "El aviso que sale cuando alguien está por irse sin comprar.",
  "avisos.cierre": "La franja de aviso arriba de todo cuando el local está cerrado.",
  "avisos.encabezado": "El título y la bajada de las páginas de adentro (Contacto, Cambios…).",
  // Catálogo.
  "catalogo.cabecera": "Arriba de todo en el catálogo: el título y el buscador.",
};

/** Dónde se ve un campo puntual, cuando dice más que su sección. */
const DONDE_CAMPO: Record<string, string> = {
  "portada.respaldo.etiqueta": "La palabrita naranja arriba del título grande.",
  "portada.respaldo.titulo": "El título grande, sobre la foto.",
  "portada.respaldo.bajada.parrafo": "El texto debajo del título grande.",
  "portada.respaldo.boton": "El botón naranja sobre la foto.",
  "portada.respaldo.imagen": "La foto de fondo, de lado a lado.",
  "portada.corte.titulo": "El título blanco grande de la banda oscura.",
  "portada.historia.titulo": "El título al lado de la foto del galpón.",
  "portada.cierre.titulo": "El título de la última banda, antes del pie.",
  "moldava.encabezado.titulo": "El título grande sobre la foto.",
  "moldava.encabezado.imagen": "La foto de fondo de arriba de todo.",
  "contacto.encabezado.titulo": "El título grande de arriba.",
  "sucursales.encabezado.titulo": "El título grande sobre la foto.",
  "sucursales.encabezado.imagen": "La foto de fondo de arriba de todo.",
};

/** Lo que no se ve en la página: Google, la pestaña y al compartir. */
const DONDE_BUSCADORES = "No se ve en la página: es lo que muestran Google, la pestaña del navegador y WhatsApp al compartir.";

/** Dónde se ve una sección, en palabras. Undefined si no hay nada que agregar al título. */
export function dondeDeLaSeccion(pagina: PaginaEditable, seccion: SeccionEditable): string | undefined {
  if (seccion.id === "buscadores") return DONDE_BUSCADORES;
  return DONDE_SECCION[`${pagina.id}.${seccion.id}`];
}

/** Dónde se ve un campo, si dice algo más que su sección. */
export function dondeDelCampo(campo: CampoEditable): string | undefined {
  return DONDE_CAMPO[campo.clave];
}

/** Las secciones de las páginas que más se usan, para el control de que todas digan dónde están. */
export const PAGINAS_CON_GUIA = ["portada", "menu", "pie", "moldava", "nosotros", "contacto", "sucursales", "avisos"];

/**
 * Cómo se recorta una foto: el ancho dividido el alto de la caja donde va, en
 * la compu (1280 px) y en el celular (390 px), medido en el sitio el
 * 22/12/2026. La medida recomendada sale del doble de lo que ocupa en la
 * compu, para que se vea nítida en pantallas finas.
 */
export interface Recorte {
  compu: number;
  celular: number;
  /** El ancho que ocupa en la compu, en píxeles de pantalla. */
  ancho: number;
}

const RECORTES: Record<string, Recorte> = {
  "portada.respaldo.imagen": { compu: 1280 / 533, celular: 390 / 465, ancho: 1280 },
  "portada.moldava.imagen": { compu: 603 / 384, celular: 331 / 384, ancho: 603 },
  "portada.corte.imagen": { compu: 520 / 332, celular: 331 / 200, ancho: 520 },
  "portada.profesionales.imagen": { compu: 611 / 320, celular: 331 / 220, ancho: 611 },
  "portada.historia.imagen": { compu: 583 / 480, celular: 331 / 360, ancho: 583 },
  "moldava.encabezado.imagen": { compu: 1269 / 273, celular: 379 / 274, ancho: 1269 },
  "moldava.lineas.contramarcos.imagen": { compu: 396 / 340, celular: 331 / 210, ancho: 396 },
  "moldava.lineas.zocalos.imagen": { compu: 396 / 340, celular: 331 / 210, ancho: 396 },
  "moldava.lineas.listoneria.imagen": { compu: 396 / 340, celular: 331 / 210, ancho: 396 },
  "moldava.proceso.imagen": { compu: 649 / 420, celular: 331 / 300, ancho: 649 },
  "nosotros.moldava.imagen": { compu: 537 / 320, celular: 331 / 288, ancho: 537 },
  "profesionales.encabezado.imagen": { compu: 1269 / 273, celular: 379 / 317, ancho: 1269 },
  "sucursales.encabezado.imagen": { compu: 1269 / 273, celular: 379 / 249, ancho: 1269 },
};

/** Las fotos para compartir: la medida que piden WhatsApp y las redes. */
const RECORTE_AL_COMPARTIR: Recorte = { compu: 1200 / 630, celular: 1200 / 630, ancho: 600 };

export function recorteDe(clave: string): Recorte | undefined {
  if (clave.endsWith(".compartir.imagen")) return RECORTE_AL_COMPARTIR;
  return RECORTES[clave];
}

/** «2560 × 1120 px»: la medida que conviene subir para que se vea nítida. */
export function medidaRecomendada(r: Recorte): string {
  const ancho = Math.min(2560, Math.round((r.ancho * 2) / 100) * 100);
  const alto = Math.round(ancho / r.compu / 10) * 10;
  return `${ancho} × ${alto} px`;
}

/**
 * Las páginas en el orden del índice: lo que más se cambia arriba. Lo que no
 * está en ninguna lista va en «Lo demás», en el orden del registro.
 */
export const GRUPOS_DE_PAGINAS: { titulo: string; ids: string[] }[] = [
  { titulo: "Lo que más se cambia", ids: ["portada", "menu", "pie", "contacto", "sucursales", "nosotros", "moldava", "avisos", "negocio"] },
  { titulo: "Productos y compras", ids: ["catalogo", "ficha", "corte", "stock", "carrito", "compra"] },
  { titulo: "Clientes", ids: ["profesionales", "eventos", "cuenta", "acceso", "asistente"] },
];

export function paginasAgrupadas(paginas: PaginaEditable[]): { titulo: string; paginas: PaginaEditable[] }[] {
  const porId = new Map(paginas.map((p) => [p.id, p]));
  const usadas = new Set<string>();
  const grupos = GRUPOS_DE_PAGINAS.map((g) => ({
    titulo: g.titulo,
    paginas: g.ids.flatMap((id) => {
      const p = porId.get(id);
      if (!p) return [];
      usadas.add(id);
      return [p];
    }),
  }));
  const resto = paginas.filter((p) => !usadas.has(p.id));
  if (resto.length) grupos.push({ titulo: "Lo demás", paginas: resto });
  return grupos.filter((g) => g.paginas.length > 0);
}
