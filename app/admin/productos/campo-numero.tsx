"use client";

import { useState, type InputHTMLAttributes } from "react";
import { numeroDelCampo, numeroParaElCampo } from "@/lib/catalogo/atributos";

/**
 * Un campo de número de la ficha que acepta la coma (la clienta, 8/12/2026:
 * «ningún campo numérico acepta la coma decimal»).
 *
 * Era `type="number"`, y el navegador rechaza la coma según el idioma del
 * sistema: «2,15» quedaba vacío sin decir nada. Ahora es texto con
 * `inputMode="decimal"` (el teclado numérico del teléfono, con coma) y se lee
 * con `numeroDelCampo`: «2,15», «18,5», «1.830» (mil ochocientos treinta).
 * Lo que no se entiende queda marcado y no se manda: el valor pasa a NaN y la
 * ficha no guarda hasta que se corrige.
 *
 * Con `metros`, el largo de una tira se escribe en metros («3,05») y se
 * guarda en mm: un número menor que 100 se toma en metros y uno mayor en mm,
 * así «3,05» y «3050» son el mismo largo, y «450» de una corredera sigue
 * siendo 450 mm.
 */
export function CampoNumero({
  valor,
  alCambiar,
  metros = false,
  invalido = false,
  className = "",
  ...resto
}: {
  valor: number | null;
  alCambiar: (n: number | null) => void;
  /** Se escribe y se muestra en metros; se guarda en mm. */
  metros?: boolean;
  /** El servidor lo rechazó. */
  invalido?: boolean;
} & Omit<InputHTMLAttributes<HTMLInputElement>, "value" | "onChange" | "type">) {
  const mostrar = (n: number | null) =>
    n === null || Number.isNaN(n) ? "" : metros ? numeroParaElCampo(n / 1000) : numeroParaElCampo(n);
  const [texto, setTexto] = useState(() => mostrar(valor));
  // Lo que valía la última vez que este campo lo escribió o lo mostró: si el
  // valor cambia desde afuera (copiar una fila, «Igualar»), se vuelve a
  // mostrar; mientras se escribe, no se pisa lo tipeado.
  const [visto, setVisto] = useState<number | null>(valor);
  if (!Object.is(valor, visto)) {
    setVisto(valor);
    if (!Number.isNaN(valor)) setTexto(mostrar(valor));
  }
  const ilegible = Number.isNaN(valor);

  function cambiar(t: string) {
    setTexto(t);
    const n = numeroDelCampo(t);
    let mm = n;
    if (n !== null && !Number.isNaN(n) && metros) mm = n < 100 ? Math.round(n * 1000) : n;
    if (n !== null && (Number.isNaN(n) || n < 0)) mm = NaN;
    setVisto(mm);
    alCambiar(mm);
  }

  return (
    <input
      {...resto}
      type="text"
      inputMode="decimal"
      autoComplete="off"
      value={texto}
      aria-invalid={invalido || ilegible || undefined}
      onChange={(e) => cambiar(e.target.value)}
      onBlur={(e) => {
        if (!Number.isNaN(valor)) setTexto(mostrar(valor));
        resto.onBlur?.(e);
      }}
      className={`${className} ${ilegible ? "ring-2 ring-destructive" : ""}`}
    />
  );
}
