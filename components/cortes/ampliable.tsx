"use client";

import { useEffect, useRef, useState } from "react";
import { X } from "lucide-react";

/**
 * El dibujo de una placa que se toca para verlo a pantalla completa. En el
 * teléfono, vertical, la placa (que es apaisada) se gira para que ocupe todo
 * el alto: a 375 px el plano medía 120 px y sus medidas no se leían (mes
 * simulado, M2S2-105). En papel no cambia nada.
 *
 * Con el teclado se comporta como cualquier diálogo: al abrirse el foco va a
 * «Cerrar», Tab no se escapa a la pantalla de atrás (que el lector de
 * pantalla seguía leyendo), y al cerrarse vuelve al dibujo que lo abrió.
 */
export function Ampliable({
  etiqueta,
  proporcion,
  children,
}: {
  etiqueta: string;
  /** Ancho sobre alto del dibujo, para que entre entero en la pantalla. */
  proporcion: number;
  children: React.ReactNode;
}) {
  const [abierto, setAbierto] = useState(false);
  const [vertical, setVertical] = useState(false);
  const disparador = useRef<HTMLButtonElement>(null);
  const cerrar = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    if (!abierto) return;
    const consulta = window.matchMedia("(orientation: portrait)");
    const leer = () => setVertical(consulta.matches);
    leer();
    consulta.addEventListener("change", leer);
    const alTeclado = (e: KeyboardEvent) => {
      if (e.key === "Escape") setAbierto(false);
      // Lo único que se puede tocar adentro es «Cerrar»: Tab se queda ahí.
      if (e.key === "Tab") {
        e.preventDefault();
        cerrar.current?.focus();
      }
    };
    window.addEventListener("keydown", alTeclado);
    cerrar.current?.focus();
    const volverA = disparador.current;
    return () => {
      consulta.removeEventListener("change", leer);
      window.removeEventListener("keydown", alTeclado);
      volverA?.focus();
    };
  }, [abierto]);

  return (
    <>
      <button
        ref={disparador}
        type="button"
        onClick={() => setAbierto(true)}
        aria-label={`Ver ${etiqueta} a pantalla completa`}
        style={{ display: "block", width: "100%", padding: 0, border: 0, background: "none", cursor: "zoom-in" }}
      >
        {children}
      </button>
      {abierto && (
        <div
          role="dialog"
          aria-modal="true"
          aria-label={etiqueta}
          className="no-imprimir"
          onClick={() => setAbierto(false)}
          style={{ position: "fixed", inset: 0, zIndex: 50, background: "#fff", overflow: "hidden" }}
        >
          <div
            style={
              vertical
                ? {
                    position: "absolute",
                    top: 0,
                    left: "100vw",
                    width: "100dvh",
                    height: "100vw",
                    transform: "rotate(90deg)",
                    transformOrigin: "top left",
                    display: "flex",
                    alignItems: "center",
                    padding: 12,
                    boxSizing: "border-box",
                  }
                : { position: "absolute", inset: 0, display: "flex", alignItems: "center", padding: 12 }
            }
          >
            <div
              style={{
                margin: "0 auto",
                width: vertical
                  ? `min(100dvh - 24px, (100vw - 24px) * ${proporcion})`
                  : `min(100vw - 24px, (100dvh - 24px) * ${proporcion})`,
              }}
            >
              {children}
            </div>
          </div>
          <button
            ref={cerrar}
            type="button"
            onClick={() => setAbierto(false)}
            aria-label="Cerrar"
            style={{
              position: "absolute",
              top: 12,
              right: 12,
              width: 44,
              height: 44,
              borderRadius: 22,
              border: "1px solid #ccc",
              background: "#fff",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
            }}
          >
            <X style={{ width: 22, height: 22 }} aria-hidden="true" />
          </button>
        </div>
      )}
    </>
  );
}
