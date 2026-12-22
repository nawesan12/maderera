/**
 * Los meses como se dicen en el panel. Va aparte del selector de mes
 * (components/admin/selector-de-mes.tsx, que es del navegador) para que una
 * página del servidor también pueda usarlo: «Comprado y vendido» se rompía
 * al llamar a una función de un archivo «use client» (22/12/2026).
 */
const NOMBRE_DEL_MES = new Intl.DateTimeFormat("es-AR", { month: "long", year: "numeric", timeZone: "UTC" });

/** «2026-11» → «noviembre de 2026». */
export function nombreDelMes(clave: string): string {
  const [a, m] = clave.split("-").map(Number);
  return NOMBRE_DEL_MES.format(new Date(Date.UTC(a, m - 1, 1)));
}
