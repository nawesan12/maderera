import type { CSSProperties } from "react";

/**
 * La cifra grande de una tarjeta («Me deben», «IVA a pagar», «Cobrado»), que
 * entra siempre en su tarjeta.
 *
 * Con la base de un año (docs/recorrido-con-volumen.md), «$ 320.393.234,10»
 * en 34 px medía 360 px y la tarjeta 230: se salía por el costado y, en el
 * inicio, daba scroll lateral a 1280. Achicar el tamaño para todos apagaba
 * la cifra chica, que es la de todos los días; cortarla con «…» escondía
 * justo los millones.
 *
 * La letra de las cifras es monoespaciada (Geist Mono: cada carácter mide
 * 0,6 em), así que el ancho sale de contar caracteres: la cifra va en su
 * tamaño (`tope`) mientras entre, y si no, en el que hace falta para que
 * entre entera (`.cifra-grande` en globals.css, con una consulta de
 * contenedor). Sin JavaScript y sin medir en el navegador.
 */
export function CifraGrande({
  children,
  tope = 34,
  className = "",
}: {
  /** La cifra ya escrita («$ 1.234,50»). */
  children: string;
  /** El tamaño, en px, cuando entra. */
  tope?: number;
  /** Peso, color y espaciado; el tamaño lo pone el componente. */
  className?: string;
}) {
  const estilo = { "--cifra-largo": children.length, "--cifra-tope": `${tope}px` } as CSSProperties;
  return (
    <span className="cifra-grande" style={estilo}>
      <span className={`tabular ${className}`}>{children}</span>
    </span>
  );
}
