import { Fragment } from "react";
import { ConSaltos } from "@/components/sitio/con-saltos";

/**
 * Un texto largo editable, con lo justo de formato para que la clienta no
 * tenga que escribir HTML: una línea en blanco abre otro párrafo y lo que va
 * entre dobles asteriscos (**así**) sale en negrita. Un salto suelto es un
 * <br />, como en `ConSaltos`.
 */
export function Parrafos({ texto, className }: { texto: string; className?: string }) {
  return (
    <>
      {texto
        .split(/\n[ \t]*\n/)
        .filter((p) => p.trim())
        .map((p, i) => (
          <p key={i} className={className}>
            <ConNegritas texto={p.trim()} />
          </p>
        ))}
    </>
  );
}

/** Un renglón con sus **negritas** y sus saltos, sin el <p> alrededor. */
export function ConNegritas({ texto }: { texto: string }) {
  return (
    <>
      {texto.split(/\*\*([\s\S]+?)\*\*/).map((tramo, i) =>
        i % 2 === 1 ? (
          <strong key={i}>
            <ConSaltos texto={tramo} />
          </strong>
        ) : (
          <Fragment key={i}>
            <ConSaltos texto={tramo} />
          </Fragment>
        ),
      )}
    </>
  );
}
