import { Fragment } from "react";

/**
 * Un texto editable con sus saltos de línea: cada uno es un <br />. Es lo que
 * deja a la clienta partir un título en dos renglones desde el panel sin
 * escribir HTML.
 */
export function ConSaltos({ texto }: { texto: string }) {
  const renglones = texto.split("\n");
  return (
    <>
      {renglones.map((r, i) => (
        <Fragment key={i}>
          {i > 0 && <br />}
          {r}
        </Fragment>
      ))}
    </>
  );
}
