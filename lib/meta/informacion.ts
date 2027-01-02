/**
 * Las preguntas frecuentes ya respondidas con los datos de hoy.
 *
 * Pura: la usan la página `/preguntas-frecuentes`, `/llms.txt` y el documento
 * para el agente de Meta. Las preguntas y sus textos salen del registro
 * editable (`lib/sitio/editables/informacion.ts`); lo que va entre llaves se
 * completa con lo que está cargado en el sistema.
 */

import {
  GRUPOS_DE_PREGUNTAS,
  claveDeGrupo,
  claveDePregunta,
} from "@/lib/sitio/editables/informacion";
import { PCT_MEDIA_POR_OMISION, precioDeFraccion } from "@/lib/ventas/forma-de-venta";

/** Un dato de una línea: «Casa Central» · «Av. Juan B. Justo 5151 · …». */
export interface DatoDeUnaLinea {
  titulo: string;
  detalle: string;
}

export interface DatosDelNegocio {
  tiendaActiva: boolean;
  sucursales: DatoDeUnaLinea[];
  /** Los cierres que vienen, ya dichos («Cerramos el jueves 24/12…»). */
  cierres: string[];
  /** El WhatsApp del sitio como se dicta, o null. */
  whatsapp: string | null;
  zonas: DatoDeUnaLinea[];
  pagos: DatoDeUnaLinea[];
  promos: DatoDeUnaLinea[];
  /** Tarifas de público; null si no se pueden decir (tienda apagada sin la regla). */
  pasada: number | null;
  canto: number | null;
  /** Dónde se corta, en una frase: «en el aserradero». */
  dondeSeCorta: string;
}

/** Lo que hace falta de los textos del sitio (`Textos`, sin la foto). */
export interface LectorDeTextos {
  t: (clave: string) => string;
  muestra: (clave: string) => boolean;
}

export interface RespuestaArmada {
  id: string;
  pregunta: string;
  /** Con el formato de `Parrafos`: línea en blanco y **negritas**. */
  respuesta: string;
  boton: { texto: string; href: string } | null;
}

export interface GrupoArmado {
  id: string;
  titulo: string;
  preguntas: RespuestaArmada[];
}

const pesos = new Intl.NumberFormat("es-AR", { style: "currency", currency: "ARS", maximumFractionDigits: 0 });
/** «$ 1.320» con un espacio que no se corta: el precio no queda partido en dos renglones. */
export const enPesos = (n: number) => pesos.format(n).replace(/\s/g, "\u00a0");

/** «lista · detalle», un renglón por dato. */
function renglones(datos: DatoDeUnaLinea[]): string {
  return datos.map((d) => (d.detalle ? `**${d.titulo}**: ${d.detalle}` : `**${d.titulo}**`)).join("\n");
}

/** El recargo de la fracción sobre lo proporcional: 62,5 % de media es 25 %. */
export const RECARGO_DE_FRACCION = `${Math.round((PCT_MEDIA_POR_OMISION / 50 - 1) * 100)} %`;

/** El ejemplo con una placa de $10.000 (la tabla que eligió Nahuel el 8/12). */
export function ejemploDeFracciones(entera = 10_000): string {
  const p = (parte: number) => enPesos(precioDeFraccion(entera, parte, PCT_MEDIA_POR_OMISION));
  return `placa de ${enPesos(entera)}: media ${p(0.5)}, tercio ${p(1 / 3)}, cuarto ${p(0.25)}, dos tercios ${p(2 / 3)} y tres cuartos ${p(0.75)}`;
}

export function valoresDe(d: DatosDelNegocio): Record<string, string> {
  return {
    sucursales: renglones(d.sucursales) || "Escribinos y te pasamos la dirección y el horario.",
    cierres: d.cierres.length ? `\n\n${d.cierres.map((c) => `**${c}**`).join("\n")}` : "",
    whatsapp: d.whatsapp ?? "de la sucursal",
    fracciones: "media, tercio, dos tercios, cuarto o tres cuartos",
    recargo: RECARGO_DE_FRACCION,
    ejemplo: ejemploDeFracciones(),
    donde: d.dondeSeCorta,
    pasada: d.pasada ? enPesos(d.pasada) : "a consultar",
    canto: d.canto ? enPesos(d.canto) : "a consultar",
    pagos: renglones(d.pagos) || "Efectivo, transferencia y tarjeta.",
    promos: d.promos.length
      ? renglones(d.promos)
      : "Este mes no hay promociones bancarias cargadas. Las que haya se publican en la portada.",
    zonas: renglones(d.zonas) || "Escribinos con la dirección y te pasamos el costo.",
  };
}

function completar(texto: string, valores: Record<string, string>): string {
  return texto.replace(/\{(\w+)\}/g, (m, k: string) => (k in valores ? valores[k]! : m));
}

/** Las preguntas prendidas, con sus respuestas completas. */
export function armarPreguntas(d: DatosDelNegocio, tx: LectorDeTextos): GrupoArmado[] {
  const valores = valoresDe(d);
  return GRUPOS_DE_PREGUNTAS.map((g) => ({
    id: g.id,
    titulo: tx.t(claveDeGrupo(g.id)),
    preguntas: g.preguntas
      .filter((p) => tx.muestra(claveDePregunta(p.id, "mostrar")))
      .map((p): RespuestaArmada => {
        const clave = !d.tiendaActiva && p.sinTienda ? claveDePregunta(p.id, "sin-tienda") : claveDePregunta(p.id, "respuesta");
        const texto = p.boton ? tx.t(claveDePregunta(p.id, "boton")).trim() : "";
        return {
          id: p.id,
          pregunta: tx.t(claveDePregunta(p.id, "pregunta")),
          respuesta: completar(tx.t(clave), valores).trim(),
          boton: texto ? { texto, href: tx.t(claveDePregunta(p.id, "boton-enlace")) } : null,
        };
      })
      // Una respuesta borrada en el panel es una pregunta que no sale.
      .filter((p) => p.respuesta),
  })).filter((g) => g.preguntas.length > 0);
}

/** Sin el formato: para el marcado, el texto plano y el PDF. */
export function textoPlano(texto: string): string {
  return texto.replace(/\*\*([\s\S]+?)\*\*/g, "$1").replace(/\n{3,}/g, "\n\n").trim();
}

/** El marcado `FAQPage` (schema.org) de las preguntas. */
export function preguntasJsonLd(grupos: GrupoArmado[]): Record<string, unknown> {
  return {
    "@context": "https://schema.org",
    "@type": "FAQPage",
    mainEntity: grupos.flatMap((g) =>
      g.preguntas.map((p) => ({
        "@type": "Question",
        name: p.pregunta,
        acceptedAnswer: { "@type": "Answer", text: textoPlano(p.respuesta) },
      })),
    ),
  };
}
