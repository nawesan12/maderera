/**
 * Cuándo se puede retirar lo que se compra en el sitio (el rediseño del
 * checkout, 26/12/2026): lo que hay en la sucursal se prepara en un par de
 * horas de atención. Es una estimación para que la persona sepa si vuelve
 * hoy o mañana, no un compromiso: el aviso de «listo para retirar» lo manda
 * el local.
 *
 * Mismo horario que `lib/plazos.ts` (del brief): lunes a viernes de 8 a 16,
 * sábados de 8 a 12. Aritmética pura, sin zona horaria: se llama en el
 * navegador, que está en la hora de quien compra (Mar del Plata).
 */

const APERTURA = 8;
const PREPARAR_HORAS = 2;

function cierreDelDia(d: Date): number {
  if (d.getDay() === 0) return 0;
  return d.getDay() === 6 ? 12 : 16;
}

export interface Estimado {
  /** 0 = hoy, 1 = mañana, más = otro día. */
  dias: number;
  /** La fecha del día (para nombrarlo si no es hoy ni mañana). */
  fecha: Date;
  /** Desde qué hora, en punto. */
  hora: number;
}

/** El primer momento en que estaría listo para retirar. */
export function listoParaRetirar(ahora: Date): Estimado {
  const hoy = new Date(ahora.getFullYear(), ahora.getMonth(), ahora.getDate());
  const cierre = cierreDelDia(ahora);
  const desde = Math.max(ahora.getHours() + (ahora.getMinutes() > 0 ? 1 : 0), APERTURA);
  if (cierre > 0 && desde + PREPARAR_HORAS <= cierre) {
    return { dias: 0, fecha: hoy, hora: desde + PREPARAR_HORAS };
  }
  // Al día de atención siguiente, apenas abre y se prepara.
  const d = new Date(hoy);
  for (let i = 1; i <= 7; i++) {
    d.setDate(d.getDate() + 1);
    if (cierreDelDia(d) > 0) break;
  }
  const dias = Math.round((d.getTime() - hoy.getTime()) / 86_400_000);
  return { dias, fecha: d, hora: APERTURA + PREPARAR_HORAS };
}

const DIAS = ["domingo", "lunes", "martes", "miércoles", "jueves", "viernes", "sábado"];

/** «hoy», «mañana» o «el lunes». */
export function nombreDelDia(e: Estimado): string {
  if (e.dias === 0) return "hoy";
  if (e.dias === 1) return "mañana";
  return `el ${DIAS[e.fecha.getDay()]}`;
}
