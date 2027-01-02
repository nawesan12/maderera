/**
 * El catálogo para Meta (Commerce Manager), que es de donde el agente de IA
 * de WhatsApp (Meta Business Agent) saca los productos y los precios.
 *
 * Es un RSS con los campos de Google Merchant (`g:`), que Meta lee igual
 * (developers.facebook.com/docs/marketing-api/catalog/reference: «Use the g:
 * prefix for attributes in the Google Merchant Center namespace»). Sale de
 * `/feeds/meta-catalogo.xml` y Commerce Manager lo vuelve a leer solo, como
 * feed programado (una vez por hora como mucho).
 *
 * **Diferencias con el de Google (`lib/merchant.ts`), a propósito:**
 * - **Las fracciones de placa van como artículos propios** del mismo grupo
 *   (`item_group_id`), con su precio: media, tercio, cuarto… con el 25 % sobre
 *   lo proporcional (`precioDeFraccion`, la misma cuenta del carrito y del
 *   mostrador). Sin esto el agente cotizaría media placa como la mitad.
 * - **Sin foto no queda afuera**: Meta exige imagen, y va la tarjeta que
 *   arma `/og/producto/<slug>` (nombre, rubro y precio). El panel la cuenta
 *   como «sin foto» para que se cargue una de verdad.
 * - **Las fotos van en JPEG**: Meta pide JPEG o PNG de 500 × 500 o más, y las
 *   del sitio son WebP. `/feeds/meta-foto` las pasa a un cuadrado de 1080.
 * - **La descripción está escrita para una IA**: medidas, espesor, marca,
 *   rubro, para qué sirve y cómo se vende, en texto plano (Meta no acepta
 *   enlaces ni formato en la descripción; tope, 9.999 letras).
 *
 * Lo que queda afuera: las medidas sin precio. Con la tienda apagada el sitio
 * no muestra precios (la API de Go no los da) y el feed sale vacío, con el
 * motivo dicho: Meta no acepta un producto sin precio.
 */

import type { StockLevel } from "@/lib/stock-level";
import { escaparXml } from "@/lib/merchant";
import { DONDE_SE_CORTA } from "@/lib/sucursales";
import { enlaceDeMedida } from "@/lib/catalogo/enlace-de-medida";
import {
  fraccionesQueVende,
  precioDeFraccion,
  type FraccionQueSeVende,
} from "@/lib/ventas/forma-de-venta";

export interface VarianteParaMeta {
  sku: string;
  medida: string;
  precio: string | null;
  disponibilidad: StockLevel;
  largoMm?: number | null;
  anchoMm?: number | null;
  espesorMm?: number | null;
}

export interface ProductoParaMeta {
  slug: string;
  nombre: string;
  descripcion: string;
  usos?: string | null;
  marca: string | null;
  categoria: string;
  rubro: string | null;
  imagenes: string[];
  aPedido: boolean;
  unidad: string;
  formaDeVenta: "entera" | "entera_o_media" | "metro_cuadrado";
  precioMediaPct: number;
  fracciones?: string[] | null;
  variantes: VarianteParaMeta[];
}

export interface OrigenDelCatalogo {
  urlSitio: string;
  nombreTienda: string;
  /** Si el sitio muestra la disponibilidad (ajuste «stock_visible»). */
  stockVisible: boolean;
}

/** Lo que el panel muestra del feed: cuántos salen y qué falta arreglar. */
export interface ResumenDelCatalogo {
  articulos: number;
  productos: number;
  /** De los artículos, cuántos son fracciones de placa. */
  fracciones: number;
  tiendaApagada: boolean;
  /** Salen con la tarjeta generada en vez de una foto. */
  sinFoto: { slug: string; nombre: string }[];
  /** Medidas que no salen porque no tienen precio. */
  sinPrecio: { slug: string; nombre: string; medidas: string[] }[];
  generado: string;
}

export const NOMBRE_DE_FRACCION: Record<FraccionQueSeVende, string> = {
  "1/2": "Media placa",
  "1/3": "Un tercio de placa",
  "2/3": "Dos tercios de placa",
  "1/4": "Un cuarto de placa",
  "3/4": "Tres cuartos de placa",
};

export const PARTE_DE_FRACCION: Record<FraccionQueSeVende, number> = { "1/2": 0.5, "1/3": 1 / 3, "2/3": 2 / 3, "1/4": 0.25, "3/4": 0.75 };

/** La clave de la fracción en el id del artículo: «1/2» es «1-2». */
const enId = (f: FraccionQueSeVende) => f.replace("/", "-");

function absoluta(origen: OrigenDelCatalogo, ruta: string): string {
  if (/^https?:\/\//.test(ruta)) return ruta;
  return `${origen.urlSitio}${ruta.startsWith("/") ? ruta : `/${ruta}`}`;
}

/**
 * La foto que acepta Meta: una JPEG o PNG va tal cual; una subida en WebP
 * pasa por `/feeds/meta-foto`; sin foto, la tarjeta del producto.
 */
export function imagenParaMeta(origen: OrigenDelCatalogo, slug: string, ruta: string | undefined): string {
  if (!ruta) return absoluta(origen, `/og/producto/${encodeURIComponent(slug)}`);
  if (/\.(jpe?g|png)(\?|$)/i.test(ruta)) return absoluta(origen, ruta);
  return absoluta(origen, `/feeds/meta-foto?src=${encodeURIComponent(ruta)}`);
}

/** Markdown de la ficha (`lib/markdown.ts`) a texto plano, sin enlaces. */
export function sinFormato(texto: string): string {
  return texto
    .replace(/\[([^\]]+)\]\([^)]*\)/g, "$1")
    .replace(/https?:\/\/\S+/g, "")
    .replace(/^#+\s*/gm, "")
    .replace(/^\s*[-*]\s+/gm, "")
    .replace(/\*\*|__|\*|_/g, "")
    .replace(/[ \t]+/g, " ")
    .replace(/\s*\n\s*/g, " ")
    .trim();
}

const mm = (n: number) => new Intl.NumberFormat("es-AR", { maximumFractionDigits: 1, useGrouping: false }).format(n);

/** «2750 × 1830 mm, 18 mm de espesor», o null sin medidas. */
export function medidasDichas(v: Pick<VarianteParaMeta, "largoMm" | "anchoMm" | "espesorMm">): string | null {
  const partes: string[] = [];
  if (v.largoMm && v.anchoMm) partes.push(`${mm(v.largoMm)} × ${mm(v.anchoMm)} mm`);
  else if (v.largoMm) partes.push(`${mm(v.largoMm)} mm de largo`);
  if (v.espesorMm) partes.push(`${mm(v.espesorMm)} mm de espesor`);
  return partes.length ? partes.join(", ") : null;
}

/**
 * Lo que se vende por metro lo dice el título: «Machimbre Pino 1/2" x 4"
 * · $ 18.700» se leía como el precio de una tabla, y el agente de WhatsApp
 * lo repetía así (clientes del sitio, 2/1/2027).
 */
const POR_UNIDAD: Record<string, string> = { metro_cuadrado: "por m²", metro_lineal: "por metro" };

function titulo(nombre: string, medida: string, fraccion: string | null, unidad = ""): string {
  const base = medida && !nombre.includes(medida) ? `${nombre} ${medida}` : nombre;
  const conParte = fraccion ? `${base} — ${fraccion}` : base;
  const t = POR_UNIDAD[unidad] ? `${conParte} (${POR_UNIDAD[unidad]})` : conParte;
  return t.length > 200 ? `${t.slice(0, 199)}…` : t;
}

/** Meta pide «in stock» u «out of stock» (con espacio, no como Google). */
function disponibilidad(nivel: StockLevel, producto: ProductoParaMeta, origen: OrigenDelCatalogo): string {
  // Con el stock escondido en el sitio, el número no está cargado: decir
  // «sin stock» en todo sería falso. Se confirma al consultar.
  if (!origen.stockVisible) return "in stock";
  if (nivel !== "sin-stock") return "in stock";
  return producto.aPedido ? "in stock" : "out of stock";
}

function descripcion(
  producto: ProductoParaMeta,
  v: VarianteParaMeta,
  fraccion: FraccionQueSeVende | null,
  vende: FraccionQueSeVende[],
  origen: OrigenDelCatalogo,
): string {
  const rubro = [producto.categoria, producto.rubro].filter(Boolean).join(" › ");
  const medidas = medidasDichas(v);
  const frases = [
    `${producto.nombre}${v.medida && !producto.nombre.includes(v.medida) ? ` ${v.medida}` : ""}.`,
    fraccion
      ? `${NOMBRE_DE_FRACCION[fraccion]}: se corta de una placa entera${medidas ? ` de ${medidas}` : ""} y se cobra la parte más un 25 %, nunca más que la entera.`
      : medidas
        ? `Medidas: ${medidas}.`
        : null,
    producto.marca ? `Marca ${producto.marca}.` : null,
    rubro ? `Categoría: ${rubro}.` : null,
    sinFormato(producto.descripcion) || null,
    producto.usos ? `Usos: ${sinFormato(producto.usos).replace(/[^.!?]$/, "$&.")}` : null,
    vende.length && !fraccion
      ? `Se vende entera o en partes (${vende.map((f) => NOMBRE_DE_FRACCION[f].toLowerCase()).join(", ")}), con un 25 % sobre lo proporcional.`
      : null,
    producto.unidad === "placa" ? `Se corta a medida, con canto, ${DONDE_SE_CORTA.frase}.` : null,
    POR_UNIDAD[producto.unidad]
      ? `Precio final ${POR_UNIDAD[producto.unidad]}, con IVA incluido, lista general.`
      : "Precio final con IVA incluido, lista general.",
    !origen.stockVisible
      ? "Disponibilidad a confirmar al consultar."
      : producto.aPedido && v.disponibilidad === "sin-stock"
        ? "Se trae a pedido."
        : null,
    `${origen.nombreTienda}, Mar del Plata.`,
  ];
  const texto = frases.filter(Boolean).join(" ").replace(/\.\./g, ".");
  return texto.length > 9999 ? `${texto.slice(0, 9998)}…` : texto;
}

/** Los artículos de Meta y el resumen para el panel. */
export function armarCatalogoMeta(
  productos: ProductoParaMeta[],
  origen: OrigenDelCatalogo,
  opciones: { tiendaActiva: boolean; hoy?: Date } = { tiendaActiva: true },
): { xml: string; resumen: ResumenDelCatalogo } {
  const hoy = opciones.hoy ?? new Date();
  const items: string[] = [];
  const resumen: ResumenDelCatalogo = {
    articulos: 0,
    productos: 0,
    fracciones: 0,
    tiendaApagada: !opciones.tiendaActiva,
    sinFoto: [],
    sinPrecio: [],
    generado: hoy.toISOString(),
  };

  for (const producto of opciones.tiendaActiva ? productos : []) {
    const conPrecio = producto.variantes.filter((v) => v.precio !== null && Number(v.precio) > 0);
    const sinPrecio = producto.variantes.filter((v) => !conPrecio.includes(v));
    if (sinPrecio.length) {
      resumen.sinPrecio.push({ slug: producto.slug, nombre: producto.nombre, medidas: sinPrecio.map((v) => v.medida) });
    }
    if (conPrecio.length === 0) continue;

    const vende =
      producto.unidad === "placa" && producto.formaDeVenta === "entera_o_media"
        ? fraccionesQueVende(producto.fracciones)
        : [];
    const enGrupo = conPrecio.length > 1 || vende.length > 0;
    const foto = producto.imagenes[0];
    if (!foto) resumen.sinFoto.push({ slug: producto.slug, nombre: producto.nombre });
    const imagen = imagenParaMeta(origen, producto.slug, foto);
    const extras = producto.imagenes.slice(1, 11).map((i) => imagenParaMeta(origen, producto.slug, i));
    const tipo = [producto.categoria, producto.rubro].filter(Boolean).join(" > ");
    resumen.productos++;

    for (const v of conPrecio) {
      const entera = Number(v.precio);
      for (const fraccion of [null, ...vende] as (FraccionQueSeVende | null)[]) {
        const precio = fraccion ? precioDeFraccion(entera, PARTE_DE_FRACCION[fraccion], producto.precioMediaPct) : entera;
        const campos: [string, string][] = [
          ["g:id", fraccion ? `${v.sku}-${enId(fraccion)}` : v.sku],
          ["g:title", titulo(producto.nombre, v.medida, fraccion ? NOMBRE_DE_FRACCION[fraccion] : null, producto.unidad)],
          ["g:description", descripcion(producto, v, fraccion, vende, origen)],
          ["g:availability", disponibilidad(v.disponibilidad, producto, origen)],
          ["g:condition", "new"],
          ["g:price", `${precio.toFixed(2)} ARS`],
          // Con la medida y la parte elegidas en la ficha: todos llevaban a
          // la entera de la primera medida, a otro precio (clientes, 2/1).
          ["g:link", absoluta(origen, enlaceDeMedida(producto.slug, enGrupo ? v.sku : null, fraccion))],
          ["g:image_link", imagen],
          ...extras.map((i): [string, string] => ["g:additional_image_link", i]),
          ["g:brand", producto.marca || origen.nombreTienda],
          ...(enGrupo
            ? ([
                ["g:item_group_id", producto.slug],
                // Todas las del grupo llevan los mismos campos de variante
                // (Meta lo exige): la medida y, si se vende en partes, cuál.
                ["g:size", v.medida || "Única"],
                ...(vende.length
                  ? [["g:additional_variant_attribute", `Presentación:${fraccion ? NOMBRE_DE_FRACCION[fraccion] : "Placa entera"}`]]
                  : []),
              ] as [string, string][])
            : []),
          ["g:product_type", tipo],
          ["g:custom_label_0", producto.categoria],
          ...(producto.rubro ? ([["g:custom_label_1", producto.rubro]] as [string, string][]) : []),
          ["g:custom_label_2", fraccion ? "fraccion" : "entera"],
        ];
        items.push(
          ["    <item>", ...campos.map(([k, val]) => `      <${k}>${escaparXml(val)}</${k}>`), "    </item>"].join("\n"),
        );
        resumen.articulos++;
        if (fraccion) resumen.fracciones++;
      }
    }
  }

  const medidasSinPrecio = resumen.sinPrecio.reduce((s, p) => s + p.medidas.length, 0);
  const comentario = opciones.tiendaActiva
    ? `${resumen.articulos} artículos de ${resumen.productos} productos (${resumen.fracciones} fracciones de placa). Con la tarjeta en vez de foto: ${resumen.sinFoto.length}. Afuera: ${medidasSinPrecio} medidas sin precio. Generado ${resumen.generado}.`
    : `0 artículos: la tienda online está apagada y el sitio no muestra precios. Generado ${resumen.generado}.`;

  const xml = [
    '<?xml version="1.0" encoding="UTF-8"?>',
    `<!-- ${escaparXml(comentario)} -->`,
    '<rss version="2.0" xmlns:g="http://base.google.com/ns/1.0">',
    "  <channel>",
    `    <title>${escaparXml(origen.nombreTienda)}</title>`,
    `    <link>${escaparXml(origen.urlSitio)}</link>`,
    `    <description>${escaparXml(`Catálogo de ${origen.nombreTienda}, Mar del Plata. Precios finales con IVA incluido, lista general.`)}</description>`,
    ...items,
    "  </channel>",
    "</rss>",
    "",
  ].join("\n");

  return { xml, resumen };
}
