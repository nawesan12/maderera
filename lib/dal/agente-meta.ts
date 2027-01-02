import "server-only";

import { cachearPublico, ETIQUETAS } from "@/lib/cache-publico";
import { listarProductosPublicos, obtenerProductoPublico, type ProductoDetalle } from "@/lib/dal/catalog";
import { ajuste, cierresParaAvisar, tienda } from "@/lib/dal/contenido";
import { placasCortablesPublicas } from "@/lib/dal/cortes-publico";
import { datosDelAsistente } from "@/app/(public)/asistente-actions";
import { armarCatalogoMeta, type ProductoParaMeta, type ResumenDelCatalogo } from "@/lib/meta/catalogo";
import { armarDocumento, type Bloque } from "@/lib/meta/documento";
import { enlacesParaElAgente } from "@/lib/meta/enlaces";
import { fechaLarga } from "@/lib/formato";
import { armarPreguntas, type DatosDelNegocio, type GrupoArmado } from "@/lib/meta/informacion";
import { combinedStockLevel } from "@/lib/stock-level";
import { NOMBRE, urlSitio } from "@/lib/seo";
import { textos } from "@/lib/sitio/textos";
import { textoDelCierre } from "@/lib/sitio/cierres";
import { telefonoLegible } from "@/lib/formato";
import { DONDE_SE_CORTA } from "@/lib/sucursales";

/**
 * Lo que sale del ERP para el agente de IA de Meta: el catálogo
 * (`/feeds/meta-catalogo.xml`), las preguntas frecuentes
 * (`/preguntas-frecuentes`, `/llms.txt`) y el documento para subirle.
 */

/** De a cuántas fichas se piden a la vez: no ahogar el pool de la base. */
const EN_PARALELO = 6;

/**
 * Todas las fichas del catálogo, a precio de público: las mismas que ve
 * quien entra sin sesión. Las usan el feed de Google y el de Meta.
 */
export async function fichasDelCatalogo(): Promise<ProductoDetalle[]> {
  const listado = await listarProductosPublicos();
  const fichas: ProductoDetalle[] = [];
  for (let i = 0; i < listado.length; i += EN_PARALELO) {
    const tanda = await Promise.all(listado.slice(i, i + EN_PARALELO).map((p) => obtenerProductoPublico(p.slug)));
    for (const p of tanda) if (p) fichas.push(p);
  }
  return fichas;
}

/** Una ficha como la toman el catálogo y el documento de Meta. */
function aProductoParaMeta(p: ProductoDetalle): ProductoParaMeta {
  return {
    slug: p.slug,
    nombre: p.name,
    descripcion: p.description,
    usos: p.usos,
    marca: p.brand,
    categoria: p.categoryName,
    rubro: p.subcategoryName,
    imagenes: p.imagenes,
    aPedido: p.aPedido,
    unidad: p.unit,
    formaDeVenta: p.formaDeVenta,
    precioMediaPct: p.precioMediaPct,
    fracciones: p.fracciones,
    variantes: p.variantes.map((v) => ({
      sku: v.sku,
      medida: v.label,
      precio: v.precio,
      disponibilidad: combinedStockLevel(v.stock.map((s) => s.nivel)),
      largoMm: v.largoMm,
      anchoMm: v.anchoMm,
      espesorMm: v.espesorMm,
    })),
  };
}

/**
 * El feed y su resumen, armados una vez y guardados con la etiqueta del
 * catálogo: un precio cambiado en el panel lo rehace. Los dos interruptores
 * van en la clave (prender la tienda no invalida el catálogo).
 */
export const catalogoParaMeta = cachearPublico(
  async (activa: boolean, stockVisible: boolean): Promise<{ xml: string; resumen: ResumenDelCatalogo }> => {
    const origen = { urlSitio: urlSitio(), nombreTienda: NOMBRE, stockVisible };
    if (!activa) return armarCatalogoMeta([], origen, { tiendaActiva: false });
    const fichas = await fichasDelCatalogo();
    return armarCatalogoMeta(
      fichas.map(aProductoParaMeta),
      origen,
      { tiendaActiva: true },
    );
  },
  ["feed-meta"],
  ETIQUETAS.catalogo,
);

/** El feed con los interruptores de hoy. */
export async function catalogoMetaDeHoy() {
  const { activa, stockVisible } = await tienda();
  return catalogoParaMeta(activa, stockVisible);
}

/**
 * La tarifa de público de la pasada y del metro de canto: la de las placas
 * (la más repetida; si hay más de una, la más baja). Con la tienda apagada y
 * sin la regla «precios_de_corte_sin_tienda», Go no las da: quedan «a
 * consultar».
 */
async function tarifas(): Promise<{ pasada: number | null; canto: number | null }> {
  try {
    const placas = await placasCortablesPublicas();
    const masRepetida = (valores: number[]) => {
      const cuenta = new Map<number, number>();
      for (const v of valores) if (v > 0) cuenta.set(v, (cuenta.get(v) ?? 0) + 1);
      return [...cuenta.entries()].sort((a, b) => b[1] - a[1] || a[0] - b[0])[0]?.[0] ?? null;
    };
    return {
      pasada: masRepetida(placas.map((p) => p.precioPorPasada)),
      canto: masRepetida(placas.map((p) => p.precioPorMetroCanto)),
    };
  } catch {
    return { pasada: null, canto: null };
  }
}

/** Los datos del negocio de hoy, como los dice el sitio. */
export async function datosDelNegocio(): Promise<DatosDelNegocio> {
  const [laTienda, sucursales, zonas, pagos, promos, cierres, numero, tarifa, tx] = await Promise.all([
    tienda(),
    datosDelAsistente("sucursales"),
    datosDelAsistente("envios"),
    datosDelAsistente("pagos"),
    datosDelAsistente("promociones"),
    cierresParaAvisar().catch(() => []),
    ajuste("whatsapp_principal"),
    tarifas(),
    textos(),
  ]);
  const plantillas = {
    durante: tx.t("avisos.cierre.durante"),
    antes: tx.t("avisos.cierre.antes"),
    unDia: tx.t("avisos.cierre.un-dia"),
    reducido: tx.t("avisos.cierre.reducido"),
    reducidoVarios: tx.t("avisos.cierre.reducido-varios"),
  };
  return {
    tiendaActiva: laTienda.activa,
    sucursales,
    cierres: cierres.filter((c) => c.fase !== "pasado").map((c) => textoDelCierre(c, plantillas)),
    whatsapp: numero ? telefonoLegible(numero) : null,
    zonas,
    pagos,
    promos,
    pasada: tarifa.pasada,
    canto: tarifa.canto,
    dondeSeCorta: DONDE_SE_CORTA.frase,
  };
}

/** Las preguntas frecuentes respondidas con lo de hoy y lo editado. */
export async function preguntasFrecuentes(): Promise<{ grupos: GrupoArmado[]; datos: DatosDelNegocio }> {
  const [datos, tx] = await Promise.all([datosDelNegocio(), textos()]);
  return { grupos: armarPreguntas(datos, tx), datos };
}

/**
 * El documento para subirle al agente, con lo de hoy. Con la tienda apagada
 * no se recorre el catálogo: los precios no se publican.
 */
export async function documentoParaElAgente(): Promise<Bloque[]> {
  const [{ grupos, datos }, { stockVisible }] = await Promise.all([preguntasFrecuentes(), tienda()]);
  const productos = datos.tiendaActiva ? (await fichasDelCatalogo()).map(aProductoParaMeta) : [];
  const sitio = urlSitio();
  return armarDocumento({
    nombre: NOMBRE,
    fecha: fechaLarga.format(new Date()),
    sitio,
    datos,
    grupos,
    enlaces: enlacesParaElAgente(sitio, datos.tiendaActiva),
    productos,
    stockVisible,
  });
}
