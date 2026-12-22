/**
 * Formatos de la bandeja, del lado del cliente.
 *
 * `lib/formato.ts` no sirve acá para las fechas porque estos componentes son
 * "use client" y reciben las fechas ya serializadas; y `haceCuanto` de allá
 * espera un Date que puede venir null. Estas son las variantes que necesita la
 * bandeja, donde el tiempo se lee distinto: en un chat importa la hora del
 * mensaje, no cuántos días pasaron.
 */

import { ZONA } from "@/lib/formato";

const hora = new Intl.DateTimeFormat("es-AR", {
  timeZone: ZONA,
  hour: "2-digit",
  minute: "2-digit",
  hour12: false,
});

const diaMes = new Intl.DateTimeFormat("es-AR", {
  timeZone: ZONA,
  day: "2-digit",
  month: "2-digit",
});

const diaCompleto = new Intl.DateTimeFormat("es-AR", {
  timeZone: ZONA,
  weekday: "long",
  day: "numeric",
  month: "long",
});

const diaArgentino = new Intl.DateTimeFormat("en-CA", { timeZone: ZONA });

/** "hace 5 min" para la lista de conversaciones. */
export function haceCuanto(fecha: Date | string | null): string {
  if (!fecha) return "";

  const momento = typeof fecha === "string" ? new Date(fecha) : fecha;
  const minutos = Math.round((Date.now() - momento.getTime()) / 60000);

  if (minutos < 1) return "recién";
  if (minutos < 60) return `${minutos} min`;

  const horas = Math.round(minutos / 60);
  if (horas < 24) return hora.format(momento);

  const dias = Math.round(horas / 24);
  if (dias === 1) return "ayer";
  if (dias < 7) return `${dias} días`;

  return diaMes.format(momento);
}

/** Hora del mensaje dentro del hilo. */
export function horaMensaje(fecha: Date | string): string {
  return hora.format(typeof fecha === "string" ? new Date(fecha) : fecha);
}

/** Separador de día entre mensajes: "hoy", "ayer" o la fecha escrita. */
export function etiquetaDia(fecha: Date | string): string {
  const momento = typeof fecha === "string" ? new Date(fecha) : fecha;
  const hoy = new Date();

  // El día en la Argentina, no el de la máquina: el servidor corre en UTC y
  // de 21 a 24 decía «Ayer» donde el navegador dice «Hoy».
  const dia = (d: Date) => diaArgentino.format(d);

  if (dia(momento) === dia(hoy)) return "Hoy";
  if (dia(momento) === dia(new Date(hoy.getTime() - 86_400_000))) return "Ayer";

  return diaCompleto.format(momento);
}

/** Número legible a partir del JID de WhatsApp. */
export function jidCorto(waJid: string): string {
  const digitos = waJid.split("@")[0].replace(/\D/g, "");
  if (digitos.length < 10) return waJid;

  const sinPais = digitos.startsWith("549")
    ? digitos.slice(3)
    : digitos.replace(/^54/, "");

  const area = sinPais.slice(0, 3);
  const resto = sinPais.slice(3);

  return `${area} ${resto.slice(0, resto.length - 4)}-${resto.slice(-4)}`;
}

/** Cuántas horas quedan de la ventana de 24 h para contestar con texto libre. */
export function horasDeVentana(ultimoEntranteAt: Date | string | null): number {
  if (!ultimoEntranteAt) return 0;

  const momento =
    typeof ultimoEntranteAt === "string"
      ? new Date(ultimoEntranteAt)
      : ultimoEntranteAt;

  const restantes = 24 - (Date.now() - momento.getTime()) / 3_600_000;
  return Math.max(Math.floor(restantes), 0);
}

/** Un pedazo de un mensaje, en negrita o no. */
export interface TramoDeMensaje {
  texto: string;
  negrita: boolean;
}

// Lo que WhatsApp pone en negrita: entre asteriscos, sin espacio pegado a
// los asteriscos y en un mismo renglón («*Fenólico 18 mm*»).
const NEGRITA = /\*([^*\s](?:[^*\n]*[^*\s])?)\*/g;

/**
 * El mensaje partido como lo muestra WhatsApp: el bot escribe los productos
 * en negrita, y en la bandeja se veían los asteriscos.
 */
export function tramosDeWhatsapp(texto: string): TramoDeMensaje[] {
  const tramos: TramoDeMensaje[] = [];
  let desde = 0;
  for (const m of texto.matchAll(NEGRITA)) {
    const i = m.index ?? 0;
    if (i > desde) tramos.push({ texto: texto.slice(desde, i), negrita: false });
    tramos.push({ texto: m[1]!, negrita: true });
    desde = i + m[0].length;
  }
  if (desde < texto.length) tramos.push({ texto: texto.slice(desde), negrita: false });
  return tramos;
}

// Una dirección web: http(s) hasta el primer espacio. El punto, la coma o el
// paréntesis del final son de la oración, no del enlace.
const ENLACE = /https?:\/\/[^\s<>"]+[^\s<>".,;:!?)»]/g;

/**
 * Un pedazo de texto partido en sus enlaces: el plano de corte que mandó el
 * bot, la publicación que pegó el cliente. En la bandeja eran texto y había
 * que copiarlos a mano (casos de la bandeja, 3).
 */
export function conEnlaces(texto: string): { texto: string; url: string | null }[] {
  const partes: { texto: string; url: string | null }[] = [];
  let desde = 0;
  for (const m of texto.matchAll(ENLACE)) {
    const i = m.index ?? 0;
    if (i > desde) partes.push({ texto: texto.slice(desde, i), url: null });
    partes.push({ texto: m[0], url: m[0] });
    desde = i + m[0].length;
  }
  if (desde < texto.length) partes.push({ texto: texto.slice(desde), url: null });
  return partes;
}

/** El mensaje sin las marcas de negrita, para la vista previa de la lista. */
export function sinMarcasDeWhatsapp(texto: string): string {
  return texto.replace(NEGRITA, "$1");
}

/**
 * Otra persona del equipo está con esta conversación: le contestó hace menos
 * de media hora, o la tiene asignada. Se dice arriba del campo para que dos
 * no le contesten lo mismo al cliente (casos de la bandeja, 7).
 */
export function otraPersonaAtendiendo(
  detalle: {
    asignadoAUserId: string | null;
    mensajes: { direccion: string; origen: string | null; enviadoPor: string | null; ocurridoAt: Date | string }[];
  },
  personal: { id: string; nombre: string }[],
  usuarioId: string,
  ahora = Date.now(),
): string | null {
  const yo = personal.find((p) => p.id === usuarioId)?.nombre ?? null;
  for (let i = detalle.mensajes.length - 1; i >= 0; i--) {
    const m = detalle.mensajes[i];
    if (m.direccion !== "saliente" || m.origen !== "panel" || !m.enviadoPor) continue;
    const minutos = Math.floor((ahora - new Date(m.ocurridoAt).getTime()) / 60_000);
    if (minutos > 30 || m.enviadoPor === yo) break;
    return `${primerNombre(m.enviadoPor)} le contestó ${minutos < 1 ? "recién" : `hace ${minutos} min`}`;
  }
  if (detalle.asignadoAUserId && detalle.asignadoAUserId !== usuarioId) {
    const quien = personal.find((p) => p.id === detalle.asignadoAUserId)?.nombre;
    if (quien) return `La atiende ${primerNombre(quien)}`;
  }
  return null;
}

export function primerNombre(nombre: string): string {
  return nombre.trim().split(/\s+/)[0] || nombre;
}
