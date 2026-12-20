import { GUION, VOLVER, claveDeLaOpcion, claveDelPaso } from "@/lib/asistente/guion";
import type { CampoEditable, PaginaEditable } from "./tipos";

/**
 * El asistente «Te ayudo a elegir» (20/12/2026: «control total de todo»).
 * Cada paso del guion —lo que dice y sus botones— sale de lib/asistente/
 * guion.ts con su texto de siempre; acá se vuelve editable sin tocar a qué
 * paso lleva cada botón, que es la lógica de la conversación.
 */

const NOMBRES_DE_PASO: Record<string, string> = {
  inicio: "Al abrirlo",
  "que-busca": "Busco un producto",
  "buscar-texto": "Buscar por nombre",
  rubros: "Por rubro",
  calcular: "Cortar placas",
  "calc-placas": "Cortar placas para un mueble",
  "calc-obra": "Techo, piso o deck",
  dudas: "Tengo una duda",
  cortes: "¿Cortan a medida?",
  envios: "¿Hacen envíos?",
  sucursales: "Horarios y direcciones",
  pagos: "Formas de pago",
  profesionales: "Cuenta corriente",
  persona: "Hablar con alguien",
};

export const ASISTENTE_GENERAL = {
  titulo: { clave: "asistente.titulo", etiqueta: "Nombre (también en el menú)", porDefecto: "Te ayudo a elegir" },
  subtitulo: { clave: "asistente.subtitulo", etiqueta: "Debajo del nombre", porDefecto: "Maderera Juan B. Justo" },
  placeholder: { clave: "asistente.escribir", etiqueta: "Dentro de la caja para escribir", porDefecto: "Escribime lo que necesitás…" },
  whatsapp: { clave: "asistente.whatsapp", etiqueta: "Botón de WhatsApp", porDefecto: "Escribir por WhatsApp" },
  verMas: { clave: "asistente.ver-mas", etiqueta: "Botón para ir a otra página", porDefecto: "Ver más" },
  volver: { clave: VOLVER.clave, etiqueta: "Botón para volver al inicio", porDefecto: VOLVER.texto },
  sinRespuesta: {
    clave: "asistente.sin-respuesta",
    etiqueta: "Si no puede contestar",
    porDefecto: "Ahora no te puedo contestar. Te paso con alguien del mostrador.",
  },
  sinNada: { clave: "asistente.sin-nada", etiqueta: "Rubro sin productos", porDefecto: "No tengo nada cargado en ese rubro." },
} satisfies Record<string, CampoEditable>;

function camposDelPaso(id: string): CampoEditable[] {
  const paso = GUION.find((p) => p.id === id)!;
  return [
    { clave: claveDelPaso(id), etiqueta: "Lo que dice", porDefecto: paso.mensaje },
    ...paso.opciones
      .filter((o) => o !== VOLVER.opcion)
      .map((o, i) => ({ clave: claveDeLaOpcion(id, i), etiqueta: `Botón ${i + 1}`, porDefecto: o.texto })),
  ];
}

export const PAGINA_ASISTENTE: PaginaEditable = {
  id: "asistente",
  titulo: "Asistente «Te ayudo a elegir»",
  ruta: "/",
  secciones: [
    { id: "general", titulo: "El panel", campos: Object.values(ASISTENTE_GENERAL) },
    ...GUION.map((p) => ({ id: `paso-${p.id}`, titulo: `Paso: ${NOMBRES_DE_PASO[p.id] ?? p.id}`, campos: camposDelPaso(p.id) })),
  ],
};
