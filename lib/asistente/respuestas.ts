import { DONDE_SE_CORTA } from "@/lib/sucursales";
import { CUENTA_PROFESIONAL_EN_EL_ASISTENTE } from "@/lib/profesionales/beneficios";
import type { components } from "@/lib/api/tipos/catalogo";

/** Lo que entendió el motor de Go (internal/asistente), el mismo del bot de WhatsApp. */
export type Entendido = components["schemas"]["Entendido"];
type Intencion = Entendido["intencion"];

/**
 * Las respuestas que **no** necesitan el catálogo.
 *
 * Todo lo que el asistente contesta y es igual para cualquiera —horarios,
 * zonas de envío, formas de pago, si cortan a medida, cómo se pide la cuenta
 * corriente— sale de acá, con los datos del equipaje. Lo que se entendió lo
 * dice el motor de Go (10/11/2026): antes había una copia en TypeScript, y el
 * sitio y el bot de WhatsApp podían entender distinto.
 */

export interface DatoSuelto {
  titulo: string;
  detalle: string;
}

export interface Equipaje {
  sucursales: DatoSuelto[];
  envios: DatoSuelto[];
  pagos: DatoSuelto[];
  /** Las promociones vigentes de la portada (cuotas, bancos). */
  promociones?: DatoSuelto[];
  /** Si la documentación está publicada (regla «ficha_tecnica»). */
  documentacion?: boolean;
}

export interface RespuestaLocal {
  texto: string;
  datos?: DatoSuelto[];
  sugerencias?: { texto: string; va: string }[];
  aPersona?: boolean;
  /** Un botón que lleva a una pantalla: el cortador con el despiece cargado. */
  enlace?: { texto: string; href: string };
}

function sinTildes(texto: string): string {
  return texto.toLowerCase().normalize("NFD").replace(/[\u0300-\u036f]/g, "");
}

/** Qué intenciones se pueden contestar sin el servidor. */
const SIN_SERVIDOR: Intencion[] = [
  "saludo",
  "gracias",
  "envios",
  "horarios",
  "pagos",
  "cortes",
  "cuenta",
  "calcular",
  "armar_corte",
  "moldava",
  "documentacion",
  "devoluciones",
  "acopio",
  "factura",
  "eventos",
  "persona",
];

function seContestaSolo(leido: Entendido): boolean {
  return SIN_SERVIDOR.includes(leido.intencion);
}

/**
 * La respuesta, si se puede dar sin preguntarle a nadie.
 *
 * Devuelve `null` cuando hace falta el catálogo, y ahí el panel sí llama al
 * servidor.
 */
export function responderLocal(
  leido: Entendido,
  equipaje: Equipaje,
): RespuestaLocal | null {
  if (!seContestaSolo(leido)) return null;

  switch (leido.intencion) {
    case "saludo":
      return {
        texto:
          "¡Hola! Decime qué estás buscando —una placa, un machimbre— o pasame un despiece y te armo el corte.",
        sugerencias: [
          { texto: "Ver los rubros", va: "rubros" },
          { texto: "Armar un corte", va: "calc-placas" },
        ],
      };

    case "gracias":
      return {
        texto: "De nada. Si necesitás algo más, escribime.",
      };

    case "envios": {
      // Si se preguntó por una zona que está en la lista, se contesta esa;
      // si no, la lista sin el «Sí»: a «¿hacen envíos a Batán?» le decía
      // que sí sin tener Batán (mes simulado, M2S1-104).
      const pregunta = sinTildes(leido.texto);
      const zona = equipaje.envios.find((z) => pregunta.includes(sinTildes(z.titulo)));
      return zona
        ? { texto: `A ${zona.titulo}, así:`, datos: [zona] }
        : { texto: "Estas son las zonas a las que entregamos:", datos: equipaje.envios, aPersona: true };
    }

    case "horarios":
      return {
        texto: "Estas son las sucursales, con horarios y teléfono:",
        datos: equipaje.sucursales,
      };

    case "pagos":
      // Las promociones de la portada van primero: a «¿puedo pagar con
      // cuotas?» le contestaba sin ninguna cuota (M2S1-200).
      return {
        texto: "Se puede pagar así:",
        datos: [...(equipaje.promociones ?? []), ...equipaje.pagos],
      };

    case "cortes":
      return {
        texto:
          `Sí, cortamos placas a medida ${DONDE_SE_CORTA.frase}. Escribime el despiece acá —«4 de 600x400 en melamina blanca con canto»— o armalo en el cortador.`,
        enlace: { texto: "Abrir el cortador", href: "/corte" },
      };

    case "cuenta":
      return {
        texto: CUENTA_PROFESIONAL_EN_EL_ASISTENTE,
        sugerencias: [{ texto: "Ir al portal", va: "profesionales" }],
      };

    case "armar_corte": {
      const d = leido.despiece!;
      const unidades = d.piezas.reduce((s, p) => s + p.cantidad, 0);
      return {
        texto: `Te armé el corte: ${unidades} ${unidades === 1 ? "pieza" : "piezas"}${d.material ? ` en ${d.material}` : ""}. Abrilo para ver cómo entra en la placa y pedirlo.`,
        enlace: { texto: "Abrir el corte", href: leido.enlace ?? "/corte" },
      };
    }

    case "moldava":
      return {
        texto: "Moldava es nuestra línea propia: molduras y listonería en pino finger joint, sin nudos, en piezas de 3,05 m.",
        enlace: { texto: "Ver Moldava", href: "/moldava" },
      };

    case "documentacion":
      // Con la ficha técnica apagada no hay biblioteca a la que mandar: un
      // enlace a /documentacion daría «no existe».
      if (!equipaje.documentacion) {
        return {
          texto: "La documentación técnica no está publicada en el sitio. Si necesitás una ficha o una tabla de carga, te la pasamos por WhatsApp.",
          aPersona: true,
        };
      }
      return {
        texto: "Las fichas técnicas y tablas de carga están en la biblioteca. Cada producto tiene las suyas en su ficha.",
        enlace: { texto: "Ver la documentación", href: "/documentacion" },
      };

    case "devoluciones":
      return {
        texto: "Los cambios y devoluciones se hacen en la sucursal donde compraste, con el comprobante.",
        enlace: { texto: "Ver las condiciones", href: "/cambios-y-devoluciones" },
      };

    case "acopio":
      return {
        texto: "Sí: comprás ahora y lo retirás en partes. El material queda reservado a tu nombre.",
        aPersona: true,
      };

    case "factura":
      return {
        texto: "Facturamos A o B según tu condición frente al IVA. Para la A, pasanos el CUIT al comprar.",
      };

    case "eventos":
      return {
        texto: "Las capacitaciones y charlas están en la agenda.",
        enlace: { texto: "Ver capacitaciones", href: "/eventos" },
      };

    case "calcular": {
      return {
        texto: "Te hago la cuenta. ¿Qué estás por hacer?",
        sugerencias:
          leido.rubro === "placas"
            ? [{ texto: "Armar el corte", va: "calc-placas" }]
            : [
                { texto: "Cortar placas", va: "calc-placas" },
                { texto: "Un techo, un piso o un deck", va: "calc-obra" },
              ],
      };
    }

    default:
      return {
        texto:
          "Te paso con alguien del mostrador. Contales qué necesitás y te responden en el horario del local.",
        aPersona: true,
      };
  }
}
