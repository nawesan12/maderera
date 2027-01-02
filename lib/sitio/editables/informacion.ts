import type { CampoEditable, PaginaEditable, SeccionEditable } from "./tipos";

/**
 * Las preguntas frecuentes (`/preguntas-frecuentes`, 1/1/2027).
 *
 * Es la página que lee el agente de IA de Meta (Meta Business Agent) cuando
 * aprende del sitio, y la misma que baja en el documento para subirle
 * (Configuración › Agente de Meta) y en `/llms.txt`. Una sola lista para las
 * tres: si una respuesta cambia acá, cambia en todos lados.
 *
 * Cada pregunta se edita y se apaga como el resto del sitio. Las respuestas
 * llevan los datos del sistema entre llaves —{sucursales}, {pasada}, {zonas}—
 * y se completan al mostrar: el horario o la tarifa no se escriben a mano,
 * salen de donde se cargan. Las que dependen de la tienda online tienen otra
 * respuesta para cuando está apagada.
 */

export interface PreguntaFrecuente {
  id: string;
  pregunta: string;
  respuesta: string;
  /** La respuesta con la tienda online apagada, si cambia. */
  sinTienda?: string;
  /** Un botón a otra página; sin texto, no sale. */
  boton?: { texto: string; enlace: string };
  /** Las llaves que usa, para la ayuda del panel. */
  llaves?: string[];
}

export interface GrupoDePreguntas {
  id: string;
  titulo: string;
  preguntas: PreguntaFrecuente[];
}

/** Qué reemplaza cada llave, para la ayuda del panel. */
const LLAVES: Record<string, string> = {
  sucursales: "la dirección, el horario y el teléfono de cada sucursal",
  cierres: "los cierres y horarios especiales que vienen (vacío si no hay)",
  whatsapp: "el WhatsApp del sitio",
  fracciones: "las partes en que se vende una placa",
  recargo: "el recargo de la fracción (hoy, 25 %)",
  ejemplo: "un ejemplo con precios",
  donde: "dónde se corta (hoy, «en el aserradero»)",
  pasada: "lo que sale cada pasada de sierra",
  canto: "lo que sale el metro de tapacanto",
  pagos: "los medios de pago",
  promos: "las promociones bancarias vigentes",
  zonas: "las zonas de envío con su costo",
};

export const GRUPOS_DE_PREGUNTAS: GrupoDePreguntas[] = [
  {
    id: "sucursales",
    titulo: "Sucursales y horarios",
    preguntas: [
      {
        id: "donde",
        pregunta: "¿Dónde están y en qué horario atienden?",
        respuesta: "{sucursales}",
        boton: { texto: "Ver las sucursales", enlace: "/sucursales" },
        llaves: ["sucursales"],
      },
      {
        id: "feriados",
        pregunta: "¿Abren los feriados?",
        respuesta:
          "Los cierres por feriados o vacaciones y los días con horario reducido se anuncian en el sitio con anticipación. Ante la duda, escribinos por WhatsApp.{cierres}",
        llaves: ["cierres"],
      },
      {
        id: "contacto",
        pregunta: "¿Cómo los contacto?",
        respuesta: "Por WhatsApp al {whatsapp}, por teléfono a cada sucursal o desde el formulario de contacto.",
        boton: { texto: "Contacto", enlace: "/contacto" },
        llaves: ["whatsapp"],
      },
    ],
  },
  {
    id: "comprar",
    titulo: "Precios, compras y presupuestos",
    preguntas: [
      {
        id: "precios",
        pregunta: "¿Los precios incluyen IVA?",
        respuesta:
          "Sí. Los precios publicados son **finales, con IVA incluido**, de la lista general. Los profesionales aprobados tienen su propia lista.",
        sinTienda: "Los precios te los pasamos por WhatsApp, y siempre son **finales, con IVA incluido**.",
      },
      {
        id: "web",
        pregunta: "¿Puedo comprar por la web?",
        respuesta:
          "Sí. Elegís en el catálogo, pagás online o al retirar, y lo retirás en la sucursal o te lo llevamos.",
        sinTienda:
          "Por ahora no vendemos por la web. En el catálogo está todo lo que trabajamos; el precio y la disponibilidad te los pasamos por WhatsApp.",
        boton: { texto: "Ver el catálogo", enlace: "/catalogo" },
      },
      {
        id: "presupuesto",
        pregunta: "¿Cómo pido un presupuesto?",
        respuesta:
          "Sumá los productos al carrito y pedí el presupuesto desde ahí, o mandanos la lista por WhatsApp con medidas y cantidades.",
        sinTienda: "Mandanos la lista por WhatsApp, con medidas y cantidades, y te la cotizamos.",
      },
      {
        id: "seguimiento",
        pregunta: "¿Cómo sigo mi pedido?",
        respuesta:
          "Con el enlace que te llega al confirmar la compra, o entrando a tu cuenta, en Pedidos. Te avisamos cuando está listo para retirar o sale el envío.",
        boton: { texto: "Mis pedidos", enlace: "/mi-cuenta/pedidos" },
      },
      {
        id: "acopio",
        pregunta: "¿Puedo comprar ahora y retirar después?",
        respuesta: "Sí: comprás ahora y lo retirás en partes. El material queda reservado a tu nombre.",
      },
    ],
  },
  {
    id: "placas",
    titulo: "Placas, cortes y canto",
    preguntas: [
      {
        id: "fracciones",
        pregunta: "¿Venden placas por la mitad o por partes?",
        respuesta:
          "Sí. Según la placa, se vende entera o en partes: {fracciones}. La parte sale lo proporcional **más un {recargo}**, y nunca más que la entera. Por ejemplo: {ejemplo}. El fenólico y los tableros de madera se venden enteros o por la mitad.",
        llaves: ["fracciones", "recargo", "ejemplo"],
      },
      {
        id: "corte",
        pregunta: "¿Cortan a medida?",
        respuesta:
          "Sí, cortamos placas a medida {donde}. Cargás las piezas en el cortador del sitio, ves cómo entran en la placa y bajás el presupuesto en PDF con el plano y el total.",
        boton: { texto: "Armar un corte", enlace: "/corte" },
        llaves: ["donde"],
      },
      {
        id: "tarifas",
        pregunta: "¿Cuánto sale el corte y el canto?",
        respuesta:
          "Cada pasada de sierra sale **{pasada}** y cada metro de tapacanto, **{canto}**. Se cobra la placa (o la parte más chica que alcanza), todas las pasadas y todos los metros de canto.",
        llaves: ["pasada", "canto"],
      },
    ],
  },
  {
    id: "pagos",
    titulo: "Pagos y facturación",
    preguntas: [
      {
        id: "medios",
        pregunta: "¿Qué medios de pago aceptan?",
        respuesta: "{pagos}",
        llaves: ["pagos"],
      },
      {
        id: "promos",
        pregunta: "¿Hay promociones con bancos o cuotas?",
        respuesta: "{promos}",
        llaves: ["promos"],
      },
      {
        id: "factura",
        pregunta: "¿Hacen Factura A?",
        respuesta: "Sí. Facturamos A o B según tu condición frente al IVA. Para la A, pasanos el CUIT al comprar.",
      },
      {
        id: "cuenta",
        pregunta: "¿Tienen cuenta corriente?",
        respuesta:
          "Sí, para profesionales del rubro —carpintería, construcción, arquitectura— con la cuenta profesional aprobada. Se pide desde el sitio y la aprobamos nosotros.",
        boton: { texto: "Pedir la cuenta profesional", enlace: "/profesionales" },
      },
    ],
  },
  {
    id: "envios",
    titulo: "Envíos y retiro",
    preguntas: [
      {
        id: "zonas",
        pregunta: "¿Hacen envíos? ¿A qué zonas?",
        respuesta: "Sí, entregamos en Mar del Plata y la zona:\n\n{zonas}",
        llaves: ["zonas"],
      },
      {
        id: "retiro",
        pregunta: "¿Puedo retirar en el local?",
        respuesta: "Sí, en la sucursal que elijas, en su horario. Te avisamos cuando está listo.",
      },
    ],
  },
  {
    id: "mas",
    titulo: "Profesionales, cambios y Moldava",
    preguntas: [
      {
        id: "profesionales",
        pregunta: "¿Tienen precios para carpinteros y constructoras?",
        respuesta:
          "Sí. Con la cuenta profesional aprobada tenés tu propia lista de precios, cuenta corriente y presupuestos para la obra.",
        sinTienda: "Con la cuenta profesional tenés cuenta corriente y presupuestos para la obra.",
        boton: { texto: "Ser profesional", enlace: "/profesionales" },
      },
      {
        id: "cambios",
        pregunta: "¿Puedo cambiar o devolver algo?",
        respuesta:
          "Cada caso se mira: cuánto pasó desde que retiraste, en qué estado está y si hay por lo que lo querés cambiar. Lo cortado a medida y lo abierto o usado no se cambia. Escribinos por WhatsApp con el número de pedido.",
        boton: { texto: "Cambios y devoluciones", enlace: "/cambios-y-devoluciones" },
      },
      {
        id: "moldava",
        pregunta: "¿Qué es Moldava?",
        respuesta:
          "Nuestra línea propia de molduras y listonería en pino finger joint, sin nudos, en piezas de 3,05 m. Se vende por unidad y también al por mayor.",
        boton: { texto: "Ver Moldava", enlace: "/moldava" },
      },
    ],
  },
];

const PARRAFO = "Una línea en blanco abre otro párrafo; **así** va en negrita.";

/** La clave de cada parte de una pregunta: `informacion.<id>.<parte>`. */
export const claveDePregunta = (id: string, parte: "mostrar" | "pregunta" | "respuesta" | "sin-tienda" | "boton" | "boton-enlace") =>
  ({
    mostrar: `informacion.${id}.mostrar`,
    pregunta: `informacion.${id}.pregunta`,
    respuesta: `informacion.${id}.respuesta.parrafo`,
    "sin-tienda": `informacion.${id}.sin-tienda.parrafo`,
    boton: `informacion.${id}.boton`,
    "boton-enlace": `informacion.${id}.boton.enlace`,
  })[parte];

export const claveDeGrupo = (id: string) => `informacion.grupo.${id}.titulo`;

function ayudaDe(p: PreguntaFrecuente): string {
  const llaves = (p.llaves ?? []).map((l) => `{${l}} es ${LLAVES[l]}`).join("; ");
  return llaves ? `${PARRAFO} ${llaves}.` : PARRAFO;
}

function camposDe(p: PreguntaFrecuente): CampoEditable[] {
  return [
    { clave: claveDePregunta(p.id, "mostrar"), etiqueta: "Mostrar esta pregunta", porDefecto: "si" },
    { clave: claveDePregunta(p.id, "pregunta"), etiqueta: "Pregunta", porDefecto: p.pregunta },
    { clave: claveDePregunta(p.id, "respuesta"), etiqueta: "Respuesta", porDefecto: p.respuesta, ayuda: ayudaDe(p) },
    ...(p.sinTienda
      ? [{ clave: claveDePregunta(p.id, "sin-tienda"), etiqueta: "Respuesta con la tienda online apagada", porDefecto: p.sinTienda, ayuda: PARRAFO }]
      : []),
    ...(p.boton
      ? [
          { clave: claveDePregunta(p.id, "boton"), etiqueta: "Botón", porDefecto: p.boton.texto, ayuda: "Vacío, el botón no sale." },
          { clave: claveDePregunta(p.id, "boton-enlace"), etiqueta: "A dónde lleva el botón", porDefecto: p.boton.enlace },
        ]
      : []),
  ];
}

export const PAGINA_INFORMACION: PaginaEditable = {
  id: "informacion",
  titulo: "Preguntas frecuentes",
  ruta: "/preguntas-frecuentes",
  secciones: [
    {
      id: "encabezado",
      titulo: "Encabezado",
      campos: [
        { clave: "informacion.metadata.titulo", etiqueta: "Título en Google", porDefecto: "Preguntas frecuentes" },
        {
          clave: "informacion.metadata.descripcion.parrafo",
          etiqueta: "Descripción en Google",
          porDefecto:
            "Horarios, medios de pago, envíos, placas enteras o en partes, cortes y canto, Factura A y cuenta corriente en Maderera Juan B. Justo, Mar del Plata.",
        },
        { clave: "informacion.compartir.imagen", etiqueta: "Foto al compartir", porDefecto: "/og/sitio", ayuda: "Sin cambiar, va la de todo el sitio." },
        { clave: "informacion.encabezado.titulo", etiqueta: "Título", porDefecto: "Preguntas frecuentes" },
        { clave: "informacion.encabezado.bajada.parrafo", etiqueta: "Bajada", porDefecto: "Lo que más nos preguntan, con los datos de hoy." },
        { clave: "informacion.cierre.titulo", etiqueta: "Al final: título", porDefecto: "¿No está lo que buscabas?" },
        { clave: "informacion.cierre.whatsapp", etiqueta: "Al final: botón de WhatsApp", porDefecto: "Escribinos por WhatsApp" },
        {
          clave: "informacion.cierre.mensaje.parrafo",
          etiqueta: "Al final: mensaje con el que se abre WhatsApp",
          porDefecto: "Hola! Tengo una consulta:",
        },
      ],
    },
    ...GRUPOS_DE_PREGUNTAS.map(
      (g): SeccionEditable => ({
        id: g.id,
        titulo: g.titulo,
        campos: [
          { clave: claveDeGrupo(g.id), etiqueta: "Título del grupo", porDefecto: g.titulo },
          ...g.preguntas.flatMap(camposDe),
        ],
      }),
    ),
  ],
};
