/**
 * La cabecera del bloque plegado de avisos del cierre.
 *
 * Cuando todos son notas (la diferencia ya asentada, el paquete armado de
 * nuevo) no hay nada que hacer: dice «N notas del cierre» y va con el estilo
 * de nota, sin el color de advertencia (recorrido del 29/12/2026: decía
 * «notas» en ámbar). Cerrado el mes, «antes de cerrar» ya no es: son los que
 * quedaron (la jornada del contador, 27/12).
 */
export function cabeceraDeLosAvisos({
  total,
  cuentan,
  cerrado,
}: {
  /** Todos los avisos de este mes, notas incluidas. */
  total: number;
  /** Los que no son notas. */
  cuentan: number;
  cerrado: boolean;
}): { titulo: string; soloNotas: boolean } {
  if (cuentan === 0) return { titulo: total === 1 ? "1 nota del cierre" : `${total} notas del cierre`, soloNotas: true };
  const n = cuentan === 1 ? "1 aviso" : `${cuentan} avisos`;
  if (cerrado) return { titulo: `${n} ${cuentan === 1 ? "quedó" : "quedaron"} al cerrar`, soloNotas: false };
  return { titulo: `${n} antes de cerrar`, soloNotas: false };
}
