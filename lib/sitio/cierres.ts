import { rellenar } from "./editables/rellenar";

/**
 * Cómo se dice un cierre del local (vacaciones, feriado) en el sitio. Pura:
 * la usan el aviso de arriba, Sucursales y la vista previa del panel.
 */
export interface CierreParaDecir {
  desde: string;
  hasta: string;
  vuelta: string;
  sucursalNombre: string | null;
  motivo: string;
  fase: "antes" | "durante" | "pasado";
}

const DIAS = ["domingo", "lunes", "martes", "miércoles", "jueves", "viernes", "sábado"];

/** «2026-12-24» → «jueves 24/12». Sin la hora de nadie: la fecha es de acá. */
export function diaDicho(iso: string): string {
  const [a, m, d] = iso.split("-").map(Number);
  if (!a || !m || !d) return iso;
  const dia = new Date(Date.UTC(a, m - 1, d)).getUTCDay();
  return `${DIAS[dia]} ${d}/${m}`;
}

export interface PlantillasDeCierre {
  durante: string;
  antes: string;
  unDia: string;
}

/** La frase del aviso; con una sola sucursal, va su nombre adelante. */
export function textoDelCierre(c: CierreParaDecir, p: PlantillasDeCierre): string {
  const plantilla = c.fase === "durante" ? p.durante : c.desde === c.hasta ? p.unDia : p.antes;
  const texto = rellenar(plantilla, {
    motivo: c.motivo.trim(),
    desde: diaDicho(c.desde),
    hasta: diaDicho(c.hasta),
    vuelta: diaDicho(c.vuelta),
  })
    .replace(/\s+([.,])/g, "$1")
    .replace(/\s{2,}/g, " ")
    .trim();
  return c.sucursalNombre ? `${c.sucursalNombre}: ${texto.charAt(0).toLowerCase()}${texto.slice(1)}` : texto;
}
