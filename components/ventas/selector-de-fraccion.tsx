"use client";

import { useRef, type KeyboardEvent } from "react";
import {
  SIMBOLO_DE_FRACCION,
  baseDe,
  fraccionesQueVende,
  nombreDePresentacion,
  orientacionDe,
  presentacionDe,
  type FraccionQueSeVende,
  type Orientacion,
  type Presentacion,
} from "@/lib/ventas/forma-de-venta";

/**
 * En qué pedazo se vende la placa del renglón: «Entera / ½ / ⅓ / ⅔ / ¼ / ¾»,
 * solo con las fracciones que tiene el producto, y para qué lado se parte
 * (decisión del 31/12/2026). Lo usan el presupuesto del panel y el
 * mostrador, igual que la tienda.
 *
 * Con el teclado: las flechas eligen la fracción, L, A y C el lado (largo,
 * ancho, cruz), y Enter o Esc devuelven el foco a quien llama (`alSalir`).
 * El foco vive en la opción elegida (`data-foco`), así un atajo lo encuentra.
 */
export function SelectorDeFraccion({
  fracciones,
  valor,
  alCambiar,
  nombre,
  dataFoco,
  alSalir,
}: {
  /** Las fracciones del producto (products.fracciones). */
  fracciones: readonly string[] | null | undefined;
  valor: Presentacion;
  alCambiar: (p: Presentacion) => void;
  /** De qué es, para el lector de pantalla: «MDF 18 mm». */
  nombre: string;
  dataFoco?: string;
  alSalir?: () => void;
}) {
  const opciones: (FraccionQueSeVende | null)[] = [null, ...fraccionesQueVende(fracciones)];
  const base = baseDe(valor);
  const lado = orientacionDe(valor) ?? "largo";
  const lados: Orientacion[] = base === "1/4" ? ["largo", "ancho", "cruz"] : ["largo", "ancho"];
  const botones = useRef<(HTMLButtonElement | null)[]>([]);
  const elegida = Math.max(0, opciones.indexOf(base));

  function elegir(i: number) {
    const b = opciones[(i + opciones.length) % opciones.length];
    alCambiar(presentacionDe(b, lado));
    botones.current[(i + opciones.length) % opciones.length]?.focus();
  }

  function teclas(e: KeyboardEvent<HTMLButtonElement>, i: number) {
    const k = e.key.toLowerCase();
    if (e.altKey || e.ctrlKey || e.metaKey) return;
    if (k === "arrowright" || k === "arrowdown") {
      e.preventDefault();
      elegir(i + 1);
    } else if (k === "arrowleft" || k === "arrowup") {
      e.preventDefault();
      elegir(i - 1);
    } else if (k === "home" || k === "end") {
      e.preventDefault();
      elegir(k === "home" ? 0 : opciones.length - 1);
    } else if (base && (k === "l" || k === "a" || (k === "c" && base === "1/4"))) {
      e.preventDefault();
      alCambiar(presentacionDe(base, k === "l" ? "largo" : k === "a" ? "ancho" : "cruz"));
    } else if (k === "enter" || k === "escape") {
      if (!alSalir) return;
      e.preventDefault();
      alSalir();
    }
  }

  const chip = (activa: boolean) =>
    `inline-flex h-11 min-w-9 items-center justify-center rounded-md px-1.5 text-base transition-colors sm:h-9 sm:min-w-10 sm:px-2.5 ${
      activa
        ? "bg-card font-semibold text-foreground shadow-[var(--sombra-hoja)]"
        : "text-muted-foreground hover:text-foreground"
    }`;

  return (
    <span className="flex flex-wrap items-center gap-1.5">
      <span role="radiogroup" aria-label={`En qué se vende ${nombre}`} className="inline-flex flex-wrap rounded-lg bg-hundida p-0.5">
        {opciones.map((b, i) => {
          const activa = i === elegida;
          return (
            <button
              key={b ?? "entera"}
              ref={(el) => {
                botones.current[i] = el;
              }}
              type="button"
              role="radio"
              aria-checked={activa}
              aria-label={b ? (nombreDePresentacion(presentacionDe(b, "largo")) ?? b).split(",")[0] : "Placa entera"}
              tabIndex={activa ? 0 : -1}
              data-foco={activa ? dataFoco : undefined}
              onClick={() => elegir(i)}
              onKeyDown={(e) => teclas(e, i)}
              className={chip(activa)}
            >
              {b ? <span className="text-xl leading-none">{SIMBOLO_DE_FRACCION[b]}</span> : "Entera"}
            </button>
          );
        })}
      </span>
      {base && (
        <span role="radiogroup" aria-label="Para qué lado se parte" className="inline-flex rounded-lg bg-hundida p-0.5">
          {lados.map((l) => (
            <button
              key={l}
              type="button"
              role="radio"
              aria-checked={l === lado}
              tabIndex={l === lado ? 0 : -1}
              onClick={() => alCambiar(presentacionDe(base, l))}
              onKeyDown={(e) => {
                if (e.key === "ArrowRight" || e.key === "ArrowLeft") {
                  e.preventDefault();
                  const j = lados.indexOf(l) + (e.key === "ArrowRight" ? 1 : -1);
                  alCambiar(presentacionDe(base, lados[(j + lados.length) % lados.length]));
                } else if ((e.key === "Enter" || e.key === "Escape") && alSalir) {
                  e.preventDefault();
                  alSalir();
                }
              }}
              className={chip(l === lado)}
            >
              {l === "largo" ? "Largo" : l === "ancho" ? "Ancho" : "Cruz"}
            </button>
          ))}
        </span>
      )}
    </span>
  );
}
