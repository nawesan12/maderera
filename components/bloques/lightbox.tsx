"use client";

import Image from "next/image";
import { useCallback, useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { ChevronLeft, ChevronRight, X } from "lucide-react";

export interface FotoGrande {
  url: string;
  alt: string | null;
}

/**
 * La vista grande de una foto, que se recorre.
 *
 * Con las flechas de la pantalla, con las del teclado y deslizando el dedo
 * en el teléfono; Escape, la X o tocar afuera la cierran y el foco vuelve a
 * la foto que la abrió. Es un diálogo modal: el foco no se escapa a la
 * página de atrás, y la página no se mueve mientras está abierta.
 */
export function Lightbox({
  fotos,
  inicial,
  alCerrar,
}: {
  fotos: FotoGrande[];
  inicial: number;
  alCerrar: () => void;
}) {
  const [actual, setActual] = useState(inicial);
  const dialogo = useRef<HTMLDivElement>(null);
  const cerrar = useRef<HTMLButtonElement>(null);
  const toque = useRef<{ x: number; y: number } | null>(null);
  const total = fotos.length;

  const mover = useCallback(
    (paso: number) => setActual((i) => (i + paso + total) % total),
    [total],
  );

  useEffect(() => {
    const antes = document.activeElement as HTMLElement | null;
    const overflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    cerrar.current?.focus();
    return () => {
      document.body.style.overflow = overflow;
      antes?.focus?.();
    };
  }, []);

  useEffect(() => {
    function tecla(e: KeyboardEvent) {
      if (e.key === "Escape") {
        e.preventDefault();
        alCerrar();
      } else if (e.key === "ArrowRight") {
        e.preventDefault();
        mover(1);
      } else if (e.key === "ArrowLeft") {
        e.preventDefault();
        mover(-1);
      } else if (e.key === "Tab" && dialogo.current) {
        // El foco da la vuelta adentro del diálogo.
        const enfocables = dialogo.current.querySelectorAll<HTMLElement>("button");
        const primero = enfocables[0];
        const ultimo = enfocables[enfocables.length - 1];
        if (e.shiftKey && document.activeElement === primero) {
          e.preventDefault();
          ultimo.focus();
        } else if (!e.shiftKey && document.activeElement === ultimo) {
          e.preventDefault();
          primero.focus();
        }
      }
    }
    window.addEventListener("keydown", tecla);
    return () => window.removeEventListener("keydown", tecla);
  }, [alCerrar, mover]);

  const foto = fotos[actual];
  if (!foto) return null;
  const siguiente = fotos[(actual + 1) % total];

  return createPortal(
    <div
      ref={dialogo}
      role="dialog"
      aria-modal="true"
      aria-label={`Foto ${actual + 1} de ${total}`}
      className="fixed inset-0 z-[100] flex flex-col bg-[#0b0907] text-white"
      onClick={(e) => {
        if (e.target === e.currentTarget) alCerrar();
      }}
      onTouchStart={(e) => {
        const t = e.touches[0];
        toque.current = { x: t.clientX, y: t.clientY };
      }}
      onTouchEnd={(e) => {
        const inicio = toque.current;
        toque.current = null;
        if (!inicio || total < 2) return;
        const t = e.changedTouches[0];
        const dx = t.clientX - inicio.x;
        const dy = t.clientY - inicio.y;
        // Un deslizamiento claro y más de costado que de arriba abajo.
        if (Math.abs(dx) > 50 && Math.abs(dx) > Math.abs(dy) * 1.5) mover(dx < 0 ? 1 : -1);
        else if (dy > 90 && Math.abs(dy) > Math.abs(dx) * 1.5) alCerrar();
      }}
    >
      <div className="flex items-center justify-between gap-4 px-4 py-3 sm:px-6">
        <p className="tabular text-sm text-white/70" aria-live="polite">
          {actual + 1} / {total}
        </p>
        <button
          ref={cerrar}
          type="button"
          onClick={alCerrar}
          className="grid h-11 w-11 place-items-center rounded-full bg-white/10 transition-colors hover:bg-white/20 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white"
          aria-label="Cerrar"
        >
          <X className="h-5 w-5" />
        </button>
      </div>

      <div
        className="relative flex-1"
        onClick={(e) => {
          if (e.target === e.currentTarget) alCerrar();
        }}
      >
        <Image
          key={foto.url}
          src={foto.url}
          alt={foto.alt ?? ""}
          fill
          sizes="100vw"
          className="animate-in fade-in object-contain duration-200"
          priority
        />
        {/* La que sigue se pide antes, para que pasar sea instantáneo. */}
        {siguiente && siguiente.url !== foto.url && (
          <Image src={siguiente.url} alt="" fill sizes="100vw" className="invisible object-contain" aria-hidden />
        )}

        {total > 1 && (
          <>
            <button
              type="button"
              onClick={() => mover(-1)}
              className="absolute left-2 top-1/2 hidden h-12 w-12 -translate-y-1/2 place-items-center rounded-full bg-white/10 transition-colors hover:bg-white/20 focus-visible:outline-2 focus-visible:outline-white sm:grid"
              aria-label="Foto anterior"
            >
              <ChevronLeft className="h-6 w-6" />
            </button>
            <button
              type="button"
              onClick={() => mover(1)}
              className="absolute right-2 top-1/2 hidden h-12 w-12 -translate-y-1/2 place-items-center rounded-full bg-white/10 transition-colors hover:bg-white/20 focus-visible:outline-2 focus-visible:outline-white sm:grid"
              aria-label="Foto siguiente"
            >
              <ChevronRight className="h-6 w-6" />
            </button>
          </>
        )}
      </div>

      <div className="flex min-h-16 items-center justify-between gap-3 px-4 py-3 sm:justify-center sm:px-6">
        {total > 1 && (
          <button
            type="button"
            onClick={() => mover(-1)}
            className="grid h-11 w-11 shrink-0 place-items-center rounded-full bg-white/10 sm:hidden"
            aria-label="Foto anterior"
          >
            <ChevronLeft className="h-5 w-5" />
          </button>
        )}
        <p className="max-w-2xl text-center text-sm leading-snug text-white/85">{foto.alt}</p>
        {total > 1 && (
          <button
            type="button"
            onClick={() => mover(1)}
            className="grid h-11 w-11 shrink-0 place-items-center rounded-full bg-white/10 sm:hidden"
            aria-label="Foto siguiente"
          >
            <ChevronRight className="h-5 w-5" />
          </button>
        )}
      </div>
    </div>,
    document.body,
  );
}
