"use client";

import { useActionState, useState } from "react";
import { Eye, EyeOff, Loader2 } from "lucide-react";
import { cambiarClave, type EstadoAccion } from "@/app/(public)/mi-cuenta/actions";

export function CambiarContrasena({ pideLaActual }: { pideLaActual: boolean }) {
  const [estado, accion, guardando] = useActionState<EstadoAccion, FormData>(cambiarClave, {});
  return (
    <form action={accion} className="tarjeta space-y-4 p-5">
      {pideLaActual && <Campo nombre="actual" etiqueta="Contraseña actual" autoComplete="current-password" />}
      <Campo nombre="nueva" etiqueta="Contraseña nueva" autoComplete="new-password" />
      <Campo nombre="repetida" etiqueta="La nueva, otra vez" autoComplete="new-password" />
      <button
        type="submit"
        disabled={guardando}
        className="boton-accion inline-flex h-12 items-center gap-2 rounded-xl px-6 text-base font-semibold disabled:opacity-60"
      >
        {guardando && <Loader2 className="h-5 w-5 animate-spin" aria-hidden />}
        Guardar la contraseña
      </button>
      {estado.error && (
        <p role="alert" className="text-base text-destructive">
          {estado.error}
        </p>
      )}
      {estado.ok && (
        <p role="status" className="text-base text-brand-green">
          {estado.ok}
        </p>
      )}
    </form>
  );
}

/*
 * Con «Ver» se lee lo que se escribió: en el teléfono una letra mal tocada
 * no se ve y la contraseña nueva quedaba distinta de la que creía haber
 * puesto. El mínimo va a la vista: antes lo decía solo el aviso del
 * navegador al tocar Guardar (objeciones de la dueña, 21/12).
 */
function Campo({ nombre, etiqueta, autoComplete }: { nombre: string; etiqueta: string; autoComplete: string }) {
  const [ver, setVer] = useState(false);
  const nueva = nombre !== "actual";
  return (
    <div>
      <div className="flex items-baseline justify-between gap-3">
        <label htmlFor={`clave-${nombre}`} className="text-base font-medium">
          {etiqueta}
        </label>
        {nombre === "nueva" && (
          <span id="clave-minimo" className="text-sm text-texto-2">
            8 o más caracteres
          </span>
        )}
      </div>
      <div className="relative mt-1.5">
        <input
          id={`clave-${nombre}`}
          type={ver ? "text" : "password"}
          name={nombre}
          required
          minLength={nueva ? 8 : 1}
          autoComplete={autoComplete}
          aria-describedby={nombre === "nueva" ? "clave-minimo" : undefined}
          autoCapitalize="none"
          autoCorrect="off"
          spellCheck={false}
          className="h-12 w-full rounded-xl border border-linea bg-background pl-3 pr-14 text-base"
        />
        <button
          type="button"
          onClick={() => setVer((v) => !v)}
          aria-label={ver ? `Ocultar ${etiqueta.toLowerCase()}` : `Ver ${etiqueta.toLowerCase()}`}
          aria-pressed={ver}
          className="absolute inset-y-0 right-0 inline-flex w-12 items-center justify-center rounded-r-xl text-texto-2 hover:text-foreground"
        >
          {ver ? <EyeOff className="h-5 w-5" aria-hidden /> : <Eye className="h-5 w-5" aria-hidden />}
        </button>
      </div>
    </div>
  );
}
