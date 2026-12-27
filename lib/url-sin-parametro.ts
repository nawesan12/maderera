/**
 * La dirección sin un parámetro de la búsqueda, o null si no lo tenía. Para
 * los enlaces que abren algo una vez (`?trasladar=1`): ya abierto, el
 * parámetro sobra, y recargar lo volvía a abrir (jornada del depósito, 7).
 */
export function urlSinParametro(href: string, nombre: string): string | null {
  const url = new URL(href);
  if (!url.searchParams.has(nombre)) return null;
  url.searchParams.delete(nombre);
  return url.pathname + url.search + url.hash;
}
