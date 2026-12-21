"use client";

import { useEffect, useRef, useState } from "react";
import { Check, Link2, MessageCircle, Share2 } from "lucide-react";

export interface TextosDeCompartir {
  compartir: string;
  whatsapp: string;
  copiar: string;
  copiado: string;
  /** Ya con el nombre del producto. */
  mensaje: string;
}

/**
 * «Compartir» en la ficha (casos de la cuarta tanda, 62). En el teléfono abre
 * el menú de compartir del sistema (WhatsApp, Instagram, lo que tenga); en
 * la computadora, «Mandar por WhatsApp» y «Copiar el link». El link es el de
 * la ficha: WhatsApp lo muestra con la foto, el nombre y, si hay precio de
 * público, desde cuánto sale (app/og/producto).
 */
export function CompartirProducto({ url, titulo, textos }: { url: string; titulo: string; textos: TextosDeCompartir }) {
  const [abierto, setAbierto] = useState(false);
  const [copiado, setCopiado] = useState(false);
  const caja = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!abierto) return;
    const cerrar = (e: MouseEvent | KeyboardEvent) => {
      if (e instanceof KeyboardEvent ? e.key === "Escape" : !caja.current?.contains(e.target as Node)) setAbierto(false);
    };
    document.addEventListener("mousedown", cerrar);
    document.addEventListener("keydown", cerrar);
    return () => {
      document.removeEventListener("mousedown", cerrar);
      document.removeEventListener("keydown", cerrar);
    };
  }, [abierto]);

  async function compartir() {
    // El menú del sistema solo donde de verdad hay uno: en el teléfono.
    const tactil = window.matchMedia("(pointer: coarse)").matches;
    if (tactil && navigator.share) {
      try {
        await navigator.share({ title: titulo, text: textos.mensaje, url });
        return;
      } catch (e) {
        if ((e as Error)?.name === "AbortError") return;
      }
    }
    setAbierto((v) => !v);
  }

  async function copiar() {
    try {
      await navigator.clipboard.writeText(url);
      setCopiado(true);
      setTimeout(() => {
        setCopiado(false);
        setAbierto(false);
      }, 1600);
    } catch {
      // Sin portapapeles: el link sigue en la barra de direcciones.
    }
  }

  const opcion =
    "flex min-h-11 w-full items-center gap-3 rounded-lg px-3 text-left text-[15px] font-medium transition-colors hover:bg-hundida";

  return (
    <div ref={caja} className="relative inline-block">
      <button
        type="button"
        onClick={compartir}
        aria-expanded={abierto}
        className="inline-flex h-11 items-center gap-2 rounded-[10px] border border-linea bg-card px-4 text-[15px] font-semibold transition-colors hover:bg-hundida"
      >
        <Share2 className="h-[18px] w-[18px]" aria-hidden />
        {textos.compartir}
      </button>
      {abierto && (
        <div className="absolute left-0 top-full z-20 mt-2 w-64 rounded-xl border border-linea bg-card p-1.5 shadow-lg">
          <a
            href={`https://wa.me/?text=${encodeURIComponent(`${textos.mensaje} ${url}`)}`}
            target="_blank"
            rel="noopener noreferrer"
            onClick={() => setAbierto(false)}
            className={opcion}
          >
            <MessageCircle className="h-5 w-5 text-verde-whatsapp" aria-hidden />
            {textos.whatsapp}
          </a>
          <button type="button" onClick={copiar} className={opcion}>
            {copiado ? <Check className="h-5 w-5 text-brand-green" aria-hidden /> : <Link2 className="h-5 w-5" aria-hidden />}
            <span aria-live="polite">{copiado ? textos.copiado : textos.copiar}</span>
          </button>
        </div>
      )}
    </div>
  );
}
