/**
 * Lo que hace falta para mostrar un texto editable que ya llegó resuelto,
 * sin traer el registro entero: los componentes de cliente importan esto y
 * no `catalogo.ts`, que con sus valores de siempre pesaría en el navegador.
 */

/**
 * Reemplaza {nombre} por su valor, como `tx.con`. Un marcador sin valor queda
 * escrito, así se nota.
 */
export function rellenar(texto: string, valores: Record<string, string | number>): string {
  return texto.replace(/\{(\w+)\}/g, (m, k: string) => (k in valores ? String(valores[k]) : m));
}

/** Los renglones de un «.parrafo»: uno por ítem o por párrafo, sin los vacíos. */
export function renglones(texto: string): string[] {
  return texto
    .split("\n")
    .map((r) => r.trim())
    .filter(Boolean);
}

/**
 * Parte un texto en sus pedazos y sus marcadores: «Si tenés cuenta, {entrar}
 * para…» da ["Si tenés cuenta, ", {marcador: "entrar"}, " para…"]. Sirve para
 * poner un enlace o una cifra donde la clienta dejó el marcador.
 */
export function partes(texto: string): (string | { marcador: string })[] {
  return texto
    .split(/(\{\w+\})/)
    .filter((p) => p !== "")
    .map((p) => {
      const m = p.match(/^\{(\w+)\}$/);
      return m ? { marcador: m[1]! } : p;
    });
}
