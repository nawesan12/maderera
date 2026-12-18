import { cache } from "react";
import "server-only";

import {
  cachearPublico,
  ETIQUETAS,
  etiquetaDeListado,
  etiquetaDeProducto,
} from "@/lib/cache-publico";
import { normalizarBusqueda } from "@/lib/busqueda";
import { api, apiInterna, apiPublica, apiPublicaDelVisitante, datos } from "@/lib/api/servidor";
import { listaVigente } from "@/lib/dal/precios-sesion";
import type { StockLevel } from "@/lib/stock-level";
import { etiquetaPublica, type ValoresDeVariante } from "@/lib/catalogo/atributos";

/**
 * El catálogo público.
 *
 * **La lógica vive en la API de Go** (backend/internal/catalogo): el precio
 * por lista con su respaldo a la general y el factor de las listas derivadas,
 * la oferta de la variante más barata, el stock combinado de las sucursales y
 * el orden. Acá quedan los nombres y tipos que usan las páginas, y la caché
 * de Next.
 *
 * Dos reglas que no se aflojan:
 *
 * - **Lo que se guarda en la caché compartida se pide sin la sesión**
 *   (`apiPublica`, `publico=true`): a precio de público, igual para todos. Un
 *   precio de lista propia ahí se le serviría a cualquiera.
 * - Lo que depende de quién mira (`listarProductos`, los precios por variante,
 *   los complementos del carrito) se pide con la cookie y no se cachea entre
 *   personas.
 *
 * Las respuestas de Go tienen exactamente estas formas: se compararon campo
 * por campo con la implementación anterior en TypeScript (143 casos, con
 * ofertas vencidas y vigentes y una lista derivada) antes de reemplazarla.
 */

export interface ProductoListado {
  id: string;
  slug: string;
  name: string;
  description: string;
  subcategory: string | null;
  /** Slug del rubro, para poder enlazar al filtro desde la tarjeta. */
  subcategorySlug: string | null;
  subcategoryName: string | null;
  brand: string | null;
  unit: string;
  /** Con qué alícuota se factura. La vitrina la necesita para desagregar bien. */
  alicuotaIva: string;
  /** Se fabrica a pedido: la ficha lo dice en vez de mostrarlo como agotado. */
  aPedido: boolean;
  /** Cómo se vende la placa: entera, entera o media, por m². */
  formaDeVenta: "entera" | "entera_o_media" | "metro_cuadrado";
  /** Precio de la media placa, en % de la entera. */
  precioMediaPct: number;
  featured: boolean;
  categorySlug: string;
  categoryName: string;
  image: string | null;
  /** Precio más bajo entre las variantes, para el "desde $…". */
  precioDesde: string | null;
  /** Precio anterior, si el producto está en oferta. */
  precioAnterior: string | null;
  /** Descuento en porcentaje, ya redondeado. */
  descuento: number | null;
  labels: string[];
  /**
   * La medida de un producto que tiene una sola. «Agregar» de la tarjeta la
   * manda: sin ella el renglón entraba al carrito sin precio, «a cotizar».
   */
  varianteUnica: string | null;
  /** El nivel en cada sucursal activa, en el orden de `branches`. */
  stock: StockDeSucursal[];
  /** La de antes, por el slug; lo nuevo lee `stock`. */
  stockCentral: StockLevel;
  /** La de antes, por el slug; lo nuevo lee `stock`. */
  stockAserradero: StockLevel;
  hayStock: boolean;
}

/** El stock de una sucursal activa, como lo manda Go. */
export interface StockDeSucursal {
  /** El slug de `branches`. */
  sucursal: string;
  nombre: string;
  nivel: StockLevel;
}

export type OrdenCatalogo = "relevancia" | "precio-asc" | "precio-desc" | "nombre";

export interface FiltrosCatalogo {
  categoria?: string;
  /** El rubro dentro de la categoría, por slug. */
  subcategoria?: string;
  busqueda?: string;
  /** Todos, con stock en alguna, o el slug de una sucursal. */
  stock?: "todos" | "en-stock" | (string & {});
  orden?: OrdenCatalogo;
  /** Solo los que están en oferta. */
  soloOfertas?: boolean;
  /** Solo los de una marca (la sección de Moldava). */
  marca?: string;
  /** Un conjunto puntual de productos, por id (los sugeridos). */
  ids?: string[];
  /** Los primeros N del listado ya ordenado: quien muestra seis no pide dos mil. */
  limite?: number;
  /** Sin foto ni descripción: para quien solo cuenta o muestra disponibilidad. */
  sinFotos?: boolean;
}

export interface VarianteDetalle {
  id: string;
  sku: string;
  label: string;
  material: string | null;
  color: string | null;
  terminacion: string | null;
  calidad: string | null;
  largoMm: number | null;
  anchoMm: number | null;
  /** Con decimales: 12,5 (00490). */
  espesorMm: number | null;
  /** El valor del atributo libre del producto: «1 litro». */
  valorLibre: string | null;
  precio: string | null;
  /** El de antes de la oferta vigente, para tacharlo; null sin oferta. */
  precioAnterior: string | null;
  /** El nivel en cada sucursal activa, en el orden de `branches`. */
  stock: StockDeSucursal[];
  /** La de antes, por el slug; lo nuevo lee `stock`. */
  stockCentral: StockLevel;
  /** La de antes, por el slug; lo nuevo lee `stock`. */
  stockAserradero: StockLevel;
  /**
   * Cuántas unidades quedan entre las dos sucursales. La ficha lo muestra
   * solo cuando el nivel es bajo, como promoción.
   */
  disponibles: number;
}

export interface ProductoDetalle {
  /** Las fracciones que vende además de la entera («1/2», «1/3»…). */
  fracciones?: string[] | null;
  id: string;
  slug: string;
  name: string;
  description: string;
  subcategory: string | null;
  subcategorySlug: string | null;
  subcategoryName: string | null;
  brand: string | null;
  unit: string;
  alicuotaIva: string;
  aPedido: boolean;
  formaDeVenta: "entera" | "entera_o_media" | "metro_cuadrado";
  precioMediaPct: number;
  featured: boolean;
  categorySlug: string;
  categoryName: string;
  imagenes: string[];
  /** Por id de medida, la posición de su foto en `imagenes` (migración 00186). */
  fotoDeMedida?: Record<string, number>;
  variantes: VarianteDetalle[];
  /**
   * Qué distingue a las variantes (00490): el selector de la ficha elige por
   * cada uno («Medida», «Espesor», «Color») en vez de una lista de etiquetas.
   */
  atributos: string[];
  /** El nombre del atributo libre: «Presentación». */
  atributoLibre: string | null;
  /** Para qué sirve y cómo se cuida, con el formato de `lib/markdown.ts`. */
  usos: string | null;
  cuidados: string | null;
  /** Los documentos públicos del producto y de su categoría. */
  documentos: DocumentoDeFicha[];
  /** Cuántos hay reservados a profesionales: de esos va solo el número. */
  documentosReservados: number;
  /** Los ids de esos reservados, sin título (los baja el profesional). */
  reservados: string[];
}

export interface DocumentoDeFicha {
  id: string;
  titulo: string;
  descripcion: string | null;
  url: string;
  formato: string;
  tamanoBytes: number | null;
}

export interface PaginaDeCatalogo {
  productos: ProductoListado[];
  total: number;
  hayMas: boolean;
  topeAlcanzado: boolean;
}

export interface Sugeridos {
  /** Lo que hace falta para usar el producto: los clavos del machimbre. */
  complementarios: ProductoListado[];
  /** La alternativa, cuando lo que se está mirando no convence o no hay stock. */
  similares: ProductoListado[];
  /** `true` cuando los similares salieron de la categoría y no de una carga. */
  similaresPorCategoria: boolean;
}

/** Cuántos productos entran en una página del catálogo (el de Go: PorPagina). */
export const POR_PAGINA = 24;

/** El año de fundación vive en `lib/empresa.ts`; se reexporta por los que ya lo importaban de acá. */
export { ANIO_FUNDACION } from "@/lib/empresa";

/** Los filtros como parámetros de la API. */
function consulta(filtros: FiltrosCatalogo) {
  return {
    categoria: filtros.categoria,
    subcategoria: filtros.subcategoria,
    busqueda: filtros.busqueda ? normalizarBusqueda(filtros.busqueda) : undefined,
    stock: filtros.stock,
    orden: filtros.orden,
    soloOfertas: filtros.soloOfertas,
    marca: filtros.marca,
    ids: filtros.ids?.join(","),
    limite: filtros.limite,
    sinFotos: filtros.sinFotos,
  };
}

/*
 * **Qué se cachea y con qué etiqueta** (tanda T8).
 *
 * Cada listado lleva `catalogo` —lo que invalidan las acciones del panel— y
 * la etiqueta de su categoría, o la de «todo». La ficha lleva la de su
 * producto. Así el aviso del stock que manda Go (la migración 00169) rearma
 * solo el listado y la ficha de lo que se vendió, y no el catálogo entero.
 *
 * **La búsqueda libre no se cachea.** Cada texto distinto era una entrada
 * nueva, para siempre y sin tope: un bot que prueba palabras llenaba la
 * caché. Con las claves de Go (filtrar y ordenar sin armar tarjetas) buscar
 * es barato, y Go le pone tope por IP; por eso va con la IP de quien busca.
 */
const etiquetasDeListado = (filtros: FiltrosCatalogo) => [
  ETIQUETAS.catalogo,
  etiquetaDeListado(filtros.categoria),
];

/** Los mismos filtros con la búsqueda canónica. */
function claveDeFiltros(filtros: FiltrosCatalogo): FiltrosCatalogo {
  return filtros.busqueda ? { ...filtros, busqueda: normalizarBusqueda(filtros.busqueda) } : filtros;
}

const hayBusqueda = (filtros: FiltrosCatalogo) => Boolean(filtros.busqueda && normalizarBusqueda(filtros.busqueda));

/** Categorías con la cantidad real de productos activos. */
export const listarCategorias = cache(
  cachearPublico(
    async () => datos(await apiPublica.GET("/api/v1/catalogo/categorias")),
    ["categorias"],
    ETIQUETAS.catalogo,
  ),
);

/** Las marcas del catálogo, o las de una categoría. */
export const marcasDelCatalogo = cache(
  cachearPublico(
    async (categoria?: string) =>
      datos(await apiPublica.GET("/api/v1/catalogo/marcas", { params: { query: { categoria } } })),
    ["marcas"],
    ETIQUETAS.catalogo,
  ),
);

/** Los rubros de una categoría que tienen algo cargado. */
export const rubrosDeCategoria = cache(
  cachearPublico(
    async (categoria: string) =>
      datos(await apiPublica.GET("/api/v1/catalogo/rubros", { params: { query: { categoria } } })),
    ["subcategorias"],
    ETIQUETAS.catalogo,
  ),
);

async function productosPublicosSinCache(filtros: FiltrosCatalogo, cliente = apiPublica): Promise<ProductoListado[]> {
  return datos(
    await cliente.GET("/api/v1/catalogo/productos", {
      params: { query: { ...consulta(filtros), publico: true } },
    }),
  ) as ProductoListado[];
}

const productosPublicosCacheados = cachearPublico(
  (filtros: FiltrosCatalogo) => productosPublicosSinCache(filtros),
  ["catalogo", "productos"],
  etiquetasDeListado,
);

/**
 * El catálogo **sin preguntar quién mira**, siempre a precio de público. Es lo
 * que deja servir la portada y el catálogo desde la caché; el precio del
 * profesional llega aparte, en `lib/dal/visitante.ts`.
 */
export async function listarProductosPublicos(filtros: FiltrosCatalogo = {}): Promise<ProductoListado[]> {
  if (filtros.ids && filtros.ids.length === 0) return [];
  if (hayBusqueda(filtros)) return productosPublicosSinCache(filtros, await apiPublicaDelVisitante());
  return productosPublicosCacheados(claveDeFiltros(filtros));
}

/*
 * La caché **por lista**, como la tenía el TS: la clave es la lista y su
 * factor, no la persona, así que todos los profesionales con la misma lista
 * comparten el resultado, y la invalida la misma etiqueta que las escrituras
 * del catálogo. El factor va en la clave: si cambia el porcentaje de una lista
 * derivada, lo viejo deja de servirse. Sin esto, cada carga del catálogo de un
 * profesional armaba los 2000 productos de nuevo.
 */
async function productosPorListaSinCache(filtros: FiltrosCatalogo, lista: string): Promise<ProductoListado[]> {
  return datos(
    await apiInterna.GET("/api/v1/catalogo/productos", { params: { query: { ...consulta(filtros), lista } } }),
  ) as ProductoListado[];
}

const productosPorListaCacheados = cachearPublico(
  (filtros: FiltrosCatalogo, lista: string, _factor: number) => productosPorListaSinCache(filtros, lista),
  ["catalogo", "productos-por-lista"],
  etiquetasDeListado,
);

/** El catálogo a la lista de quien mira. */
export async function listarProductos(filtros: FiltrosCatalogo = {}): Promise<ProductoListado[]> {
  if (filtros.ids && filtros.ids.length === 0) return [];
  const lista = await listaVigente();
  if (!lista.esDiferenciada || !lista.id) return listarProductosPublicos(filtros);
  if (hayBusqueda(filtros)) return productosPorListaSinCache(filtros, lista.id);
  return productosPorListaCacheados(claveDeFiltros(filtros), lista.id, lista.factorDerivado);
}

export interface ResumenDeCatalogo {
  cantidad: number;
  /** El menor precio positivo. Null con la tienda apagada o sin precios. */
  desde: number | null;
  /** La primera foto en el orden del listado. */
  imagen: string | null;
}

/**
 * Cuántos son, desde cuánto y una foto, sin armar el listado: lo que piden el
 * metadata de una categoría y su imagen para compartir. Antes cada uno se
 * bajaba la categoría entera para contarla.
 */
export const resumenPublico = cachearPublico(
  async (filtros: FiltrosCatalogo): Promise<ResumenDeCatalogo> =>
    datos(
      await apiPublica.GET("/api/v1/catalogo/productos/resumen", {
        params: { query: { ...consulta(filtros), publico: true } },
      }),
    ),
  ["catalogo", "resumen"],
  etiquetasDeListado,
);

/** El resumen a la lista de quien mira (el factor va en la clave, como el listado). */
const resumenPorLista = cachearPublico(
  async (filtros: FiltrosCatalogo, lista: string, _factor: number): Promise<ResumenDeCatalogo> =>
    datos(
      await apiInterna.GET("/api/v1/catalogo/productos/resumen", {
        params: { query: { ...consulta(filtros), lista } },
      }),
    ),
  ["catalogo", "resumen-por-lista"],
  etiquetasDeListado,
);

/**
 * Cuántos productos en oferta hay para quien mira, memoizado: el catálogo arma
 * el panel de filtros dos veces (el cajón del teléfono y la columna del
 * escritorio) y las dos lo piden. Antes se bajaba el listado de ofertas
 * entero para hacerle `.length`.
 */
export const cantidadDeOfertas = cache(async (): Promise<number> => {
  const lista = await listaVigente();
  const r =
    lista.esDiferenciada && lista.id
      ? await resumenPorLista({ soloOfertas: true }, lista.id, lista.factorDerivado)
      : await resumenPublico({ soloOfertas: true });
  return r.cantidad;
});

/**
 * Una página del catálogo a precio de público, con el total para decir «viste
 * N de M». El recorte y el tope (5 páginas, que evita ?pagina=9999) los hace Go.
 */
async function paginaSinCache(filtros: FiltrosCatalogo, pagina: number, cliente = apiPublica): Promise<PaginaDeCatalogo> {
  if (filtros.ids && filtros.ids.length === 0) {
    return { productos: [], total: 0, hayMas: false, topeAlcanzado: false };
  }
  return datos(
    await cliente.GET("/api/v1/catalogo/productos/pagina", {
      params: { query: { ...consulta(filtros), pagina: Math.max(1, Math.floor(pagina) || 1), publico: true } },
    }),
  ) as PaginaDeCatalogo;
}

const paginaCacheada = cachearPublico(
  (filtros: FiltrosCatalogo, pagina: number) => paginaSinCache(filtros, pagina),
  ["catalogo", "pagina"],
  etiquetasDeListado,
);

export async function paginaDeProductosPublica(filtros: FiltrosCatalogo = {}, pagina = 1): Promise<PaginaDeCatalogo> {
  if (hayBusqueda(filtros)) return paginaSinCache(filtros, pagina, await apiPublicaDelVisitante());
  return paginaCacheada(claveDeFiltros(filtros), pagina);
}

/**
 * La ficha **a precio de público**, la misma para todo el que entre (el precio
 * de la lista propia lo corrige `preciosDeFicha`). Null si no existe o está
 * dada de baja. Memoizada por pedido: la página y su `generateMetadata` piden
 * la misma.
 */
const fichaCacheada = cachearPublico(
  async (slug: string): Promise<ProductoDetalle | null> => {
    const r = await apiPublica.GET("/api/v1/catalogo/productos/{slug}", {
      params: { path: { slug }, query: { publico: true } },
    });
    if (r.response.status === 404) return null;
    return datos(r) as ProductoDetalle;
  },
  // «v2»: la ficha sumó usos, cuidados y documentos (9/11/2026). Con la
  // clave de antes, una entrada guardada por la versión anterior volvía sin
  // esos campos y tiraba la página.
  ["catalogo", "producto", "v2"],
  (slug) => [ETIQUETAS.catalogo, etiquetaDeProducto(slug)],
);

export const obtenerProductoPublico = cache(async (slug: string): Promise<ProductoDetalle | null> => {
  const p = await fichaCacheada(slug);
  if (!p) return null;
  const atributos = p.atributos ?? [];
  return {
    ...p,
    atributos,
    atributoLibre: p.atributoLibre ?? null,
    // El cliente ve las medidas en metros (8/12/2026): la etiqueta que
    // guarda el panel está en mm. Así llega en metros al selector, a la
    // ficha técnica, al carrito y al marcado para Google.
    variantes: p.variantes.map((v) => ({
      ...v,
      valorLibre: v.valorLibre ?? null,
      label: etiquetaPublica(v.label, atributos, valoresDeDetalle(v)),
    })),
    usos: p.usos ?? null,
    cuidados: p.cuidados ?? null,
    documentos: p.documentos ?? [],
    documentosReservados: p.documentosReservados ?? 0,
    reservados: p.reservados ?? [],
  };
});

/** Los atributos de una variante de la ficha pública. */
export function valoresDeDetalle(v: VarianteDetalle): ValoresDeVariante {
  return {
    largoMm: v.largoMm,
    anchoMm: v.anchoMm,
    espesorMm: v.espesorMm,
    material: v.material,
    color: v.color,
    terminacion: v.terminacion,
    calidad: v.calidad,
    libre: v.valorLibre,
  };
}

/**
 * Qué precio tiene cada variante para la lista de quien pide. Vacío para la
 * lista general: no hay nada que corregir.
 */
export async function preciosPropiosPorVariante(): Promise<Record<string, string>> {
  const lista = await listaVigente();
  if (!lista.esDiferenciada || !lista.id) return {};
  return preciosPorListaCacheados(lista.id, lista.factorDerivado);
}

/** Por lista, como el listado. */
const preciosPorListaCacheados = cachearPublico(
  async (lista: string, _factor: number): Promise<Record<string, string>> =>
    datos(await apiInterna.GET("/api/v1/catalogo/precios-por-variante", { params: { query: { lista } } })),
  ["catalogo", "precios-por-lista"],
  ETIQUETAS.catalogo,
);

/** Un escalón del descuento por cantidad de una medida: desde cuánto y cuánto. */
export interface TramoDeVolumen {
  desde: number;
  porcentaje: number;
}

/**
 * Los tramos del descuento por cantidad de la lista de quien mira, por id de
 * variante (17/12/2026): la ficha le dice al profesional «−5 % llevando 10 o
 * más» antes de agregar. Los calcula Go con la regla del carrito
 * (backend/internal/checkout/volumen.go). Vacío para el público.
 */
export async function escalasPropiasPorVariante(): Promise<Record<string, TramoDeVolumen[]>> {
  const lista = await listaVigente();
  if (!lista.esDiferenciada || !lista.id) return {};
  return escalasPorListaCacheadas(lista.id);
}

/** Por lista; se invalidan con el catálogo, que es lo que tocan las escalas al guardarse. */
const escalasPorListaCacheadas = cachearPublico(
  async (lista: string): Promise<Record<string, TramoDeVolumen[]>> =>
    datos(await apiInterna.GET("/api/v1/interno/escalas-de-volumen", { params: { query: { lista } } })),
  ["catalogo", "escalas-por-lista"],
  ETIQUETAS.catalogo,
);

/**
 * Los sugeridos de una ficha: los que cargó el vendedor, y si no cargó
 * similares, otros de la categoría. A precio de público, como la ficha.
 */
const sugeridosCacheados = cachearPublico(
  async (productId: string, categorySlug: string, excluirSlug: string, limite: number): Promise<Sugeridos> =>
    datos(
      await apiPublica.GET("/api/v1/catalogo/productos/{id}/sugeridos", {
        params: { path: { id: productId }, query: { categoria: categorySlug, excluir: excluirSlug, limite } },
      }),
    ) as Sugeridos,
  ["catalogo", "sugeridos"],
  ETIQUETAS.catalogo,
);

export function productosSugeridos(productId: string, categorySlug: string, excluirSlug: string, limite = 4): Promise<Sugeridos> {
  return sugeridosCacheados(productId, categorySlug, excluirSlug, limite);
}

/** Complementos de lo que ya está en el carrito, con stock, a la lista de quien mira. */
export async function complementosDelCarrito(variantIds: string[], limite = 4): Promise<ProductoListado[]> {
  const variantes = variantIds.filter(Boolean);
  if (variantes.length === 0) return [];
  return datos(
    await (await api()).POST("/api/v1/catalogo/complementos", { body: { variantes, limite } }),
  ) as ProductoListado[];
}

/** Los números que la página «Nosotros» muestra en grande, contados en la base. */
export const numerosDeLaEmpresa = cache(
  cachearPublico(
    async () => datos(await apiPublica.GET("/api/v1/catalogo/numeros")),
    ["numeros-de-la-empresa"],
    ETIQUETAS.catalogo,
  ),
);

/** Todo lo que la portada necesita, en una sola pasada y a precio de público. */
export const datosDePortada = cachearPublico(
  async () => {
    const p = datos(await apiPublica.GET("/api/v1/catalogo/portada"));
    return {
      ...p,
      ofertas: p.ofertas as ProductoListado[],
      destacados: p.destacados as ProductoListado[],
    };
  },
  ["portada"],
  // Muestra ofertas y destacados con stock: una venta la cambia.
  [ETIQUETAS.catalogo, etiquetaDeListado()],
);
