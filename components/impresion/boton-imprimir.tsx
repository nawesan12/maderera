"use client";

import { Printer } from "lucide-react";

export function BotonImprimir() {
  return (
    <button
      type="button"
      onClick={() => window.print()}
      className="boton-accion inline-flex h-11 items-center gap-2 rounded-xl px-5 text-base font-medium"
    >
      <Printer className="h-5 w-5" aria-hidden />
      Imprimir o guardar en PDF
    </button>
  );
}
