"use client";

import { useRef } from "react";
import { Camera } from "lucide-react";

/**
 * «Sacar una foto» en el teléfono: abre la cámara de atrás directo, sin pasar
 * por la galería (casos de la dueña, 6: cargar un producto con la foto
 * sacada en el momento). En la computadora no aparece: no hay cámara que
 * apuntar a una placa.
 */
export function SacarFoto({ alSacar, deshabilitado }: { alSacar: (archivos: FileList) => void; deshabilitado?: boolean }) {
  const ref = useRef<HTMLInputElement>(null);
  return (
    <label
      className={`hidden min-h-12 w-full cursor-pointer items-center justify-center gap-2 rounded-xl bg-accion px-4 text-base font-semibold text-white transition-colors hover:bg-accion-hover pointer-coarse:flex ${
        deshabilitado ? "pointer-events-none opacity-60" : ""
      }`}
    >
      <Camera className="h-5 w-5" aria-hidden />
      Sacar una foto
      <input
        ref={ref}
        type="file"
        accept="image/*"
        capture="environment"
        className="sr-only"
        disabled={deshabilitado}
        onChange={(e) => {
          if (e.target.files?.length) alSacar(e.target.files);
          if (ref.current) ref.current.value = "";
        }}
      />
    </label>
  );
}
