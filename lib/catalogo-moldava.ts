/**
 * Las semanas del listado de quienes bajaron el catálogo de Moldava
 * (/admin/catalogo-moldava).
 *
 * El reporte de los lunes (backend/internal/contenido/catalogo_reporte.go)
 * cuenta de lunes a domingo en hora de Buenos Aires, y la campana lleva a
 * esa misma semana: los atajos de la pantalla tienen que cortar igual, o el
 * correo diría 4 y el panel 5.
 *
 * Todo trabaja con días `aaaa-mm-dd` y aritmética en UTC: el día ya viene
 * resuelto en hora argentina (`hoyEnArgentina`), y sumarle días con la zona
 * del proceso es lo que hace saltar una fecha cuando Next corre en UTC.
 */

export const RUTA_CATALOGO_MOLDAVA = "/admin/catalogo-moldava";

const DIA = /^\d{4}-\d{2}-\d{2}$/;

function partes(dia: string): [number, number, number] {
  const [a, m, d] = dia.split("-").map(Number);
  return [a, m, d];
}

/** Es un día de verdad (`2026-02-30` no). */
export function esDia(valor: string | null | undefined): valor is string {
  if (!valor || !DIA.test(valor)) return false;
  const [a, m, d] = partes(valor);
  const f = new Date(Date.UTC(a, m - 1, d));
  return f.getUTCFullYear() === a && f.getUTCMonth() === m - 1 && f.getUTCDate() === d;
}

/** `dia` más `n` días (n puede ser negativo). */
export function sumarDias(dia: string, n: number): string {
  const [a, m, d] = partes(dia);
  return new Date(Date.UTC(a, m - 1, d + n)).toISOString().slice(0, 10);
}

/** El lunes de la semana de `dia`. */
export function lunesDe(dia: string): string {
  const [a, m, d] = partes(dia);
  const desdeLunes = (new Date(Date.UTC(a, m - 1, d)).getUTCDay() + 6) % 7;
  return sumarDias(dia, -desdeLunes);
}

/** El listado con esos días puestos. */
export function enlaceDelListado(desde: string, hasta: string): string {
  return `${RUTA_CATALOGO_MOLDAVA}?desde=${desde}&hasta=${hasta}`;
}

export interface Atajo {
  etiqueta: string;
  desde: string;
  hasta: string;
}

/**
 * Los cortes de todos los días: la semana pasada es la del reporte del
 * lunes; los 30 días son lo que muestra la pantalla sin fechas.
 */
export function atajosDelListado(hoy: string): Atajo[] {
  const lunes = lunesDe(hoy);
  return [
    { etiqueta: "Esta semana", desde: lunes, hasta: hoy },
    { etiqueta: "Semana pasada", desde: sumarDias(lunes, -7), hasta: sumarDias(lunes, -1) },
    { etiqueta: "30 días", desde: sumarDias(hoy, -29), hasta: hoy },
  ];
}

/**
 * Las fechas de la URL, listas para la API: las dos o ninguna (la API pone
 * los últimos 30 días), y al revés se dan vuelta, como en el resto de los
 * filtros (`leerRango`). Una sola es ese día.
 */
export function leerDias(
  desde: string | undefined,
  hasta: string | undefined,
): { desde?: string; hasta?: string } {
  const a = esDia(desde) ? desde : undefined;
  const b = esDia(hasta) ? hasta : undefined;
  if (!a && !b) return {};
  const x = a ?? b!;
  const y = b ?? a!;
  return x <= y ? { desde: x, hasta: y } : { desde: y, hasta: x };
}

/** «1/12» para el resumen de la pantalla. */
export function diaCorto(dia: string): string {
  const [, m, d] = partes(dia);
  return `${d}/${m}`;
}
