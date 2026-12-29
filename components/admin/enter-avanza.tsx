"use client";

import { useEffect } from "react";
import { avanzaConEnter, enviaConCtrlEnter, siguienteCampo } from "@/lib/teclado/avance";

/** Lo que puede recibir el foco dentro de un formulario, en orden de tabulación. */
const FOCUSABLES =
  "input:not([type=hidden]), select, textarea, button:not([type=button])";

/**
 * Los campos del formulario por los que avanza Enter, en orden. `actual`
 * cuenta aunque no se vea (es donde está el foco).
 */
export function camposDelFormulario(
  formulario: HTMLFormElement,
  actual?: HTMLElement,
): HTMLElement[] {
  return Array.from(formulario.querySelectorAll<HTMLElement>(FOCUSABLES)).filter(
    (el) =>
      !(el as HTMLInputElement).disabled &&
      el.getAttribute("aria-hidden") !== "true" &&
      // `offsetParent` en nulo es la forma barata de saber que no se ve.
      (el.offsetParent !== null || el === actual),
  );
}

/**
 * El formulario de un campo: el de adentro, o el que nombra con `form="…"`
 * («Lo que entró al banco» en Cobranzas vive fuera de su formulario, y
 * Ctrl + Enter no hacía nada).
 */
function formularioDe(objetivo: EventTarget | null): HTMLFormElement | null {
  if (!(objetivo instanceof HTMLElement)) return null;
  const propio = (objetivo as HTMLInputElement).form;
  return propio instanceof HTMLFormElement ? propio : objetivo.closest("form");
}

/** El primer botón que envía el formulario, esté adentro o lo nombre con `form="…"`. */
function botonDeEnviar(formulario: HTMLFormElement): HTMLButtonElement | null {
  for (const el of Array.from(formulario.elements)) {
    if (el instanceof HTMLButtonElement && el.type === "submit") return el;
  }
  return null;
}

/** Pone el foco en un campo y deja su valor seleccionado. */
export function enfocarCampo(siguiente: HTMLElement) {
  siguiente.focus();
  // Dejar el valor seleccionado convierte "corregir" en "escribir encima",
  // que es como se carga cuando se va rápido.
  if (
    siguiente instanceof HTMLInputElement &&
    siguiente.type !== "checkbox" &&
    siguiente.type !== "radio"
  ) {
    siguiente.select?.();
  }
}

/**
 * Enter pasa al campo siguiente, en todo el panel.
 *
 * **Va una sola vez, en el layout**, y no formulario por formulario. Son más de
 * veinte pantallas de carga y la regla es la misma en todas; repetirla en cada
 * una garantizaba que tres quedaran distintas. El comportamiento es el que pidió
 * la clienta: se carga un dato, Enter, el siguiente, y en el último Enter envía.
 *
 * Tres cuidados, que son los que hacen que esto no rompa nada de lo que ya
 * andaba:
 *
 * 1. **Si alguien ya atendió la tecla, no se hace nada.** El buscador de
 *    productos usa Enter para elegir de la lista, el despiece del mostrador para
 *    agregar otra medida. Todos ésos llaman a `preventDefault`, así que se los
 *    reconoce por `defaultPrevented` y se los deja pasar.
 * 2. **Solo adentro de un formulario.** Fuera de uno, Enter no tiene a dónde
 *    avanzar ni qué enviar.
 * 3. **Cada campo puede optar por salirse** con `data-enter="enviar"`.
 *
 * Los campos escondidos o deshabilitados no cuentan: avanzar a uno de ésos deja
 * el foco en la nada y parece que la tecla no hizo nada.
 */
export function EnterAvanza() {
  useEffect(() => {
    function alTeclear(evento: KeyboardEvent) {
      if (evento.key !== "Enter") return;
      // Ctrl + Enter envía el formulario, como cobra en el mostrador.
      if (enviaConCtrlEnter(evento)) {
        const destino = formularioDe(evento.target);
        // Un botón de enviar apagado no se saltea: requestSubmit mandaría igual.
        const boton = destino ? botonDeEnviar(destino) : null;
        if (destino && boton && !boton.disabled) {
          evento.preventDefault();
          destino.requestSubmit(boton);
        }
        return;
      }
      if (evento.defaultPrevented) return;
      // Alt + Enter y Mayús + Enter son de cada pantalla (la media placa).
      if (evento.ctrlKey || evento.metaKey || evento.altKey || evento.shiftKey) {
        return;
      }

      const activo = evento.target;
      if (!(activo instanceof HTMLElement)) return;

      const campo = activo as HTMLInputElement;

      if (
        !avanzaConEnter({
          etiqueta: campo.tagName,
          tipo: campo.type,
          comportamiento: campo.dataset.enter,
        })
      ) {
        return;
      }

      const formulario = campo.closest("form");
      if (!formulario) return;

      const siguiente = siguienteCampo(camposDelFormulario(formulario, campo), campo);

      // En el último no se hace nada: Enter envía, que es lo que se espera
      // después de cargar el último dato.
      if (!siguiente) return;

      evento.preventDefault();
      enfocarCampo(siguiente);
    }

    window.addEventListener("keydown", alTeclear);
    return () => window.removeEventListener("keydown", alTeclear);
  }, []);

  return null;
}
