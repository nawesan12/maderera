import type { components } from "@/lib/api/tipos/whatsapp";
import { formatearImporte, plural } from "@/lib/formato";

/**
 * Lo que se dice del resumen del bot (backend/internal/whatsapp/resumen_del_bot.go),
 * en palabras de la dueña: «Hoy el bot atendió 34 personas», «28 las
 * resolvió solo», «2 esperan respuesta». Puro, para el inicio y la bandeja.
 */

export type ResumenDelBot = components["schemas"]["ResumenDelBot"];
export type CifrasDelBot = components["schemas"]["CifrasDelBot"];

/** «Hoy el bot atendió 34 personas»; sin nadie, «Hoy todavía no escribió nadie». */
export function titularDelDia(c: CifrasDelBot): string {
  if (c.personas === 0) return "Hoy todavía no escribió nadie";
  return `Hoy el bot atendió ${plural(c.personas, "persona")}`;
}

/** Las tres cifras de abajo del titular, con su texto. */
export function partesDelDia(c: CifrasDelBot): { clave: "solo" | "persona" | "esperan"; cantidad: number; texto: string }[] {
  if (c.personas === 0) return [];
  const partes: ReturnType<typeof partesDelDia> = [
    { clave: "solo", cantidad: c.solo, texto: c.solo === 1 ? "la resolvió solo" : "las resolvió solo" },
    { clave: "persona", cantidad: c.conPersona, texto: c.conPersona === 1 ? "pidió una persona" : "pidieron una persona" },
  ];
  // Las que esperan son lo urgente: van aunque sean cero si alguien pidió
  // una persona, para que «0 en Para contestar» diga que está todo
  // contestado. Son las de esa lista ahora, no una parte de «pidieron una
  // persona»: también las que pidieron ayer o las que alguien tiene
  // asignadas, así que pueden ser más (revisión del 27/12). El texto nombra
  // la lista para que no se lea como una parte de la cifra de al lado.
  if (c.conPersona > 0 || c.esperan > 0) {
    partes.push({ clave: "esperan", cantidad: c.esperan, texto: "en Para contestar" });
  }
  return partes;
}

/**
 * Lo que vendió, en una frase: «Mandó 3 links de pago: 2 pagados por
 * $ 150.000» o null si no armó nada. Los presupuestos y carritos van aparte.
 */
export function ventasDelDia(c: CifrasDelBot): string | null {
  if (c.links === 0) return null;
  const links = `Mandó ${plural(c.links, "link")} de pago`;
  if (c.pagados === 0) return `${links}: todavía sin pagar`;
  return `${links}: ${c.pagados === c.links && c.links > 1 ? "todos pagados" : plural(c.pagados, "pagado")} por ${formatearImporte(c.cobrado)}`;
}

/** «Armó 2 presupuestos y dejó 1 carrito sin terminar», o null. */
export function armadoDelDia(c: CifrasDelBot): string | null {
  const partes: string[] = [];
  if (c.presupuestos > 0) partes.push(`armó ${plural(c.presupuestos, "presupuesto")} para revisar`);
  if (c.carritosAbiertos > 0) partes.push(`${plural(c.carritosAbiertos, "carrito")} sin terminar`);
  if (partes.length === 0) return null;
  const frase = partes.join(" y ");
  return frase[0].toUpperCase() + frase.slice(1);
}

/** «pidió un descuento» → «Pidió un descuento»: las razones del bot vienen en minúscula. */
export function conMayuscula(texto: string): string {
  return texto ? texto[0].toUpperCase() + texto.slice(1) : texto;
}

/** «En los últimos 7 días: 180 personas, 150 resueltas por el bot». */
export function fraseDeLaSemana(s: CifrasDelBot): string | null {
  if (s.personas === 0) return null;
  const solas = s.solo === 1 ? "1 resuelta por el bot" : `${s.solo} resueltas por el bot`;
  return `En los últimos 7 días: ${plural(s.personas, "persona")}, ${solas}`;
}
