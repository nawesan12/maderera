import { DONDE_SE_CORTA } from "@/lib/sucursales";
import { CUENTA_PROFESIONAL_EN_EL_ASISTENTE } from "@/lib/profesionales/beneficios";
/**
 * El guion del asistente del sitio.
 *
 * **Sin inteligencia artificial, y no por limitación sino por decisión.** Lo
 * que la gente pregunta en una maderera es un conjunto chico y conocido: si
 * cortan a medida, si hacen envíos, cuánto sale el flete, qué placa usar para
 * un mueble, cuánto machimbre entra en un techo. Todo eso tiene respuesta
 * exacta, y una respuesta exacta escrita por el negocio es mejor que una
 * generada: no inventa un precio, no promete un plazo que nadie prometió, y se
 * corrige editando un renglón en vez de rezándole a un modelo.
 *
 * Lo que sí tiene de vivo: los productos y los precios salen del catálogo real
 * —con la lista que le toca a quien está mirando—, y los horarios, teléfonos y
 * costos de envío salen de las mismas tablas que el resto del sitio. El guion
 * dice *qué se pregunta*; los datos los pone el sistema.
 *
 * Es un dato y no código: se lee de un vistazo, se le agrega una rama sin tocar
 * la pantalla, y se puede probar sin levantar un navegador.
 */

/** Qué hace un paso además de mostrar texto. */
export type AccionDelPaso =
  /** Muestra los productos de una categoría del catálogo. */
  | { tipo: "categoria"; slug: string }
  /** Deja escribir y busca en el catálogo. */
  | { tipo: "buscar" }
  /** Manda a una página del sitio. */
  | { tipo: "ir"; ruta: string }
  /** Pasa la conversación a una persona, con el texto ya escrito. */
  | { tipo: "whatsapp"; mensaje: string }
  /** Un dato que el servidor completa: horarios, envíos, sucursales. */
  | { tipo: "dato"; cual: "sucursales" | "envios" | "pagos" };

export interface OpcionDelPaso {
  texto: string;
  /** A qué paso va. */
  va: string;
}

export interface PasoDelGuion {
  id: string;
  /** Lo que dice el asistente al llegar acá. */
  mensaje: string;
  /** Lo que puede hacer además de hablar. */
  accion?: AccionDelPaso;
  /** Los botones. Vacío significa que el paso termina la rama. */
  opciones: OpcionDelPaso[];
}

/** El paso donde arranca todo. */
export const PASO_INICIAL = "inicio";

/** Vuelve al principio; se agrega solo a los pasos que no lo tengan. */
const VOLVER_OPCION: OpcionDelPaso = { texto: "Volver al inicio", va: PASO_INICIAL };

/**
 * El botón de volver que se suma a cada rama, con su clave de Textos y fotos
 * del sitio (lib/sitio/editables/asistente.ts).
 */
export const VOLVER = { clave: "asistente.volver", texto: VOLVER_OPCION.texto, opcion: VOLVER_OPCION } as const;

/** La clave editable de lo que dice un paso. */
export const claveDelPaso = (id: string) => `asistente.paso.${id}.parrafo`;
/** La clave editable del botón número `i` (desde 0) de un paso, sin contar «Volver». */
export const claveDeLaOpcion = (id: string, i: number) => `asistente.paso.${id}.opcion${i + 1}`;

/**
 * Un paso con lo que la clienta cambió en Textos y fotos del sitio (20/12/2026).
 * A dónde lleva cada botón no cambia: eso es la conversación.
 */
export function pasoConTextos(paso: PasoDelGuion, textos: Record<string, string> | undefined): PasoDelGuion {
  if (!textos) return paso;
  let i = 0;
  return {
    ...paso,
    mensaje: textos[claveDelPaso(paso.id)] ?? paso.mensaje,
    opciones: paso.opciones.map((o) =>
      o === VOLVER_OPCION
        ? { ...o, texto: textos[VOLVER.clave] ?? o.texto }
        : { ...o, texto: textos[claveDeLaOpcion(paso.id, i++)] ?? o.texto },
    ),
  };
}

const PASOS: PasoDelGuion[] = [
  {
    id: "inicio",
    mensaje:
      "¡Hola! Te ayudo a encontrar lo que buscás. ¿Con qué te doy una mano?",
    opciones: [
      { texto: "Busco un producto", va: "que-busca" },
      { texto: "Quiero cortar placas", va: "calcular" },
      { texto: "Tengo una duda", va: "dudas" },
      { texto: "Quiero hablar con alguien", va: "persona" },
    ],
  },

  /* ---------------------------------------------------------------- buscar */
  {
    id: "que-busca",
    mensaje: "¿Sabés qué necesitás o preferís que te muestre por rubro?",
    opciones: [
      { texto: "Lo busco por nombre", va: "buscar-texto" },
      { texto: "Mostrame por rubro", va: "rubros" },
    ],
  },
  {
    id: "buscar-texto",
    mensaje:
      "Escribí lo que buscás: el nombre, la medida o el código. Por ejemplo «fenólico 18» o «machimbre pino».",
    accion: { tipo: "buscar" },
    opciones: [{ texto: "Mejor mostrame por rubro", va: "rubros" }],
  },
  {
    id: "rubros",
    mensaje: "¿De qué rubro?",
    // Las opciones de este paso se arman con las categorías reales del
    // catálogo: una lista escrita a mano se desactualiza el día que alguien
    // agrega un rubro desde el panel.
    opciones: [],
  },

  /* ------------------------------------------------------------- calcular */
  {
    id: "calcular",
    mensaje:
      "Te hago la cuenta. ¿Qué estás por hacer?",
    opciones: [
      { texto: "Cortar placas para un mueble", va: "calc-placas" },
      { texto: "Un techo, un piso o un deck", va: "calc-obra" },
    ],
  },
  {
    id: "calc-placas",
    mensaje: "Cargá las piezas y te muestro cómo entran en la placa.",
    accion: { tipo: "ir", ruta: "/corte" },
    opciones: [],
  },
  {
    // Las calculadoras de materiales salieron del sitio (9/11/2026): la cuenta
    // de una obra la hace alguien del mostrador.
    id: "calc-obra",
    mensaje: "Pasanos las medidas por WhatsApp y te hacemos la cuenta.",
    accion: { tipo: "whatsapp", mensaje: "Hola! Quería que me ayuden a calcular el material para " },
    opciones: [],
  },

  /* ---------------------------------------------------------------- dudas */
  {
    id: "dudas",
    mensaje: "¿Sobre qué?",
    opciones: [
      { texto: "¿Cortan a medida?", va: "cortes" },
      { texto: "¿Hacen envíos?", va: "envios" },
      { texto: "Horarios y direcciones", va: "sucursales" },
      { texto: "Formas de pago", va: "pagos" },
      { texto: "Quiero cuenta corriente", va: "profesionales" },
    ],
  },
  {
    id: "cortes",
    mensaje:
      `Sí. Cortamos placas a medida ${DONDE_SE_CORTA.frase}: pasanos el despiece con las medidas en milímetros y te lo preparamos. Si son muchas piezas, lo más cómodo es mandarlo por WhatsApp y te cotizamos el corte junto con el material.`,
    opciones: [
      { texto: "Mandar el despiece", va: "persona" },
      { texto: "Calcular cuántas placas necesito", va: "calc-placas" },
    ],
  },
  {
    id: "envios",
    mensaje: "Sí, entregamos en Mar del Plata y la zona. Estas son las zonas y lo que sale el flete:",
    accion: { tipo: "dato", cual: "envios" },
    opciones: [{ texto: "Ver el catálogo", va: "rubros" }],
  },
  {
    id: "sucursales",
    mensaje: "Tenemos dos sucursales:",
    accion: { tipo: "dato", cual: "sucursales" },
    opciones: [],
  },
  {
    id: "pagos",
    mensaje: "Se puede pagar así:",
    accion: { tipo: "dato", cual: "pagos" },
    opciones: [],
  },
  {
    id: "profesionales",
    mensaje: CUENTA_PROFESIONAL_EN_EL_ASISTENTE,
    accion: { tipo: "ir", ruta: "/profesionales" },
    opciones: [],
  },

  /* -------------------------------------------------------------- persona */
  {
    id: "persona",
    mensaje:
      "Te paso con alguien del mostrador. Contales qué necesitás y te responden en el horario del local.",
    accion: {
      tipo: "whatsapp",
      mensaje: "Hola! Vengo del asistente de la web y quería consultar por...",
    },
    opciones: [],
  },
];

/** Todos los pasos, con la vuelta al inicio ya agregada donde corresponde. */
export const GUION: PasoDelGuion[] = PASOS.map((paso) => ({
  ...paso,
  opciones:
    paso.id === PASO_INICIAL || paso.opciones.some((o) => o.va === PASO_INICIAL)
      ? paso.opciones
      : [...paso.opciones, VOLVER_OPCION],
}));

export function pasoPorId(id: string): PasoDelGuion | null {
  return GUION.find((p) => p.id === id) ?? null;
}

/** Los destinos que no existen. Vacío es lo que se espera. */
export function ramasRotas(): string[] {
  const ids = new Set(GUION.map((p) => p.id));
  const rotas: string[] = [];

  for (const paso of GUION) {
    for (const opcion of paso.opciones) {
      if (!ids.has(opcion.va)) rotas.push(`${paso.id} → ${opcion.va}`);
    }
  }

  return rotas;
}
