"use client";

import { useLayoutEffect, useRef } from "react";

/**
 * Un texto que se escribe directo sobre la vista previa del carrusel, con la
 * letra del sitio.
 *
 * `contentEditable` y no un `<input>` encima: un input no parte el título en
 * renglones como lo hace el banner, y lo que se ve mientras se escribe tiene
 * que ser lo que va a salir. Lo que lo hace confiable:
 *
 * - Es **texto plano**: pegar desde Word o desde una página no trae negritas
 *   ni colores, y Enter no parte el renglón (termina de escribir).
 * - **Controlado a medias**: lo que se escribe sube con `alCambiar`, y el DOM
 *   se pisa solo si el valor cambió desde afuera (el campo del formulario).
 *   Pisarlo en cada letra mandaba el cursor al principio.
 * - Respeta el tope de Go: más largo no se guarda.
 */
export function TextoEditable({
  valor,
  alCambiar,
  etiqueta,
  placeholder,
  largo,
  id,
  invalido = false,
}: {
  valor: string;
  alCambiar: (v: string) => void;
  /** Para el lector de pantalla: «Título», «Bajada»… */
  etiqueta: string;
  placeholder: string;
  largo: number;
  id?: string;
  invalido?: boolean;
}) {
  const ref = useRef<HTMLSpanElement>(null);

  useLayoutEffect(() => {
    const el = ref.current;
    if (el && el.textContent !== valor) el.textContent = valor;
  }, [valor]);

  function alEscribir(el: HTMLSpanElement) {
    let t = (el.textContent ?? "").replace(/[\r\n]+/g, " ");
    if (t.length > largo) {
      t = t.slice(0, largo);
      el.textContent = t;
      cursorAlFinal(el);
    }
    // Sin texto, el navegador deja un <br> y `:empty` deja de valer.
    if (t === "" && el.innerHTML !== "") el.innerHTML = "";
    alCambiar(t);
  }

  return (
    <span
      ref={ref}
      id={id}
      role="textbox"
      aria-label={etiqueta}
      aria-multiline={false}
      aria-invalid={invalido || undefined}
      contentEditable="plaintext-only"
      suppressContentEditableWarning
      spellCheck
      data-placeholder={placeholder}
      data-vacio={valor === "" ? "" : undefined}
      onInput={(e) => alEscribir(e.currentTarget)}
      onKeyDown={(e) => {
        if (e.key === "Enter" || e.key === "Escape") {
          e.preventDefault();
          e.currentTarget.blur();
        }
      }}
      onPaste={(e) => {
        e.preventDefault();
        const t = e.clipboardData.getData("text/plain").replace(/\s+/g, " ");
        // insertText deja el deshacer del navegador andando, a diferencia de
        // pisar el texto a mano.
        document.execCommand("insertText", false, t);
      }}
      onDrop={(e) => e.preventDefault()}
      // Todo a tamaño del sitio: la vista previa lo achica a la mitad o menos,
      // así que el contorno va grueso para que se vea después de escalar.
      className={`inline-block min-w-[1ch] cursor-text rounded-[6px] outline-offset-[6px] transition-[outline-color] hover:outline-[3px] hover:outline-dashed hover:outline-white/70 focus:outline-[4px] focus:outline-solid focus:outline-white data-[vacio]:before:text-white/55 data-[vacio]:before:content-[attr(data-placeholder)] ${
        invalido ? "outline-[4px] outline-dashed outline-[#ffb4a2]" : ""
      }`}
    />
  );
}

function cursorAlFinal(el: HTMLElement) {
  const sel = window.getSelection();
  if (!sel) return;
  const r = document.createRange();
  r.selectNodeContents(el);
  r.collapse(false);
  sel.removeAllRanges();
  sel.addRange(r);
}

/** Pone el foco en el texto y lo deja todo elegido: para escribir encima de una vez. */
export function elegirTodo(el: HTMLElement | null) {
  if (!el) return;
  el.focus();
  const sel = window.getSelection();
  if (!sel) return;
  const r = document.createRange();
  r.selectNodeContents(el);
  sel.removeAllRanges();
  sel.addRange(r);
}
