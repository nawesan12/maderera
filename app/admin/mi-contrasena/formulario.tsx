"use client";

import { useActionState } from "react";
import { Loader2 } from "lucide-react";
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

function Campo({ nombre, etiqueta, autoComplete }: { nombre: string; etiqueta: string; autoComplete: string }) {
  return (
    <label className="block">
      <span className="text-base font-medium">{etiqueta}</span>
      <input
        type="password"
        name={nombre}
        required
        minLength={nombre === "actual" ? 1 : 8}
        autoComplete={autoComplete}
        className="mt-1.5 h-12 w-full rounded-xl border border-linea bg-background px-3 text-base"
      />
    </label>
  );
}
