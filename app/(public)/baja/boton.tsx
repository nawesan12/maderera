"use client";

import { useState, useTransition } from "react";
import { Loader2 } from "lucide-react";
import { confirmarBaja } from "./actions";

export interface TextosDeLaBaja {
  explicacion: string;
  boton: string;
  listo: string;
  listoTexto: string;
  deshacer: string;
}

export function BotonDeBaja({
  e,
  t,
  dadoDeBaja,
  textos,
}: {
  e: string;
  t: string;
  dadoDeBaja: boolean;
  /** Textos y fotos del sitio › Dejar de recibir novedades. */
  textos: TextosDeLaBaja;
}) {
  const [baja, setBaja] = useState(dadoDeBaja);
  const [error, setError] = useState<string | null>(null);
  const [pendiente, empezar] = useTransition();

  function cambiar(recibir: boolean) {
    empezar(async () => {
      const r = await confirmarBaja(e, t, recibir);
      if (r.error) setError(r.error);
      else setBaja(!recibir);
    });
  }

  return (
    <div className="mt-6" aria-live="polite">
      {baja ? (
        <>
          <p className="text-lg font-medium">{textos.listo}</p>
          <p className="mt-1 text-texto-2">{textos.listoTexto}</p>
          <button type="button" onClick={() => cambiar(true)} disabled={pendiente} className="mt-4 inline-flex min-h-11 items-center text-base font-medium text-acento-texto underline-offset-4 hover:underline disabled:opacity-60">
            {textos.deshacer}
          </button>
        </>
      ) : (
        <>
          <p className="mb-5 text-texto-2">
            {textos.explicacion}
          </p>
          <button
            type="button"
            onClick={() => cambiar(false)}
            disabled={pendiente}
            className="inline-flex h-12 items-center gap-2 rounded-full bg-accion px-6 text-base font-semibold text-white transition-colors hover:bg-brand-orange-dark disabled:opacity-60"
          >
            {pendiente && <Loader2 className="h-5 w-5 animate-spin" />}
            {textos.boton}
          </button>
        </>
      )}
      {error && <p role="alert" className="estado-problema mt-3 font-medium">{error}</p>}
    </div>
  );
}
