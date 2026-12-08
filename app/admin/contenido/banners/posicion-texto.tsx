"use client";

import { useRef, type KeyboardEvent } from "react";
import {
  POSICIONES,
  nombreDePosicion,
  partes,
  type PosicionTexto,
} from "@/lib/banner-texto";

/**
 * Dónde va el texto: una grilla de nueve, con la forma del banner.
 *
 * Es el control de alineación de cualquier programa de diseño, que la clienta
 * ya conoce: se toca el lugar, no se lee una lista de nueve opciones. Cada
 * casilla dibuja los renglones apoyados del lado que corresponde, así se ve
 * qué hace antes de tocarla.
 *
 * Con teclado se mueve con las flechas en las dos direcciones (es una sola
 * parada de Tab, como un grupo de radios), y viaja con el formulario en un
 * campo escondido.
 */
export function PosicionDelTexto({
  valor,
  alCambiar,
  idEtiqueta,
}: {
  valor: PosicionTexto;
  alCambiar: (p: PosicionTexto) => void;
  /** El id del texto que nombra al grupo. */
  idEtiqueta: string;
}) {
  const casillas = useRef<(HTMLButtonElement | null)[]>([]);

  function mover(e: KeyboardEvent, indice: number) {
    const fila = Math.floor(indice / 3);
    const columna = indice % 3;
    const destino = {
      ArrowLeft: fila * 3 + Math.max(0, columna - 1),
      ArrowRight: fila * 3 + Math.min(2, columna + 1),
      ArrowUp: Math.max(0, fila - 1) * 3 + columna,
      ArrowDown: Math.min(2, fila + 1) * 3 + columna,
      Home: fila * 3,
      End: fila * 3 + 2,
    }[e.key];
    if (destino === undefined) return;
    e.preventDefault();
    alCambiar(POSICIONES[destino]);
    casillas.current[destino]?.focus();
  }

  return (
    <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
      <input type="hidden" name="posicionTexto" value={valor} />
      <div
        role="radiogroup"
        aria-labelledby={idEtiqueta}
        className="tarjeta-hundida grid h-[140px] w-[240px] shrink-0 grid-cols-3 grid-rows-3 gap-1 rounded-xl p-1.5"
      >
        {POSICIONES.map((p, i) => {
          const elegida = p === valor;
          const [h] = partes(p);
          return (
            <button
              key={p}
              ref={(b) => {
                casillas.current[i] = b;
              }}
              type="button"
              role="radio"
              aria-checked={elegida}
              aria-label={nombreDePosicion(p)}
              tabIndex={elegida ? 0 : -1}
              onClick={() => alCambiar(p)}
              onKeyDown={(e) => mover(e, i)}
              className={`group/casilla flex flex-col justify-center gap-[3px] rounded-md px-2.5 transition-colors focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-accion ${
                { izquierda: "items-start", centro: "items-center", derecha: "items-end" }[h]
                // `bg-(--accion)` y no `bg-accion`: esa clase le pone el
                // relieve de los botones de acción (globals.css). La grilla
                // mide 140 de alto porque cada botón del panel mide 40 como
                // mínimo; más bajita, la casilla se salía.
              } ${elegida ? "bg-(--accion) shadow-sm" : "hover:bg-muted"}`}
            >
              {/* Los renglones: el título más largo, la bajada más corta. */}
              <span
                aria-hidden
                className={`block h-[3px] w-6 rounded-full ${
                  elegida ? "bg-white" : "bg-foreground/20 group-hover/casilla:bg-foreground/40"
                }`}
              />
              <span
                aria-hidden
                className={`block h-[3px] w-3.5 rounded-full ${
                  elegida ? "bg-white/75" : "bg-foreground/12 group-hover/casilla:bg-foreground/30"
                }`}
              />
            </button>
          );
        })}
      </div>
      <p className="text-[15px] font-medium text-muted-foreground" aria-hidden>
        {nombreDePosicion(valor)}
      </p>
    </div>
  );
}
