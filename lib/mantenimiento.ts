/**
 * Cómo se dice cuánto le falta a una tarea de mantenimiento (casos de la
 * cuarta tanda, 78). La misma frase en la pantalla de mantenimiento y en el
 * aviso del taller.
 */

/** «12,5 m» por debajo de 100; de ahí para arriba, sin decimales. */
export function metros(n: number): string {
  return `${n.toLocaleString("es-AR", { maximumFractionDigits: Math.abs(n) < 100 ? 1 : 0 })} m`;
}

export function cuantoFalta(t: { metros: number; cadaMetros: number }): string {
  const falta = t.cadaMetros - t.metros;
  if (falta > 0.05) return `faltan ${metros(falta)}`;
  if (falta > -0.05) return "toca hoy";
  return `pasada por ${metros(-falta)}`;
}
