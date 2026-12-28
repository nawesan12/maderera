import type { components } from "@/lib/api/tipos/whatsapp";
import { ZONA } from "@/lib/formato";

/**
 * Las veces que el bot pasó una conversación a una persona
 * (backend/internal/whatsapp/derivaciones.go), dichas en una línea para la
 * ficha de la bandeja: «El bot la pasó a una persona a las 15:20: pidió un
 * descuento · le contestó Vera a las 15:31». Puro.
 */

export type Derivacion = components["schemas"]["DetalleConversacion"]["derivaciones"][number];

const hora = new Intl.DateTimeFormat("es-AR", { timeZone: ZONA, hour: "2-digit", minute: "2-digit", hour12: false });
const dia = new Intl.DateTimeFormat("es-AR", { timeZone: ZONA, day: "2-digit", month: "2-digit" });
const diaClave = new Intl.DateTimeFormat("en-CA", { timeZone: ZONA, year: "numeric", month: "2-digit", day: "2-digit" });

/** «a las 15:20», «ayer a las 15:20» o «el 20/12 a las 15:20», en hora argentina. */
export function cuandoFue(fecha: string, ahora: Date = new Date()): string {
  const f = new Date(fecha);
  const a = `a las ${hora.format(f)}`;
  if (diaClave.format(f) === diaClave.format(ahora)) return a;
  if (diaClave.format(f) === diaClave.format(new Date(ahora.getTime() - 86_400_000))) return `ayer ${a}`;
  return `el ${dia.format(f)} ${a}`;
}

function nombreDePila(nombre: string | null): string | null {
  const n = nombre?.trim().split(/\s+/)[0];
  return n ? n : null;
}

/** Qué pasó después: quién la tomó y cómo terminó. */
function despues(d: Derivacion, ahora: Date): string[] {
  const partes: string[] = [];
  if (d.via === "enlace" && d.enlaceAbiertoAt) partes.push(`abrió el enlace ${cuandoFue(d.enlaceAbiertoAt, ahora)}`);
  if (d.tomadaAt) {
    const quien = nombreDePila(d.tomadaPor);
    const cuando = cuandoFue(d.tomadaAt, ahora);
    switch (d.tomadaComo) {
      case "telefono":
        partes.push(`le contestaron desde el teléfono ${cuando}`);
        break;
      case "asignada":
        partes.push(quien ? `se la asignaron a ${quien} ${cuando}` : `la asignaron ${cuando}`);
        break;
      case "atiendo":
        partes.push(quien ? `la tomó ${quien} ${cuando}` : `la tomó una persona ${cuando}`);
        break;
      default:
        partes.push(quien ? `le contestó ${quien} ${cuando}` : `le contestaron ${cuando}`);
    }
  }
  if (d.terminadaAt) {
    const cuando = cuandoFue(d.terminadaAt, ahora);
    partes.push(d.terminadaComo === "bot" ? `volvió al bot ${cuando}` : `resuelta ${cuando}`);
  } else if (!d.tomadaAt && d.via === "panel") {
    partes.push("nadie la tomó todavía");
  }
  return partes;
}

/** La línea de una derivación, con lo que pasó después. */
export function fraseDeLaDerivacion(d: Derivacion, ahora: Date = new Date()): string {
  const a = d.via === "enlace" ? "al WhatsApp de la persona" : "a una persona";
  return [`El bot la pasó ${a} ${cuandoFue(d.at, ahora)}: ${d.razon}`, ...despues(d, ahora)].join(" · ");
}
