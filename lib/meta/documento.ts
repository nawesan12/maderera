/**
 * El documento para subirle al agente de IA de Meta (Meta Business Agent):
 * las reglas de venta, las preguntas frecuentes, los enlaces y la lista de
 * precios vigente, con la fecha. Se baja de Configuración › Agente de Meta en
 * PDF (y en texto, por si la app no toma el PDF).
 *
 * Pura: arma los bloques; `lib/pdf/agente-meta.ts` los dibuja y
 * `documentoEnTexto` los escribe.
 */

import { fraccionesQueVende, precioDeFraccion } from "@/lib/ventas/forma-de-venta";
import { NOMBRE_DE_FRACCION, PARTE_DE_FRACCION, type ProductoParaMeta } from "./catalogo";
import { enPesos, ejemploDeFracciones, RECARGO_DE_FRACCION, textoPlano, type DatosDelNegocio, type GrupoArmado } from "./informacion";
import type { EnlaceParaElAgente } from "./enlaces";

export type Bloque =
  | { tipo: "titulo"; texto: string }
  | { tipo: "seccion"; texto: string }
  | { tipo: "subtitulo"; texto: string }
  | { tipo: "parrafo"; texto: string }
  | { tipo: "punto"; texto: string }
  | { tipo: "precio"; texto: string; precio: string; detalle?: string };

export interface EntradaDelDocumento {
  nombre: string;
  /** «1 de enero de 2027». */
  fecha: string;
  sitio: string;
  datos: DatosDelNegocio;
  grupos: GrupoArmado[];
  enlaces: EnlaceParaElAgente[];
  productos: ProductoParaMeta[];
  stockVisible: boolean;
}


/** La lista de precios por categoría, con las fracciones de cada placa. */
export function listaDePrecios(productos: ProductoParaMeta[]): { categoria: string; renglones: Extract<Bloque, { tipo: "precio" }>[] }[] {
  const porCategoria = new Map<string, Extract<Bloque, { tipo: "precio" }>[]>();
  const ordenados = [...productos].sort(
    (a, b) => a.categoria.localeCompare(b.categoria, "es") || a.nombre.localeCompare(b.nombre, "es"),
  );
  for (const p of ordenados) {
    const vende = p.unidad === "placa" && p.formaDeVenta === "entera_o_media" ? fraccionesQueVende(p.fracciones) : [];
    for (const v of p.variantes) {
      const entera = Number(v.precio);
      if (v.precio === null || !(entera > 0)) continue;
      const nombre = v.medida && !p.nombre.includes(v.medida) ? `${p.nombre} ${v.medida}` : p.nombre;
      const renglon: Extract<Bloque, { tipo: "precio" }> = {
        tipo: "precio",
        texto: nombre,
        precio: enPesos(entera),
        ...(vende.length
          ? {
              detalle: vende
                .map((f) => `${NOMBRE_DE_FRACCION[f].toLowerCase()} ${enPesos(precioDeFraccion(entera, PARTE_DE_FRACCION[f], p.precioMediaPct))}`)
                .join(" · "),
            }
          : {}),
      };
      const lista = porCategoria.get(p.categoria) ?? [];
      lista.push(renglon);
      porCategoria.set(p.categoria, lista);
    }
  }
  return [...porCategoria.entries()].map(([categoria, renglones]) => ({ categoria, renglones }));
}

/** Lo que el agente tiene que respetar siempre, en frases cortas. */
function reglasDeVenta(e: EntradaDelDocumento): string[] {
  const d = e.datos;
  return [
    d.tiendaActiva
      ? "Los precios de este documento son finales, con IVA incluido, de la lista general (público). Valen a la fecha de arriba: si un cliente pregunta por un precio, confirmalo en el catálogo del sitio, que siempre está al día."
      : "La tienda online está apagada: no se publican precios. Si piden precio, tomá el pedido (producto, medida, cantidad) y decí que un vendedor les pasa el precio.",
    "Los profesionales y empresas con cuenta aprobada tienen su propia lista: no la informes. Que entren a su cuenta en el sitio o lo consulten con un vendedor.",
    `Las placas se venden enteras o, según la placa, en partes (media, tercio, dos tercios, cuarto, tres cuartos). La parte sale lo proporcional más un ${RECARGO_DE_FRACCION}, y nunca más que la entera. Ejemplo con una ${ejemploDeFracciones()}. El fenólico y los tableros de madera, solo enteros o por la mitad. La lista de abajo tiene el precio de cada parte.`,
    `Cortamos a medida ${d.dondeSeCorta}. Se cobra la placa (o la parte más chica que alcanza), cada pasada de sierra${d.pasada ? ` (${enPesos(d.pasada)})` : ""} y cada metro de tapacanto${d.canto ? ` (${enPesos(d.canto)})` : ""}. Para un corte, mandá el enlace del cortador: el cliente carga las piezas y baja el presupuesto en PDF.`,
    e.stockVisible
      ? "La disponibilidad cambia todos los días: confirmala antes de prometer una entrega."
      : "No confirmes stock: decí que la disponibilidad se confirma con un vendedor.",
    "No tomes pagos ni pidas datos de tarjeta por el chat. Los pagos se hacen en el sitio, en el local o por transferencia con los datos que pasa un vendedor.",
    "Si el cliente pide hablar con una persona, tiene un reclamo, un cambio, una devolución o algo que no está en este documento, pasalo a una persona del equipo en el horario de las sucursales.",
  ];
}

export function armarDocumento(e: EntradaDelDocumento): Bloque[] {
  const b: Bloque[] = [
    { tipo: "titulo", texto: `${e.nombre}: información para el agente de WhatsApp` },
    { tipo: "parrafo", texto: `Vigente al ${e.fecha}. Sale del sistema de la maderera: cuando cambien precios, horarios o promociones, bajalo de nuevo y reemplazalo. Sitio: ${e.sitio}` },
    { tipo: "seccion", texto: "Reglas de venta" },
    ...reglasDeVenta(e).map((texto): Bloque => ({ tipo: "punto", texto })),
    { tipo: "seccion", texto: "Enlaces para mandar" },
    ...e.enlaces.map((l): Bloque => ({ tipo: "punto", texto: `${l.titulo}: ${l.url} (${l.para})` })),
    { tipo: "seccion", texto: "Preguntas frecuentes" },
  ];
  for (const g of e.grupos) {
    b.push({ tipo: "subtitulo", texto: g.titulo });
    for (const p of g.preguntas) {
      b.push({ tipo: "parrafo", texto: `${p.pregunta}\n${textoPlano(p.respuesta)}` });
    }
  }
  b.push({ tipo: "seccion", texto: "Lista de precios" });
  const lista = e.datos.tiendaActiva ? listaDePrecios(e.productos) : [];
  if (lista.length === 0) {
    b.push({
      tipo: "parrafo",
      texto: e.datos.tiendaActiva
        ? "No hay productos con precio cargado."
        : "Con la tienda online apagada no se publican precios: se pasan por consulta.",
    });
  } else {
    b.push({ tipo: "parrafo", texto: `Precios finales con IVA incluido, lista general, al ${e.fecha}. En las placas que se venden en partes, debajo va el precio de cada parte.` });
    for (const c of lista) {
      b.push({ tipo: "subtitulo", texto: c.categoria }, ...c.renglones);
    }
  }
  return b;
}

/** El mismo documento en texto plano (Markdown liviano). */
export function documentoEnTexto(bloques: Bloque[]): string {
  return bloques
    .map((x) => {
      switch (x.tipo) {
        case "titulo":
          return `# ${x.texto}\n`;
        case "seccion":
          return `\n## ${x.texto}\n`;
        case "subtitulo":
          return `\n### ${x.texto}\n`;
        case "punto":
          return `- ${x.texto}`;
        case "precio":
          return `- ${x.texto}: ${x.precio}${x.detalle ? ` (${x.detalle})` : ""}`;
        default:
          return `${x.texto}\n`;
      }
    })
    .join("\n")
    .replace(/\n{3,}/g, "\n\n")
    .trim()
    .concat("\n");
}
